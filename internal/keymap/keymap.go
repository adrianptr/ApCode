// Package keymap is the registry of keyboard shortcuts. Menus, the status bar
// and the help screen all read it, so that they never disagree.
package keymap

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/aptecstudio/apcode/internal/input"
)

// Command names an action, such as "quit".
type Command string

// Binding connects a command to its keys.
type Binding struct {
	Command Command
	Title   string // A short description in lower case.
	Keys    []input.Key
	// Default is what the keys were when the command was registered.
	Default []input.Key
	// Everywhere makes the shortcut work while a dialog or a menu is open.
	Everywhere bool
}

// Map is a set of bindings in the order of registration.
type Map struct {
	bindings []Binding
}

// Add registers a command. The keys are written as in Parse, and the first one
// is the one shown to the user. Add panics on an invalid key or on a key or
// command already registered, because bindings are part of the program.
func (m *Map) Add(cmd Command, title string, everywhere bool, keys ...string) {
	if _, ok := m.Binding(cmd); ok {
		panic(fmt.Sprintf("keymap: command %q registered twice", cmd))
	}
	b := Binding{Command: cmd, Title: title, Everywhere: everywhere}
	for _, s := range keys {
		k, err := Parse(s)
		if err != nil {
			panic("keymap: " + err.Error())
		}
		if other, ok := m.Lookup(k); ok {
			panic(fmt.Sprintf("keymap: %s is bound to %q and %q", s, other.Command, cmd))
		}
		b.Keys = append(b.Keys, k)
	}
	b.Default = slices.Clone(b.Keys)
	m.bindings = append(m.bindings, b)
}

// Rebind gives a command other keys, written as in Parse, or none. A key that
// another command has is refused, and the error names that command. Nothing
// changes when it fails.
func (m *Map) Rebind(cmd Command, keys ...string) error {
	i := slices.IndexFunc(m.bindings, func(b Binding) bool { return b.Command == cmd })
	if i < 0 {
		return fmt.Errorf("unknown command %q", cmd)
	}
	var parsed []input.Key
	for _, s := range keys {
		k, err := Parse(s)
		if err != nil {
			return err
		}
		if slices.Contains(parsed, k) {
			return fmt.Errorf("the key %s is written twice", s)
		}
		if other, ok := m.Lookup(k); ok && other.Command != cmd {
			return &ConflictError{Key: k, Command: other.Command, Title: other.Title}
		}
		parsed = append(parsed, k)
	}
	m.bindings[i].Keys = parsed
	return nil
}

// Reset gives a command the keys it was registered with.
func (m *Map) Reset(cmd Command) {
	for i, b := range m.bindings {
		if b.Command == cmd {
			m.bindings[i].Keys = slices.Clone(b.Default)
		}
	}
}

// ConflictError reports a key that another command already has.
type ConflictError struct {
	Key     input.Key
	Command Command
	Title   string
}

func (e *ConflictError) Error() string {
	return fmt.Sprintf("%s is bound to %q", e.Key, e.Command)
}

// Lookup returns the binding of a key.
func (m *Map) Lookup(k input.Key) (Binding, bool) {
	for _, b := range m.bindings {
		if slices.Contains(b.Keys, k) {
			return b, true
		}
	}
	return Binding{}, false
}

// Binding returns the binding of a command.
func (m *Map) Binding(cmd Command) (Binding, bool) {
	for _, b := range m.bindings {
		if b.Command == cmd {
			return b, true
		}
	}
	return Binding{}, false
}

// Label returns the name of the main key of a command, or an empty string.
func (m *Map) Label(cmd Command) string {
	if b, ok := m.Binding(cmd); ok && len(b.Keys) > 0 {
		return b.Keys[0].String()
	}
	return ""
}

// Bindings returns all the bindings.
func (m *Map) Bindings() []Binding {
	return slices.Clone(m.bindings)
}

var keyNames = map[string]input.Code{
	"enter": input.KeyEnter, "tab": input.KeyTab, "backspace": input.KeyBackspace,
	"esc": input.KeyEscape, "up": input.KeyUp, "down": input.KeyDown,
	"left": input.KeyLeft, "right": input.KeyRight, "home": input.KeyHome,
	"end": input.KeyEnd, "pgup": input.KeyPageUp, "pgdn": input.KeyPageDown,
	"insert": input.KeyInsert, "delete": input.KeyDelete,
	"f1": input.KeyF1, "f2": input.KeyF2, "f3": input.KeyF3, "f4": input.KeyF4,
	"f5": input.KeyF5, "f6": input.KeyF6, "f7": input.KeyF7, "f8": input.KeyF8,
	"f9": input.KeyF9, "f10": input.KeyF10, "f11": input.KeyF11, "f12": input.KeyF12,
}

// Parse converts a name such as "ctrl+t", "alt+right" or "f10" into a key.
// It is the reverse of input.Key.String.
func Parse(s string) (input.Key, error) {
	var k input.Key
	name := s
	for {
		prefix, rest, found := strings.Cut(name, "+")
		if !found || rest == "" {
			break
		}
		switch prefix {
		case "ctrl":
			k.Mod |= input.Ctrl
		case "alt":
			k.Mod |= input.Alt
		case "shift":
			k.Mod |= input.Shift
		default:
			return input.Key{}, fmt.Errorf("unknown modifier in key %q", s)
		}
		name = rest
	}

	if code, ok := keyNames[name]; ok {
		k.Code = code
		return k, nil
	}
	if name == "space" {
		name = " "
	}
	r, n := utf8.DecodeRuneInString(name)
	if n == 0 || n != len(name) || !unicode.IsPrint(r) {
		return input.Key{}, fmt.Errorf("unknown key %q", s)
	}
	k.Code, k.Rune = input.KeyRune, r
	return k, nil
}
