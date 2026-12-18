// Package alpha exercises same-package calls, method calls and a stub.
package alpha

import (
	"errors"
	"strings"
	"sync"
)

// Config holds options for a Runner.
type Config struct {
	Name    string
	Retries int
}

// runState tracks retry bookkeeping inside a Runner.
type runState struct {
	attempts int
}

// Runner executes work items.
type Runner struct {
	cfg   Config
	mu    sync.Mutex
	state runState
}

// NewRunner returns a Runner for cfg.
func NewRunner(cfg Config) *Runner {
	return &Runner{cfg: cfg}
}

// Run processes items and returns the number of processed items.
func (r *Runner) Run(items []string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.state.attempts++
	out := make([]string, 0, len(items))
	for _, it := range items {
		out = append(out, r.Label()+helperFormat(it))
	}
	return len(out)
}

// Label returns the runner name.
func (r *Runner) Label() string {
	return r.cfg.Name
}

// cleanup releases the runner lock. It is a placeholder for future work.
func (r *Runner) cleanup() {
	r.mu.Lock()
	defer r.mu.Unlock()
}

// Start builds a Runner and runs one batch.
func Start(cfg Config) int {
	r := NewRunner(cfg)
	return r.Run([]string{"a", "b"})
}

// Normalize trims s and splits it on commas.
func Normalize(s string) []string {
	return strings.Split(strings.TrimSpace(s), ",")
}

// Reset is not implemented yet.
func Reset() error {
	return errors.New("not implemented")
}

// helperFormat formats a single part.
func helperFormat(part string) string {
	return "<" + part + ">"
}
