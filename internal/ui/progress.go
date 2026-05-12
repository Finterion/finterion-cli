package ui

import (
	"fmt"
	"strings"
	"sync"
	"time"
)

// ProgressBar is a minimal, dependency-free progress bar for upload chunks.
// It is safe to call Add concurrently.
type ProgressBar struct {
	label   string
	total   int64
	width   int

	mu      sync.Mutex
	current int64
	done    bool
	start   time.Time
}

// NewProgressBar creates a bar; pass total=0 for an indeterminate spinner.
func NewProgressBar(label string, total int64) *ProgressBar {
	return &ProgressBar{label: label, total: total, width: 20, start: time.Now()}
}

// Add advances the bar by n bytes and redraws.
func (p *ProgressBar) Add(n int64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.current += n
	p.draw()
}

// Finish redraws as 100% and emits a newline.
func (p *ProgressBar) Finish() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.done {
		return
	}
	p.done = true
	if p.total > 0 {
		p.current = p.total
	}
	p.draw()
	if !JSON() {
		fmt.Fprintln(Stdout())
	}
}

func (p *ProgressBar) draw() {
	if JSON() {
		return
	}
	var bar string
	if p.total > 0 {
		ratio := float64(p.current) / float64(p.total)
		if ratio > 1 {
			ratio = 1
		}
		filled := int(ratio * float64(p.width))
		bar = "[" + strings.Repeat("█", filled) + strings.Repeat(" ", p.width-filled) + "]"
		fmt.Fprintf(Stdout(), "\r↑ Uploaded  %-32s  %9s  %s %3.0f%%",
			p.label, humanBytes(p.current)+"/"+humanBytes(p.total), bar, ratio*100)
	} else {
		fmt.Fprintf(Stdout(), "\r↑ Uploaded  %-32s  %9s  ...",
			p.label, humanBytes(p.current))
	}
}

func humanBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for x := n / unit; x >= unit; x /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGTPE"[exp])
}
