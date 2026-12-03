// Package pty starts a program attached to a pseudo terminal, so that it
// behaves as in a real terminal, and gives access to the bytes that it writes
// and reads. It uses the pseudo terminals of Linux and macOS, and ConPTY on
// Windows.
package pty

import (
	"io"
	"os"
	"slices"
	"strings"

	"github.com/aptecstudio/apcode/internal/i18n"
)

// ErrUnsupported reports a system where a pseudo terminal is not available.
var ErrUnsupported = i18n.Err("pty.unsupported")

// Options says what to start.
type Options struct {
	Command string
	Args    []string
	Dir     string   // The folder to start in, or empty for the current one.
	Env     []string // The environment, as "NAME=value", or nil for that of ApCode.
	Cols    int
	Rows    int
}

// Process is a program running in a pseudo terminal.
type Process interface {
	// Read returns what the program wrote, and io.EOF when it has ended and
	// everything was read.
	io.Reader
	// Write sends bytes to the program, as if they were typed.
	io.Writer
	// Resize tells the program that the terminal has a new size.
	Resize(cols, rows int) error
	// Wait blocks until the program ends, and returns its exit code.
	Wait() (int, error)
	// Close ends the program, if it is still running, and frees what it uses.
	Close() error
}

// SplitCommand cuts a command line in its words. Double quotes keep spaces
// together, as in a path; there are no other quotes and no escapes.
func SplitCommand(line string) []string {
	var fields []string
	var current strings.Builder
	quoted, started := false, false
	for _, r := range line {
		switch {
		case r == '"':
			quoted, started = !quoted, true
		case (r == ' ' || r == '\t') && !quoted:
			if started {
				fields = append(fields, current.String())
				current.Reset()
				started = false
			}
		default:
			current.WriteRune(r)
			started = true
		}
	}
	if started {
		fields = append(fields, current.String())
	}
	return fields
}

// Environment returns the variables for a program that runs in a terminal: the
// given ones, or those of ApCode, with the ones that tell the program what the
// terminal is.
func Environment(base []string) []string {
	if base == nil {
		base = os.Environ()
	}
	env := slices.Clone(base)
	set := func(name, value string) {
		env = slices.DeleteFunc(env, func(e string) bool {
			key, _, _ := strings.Cut(e, "=")
			return strings.EqualFold(key, name)
		})
		env = append(env, name+"="+value)
	}
	set("TERM", "xterm-256color")
	set("COLORTERM", "truecolor")
	return env
}

// errEOF is what Read returns at the end of the output of a program.
var errEOF = io.EOF
