// Package beta calls into package alpha.
package beta

import (
	"strings"

	"example.com/evalcorpus/alpha"
)

// Job is a unit of work handled by beta.
type Job struct {
	name string
}

// trim returns the job name without surrounding spaces.
func (j *Job) trim() string {
	return strings.TrimSpace(j.name)
}

// Run executes the job by delegating to alpha.
func (j *Job) Run() string {
	parts := alpha.Normalize(j.trim())
	return strings.Join(parts, "+")
}

// Dispatch runs a job built from name.
func Dispatch(name string) string {
	j := &Job{name: name}
	return j.Run()
}

// Count returns the number of runes in s.
func Count(s string) int {
	return len([]rune(s))
}
