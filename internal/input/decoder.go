package input

import (
	"bytes"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	esc = 0x1B

	pasteStart = "\x1b[200~"
	pasteEnd   = "\x1b[201~"

	// maxSequence is the longest escape sequence that is waited for.
	maxSequence = 64

	// maxPaste is the largest paste kept in memory before it is delivered
	// in pieces.
	maxPaste = 16 << 20
)

// Decoder turns the bytes sent by a terminal into events. The zero value is
// ready to use.
//
// Some input is ambiguous until more bytes arrive: a lone escape byte can be
// the escape key or the start of a sequence. The caller waits for a short time
// while Pending reports true, and then calls Flush.
type Decoder struct {
	buf     []byte
	pasting bool
	paste   []byte
}

// Feed decodes data and returns the events that are complete.
func (d *Decoder) Feed(data []byte) []Event {
	d.buf = append(d.buf, data...)
	return d.decode(false)
}

// Flush decodes the pending bytes as they are, because no more input is
// expected soon.
func (d *Decoder) Flush() []Event {
	return d.decode(true)
}

// Pending reports whether the decoder is waiting for more input.
func (d *Decoder) Pending() bool {
	return len(d.buf) > 0 || d.pasting
}

// Pasting reports whether a bracketed paste is in progress. A paste may take
// longer to arrive than an escape sequence.
func (d *Decoder) Pasting() bool {
	return d.pasting
}

func (d *Decoder) decode(final bool) []Event {
	var events []Event
	for {
		if d.pasting {
			ev, done := d.decodePaste(final)
			if ev != nil {
				events = append(events, ev)
			}
			if !done {
				break
			}
			continue
		}
		if len(d.buf) == 0 {
			break
		}
		if bytes.HasPrefix(d.buf, []byte(pasteStart)) {
			d.buf = d.buf[len(pasteStart):]
			d.pasting = true
			continue
		}

		ev, n := parse(d.buf, final)
		if n == 0 {
			break
		}
		d.buf = d.buf[n:]
		if ev != nil {
			events = append(events, ev)
		}
	}
	if len(d.buf) == 0 {
		d.buf = nil
	}
	return events
}

// decodePaste collects pasted text. It reports whether the paste is over.
func (d *Decoder) decodePaste(final bool) (Event, bool) {
	// Only the new bytes, plus a possibly split end marker, need a search.
	from := max(len(d.paste)-len(pasteEnd)+1, 0)
	d.paste = append(d.paste, d.buf...)
	d.buf = nil

	if i := bytes.Index(d.paste[from:], []byte(pasteEnd)); i >= 0 {
		i += from
		text := d.paste[:i]
		d.buf = append([]byte(nil), d.paste[i+len(pasteEnd):]...)
		d.paste, d.pasting = nil, false
		return newPaste(text), true
	}

	switch {
	case final:
		// The end marker never arrived: deliver what there is.
		text := d.paste
		d.paste, d.pasting = nil, false
		return newPaste(text), true
	case len(d.paste) > maxPaste:
		// Keep the tail, which may hold the start of the end marker.
		cut := len(d.paste) - len(pasteEnd)
		for cut > 0 && !utf8.RuneStart(d.paste[cut]) {
			cut--
		}
		text := d.paste[:cut]
		d.paste = append([]byte(nil), d.paste[cut:]...)
		return newPaste(text), false
	}
	return nil, false
}

func newPaste(text []byte) Event {
	s := strings.ToValidUTF8(string(text), "�")
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return Paste{Text: strings.ReplaceAll(s, "\r", "\n")}
}

// parse decodes the first event in b. It returns the number of bytes used,
// which is zero when more input is needed. When final is true it always uses
// at least one byte.
func parse(b []byte, final bool) (Event, int) {
	if b[0] != esc {
		return parsePlain(b, final)
	}
	if len(b) == 1 {
		if final {
			return Key{Code: KeyEscape}, 1
		}
		return nil, 0
	}

	switch b[1] {
	case '[':
		if ev, n, complete := parseCSI(b); complete {
			return ev, n
		}
	case 'O':
		if len(b) >= 3 {
			if ev, ok := parseSS3(b[2]); ok {
				return ev, 3
			}
			return Key{Code: KeyRune, Rune: 'O', Mod: Alt}, 2
		}
	case esc:
		// Some terminals send alt with a special key as two escapes.
		if len(b) == 2 {
			if final {
				return Key{Code: KeyEscape, Mod: Alt}, 2
			}
			return nil, 0
		}
		if b[2] != '[' && b[2] != 'O' {
			return Key{Code: KeyEscape}, 1
		}
		ev, n := parse(b[1:], final)
		if n == 0 {
			return nil, 0
		}
		if k, ok := ev.(Key); ok {
			k.Mod |= Alt
			return k, n + 1
		}
		return Key{Code: KeyEscape}, 1
	default:
		return parseAlt(b, final)
	}

	// The sequence is incomplete.
	if !final {
		return nil, 0
	}
	return parseAlt(b, final)
}

// parseAlt decodes an escape followed by an ordinary key, which is how
// terminals send alt combinations.
func parseAlt(b []byte, final bool) (Event, int) {
	ev, n := parsePlain(b[1:], final)
	if n == 0 {
		return nil, 0
	}
	if k, ok := ev.(Key); ok {
		k.Mod |= Alt
		return k, n + 1
	}
	return Key{Code: KeyEscape}, 1
}

// parsePlain decodes a control byte or a UTF-8 character.
func parsePlain(b []byte, final bool) (Event, int) {
	switch c := b[0]; {
	case c == '\r':
		return Key{Code: KeyEnter}, 1
	case c == '\t':
		return Key{Code: KeyTab}, 1
	case c == 0x7F:
		return Key{Code: KeyBackspace}, 1
	case c == 0x08:
		return Key{Code: KeyBackspace, Mod: Ctrl}, 1
	case c == esc:
		return Key{Code: KeyEscape}, 1
	case c == 0x00:
		return Key{Code: KeyRune, Rune: ' ', Mod: Ctrl}, 1
	case c <= 0x1A:
		return Key{Code: KeyRune, Rune: rune('a' + c - 1), Mod: Ctrl}, 1
	case c < 0x20:
		return Key{Code: KeyRune, Rune: rune(`\]^_`[c-0x1C]), Mod: Ctrl}, 1
	}

	if !utf8.FullRune(b) && !final {
		return nil, 0
	}
	r, n := utf8.DecodeRune(b)
	if r == utf8.RuneError && n == 1 || r >= 0x80 && r < 0xA0 {
		return nil, n // Drop invalid bytes and C1 controls.
	}
	return Key{Code: KeyRune, Rune: r}, n
}

var ss3Keys = map[byte]Code{
	'A': KeyUp, 'B': KeyDown, 'C': KeyRight, 'D': KeyLeft,
	'H': KeyHome, 'F': KeyEnd, 'M': KeyEnter,
	'P': KeyF1, 'Q': KeyF2, 'R': KeyF3, 'S': KeyF4,
}

func parseSS3(c byte) (Event, bool) {
	code, ok := ss3Keys[c]
	return Key{Code: code}, ok
}

var letterKeys = map[byte]Code{
	'A': KeyUp, 'B': KeyDown, 'C': KeyRight, 'D': KeyLeft,
	'H': KeyHome, 'F': KeyEnd,
	'P': KeyF1, 'Q': KeyF2, 'R': KeyF3, 'S': KeyF4,
}

var tildeKeys = map[int]Code{
	1: KeyHome, 2: KeyInsert, 3: KeyDelete, 4: KeyEnd,
	5: KeyPageUp, 6: KeyPageDown, 7: KeyHome, 8: KeyEnd,
	11: KeyF1, 12: KeyF2, 13: KeyF3, 14: KeyF4, 15: KeyF5,
	17: KeyF6, 18: KeyF7, 19: KeyF8, 20: KeyF9, 21: KeyF10,
	23: KeyF11, 24: KeyF12,
}

// parseCSI decodes a control sequence starting with "ESC [". It reports false
// when the sequence is not complete.
func parseCSI(b []byte) (Event, int, bool) {
	if len(b) < 3 {
		return nil, 0, false
	}

	switch b[2] {
	case '[': // The function keys F1 to F5 of the Linux console.
		if len(b) < 4 {
			return nil, 0, false
		}
		if b[3] >= 'A' && b[3] <= 'E' {
			return Key{Code: KeyF1 + Code(b[3]-'A')}, 4, true
		}
		return Unknown{Sequence: string(b[:4])}, 4, true
	case 'M': // A mouse report in the original, byte based, encoding.
		if len(b) < 6 {
			return nil, 0, false
		}
		code := int(b[3]) - 32
		release := code&3 == 3 && code&(32|64|128) == 0
		return mouseEvent(code, int(b[4])-33, int(b[5])-33, release), 6, true
	}

	// Parameter and intermediate bytes, then one final byte.
	i := 2
	for i < len(b) && b[i] >= 0x20 && b[i] <= 0x3F {
		i++
	}
	if i >= maxSequence {
		return Unknown{Sequence: string(b[:i])}, i, true
	}
	if i == len(b) {
		return nil, 0, false
	}
	final := b[i]
	if final < 0x40 || final > 0x7E {
		// A control byte interrupts the sequence.
		return Unknown{Sequence: string(b[:i])}, i, true
	}
	n := i + 1
	params := string(b[2:i])
	unknown := Unknown{Sequence: string(b[:n])}

	if rest, ok := strings.CutPrefix(params, "<"); ok {
		p, ok := numbers(rest)
		if !ok || len(p) != 3 || final != 'M' && final != 'm' {
			return unknown, n, true
		}
		return mouseEvent(p[0], p[1]-1, p[2]-1, final == 'm'), n, true
	}

	p, ok := numbers(params)
	if !ok {
		return unknown, n, true
	}
	param := func(i, def int) int {
		if i < len(p) && p[i] != 0 {
			return p[i]
		}
		return def
	}
	mod := modifiers(param(1, 1))

	switch {
	case final == '~' && param(0, 0) == 27 && len(p) == 3:
		return charKey(p[2], mod), n, true
	case final == '~':
		if code, ok := tildeKeys[param(0, 0)]; ok {
			return Key{Code: code, Mod: mod}, n, true
		}
	case final == 'u' && len(p) > 0:
		return charKey(p[0], mod), n, true
	case final == 'Z':
		return Key{Code: KeyTab, Mod: Shift}, n, true
	case final == 'I' && params == "":
		return Focus{Gained: true}, n, true
	case final == 'O' && params == "":
		return Focus{Gained: false}, n, true
	case param(0, 1) == 1:
		if code, ok := letterKeys[final]; ok {
			return Key{Code: code, Mod: mod}, n, true
		}
	}
	return unknown, n, true
}

// numbers parses a list of parameters separated by semicolons. Empty
// parameters are zero.
func numbers(s string) ([]int, bool) {
	if s == "" {
		return nil, true
	}
	fields := strings.Split(s, ";")
	list := make([]int, len(fields))
	for i, f := range fields {
		if f == "" {
			continue
		}
		v, err := strconv.Atoi(f)
		if err != nil || v < 0 {
			return nil, false
		}
		list[i] = v
	}
	return list, true
}

// modifiers converts the modifier parameter of a sequence.
func modifiers(p int) Mod {
	bits := p - 1
	var m Mod
	if bits&1 != 0 {
		m |= Shift
	}
	if bits&2 != 0 {
		m |= Alt
	}
	if bits&4 != 0 {
		m |= Ctrl
	}
	return m
}

// charKey converts a key reported by its code point.
func charKey(c int, mod Mod) Event {
	switch c {
	case '\r':
		return Key{Code: KeyEnter, Mod: mod}
	case '\t':
		return Key{Code: KeyTab, Mod: mod}
	case esc:
		return Key{Code: KeyEscape, Mod: mod}
	case 0x08, 0x7F:
		return Key{Code: KeyBackspace, Mod: mod}
	}
	r := rune(c)
	if c < 0x20 || c > utf8.MaxRune || !utf8.ValidRune(r) {
		return Unknown{Sequence: "key " + strconv.Itoa(c)}
	}
	return Key{Code: KeyRune, Rune: r, Mod: mod}
}

// mouseEvent converts the button code of a mouse report.
func mouseEvent(code, x, y int, release bool) Event {
	m := Mouse{X: max(x, 0), Y: max(y, 0)}
	if code&4 != 0 {
		m.Mod |= Shift
	}
	if code&8 != 0 {
		m.Mod |= Alt
	}
	if code&16 != 0 {
		m.Mod |= Ctrl
	}

	low := code & 3
	switch {
	case code&128 != 0:
		return Unknown{Sequence: "mouse button " + strconv.Itoa(code)}
	case code&64 != 0:
		m.Button = WheelUp + Button(low)
	case low != 3:
		m.Button = ButtonLeft + Button(low)
	}

	switch {
	case release:
		m.Action = Release
	case code&32 != 0 && m.Button == ButtonNone:
		m.Action = Move
	case code&32 != 0:
		m.Action = Drag
	}
	return m
}
