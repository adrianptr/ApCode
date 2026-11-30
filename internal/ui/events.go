package ui

import "github.com/aptecstudio/apcode/internal/input"

// isKey reports whether ev is the key with the given code and no modifiers.
func isKey(ev input.Event, code input.Code) bool {
	k, ok := ev.(input.Key)
	return ok && k.Code == code && k.Mod == 0
}

func isSpace(ev input.Event) bool {
	k, ok := ev.(input.Key)
	return ok && k == input.Key{Code: input.KeyRune, Rune: ' '}
}

// isClick reports whether ev is a press of the left button.
func isClick(ev input.Event) (input.Mouse, bool) {
	m, ok := ev.(input.Mouse)
	return m, ok && m.Action == input.Press && m.Button == input.ButtonLeft
}

// wheelDelta returns the direction of a vertical wheel event, or zero.
func wheelDelta(ev input.Event) int {
	if m, ok := ev.(input.Mouse); ok {
		switch m.Button {
		case input.WheelUp:
			return -1
		case input.WheelDown:
			return 1
		}
	}
	return 0
}
