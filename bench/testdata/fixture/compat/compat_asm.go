// Package compat provides legacy compatibility shims. Some functions are
// declared without bodies and backed by assembly elsewhere.
package compat

// LegacySync synchronizes legacy directories. Backed by assembly.
func LegacySync(dir string) error

// LegacyFlush flushes legacy buffers. Backed by assembly.
func LegacyFlush(fd int) error
