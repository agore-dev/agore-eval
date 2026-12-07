package ui

import (
	"fmt"
	"os"
	"sync"
)

// Progress is a transient multi-line progress stream. In an interactive
// terminal the lines can be cleared before the final summary; in a pipe they
// stay as ordinary stderr logs.
type Progress struct {
	mu      sync.Mutex
	lines   int
	enabled bool
}

func NewProgress(enabled bool) *Progress {
	return &Progress{enabled: enabled}
}

func (p *Progress) Line(line string) {
	if p == nil || !p.enabled {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	fmt.Fprintln(os.Stderr, line)
	p.lines++
}

// Clear removes the progress lines from an interactive terminal. It is a
// no-op for pipes so CI logs keep the per-result history.
func (p *Progress) Clear() {
	if p == nil || !p.enabled || !interactive {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.lines == 0 {
		return
	}
	fmt.Fprintf(os.Stderr, "\033[%dA\033[J", p.lines)
	p.lines = 0
}
