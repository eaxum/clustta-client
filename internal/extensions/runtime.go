package extensions

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/dop251/goja"
)

const (
	defaultInvocationTimeout = 10 * time.Minute
	defaultHTTPTimeout       = 10 * time.Minute
	maxHTTPResponseSize      = 16 << 20
	maxExtensionSleep        = 2 * time.Second
)

var methodCapabilities = map[string]string{
	"getProjects":           "projects.read",
	"getProjectCollections": "hierarchy.read",
	"getProjectAssets":      "tasks.read",
	"getCollectionTypes":    "types.read",
	"getAssetTypes":         "types.read",
	"getTaskStatuses":       "statuses.read",
	"updateAssetStatus":     "task.status.write",
	"uploadPreview":         "preview.upload",
	"getExternalEntityURL":  "entity-url.read",
}

// BrokerConfig contains native-only request state hidden from JavaScript.
type BrokerConfig struct {
	APIURL        string            `json:"apiUrl"`
	AccessToken   string            `json:"accessToken"`
	Header        string            `json:"header"`
	Scheme        string            `json:"scheme"`
	AllowedFiles  []string          `json:"allowedFiles,omitempty"`
	ExtraHeaders  map[string]string `json:"extraHeaders,omitempty"`
	RequestTimout time.Duration     `json:"-"`
}

// ProgressFunc receives extension-owned upload progress.
type ProgressFunc func(bytesSent, totalBytes int64)

// Runtime executes one validated extension through a capability-limited SDK.
type Runtime struct {
	manifest   Manifest
	vm         *goja.Runtime
	handlers   *goja.Object
	broker     *httpBroker
	invocation time.Duration
}

// NewRuntime loads an installed extension and prepares its restricted SDK.
func NewRuntime(extensionPath string, brokerConfig BrokerConfig, onProgress ProgressFunc) (*Runtime, error) {
	manifestData, err := os.ReadFile(filepath.Join(extensionPath, manifestFileName))
	if err != nil {
		return nil, fmt.Errorf("read extension manifest: %w", err)
	}
	manifest, err := ParseManifest(manifestData)
	if err != nil {
		return nil, err
	}
	entrypointPath := filepath.Join(extensionPath, filepath.FromSlash(manifest.Entrypoint))
	entrypoint, err := os.ReadFile(entrypointPath)
	if err != nil {
		return nil, fmt.Errorf("read extension entrypoint: %w", err)
	}

	vm := goja.New()
	vm.SetFieldNameMapper(goja.TagFieldNameMapper("json", true))
	runtime := &Runtime{
		manifest:   manifest,
		vm:         vm,
		broker:     newHTTPBroker(manifest, brokerConfig, onProgress),
		invocation: defaultInvocationTimeout,
	}
	if err := runtime.installSDK(); err != nil {
		return nil, err
	}
	if _, err := vm.RunScript(manifest.Entrypoint, string(entrypoint)); err != nil {
		return nil, fmt.Errorf("load extension %s: %w", manifest.ID, err)
	}
	if runtime.handlers == nil {
		return nil, errors.New("extension entrypoint did not call clustta.register")
	}
	return runtime, nil
}

// Invoke calls one named extension handler with JSON-compatible parameters.
func (r *Runtime) Invoke(method string, params json.RawMessage) (json.RawMessage, error) {
	if !extensionMethodPattern.MatchString(method) {
		return nil, fmt.Errorf("invalid extension method %q", method)
	}
	requiredCapability, knownMethod := methodCapabilities[method]
	if !knownMethod {
		return nil, fmt.Errorf("extension method is not part of integration API version 1: %s", method)
	}
	if !r.hasCapability(requiredCapability) {
		return nil, fmt.Errorf("extension method %s requires capability %s", method, requiredCapability)
	}
	handlerValue := r.handlers.Get(method)
	handler, ok := goja.AssertFunction(handlerValue)
	if !ok {
		return nil, fmt.Errorf("extension method is not supported: %s", method)
	}
	var input any
	if len(params) > 0 && string(params) != "null" {
		if err := json.Unmarshal(params, &input); err != nil {
			return nil, fmt.Errorf("decode extension parameters: %w", err)
		}
	}
	timer := time.AfterFunc(r.invocation, func() {
		r.vm.Interrupt("extension invocation timed out")
	})
	defer timer.Stop()
	result, err := handler(goja.Undefined(), r.vm.ToValue(input))
	if err != nil {
		return nil, fmt.Errorf("extension %s %s failed: %w", r.manifest.ID, method, err)
	}
	if _, isPromise := result.Export().(*goja.Promise); isPromise {
		return nil, errors.New("extension handlers must return synchronously in integration API version 1")
	}
	encoded, err := json.Marshal(result.Export())
	if err != nil {
		return nil, fmt.Errorf("encode extension result: %w", err)
	}
	return encoded, nil
}

func (r *Runtime) installSDK() error {
	sdk := r.vm.NewObject()
	if err := sdk.Set("register", func(call goja.FunctionCall) goja.Value {
		if r.handlers != nil {
			panic(r.vm.NewTypeError("clustta.register may only be called once"))
		}
		if len(call.Arguments) != 1 {
			panic(r.vm.NewTypeError("clustta.register requires one handler object"))
		}
		handlers := call.Argument(0).ToObject(r.vm)
		r.handlers = handlers
		return goja.Undefined()
	}); err != nil {
		return err
	}
	if err := sdk.Set("http", func(call goja.FunctionCall) goja.Value {
		request := extensionHTTPRequest{}
		if err := r.vm.ExportTo(call.Argument(0), &request); err != nil {
			panic(r.vm.NewTypeError("invalid HTTP request: %s", err))
		}
		response, err := r.broker.request(request)
		if err != nil {
			panic(r.vm.NewGoError(err))
		}
		return r.vm.ToValue(response.sdkValue())
	}); err != nil {
		return err
	}
	if err := sdk.Set("upload", func(call goja.FunctionCall) goja.Value {
		if !r.hasCapability("preview.upload") {
			panic(r.vm.NewGoError(errors.New("preview upload capability is not declared")))
		}
		request := extensionUploadRequest{}
		if err := r.vm.ExportTo(call.Argument(0), &request); err != nil {
			panic(r.vm.NewTypeError("invalid upload request: %s", err))
		}
		response, err := r.broker.upload(request)
		if err != nil {
			panic(r.vm.NewGoError(err))
		}
		return r.vm.ToValue(response.sdkValue())
	}); err != nil {
		return err
	}
	if err := sdk.Set("uploadRaw", func(call goja.FunctionCall) goja.Value {
		if !r.hasCapability("preview.upload") {
			panic(r.vm.NewGoError(errors.New("preview upload capability is not declared")))
		}
		request := extensionRawUploadRequest{}
		if err := r.vm.ExportTo(call.Argument(0), &request); err != nil {
			panic(r.vm.NewTypeError("invalid raw upload request: %s", err))
		}
		response, err := r.broker.uploadRaw(request)
		if err != nil {
			panic(r.vm.NewGoError(err))
		}
		return r.vm.ToValue(response.sdkValue())
	}); err != nil {
		return err
	}
	if err := sdk.Set("sleep", func(milliseconds int64) {
		duration := time.Duration(milliseconds) * time.Millisecond
		if duration < 0 || duration > maxExtensionSleep {
			panic(r.vm.NewTypeError("sleep duration must be between 0 and %d milliseconds", maxExtensionSleep.Milliseconds()))
		}
		time.Sleep(duration)
	}); err != nil {
		return err
	}
	if err := sdk.Set("hasCapability", func(capability string) bool {
		return r.hasCapability(capability)
	}); err != nil {
		return err
	}
	return r.vm.Set("clustta", sdk)
}

func (r *Runtime) hasCapability(capability string) bool {
	for _, declared := range r.manifest.Capabilities {
		if declared == capability {
			return true
		}
	}
	return false
}

type extensionHTTPRequest struct {
	Method  string            `json:"method"`
	Path    string            `json:"path"`
	Body    any               `json:"body,omitempty"`
	Headers map[string]string `json:"headers,omitempty"`
}

type extensionUploadRequest struct {
	Method    string            `json:"method"`
	Path      string            `json:"path"`
	FilePath  string            `json:"filePath"`
	FieldName string            `json:"fieldName,omitempty"`
	Fields    map[string]string `json:"fields,omitempty"`
	Headers   map[string]string `json:"headers,omitempty"`
}

type extensionRawUploadRequest struct {
	Method             string            `json:"method"`
	Path               string            `json:"path"`
	FilePath           string            `json:"filePath"`
	ContentType        string            `json:"contentType,omitempty"`
	Headers            map[string]string `json:"headers,omitempty"`
	SkipAuthentication bool              `json:"skipAuthentication,omitempty"`
}

type extensionHTTPResponse struct {
	Status int         `json:"status"`
	Body   any         `json:"body"`
	Header http.Header `json:"headers"`
}

func (r extensionHTTPResponse) sdkValue() map[string]any {
	return map[string]any{
		"status":  r.Status,
		"body":    r.Body,
		"headers": r.Header,
	}
}

type httpBroker struct {
	manifest   Manifest
	config     BrokerConfig
	client     *http.Client
	baseURL    *url.URL
	allowed    map[string]struct{}
	delegated  map[string]struct{}
	files      map[string]struct{}
	onProgress ProgressFunc
}

func newHTTPBroker(manifest Manifest, config BrokerConfig, onProgress ProgressFunc) *httpBroker {
	timeout := config.RequestTimout
	if timeout <= 0 {
		timeout = defaultHTTPTimeout
	}
	baseURL, _ := url.Parse(strings.TrimRight(strings.TrimSpace(config.APIURL), "/"))
	allowed := make(map[string]struct{})
	for _, host := range manifest.NetworkHosts {
		if host == "$apiUrl" {
			if baseURL != nil && baseURL.Scheme != "" && baseURL.Host != "" {
				allowed[strings.ToLower(baseURL.Scheme+"://"+baseURL.Host)] = struct{}{}
			}
			continue
		}
		allowed[strings.ToLower(strings.TrimRight(host, "/"))] = struct{}{}
	}
	files := make(map[string]struct{}, len(config.AllowedFiles))
	for _, path := range config.AllowedFiles {
		absolute, err := filepath.Abs(path)
		if err == nil {
			files[filepath.Clean(absolute)] = struct{}{}
		}
	}
	broker := &httpBroker{
		manifest:   manifest,
		config:     config,
		baseURL:    baseURL,
		allowed:    allowed,
		delegated:  make(map[string]struct{}),
		files:      files,
		onProgress: onProgress,
	}
	broker.client = &http.Client{
		Timeout: timeout,
		CheckRedirect: func(request *http.Request, _ []*http.Request) error {
			if !broker.isAllowedURL(request.URL) {
				return errors.New("extension redirect host is not allowed")
			}
			return nil
		},
	}
	return broker
}

func (b *httpBroker) request(input extensionHTTPRequest) (extensionHTTPResponse, error) {
	target, err := b.resolveURL(input.Path)
	if err != nil {
		return extensionHTTPResponse{}, err
	}
	method := strings.ToUpper(strings.TrimSpace(input.Method))
	if method == "" {
		method = http.MethodGet
	}
	var body io.Reader
	if input.Body != nil {
		encoded, err := json.Marshal(input.Body)
		if err != nil {
			return extensionHTTPResponse{}, err
		}
		body = bytes.NewReader(encoded)
	}
	request, err := http.NewRequest(method, target, body)
	if err != nil {
		return extensionHTTPResponse{}, err
	}
	if input.Body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	b.applyHeaders(request, input.Headers, true)
	return b.do(request)
}

func (b *httpBroker) upload(input extensionUploadRequest) (extensionHTTPResponse, error) {
	target, err := b.resolveURL(input.Path)
	if err != nil {
		return extensionHTTPResponse{}, err
	}
	absolute, err := filepath.Abs(input.FilePath)
	if err != nil {
		return extensionHTTPResponse{}, err
	}
	absolute = filepath.Clean(absolute)
	if _, allowed := b.files[absolute]; !allowed {
		return extensionHTTPResponse{}, errors.New("extension attempted to upload an unapproved file")
	}
	file, err := os.Open(absolute)
	if err != nil {
		return extensionHTTPResponse{}, err
	}
	defer file.Close()
	fileInfo, err := file.Stat()
	if err != nil {
		return extensionHTTPResponse{}, err
	}
	fieldName := strings.TrimSpace(input.FieldName)
	if fieldName == "" {
		fieldName = "file"
	}
	prefix := &bytes.Buffer{}
	writer := multipart.NewWriter(prefix)
	for key, value := range input.Fields {
		if err := writer.WriteField(key, value); err != nil {
			return extensionHTTPResponse{}, err
		}
	}
	if _, err := writer.CreateFormFile(fieldName, filepath.Base(absolute)); err != nil {
		return extensionHTTPResponse{}, err
	}
	prefixSize := prefix.Len()
	if err := writer.Close(); err != nil {
		return extensionHTTPResponse{}, err
	}
	prefixBytes := append([]byte(nil), prefix.Bytes()[:prefixSize]...)
	suffixBytes := append([]byte(nil), prefix.Bytes()[prefixSize:]...)
	fileBody := io.Reader(file)
	if b.onProgress != nil {
		fileBody = &uploadProgressReader{
			reader:     file,
			total:      fileInfo.Size(),
			onProgress: b.onProgress,
		}
	}
	body := io.MultiReader(bytes.NewReader(prefixBytes), fileBody, bytes.NewReader(suffixBytes))
	method := strings.ToUpper(strings.TrimSpace(input.Method))
	if method == "" {
		method = http.MethodPost
	}
	request, err := http.NewRequest(method, target, body)
	if err != nil {
		return extensionHTTPResponse{}, err
	}
	request.Header.Set("Content-Type", writer.FormDataContentType())
	request.ContentLength = int64(len(prefixBytes)+len(suffixBytes)) + fileInfo.Size()
	b.applyHeaders(request, input.Headers, true)
	return b.do(request)
}

func (b *httpBroker) uploadRaw(input extensionRawUploadRequest) (extensionHTTPResponse, error) {
	target, err := b.resolveURL(input.Path)
	if err != nil {
		return extensionHTTPResponse{}, err
	}
	file, fileInfo, err := b.openApprovedFile(input.FilePath)
	if err != nil {
		return extensionHTTPResponse{}, err
	}
	defer file.Close()
	body := io.Reader(file)
	if b.onProgress != nil {
		body = &uploadProgressReader{reader: file, total: fileInfo.Size(), onProgress: b.onProgress}
	}
	method := strings.ToUpper(strings.TrimSpace(input.Method))
	if method == "" {
		method = http.MethodPost
	}
	request, err := http.NewRequest(method, target, body)
	if err != nil {
		return extensionHTTPResponse{}, err
	}
	request.ContentLength = fileInfo.Size()
	if input.ContentType != "" {
		request.Header.Set("Content-Type", input.ContentType)
	}
	b.applyHeaders(request, input.Headers, !input.SkipAuthentication)
	response, err := b.do(request)
	delete(b.delegated, target)
	return response, err
}

func (b *httpBroker) openApprovedFile(filePath string) (*os.File, os.FileInfo, error) {
	absolute, err := filepath.Abs(filePath)
	if err != nil {
		return nil, nil, err
	}
	absolute = filepath.Clean(absolute)
	if _, allowed := b.files[absolute]; !allowed {
		return nil, nil, errors.New("extension attempted to upload an unapproved file")
	}
	file, err := os.Open(absolute)
	if err != nil {
		return nil, nil, err
	}
	fileInfo, err := file.Stat()
	if err != nil {
		file.Close()
		return nil, nil, err
	}
	return file, fileInfo, nil
}

func (b *httpBroker) resolveURL(path string) (string, error) {
	if b.baseURL == nil || b.baseURL.Scheme == "" || b.baseURL.Host == "" {
		return "", errors.New("extension API URL is invalid")
	}
	var target *url.URL
	parsed, err := url.Parse(strings.TrimSpace(path))
	if err != nil {
		return "", errors.New("extension request URL is invalid")
	}
	if parsed.IsAbs() {
		target = parsed
	} else {
		if !isSafeAPIPath(parsed.Path) {
			return "", errors.New("extension request path must be absolute")
		}
		target = b.baseURL.ResolveReference(parsed)
	}
	if target.Scheme != "http" && target.Scheme != "https" {
		return "", errors.New("extension request must use HTTP or HTTPS")
	}
	if !b.isAllowedURL(target) {
		return "", fmt.Errorf("extension request host is not allowed: %s", target.Host)
	}
	return target.String(), nil
}

func (b *httpBroker) isAllowedURL(target *url.URL) bool {
	if b.isDeclaredURL(target) {
		return true
	}
	_, delegated := b.delegated[target.String()]
	return delegated
}

func (b *httpBroker) isDeclaredURL(target *url.URL) bool {
	origin := strings.ToLower(target.Scheme + "://" + target.Host)
	_, allowed := b.allowed[origin]
	return allowed
}

func (b *httpBroker) applyHeaders(request *http.Request, extensionHeaders map[string]string, includeAuthentication bool) {
	for key, value := range b.config.ExtraHeaders {
		request.Header.Set(key, value)
	}
	for key, value := range extensionHeaders {
		canonical := http.CanonicalHeaderKey(key)
		if canonical == "Authorization" || canonical == "Proxy-Authorization" || canonical == "Cookie" {
			continue
		}
		request.Header.Set(canonical, value)
	}
	if !includeAuthentication || b.config.AccessToken == "" {
		return
	}
	header := strings.TrimSpace(b.config.Header)
	if header == "" {
		header = "Authorization"
	}
	value := b.config.AccessToken
	if scheme := strings.TrimSpace(b.config.Scheme); scheme != "" {
		value = scheme + " " + value
	}
	request.Header.Set(header, value)
}

func (b *httpBroker) do(request *http.Request) (extensionHTTPResponse, error) {
	response, err := b.client.Do(request)
	if err != nil {
		return extensionHTTPResponse{}, fmt.Errorf("extension HTTP request failed: %w", err)
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, maxHTTPResponseSize+1))
	if err != nil {
		return extensionHTTPResponse{}, err
	}
	if len(data) > maxHTTPResponseSize {
		return extensionHTTPResponse{}, errors.New("extension HTTP response is too large")
	}
	var body any
	if len(data) > 0 && json.Unmarshal(data, &body) != nil {
		body = string(data)
	}
	result := extensionHTTPResponse{Status: response.StatusCode, Body: body, Header: response.Header.Clone()}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		// Only echo bodies from declared API hosts. Delegated (presigned) storage
		// URLs can return error documents containing key ids and signatures.
		if snippet := summarizeErrorBody(data); snippet != "" && b.isDeclaredURL(request.URL) {
			return result, fmt.Errorf("extension HTTP request returned status %d: %s", response.StatusCode, snippet)
		}
		return result, fmt.Errorf("extension HTTP request returned status %d", response.StatusCode)
	}
	if b.isDeclaredURL(request.URL) {
		b.rememberDelegatedURLs(body)
	}
	return result, nil
}

// maxErrorBodyBytes bounds how much of a non-2xx response body is echoed in an error.
const maxErrorBodyBytes = 500

// summarizeErrorBody collapses whitespace in an error response body and truncates
// it to maxErrorBodyBytes on a rune boundary, appending an ellipsis when cut.
func summarizeErrorBody(data []byte) string {
	text := strings.ToValidUTF8(string(data), "\uFFFD")
	text = strings.Join(strings.Fields(text), " ")
	if len(text) <= maxErrorBodyBytes {
		return text
	}
	cut := maxErrorBodyBytes
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}
	return text[:cut] + "…"
}

func (b *httpBroker) rememberDelegatedURLs(value any) {
	switch typed := value.(type) {
	case map[string]any:
		for _, item := range typed {
			b.rememberDelegatedURLs(item)
		}
	case []any:
		for _, item := range typed {
			b.rememberDelegatedURLs(item)
		}
	case string:
		parsed, err := url.Parse(typed)
		if err == nil && parsed.Scheme == "https" && parsed.Host != "" && parsed.User == nil {
			b.delegated[parsed.String()] = struct{}{}
		}
	}
}

type uploadProgressReader struct {
	reader     io.Reader
	total      int64
	read       int64
	onProgress ProgressFunc
}

func (r *uploadProgressReader) Read(buffer []byte) (int, error) {
	count, err := r.reader.Read(buffer)
	r.read += int64(count)
	r.onProgress(r.read, r.total)
	return count, err
}
