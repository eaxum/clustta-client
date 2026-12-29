package main

import (
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
)

const progressBarWidth = 20

var spinnerFrames = []rune{'|', '/', '-', '\\'}

func isTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	info, err := f.Stat()
	if err != nil {
		return false
	}
	return (info.Mode() & os.ModeCharDevice) != 0
}

type progressReporter struct {
	mu           sync.Mutex
	w            io.Writer
	tty          bool
	silent       bool
	frame        int
	lastWidth    int
	lastStage    string
	lastProgress int
	drew         bool
}

func newProgressReporter(w io.Writer, silent bool) *progressReporter {
	return &progressReporter{
		w:            w,
		tty:          isTerminal(w),
		silent:       silent,
		lastProgress: -1,
	}
}

func (r *progressReporter) Callback() func(string, int) {
	if r == nil || r.silent {
		return nil
	}
	return r.Update
}

func (r *progressReporter) Update(stage string, progress int) {
	if r == nil || r.silent {
		return
	}
	if progress < 0 {
		progress = 0
	}
	if progress > 100 {
		progress = 100
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	if !r.tty {
		if stage == r.lastStage && progress == r.lastProgress {
			return
		}
		r.lastStage = stage
		r.lastProgress = progress
		_, _ = fmt.Fprintf(r.w, "[%3d%%] %s\n", progress, stage)
		return
	}

	r.lastStage = stage
	r.lastProgress = progress
	spin := spinnerFrames[r.frame%len(spinnerFrames)]
	r.frame++

	filled := (progress * progressBarWidth) / 100
	var bar strings.Builder
	bar.Grow(progressBarWidth)
	for i := 0; i < progressBarWidth; i++ {
		switch {
		case i < filled:
			bar.WriteByte('=')
		case i == filled && progress < 100:
			bar.WriteByte('>')
		default:
			bar.WriteByte(' ')
		}
	}

	line := fmt.Sprintf("%c [%s] %3d%% %s", spin, bar.String(), progress, stage)
	pad := ""
	if r.lastWidth > len(line) {
		pad = strings.Repeat(" ", r.lastWidth-len(line))
	}
	r.lastWidth = len(line)
	r.drew = true
	_, _ = fmt.Fprintf(r.w, "\r%s%s", line, pad)
}

func (r *progressReporter) Finish() {
	if r == nil || r.silent {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.tty || !r.drew {
		return
	}
	_, _ = fmt.Fprintf(r.w, "\r%s\r", strings.Repeat(" ", r.lastWidth))
	r.lastWidth = 0
	r.drew = false
}
