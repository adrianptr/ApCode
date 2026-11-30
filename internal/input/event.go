// Package input defines terminal input events and decodes them from the bytes
// sent by a terminal.
package input

import (
	"fmt"
	"os"
	"strings"
)

// Event is one of Key, Mouse, Paste, Focus, Resize, Quit or Unknown.
type Event interface{}

// Mod is a set of modifier keys.
type Mod uint8

// The modifier keys.
const (
	Shift Mod = 1 << iota
	Alt
	Ctrl
)

// String returns the modifiers as a prefix, such as "ctrl+shift+".
func (m Mod) String() string {
	var b strings.Builder
	if m&Ctrl != 0 {
		b.WriteString("ctrl+")
	}
	if m&Alt != 0 {
		b.WriteString("alt+")
	}
	if m&Shift != 0 {
		b.WriteString("shift+")
	}
	return b.String()
}

// Code identifies a key.
type Code int

// The key codes. KeyRune is a key that produces a character.
const (
	KeyRune Code = iota
	KeyEnter
	KeyTab
	KeyBackspace
	KeyEscape
	KeyUp
	KeyDown
	KeyLeft
	KeyRight
	KeyHome
	KeyEnd
	KeyPageUp
	KeyPageDown
	KeyInsert
	KeyDelete
	KeyF1
	KeyF2
	KeyF3
	KeyF4
	KeyF5
	KeyF6
	KeyF7
	KeyF8
	KeyF9
	KeyF10
	KeyF11
	KeyF12
)

var codeNames = [...]string{
	"", "enter", "tab", "backspace", "esc", "up", "down", "left", "right",
	"home", "end", "pgup", "pgdn", "insert", "delete",
	"f1", "f2", "f3", "f4", "f5", "f6", "f7", "f8", "f9", "f10", "f11", "f12",
}

// Key is a key press.
type Key struct {
	Code Code
	Rune rune // The character, when Code is KeyRune.
	Mod  Mod
}

// String returns the name of the key, such as "ctrl+t" or "shift+tab".
func (k Key) String() string {
	switch {
	case k.Code == KeyRune && k.Rune == ' ':
		return k.Mod.String() + "space"
	case k.Code == KeyRune:
		return k.Mod.String() + string(k.Rune)
	case k.Code > 0 && int(k.Code) < len(codeNames):
		return k.Mod.String() + codeNames[k.Code]
	}
	return fmt.Sprintf("%skey(%d)", k.Mod, k.Code)
}

// Button is a mouse button.
type Button int

// The mouse buttons. The wheel directions are reported as buttons.
const (
	ButtonNone Button = iota
	ButtonLeft
	ButtonMiddle
	ButtonRight
	WheelUp
	WheelDown
	WheelLeft
	WheelRight
)

// Action is what happened to a mouse button.
type Action int

// The mouse actions.
const (
	Press Action = iota
	Release
	Drag // The pointer moved with a button held down.
	Move // The pointer moved with no button held down.
)

// Mouse is a mouse event. X and Y are cell coordinates starting at zero.
type Mouse struct {
	X, Y   int
	Button Button
	Action Action
	Mod    Mod
}

// Paste is text pasted into the terminal. Line breaks are always "\n".
type Paste struct {
	Text string
}

// Focus reports that the terminal window gained or lost the focus.
type Focus struct {
	Gained bool
}

// Resize reports the new size of the terminal, in cells.
type Resize struct {
	Width, Height int
}

// Quit asks the program to terminate. Signal is nil when the terminal input
// was closed.
type Quit struct {
	Signal os.Signal
}

// Unknown is a well formed escape sequence that has no meaning here.
type Unknown struct {
	Sequence string
}
