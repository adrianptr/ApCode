//go:build !linux && !darwin && !windows

package pty

import "os"

// DefaultShell returns the shell of the user, or /bin/sh.
func DefaultShell() string {
	if shell := os.Getenv("SHELL"); shell != "" {
		return shell
	}
	return "/bin/sh"
}

// Start is not available on this system.
func Start(Options) (Process, error) {
	return nil, ErrUnsupported
}
