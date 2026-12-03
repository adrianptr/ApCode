package vt

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/aptecstudio/apcode/internal/input"
)

// modifier returns the number that the sequences of xterm use for a set of
// modifiers: one more than the sum of shift 1, alt 2 and ctrl 4.
func modifier(m input.Mod) int {
	n := 0
	if m&input.Shift != 0 {
		n |= 1
	}
	if m&input.Alt != 0 {
		n |= 2
	}
	if m&input.Ctrl != 0 {
		n |= 4
	}
	return n + 1
}

// EncodeKey returns the bytes that a program expects for a key. With
// application, the arrows are sent in their application form, as programs
// ask for.
func EncodeKey(k input.Key, application bool) []byte {
	mod := modifier(k.Mod)
	plain := mod == 1

	// Sequences of the form ESC [ letter, or ESC O letter for the application
	// arrows, with the modifiers after a "1;" when there are any.
	letter := func(c byte) []byte {
		switch {
		case !plain:
			return []byte(fmt.Sprintf("\x1b[1;%d%c", mod, c))
		case application:
			return []byte{0x1b, 'O', c}
		}
		return []byte{0x1b, '[', c}
	}
	// Sequences of the form ESC [ number ~.
	tilde := func(n int) []byte {
		if !plain {
			return []byte(fmt.Sprintf("\x1b[%d;%d~", n, mod))
		}
		return []byte(fmt.Sprintf("\x1b[%d~", n))
	}
	// F1 to F4 are ESC O letter, or ESC [ 1 ; m letter with modifiers.
	function := func(c byte) []byte {
		if !plain {
			return []byte(fmt.Sprintf("\x1b[1;%d%c", mod, c))
		}
		return []byte{0x1b, 'O', c}
	}

	switch k.Code {
	case input.KeyEnter:
		return withAlt(k, []byte{'\r'})
	case input.KeyTab:
		if k.Mod&input.Shift != 0 {
			return []byte("\x1b[Z")
		}
		return withAlt(k, []byte{'\t'})
	case input.KeyBackspace:
		return withAlt(k, []byte{0x7f})
	case input.KeyEscape:
		return withAlt(k, []byte{0x1b})
	case input.KeyUp:
		return letter('A')
	case input.KeyDown:
		return letter('B')
	case input.KeyRight:
		return letter('C')
	case input.KeyLeft:
		return letter('D')
	case input.KeyHome:
		return letter('H')
	case input.KeyEnd:
		return letter('F')
	case input.KeyInsert:
		return tilde(2)
	case input.KeyDelete:
		return tilde(3)
	case input.KeyPageUp:
		return tilde(5)
	case input.KeyPageDown:
		return tilde(6)
	case input.KeyF1:
		return function('P')
	case input.KeyF2:
		return function('Q')
	case input.KeyF3:
		return function('R')
	case input.KeyF4:
		return function('S')
	case input.KeyF5:
		return tilde(15)
	case input.KeyF6:
		return tilde(17)
	case input.KeyF7:
		return tilde(18)
	case input.KeyF8:
		return tilde(19)
	case input.KeyF9:
		return tilde(20)
	case input.KeyF10:
		return tilde(21)
	case input.KeyF11:
		return tilde(23)
	case input.KeyF12:
		return tilde(24)
	case input.KeyRune:
		return runeBytes(k)
	}
	return nil
}

// withAlt puts ESC before the bytes of a key that has alt.
func withAlt(k input.Key, b []byte) []byte {
	if k.Mod&input.Alt != 0 {
		return append([]byte{0x1b}, b...)
	}
	return b
}

// runeBytes encodes a character, with ctrl as the control character and alt as
// ESC before it.
func runeBytes(k input.Key) []byte {
	r := k.Rune
	if k.Mod&input.Ctrl != 0 {
		switch {
		case r >= 'a' && r <= 'z':
			r = r - 'a' + 1
		case r >= 'A' && r <= 'Z':
			r = r - 'A' + 1
		case r == ' ' || r == '@' || r == '2':
			r = 0
		case r >= '[' && r <= '_':
			r = r - '[' + 27
		case r == '?':
			r = 0x7f
		case r == '3':
			r = 27
		case r == '4':
			r = 28
		case r == '5':
			r = 29
		case r == '6':
			r = 30
		case r == '7':
			r = 31
		}
	}
	b := utf8.AppendRune(nil, r)
	return withAlt(k, b)
}

// EncodePaste returns the bytes for a text that is pasted. With bracketed, the
// text is wrapped in the marks that tell a program that it is a paste. Without
// them, line breaks are sent as the enter key sends them.
func EncodePaste(text string, bracketed bool) []byte {
	if bracketed {
		return []byte("\x1b[200~" + text + "\x1b[201~")
	}
	return []byte(strings.ReplaceAll(text, "\n", "\r"))
}
