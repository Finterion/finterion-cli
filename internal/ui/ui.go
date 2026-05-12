// Package ui centralises terminal output: colour, verbosity, json/text mode,
// progress bars. All commands write through this package so that --no-color,
// --output json, and -v are honoured uniformly.
package ui

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sync"
)

type Options struct {
	NoColor   bool
	Verbosity int
	Output    string // "text" or "json"
	Stdout    io.Writer
	Stderr    io.Writer
}

var (
	mu     sync.RWMutex
	active Options
)

// Configure installs UI options for the rest of the process.
func Configure(o Options) {
	mu.Lock()
	defer mu.Unlock()
	if o.Stdout == nil {
		o.Stdout = os.Stdout
	}
	if o.Stderr == nil {
		o.Stderr = os.Stderr
	}
	if o.Output == "" {
		o.Output = "text"
	}
	active = o
}

func current() Options {
	mu.RLock()
	defer mu.RUnlock()
	return active
}

// Stdout returns the writer commands should use for primary output.
func Stdout() io.Writer { return current().Stdout }

// Stderr returns the writer for diagnostic output.
func Stderr() io.Writer { return current().Stderr }

// Verbosity returns the -v repeat count.
func Verbosity() int { return current().Verbosity }

// JSON returns true if --output json is active.
func JSON() bool { return current().Output == "json" }

// --- coloured glyphs ---

const (
	green = "\x1b[32m"
	red   = "\x1b[31m"
	yel   = "\x1b[33m"
	dim   = "\x1b[2m"
	rst   = "\x1b[0m"
)

func colour(c, s string) string {
	if current().NoColor {
		return s
	}
	return c + s + rst
}

// Successf prints "✓ message".
func Successf(format string, args ...any) {
	if JSON() {
		return
	}
	fmt.Fprintln(Stdout(), colour(green, "✓ ")+fmt.Sprintf(format, args...))
}

// Stepf prints a generic ↑/→ progress line.
func Stepf(format string, args ...any) {
	if JSON() {
		return
	}
	fmt.Fprintln(Stdout(), colour(dim, "↑ ")+fmt.Sprintf(format, args...))
}

// Warnf prints "! message" in yellow on stderr.
func Warnf(format string, args ...any) {
	if JSON() {
		return
	}
	fmt.Fprintln(Stderr(), colour(yel, "! ")+fmt.Sprintf(format, args...))
}

// Errorf prints "✗ message" in red on stderr.
func Errorf(format string, args ...any) {
	if JSON() {
		return
	}
	fmt.Fprintln(Stderr(), colour(red, "✗ ")+fmt.Sprintf(format, args...))
}

// Debugf prints when verbosity >= level.
func Debugf(level int, format string, args ...any) {
	if Verbosity() < level {
		return
	}
	fmt.Fprintln(Stderr(), colour(dim, fmt.Sprintf("[v%d] ", level))+fmt.Sprintf(format, args...))
}

// EmitJSON writes v to stdout as indented JSON. Used by --output json.
func EmitJSON(v any) error {
	enc := json.NewEncoder(Stdout())
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

// Emit prints either a JSON document or a text fallback depending on mode.
func Emit(jsonValue any, textFn func()) {
	if JSON() {
		_ = EmitJSON(jsonValue)
		return
	}
	textFn()
}
