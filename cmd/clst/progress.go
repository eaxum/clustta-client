package main

import (
	"fmt"
	"io"
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	progressBarWidth = 20
	spinnerInterval  = 100 * time.Millisecond

	ansiBlue  = "\x1b[34m"
	ansiGreen = "\x1b[32m"
	ansiReset = "\x1b[0m"
)

var (
	spinnerFrames  = []rune{'|', '/', '-', '\\'}
	dataSavedRegex = regexp.MustCompile(`Data saved:[^(]*\(([0-9]+(?:\.[0-9]+)?)%\)`)
)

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

func parseSavedPercent(stage string) float64 {
	match := dataSavedRegex.FindStringSubmatch(stage)
	if len(match) < 2 {
		return 0
	}
	pct, err := strconv.ParseFloat(match[1], 64)
	if err != nil || pct < 0 {
		return 0
	}
	if pct > 100 {
		return 100
	}
	return pct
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
	savedPct     float64
	hasPercent   bool
	drew         bool
	started      bool
	stopOnce     sync.Once
	done         chan struct{}
}

func newProgressReporter(w io.Writer, silent bool) *progressReporter {
	return &progressReporter{
		w:            w,
		tty:          isTerminal(w),
		silent:       silent,
		lastProgress: -1,
		done:         make(chan struct{}),
	}
}

func (r *progressReporter) Callback() func(string, int) {
	if r == nil || r.silent {
		return nil
	}
	return r.Update
}

// Start begins displaying an animated spinner immediately for indeterminate async work.
func (r *progressReporter) Start(initialStage string) {
	if r == nil || r.silent {
		return
	}
	r.mu.Lock()
	r.lastStage = initialStage
	r.hasPercent = false
	r.savedPct = 0
	if !r.tty {
		r.mu.Unlock()
		return
	}
	r.drawLocked()
	alreadyStarted := r.started
	r.started = true
	r.mu.Unlock()

	if alreadyStarted {
		return
	}
	go func() {
		ticker := time.NewTicker(spinnerInterval)
		defer ticker.Stop()
		for {
			select {
			case <-r.done:
				return
			case <-ticker.C:
				r.mu.Lock()
				r.drawLocked()
				r.mu.Unlock()
			}
		}
	}()
}

func (r *progressReporter) Update(stage string, progress int) {
	r.UpdateWithSaved(stage, progress, parseSavedPercent(stage))
}

func (r *progressReporter) UpdateWithSaved(stage string, progress int, savedPct float64) {
	if r == nil || r.silent {
		return
	}
	if progress < 0 {
		progress = 0
	}
	if progress > 100 {
		progress = 100
	}
	if savedPct < 0 {
		savedPct = 0
	}
	if savedPct > 100 {
		savedPct = 100
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	if !r.tty {
		if stage == r.lastStage && progress == r.lastProgress {
			return
		}
		r.lastStage = stage
		r.lastProgress = progress
		r.savedPct = savedPct
		r.hasPercent = true
		_, _ = fmt.Fprintf(r.w, "[%3d%%] %s\n", progress, stage)
		return
	}

	r.lastStage = stage
	r.lastProgress = progress
	r.savedPct = savedPct
	r.hasPercent = progress > 0
	r.drawLocked()
}

func (r *progressReporter) drawLocked() {
	spin := spinnerFrames[r.frame%len(spinnerFrames)]
	r.frame++

	var line string
	var visibleWidth int
	if r.hasPercent {
		filled := (r.lastProgress * progressBarWidth) / 100
		if r.savedPct > 0 {
			savedCols := int(math.Round(float64(filled) * r.savedPct / 100.0))
			if savedCols > filled {
				savedCols = filled
			}
			downloadedCols := filled - savedCols
			emptyCols := progressBarWidth - filled
			bar := ansiBlue + strings.Repeat("=", downloadedCols) +
				ansiGreen + strings.Repeat("=", savedCols) +
				ansiReset + strings.Repeat(" ", emptyCols)
			suffix := fmt.Sprintf(" %3d%% %s", r.lastProgress, r.lastStage)
			line = fmt.Sprintf("%c [%s]%s", spin, bar, suffix)
			visibleWidth = 4 + progressBarWidth + utf8.RuneCountInString(suffix)
		} else {
			var bar strings.Builder
			bar.Grow(progressBarWidth)
			for i := 0; i < progressBarWidth; i++ {
				switch {
				case i < filled:
					bar.WriteByte('=')
				case i == filled && r.lastProgress < 100:
					bar.WriteByte('>')
				default:
					bar.WriteByte(' ')
				}
			}
			line = fmt.Sprintf("%c [%s] %3d%% %s", spin, bar.String(), r.lastProgress, r.lastStage)
			visibleWidth = utf8.RuneCountInString(line)
		}
	} else {
		line = fmt.Sprintf("%c %s", spin, r.lastStage)
		visibleWidth = utf8.RuneCountInString(line)
	}

	pad := ""
	if r.lastWidth > visibleWidth {
		pad = strings.Repeat(" ", r.lastWidth-visibleWidth)
	}
	r.lastWidth = visibleWidth
	r.drew = true
	_, _ = fmt.Fprintf(r.w, "\r%s%s", line, pad)
}

func (r *progressReporter) Finish() {
	if r == nil || r.silent {
		return
	}
	r.stopOnce.Do(func() {
		close(r.done)
	})
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.tty || !r.drew {
		return
	}
	_, _ = fmt.Fprintf(r.w, "\r%s\r", strings.Repeat(" ", r.lastWidth))
	r.lastWidth = 0
	r.drew = false
}
