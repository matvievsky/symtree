// Package registry tracks registered components by name.
package registry

import (
	"fmt"
	"sort"
)

// Options configures a Registry.
type Options struct {
	Workers int
	Prefix  string
	Strict  bool
}

// Registry holds named component targets.
type Registry struct {
	opts   Options
	items  map[string]string
	closed bool
}

// NewRegistry builds a Registry. It fails when workers is not positive.
func NewRegistry(opts Options, workers int) (*Registry, error) {
	if workers <= 0 {
		return nil, fmt.Errorf("registry: workers must be positive, got %d", workers)
	}
	return &Registry{opts: opts, items: map[string]string{}}, nil
}

// Add registers target under name.
func (r *Registry) Add(name, target string) error {
	if r.closed {
		return fmt.Errorf("registry: closed")
	}
	if _, dup := r.items[name]; dup && r.opts.Strict {
		return fmt.Errorf("registry: duplicate name %q", name)
	}
	r.items[name] = target
	return nil
}

// Len reports how many components are registered.
func (r *Registry) Len() int { return len(r.items) }

// Names returns the registered names in sorted order.
func (r *Registry) Names() []string {
	out := make([]string, 0, len(r.items))
	for n := range r.items {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}
