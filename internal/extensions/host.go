package extensions

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"runtime/debug"
	"sync"
)

const HostArgument = "--extension-host"

const extensionHostMemoryLimit = 128 << 20

// HostRequest invokes one extension method in an isolated host process.
type HostRequest struct {
	ExtensionPath string          `json:"extensionPath"`
	Method        string          `json:"method"`
	Params        json.RawMessage `json:"params"`
	Broker        BrokerConfig    `json:"broker"`
}

// HostMessage is the JSON-line protocol emitted by the extension host.
type HostMessage struct {
	Type      string          `json:"type"`
	Result    json.RawMessage `json:"result,omitempty"`
	Error     string          `json:"error,omitempty"`
	BytesSent int64           `json:"bytesSent,omitempty"`
	Total     int64           `json:"total,omitempty"`
}

// IsHostProcess reports whether the current process was launched as an extension host.
func IsHostProcess(arguments []string) bool {
	return len(arguments) > 0 && arguments[0] == HostArgument
}

// RunHost serves one invocation from input and exits after writing the result.
func RunHost(input io.Reader, output io.Writer) error {
	runtime.GOMAXPROCS(1)
	debug.SetMemoryLimit(extensionHostMemoryLimit)
	request := HostRequest{}
	if err := json.NewDecoder(io.LimitReader(input, maxHTTPResponseSize)).Decode(&request); err != nil {
		return fmt.Errorf("decode extension host request: %w", err)
	}
	encoder := json.NewEncoder(output)
	var encoderLock sync.Mutex
	emit := func(message HostMessage) error {
		encoderLock.Lock()
		defer encoderLock.Unlock()
		return encoder.Encode(message)
	}
	runtime, err := NewRuntime(request.ExtensionPath, request.Broker, func(sent, total int64) {
		_ = emit(HostMessage{Type: "progress", BytesSent: sent, Total: total})
	})
	if err != nil {
		_ = emit(HostMessage{Type: "result", Error: err.Error()})
		return err
	}
	result, err := runtime.Invoke(request.Method, request.Params)
	if err != nil {
		_ = emit(HostMessage{Type: "result", Error: err.Error()})
		return err
	}
	return emit(HostMessage{Type: "result", Result: result})
}

// ProcessInvoker runs an extension through the current executable's host mode.
type ProcessInvoker struct {
	executable string
}

// NewProcessInvoker creates a host invoker using the installed Clustta executable.
func NewProcessInvoker() (*ProcessInvoker, error) {
	executable, err := os.Executable()
	if err != nil {
		return nil, err
	}
	return &ProcessInvoker{executable: executable}, nil
}

// Invoke starts an isolated extension host and waits for one result.
func (i *ProcessInvoker) Invoke(request HostRequest, onProgress ProgressFunc) (json.RawMessage, error) {
	command := exec.Command(i.executable, HostArgument)
	stdin, err := command.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := command.StdoutPipe()
	if err != nil {
		return nil, err
	}
	stderr, err := command.StderrPipe()
	if err != nil {
		return nil, err
	}
	if err := command.Start(); err != nil {
		return nil, err
	}
	encodeErr := json.NewEncoder(stdin).Encode(request)
	closeErr := stdin.Close()
	if encodeErr != nil {
		_ = command.Process.Kill()
		return nil, encodeErr
	}
	if closeErr != nil {
		_ = command.Process.Kill()
		return nil, closeErr
	}

	message := HostMessage{}
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 64*1024), maxHTTPResponseSize)
	for scanner.Scan() {
		if err := json.Unmarshal(scanner.Bytes(), &message); err != nil {
			_ = command.Process.Kill()
			return nil, fmt.Errorf("decode extension host response: %w", err)
		}
		if message.Type == "progress" {
			if onProgress != nil {
				onProgress(message.BytesSent, message.Total)
			}
			continue
		}
		if message.Type == "result" {
			break
		}
	}
	stderrData, _ := io.ReadAll(io.LimitReader(stderr, 64<<10))
	waitErr := command.Wait()
	if message.Type != "result" {
		if err := scanner.Err(); err != nil {
			return nil, err
		}
		if waitErr != nil {
			return nil, fmt.Errorf("extension host failed: %w: %s", waitErr, string(stderrData))
		}
		return nil, errors.New("extension host exited without a result")
	}
	if message.Error != "" {
		return nil, errors.New(message.Error)
	}
	if waitErr != nil {
		return nil, fmt.Errorf("extension host failed after result: %w", waitErr)
	}
	return message.Result, nil
}
