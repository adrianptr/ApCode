package vt

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/aptecstudio/apcode/internal/screen"
)

// The states of the parser of escape sequences.
type state int

const (
	ground       state = iota
	escape             // After ESC.
	escapeMore         // After ESC and an intermediate character, such as "(".
	csiParams          // After ESC [, reading parameters.
	csiIgnore          // A sequence that is not valid, up to its end.
	oscString          // After ESC ], reading the text of a command.
	ignoreStr          // A string that is skipped: DCS, PM, APC or SOS.
	ignoreStrEsc       // The ESC that may end the string.
	oscEsc             // The ESC that may end the command.
)

// maxString limits the text of a command, so that a program cannot make the
// terminal keep an endless one.
const maxString = 4096

type parser struct {
	state state

	// A character in UTF-8 that is being read.
	utf8 []byte
	need int

	// The sequence that is being read.
	private byte   // "?", "<", "=" or ">" after "[", or zero.
	inter   []byte // Intermediate characters.
	params  []int  // The parameters, with -1 for one that is empty.
	colon   []bool // Whether each parameter was separated from the one before by ":".
	current int    // The parameter being read, or -1.
	started bool   // Whether a parameter, or a separator, was seen.
	text    []byte // The text of a command.

	lastRune rune // For the sequence that repeats a character.

	g0, g1 bool // Whether each character set is the line drawing one.
	shift  bool // Whether the second set is in use.
}

func (p *parser) resetSequence() {
	p.private, p.inter, p.params, p.colon = 0, p.inter[:0], p.params[:0], p.colon[:0]
	p.current, p.started = -1, false
}

// feed reads one byte of the output of the program.
func (t *Terminal) feed(b byte) {
	p := &t.parser
	// These end whatever is being read, in any state.
	switch b {
	case 0x18, 0x1a:
		p.state = ground
		p.utf8, p.need = p.utf8[:0], 0
		return
	case 0x1b:
		switch p.state {
		case ignoreStr:
			p.state = ignoreStrEsc
			return
		case oscString:
			p.state = oscEsc
			return
		}
		p.state = escape
		p.inter = p.inter[:0]
		p.utf8, p.need = p.utf8[:0], 0
		return
	}

	switch p.state {
	case ground:
		t.ground(b)
	case escape:
		t.afterEscape(b)
	case escapeMore:
		t.afterEscapeMore(b)
	case csiParams:
		t.csiByte(b)
	case csiIgnore:
		if b >= 0x40 && b <= 0x7e {
			p.state = ground
		} else if b < 0x20 {
			t.control(b)
		}
	case oscString:
		switch {
		case b == 0x07:
			t.endOSC()
		case b >= 0x20 && len(p.text) < maxString:
			p.text = append(p.text, b)
		}
	case oscEsc:
		// ESC \ ends the command; any other byte after ESC starts a new one.
		p.state = ground
		if b == '\\' {
			t.endOSCText()
		} else {
			t.endOSCText()
			t.afterEscape(b)
		}
	case ignoreStr:
		if b == 0x07 {
			p.state = ground
		}
	case ignoreStrEsc:
		p.state = ground
		if b != '\\' {
			t.afterEscape(b)
		}
	}
}

// ground reads a byte of plain text, which is UTF-8, or a control character.
func (t *Terminal) ground(b byte) {
	p := &t.parser
	switch {
	case p.need > 0:
		if b&0xc0 != 0x80 {
			// The character was cut: show a mark, and read this byte again.
			p.utf8, p.need = p.utf8[:0], 0
			t.print(utf8.RuneError)
			t.ground(b)
			return
		}
		p.utf8 = append(p.utf8, b)
		p.need--
		if p.need == 0 {
			r, _ := utf8.DecodeRune(p.utf8)
			p.utf8 = p.utf8[:0]
			t.print(r)
		}
	case b < 0x20:
		t.control(b)
	case b == 0x7f:
	case b < 0x80:
		t.print(rune(b))
	case b >= 0xc2 && b < 0xe0:
		p.utf8, p.need = append(p.utf8[:0], b), 1
	case b >= 0xe0 && b < 0xf0:
		p.utf8, p.need = append(p.utf8[:0], b), 2
	case b >= 0xf0 && b < 0xf5:
		p.utf8, p.need = append(p.utf8[:0], b), 3
	default:
		t.print(utf8.RuneError)
	}
}

func (t *Terminal) print(r rune) {
	t.parser.lastRune = r
	t.put(r)
}

// control runs a control character.
func (t *Terminal) control(b byte) {
	switch b {
	case 0x08: // Backspace.
		if t.x > 0 {
			t.x--
		}
		t.pending = false
	case 0x09: // Tab.
		t.tab(1)
	case 0x0a, 0x0b, 0x0c: // Line feed.
		t.pending = false
		t.lineFeed()
	case 0x0d: // Carriage return.
		t.x, t.pending = 0, false
	case 0x0e: // Shift out.
		t.parser.shift = true
		t.graphics = t.parser.g1
	case 0x0f: // Shift in.
		t.parser.shift = false
		t.graphics = t.parser.g0
	}
}

// tab moves the cursor forward over n tab stops.
func (t *Terminal) tab(n int) {
	t.pending = false
	for ; n > 0; n-- {
		x := t.x + 1
		for x < t.cols-1 && !t.tabs[x] {
			x++
		}
		t.x = min(x, t.cols-1)
	}
}

// backTab moves the cursor back over n tab stops.
func (t *Terminal) backTab(n int) {
	t.pending = false
	for ; n > 0; n-- {
		x := t.x - 1
		for x > 0 && !t.tabs[x] {
			x--
		}
		t.x = max(x, 0)
	}
}

// afterEscape reads the byte that follows ESC.
func (t *Terminal) afterEscape(b byte) {
	p := &t.parser
	switch {
	case b < 0x20:
		t.control(b)
	case b == '[':
		p.state = csiParams
		p.resetSequence()
	case b == ']':
		p.state = oscString
		p.text = p.text[:0]
	case b == 'P' || b == 'X' || b == '^' || b == '_':
		p.state = ignoreStr
	case b >= 0x20 && b <= 0x2f:
		p.state = escapeMore
		p.inter = append(p.inter[:0], b)
	default:
		p.state = ground
		t.escapeSequence(b)
	}
}

// afterEscapeMore reads the rest of a sequence such as ESC ( 0.
func (t *Terminal) afterEscapeMore(b byte) {
	p := &t.parser
	switch {
	case b < 0x20:
		t.control(b)
	case b >= 0x20 && b <= 0x2f:
		p.inter = append(p.inter, b)
	default:
		p.state = ground
		switch string(p.inter) {
		case "(":
			p.g0 = b == '0'
		case ")":
			p.g1 = b == '0'
		case "#":
			if b == '8' { // Fill the screen with E.
				for y := range t.grid() {
					for x := range t.grid()[y] {
						t.grid()[y][x] = screen.Cell{Text: "E"}
					}
				}
			}
		}
		t.graphics = p.g0
		if p.shift {
			t.graphics = p.g1
		}
	}
}

// escapeSequence runs the sequences of the form ESC and one character.
func (t *Terminal) escapeSequence(b byte) {
	switch b {
	case '7':
		t.save()
	case '8':
		t.restore()
	case 'D':
		t.pending = false
		t.lineFeed()
	case 'E':
		t.x, t.pending = 0, false
		t.lineFeed()
	case 'M':
		t.pending = false
		t.reverseLineFeed()
	case 'H':
		t.tabs[min(t.x, t.cols-1)] = true
	case 'c':
		t.reset()
	}
}

func (t *Terminal) save() {
	t.saved = savedCursor{t.x, t.y, t.pending, t.style, t.origin, t.graphics}
}

func (t *Terminal) restore() {
	s := t.saved
	t.x, t.y, t.pending, t.style, t.origin = min(s.x, t.cols-1), min(s.y, t.rows-1), s.pending, s.style, s.origin
	t.graphics = s.graphics
}

// csiByte reads a byte of a sequence that starts with ESC [.
func (t *Terminal) csiByte(b byte) {
	p := &t.parser
	switch {
	case b < 0x20:
		t.control(b)
	case b >= '0' && b <= '9':
		if p.current < 0 {
			p.current = 0
		}
		p.started = true
		if p.current < 1<<20 {
			p.current = p.current*10 + int(b-'0')
		}
	case b == ';' || b == ':':
		p.params = append(p.params, p.current)
		p.colon = append(p.colon, b == ':')
		p.current, p.started = -1, true
	case b >= '<' && b <= '?':
		if p.started || len(p.inter) > 0 || p.private != 0 {
			p.state = csiIgnore
			return
		}
		p.private = b
	case b >= 0x20 && b <= 0x2f:
		p.inter = append(p.inter, b)
	case b >= 0x40 && b <= 0x7e:
		if p.started || p.current >= 0 {
			p.params = append(p.params, p.current)
			p.colon = append(p.colon, false)
		}
		p.state = ground
		t.csi(b)
	default:
		p.state = csiIgnore
	}
}

// arg returns a parameter of the sequence, or the default when it is missing
// or zero, as most sequences read them.
func (t *Terminal) arg(i, def int) int {
	if p := t.parser.params; i < len(p) && p[i] > 0 {
		return p[i]
	}
	return def
}

// raw returns a parameter, or zero when it is missing or empty.
func (t *Terminal) raw(i int) int {
	if p := t.parser.params; i < len(p) && p[i] > 0 {
		return p[i]
	}
	return 0
}

// csi runs a control sequence.
func (t *Terminal) csi(final byte) {
	p := &t.parser
	if p.private != 0 {
		t.privateCSI(final)
		return
	}
	if len(p.inter) > 0 {
		return
	}
	row := t.grid()[t.y]
	switch final {
	case '@': // Insert blank characters.
		n := min(t.arg(0, 1), t.cols-t.x)
		copy(row[t.x+n:], row[t.x:])
		for i := 0; i < n; i++ {
			row[t.x+i] = t.blank()
		}
		t.pending = false
	case 'A':
		t.moveUp(t.arg(0, 1))
	case 'B', 'e':
		t.moveDown(t.arg(0, 1))
	case 'C', 'a':
		t.x, t.pending = min(t.x+t.arg(0, 1), t.cols-1), false
	case 'D':
		t.x, t.pending = max(t.x-t.arg(0, 1), 0), false
	case 'E':
		t.moveDown(t.arg(0, 1))
		t.x, t.pending = 0, false
	case 'F':
		t.moveUp(t.arg(0, 1))
		t.x, t.pending = 0, false
	case 'G', '`':
		t.x, t.pending = min(t.arg(0, 1)-1, t.cols-1), false
	case 'H', 'f':
		t.moveTo(t.arg(1, 1)-1, t.arg(0, 1)-1)
	case 'I':
		t.tab(t.arg(0, 1))
	case 'J':
		t.eraseDisplay(t.raw(0))
	case 'K':
		switch t.raw(0) {
		case 0:
			t.eraseRow(t.y, t.x, t.cols)
		case 1:
			t.eraseRow(t.y, 0, t.x+1)
		case 2:
			t.eraseRow(t.y, 0, t.cols)
		}
	case 'L': // Insert lines.
		if t.y >= t.top && t.y <= t.bottom {
			saved := t.top
			t.top = t.y
			t.scrollDown(t.arg(0, 1))
			t.top = saved
			t.x, t.pending = 0, false
		}
	case 'M': // Delete lines.
		if t.y >= t.top && t.y <= t.bottom {
			saved, history := t.top, t.maxHistory
			t.top, t.maxHistory = t.y, 0
			t.scrollUp(t.arg(0, 1))
			t.top, t.maxHistory = saved, history
			t.x, t.pending = 0, false
		}
	case 'P': // Delete characters.
		n := min(t.arg(0, 1), t.cols-t.x)
		copy(row[t.x:], row[t.x+n:])
		for i := t.cols - n; i < t.cols; i++ {
			row[i] = t.blank()
		}
		t.pending = false
	case 'S':
		t.scrollUp(t.arg(0, 1))
	case 'T':
		t.scrollDown(t.arg(0, 1))
	case 'X': // Erase characters.
		t.eraseRow(t.y, t.x, t.x+t.arg(0, 1))
	case 'Z':
		t.backTab(t.arg(0, 1))
	case 'b': // Repeat the last character.
		for i := 0; i < min(t.arg(0, 1), 65536); i++ {
			if p.lastRune != 0 {
				t.put(p.lastRune)
			}
		}
	case 'c': // What is this terminal?
		t.reply = append(t.reply, "\x1b[?1;2c"...)
	case 'd':
		t.moveTo(t.x, t.arg(0, 1)-1)
	case 'g':
		switch t.raw(0) {
		case 0:
			t.tabs[min(t.x, t.cols-1)] = false
		case 3:
			clear(t.tabs)
		}
	case 'h', 'l':
		for i := range p.params {
			if t.raw(i) == 4 {
				t.insert = final == 'h'
			}
		}
	case 'm':
		t.sgr()
	case 'n':
		switch t.raw(0) {
		case 5:
			t.reply = append(t.reply, "\x1b[0n"...)
		case 6:
			y := t.y
			if t.origin {
				y -= t.top
			}
			t.reply = append(t.reply, fmt.Sprintf("\x1b[%d;%dR", y+1, min(t.x, t.cols-1)+1)...)
		}
	case 'r': // The scrolling region.
		top, bottom := t.arg(0, 1)-1, t.arg(1, t.rows)-1
		if top < bottom && bottom < t.rows {
			t.top, t.bottom = top, bottom
			t.moveTo(0, 0)
		}
	case 's':
		t.save()
	case 'u':
		t.restore()
	}
}

func (t *Terminal) moveUp(n int) {
	top := 0
	if t.y >= t.top {
		top = t.top
	}
	t.y, t.pending = max(t.y-n, top), false
}

func (t *Terminal) moveDown(n int) {
	bottom := t.rows - 1
	if t.y <= t.bottom {
		bottom = t.bottom
	}
	t.y, t.pending = min(t.y+n, bottom), false
}

// eraseDisplay blanks part of the screen: 0 from the cursor on, 1 up to the
// cursor, 2 all of it, 3 all of it and the history too.
func (t *Terminal) eraseDisplay(mode int) {
	switch mode {
	case 0:
		t.eraseRow(t.y, t.x, t.cols)
		for y := t.y + 1; y < t.rows; y++ {
			t.eraseRow(y, 0, t.cols)
		}
	case 1:
		for y := 0; y < t.y; y++ {
			t.eraseRow(y, 0, t.cols)
		}
		t.eraseRow(t.y, 0, t.x+1)
	case 2, 3:
		for y := 0; y < t.rows; y++ {
			t.eraseRow(y, 0, t.cols)
		}
		if mode == 3 {
			t.history = nil
		}
	}
}

// privateCSI runs the sequences that start with ESC [ ?.
func (t *Terminal) privateCSI(final byte) {
	if t.parser.private != '?' || (final != 'h' && final != 'l') {
		return
	}
	on := final == 'h'
	for _, mode := range t.parser.params {
		switch mode {
		case 1:
			t.appCursor = on
		case 6:
			t.origin = on
			t.moveTo(0, 0)
		case 7:
			t.autoWrap = on
		case 25:
			t.cursorVisible = on
		case 47, 1047:
			t.useAlternate(on, false)
		case 1049:
			t.useAlternate(on, true)
		case 2004:
			t.bracketedPaste = on
		}
	}
}

// useAlternate switches between the normal and the alternate screen. With
// save, the cursor is kept for the way back.
func (t *Terminal) useAlternate(on, save bool) {
	if on == t.onAlternate {
		return
	}
	if on {
		if save {
			t.save()
		}
		t.onAlternate = true
		t.alternate = t.newGrid()
		return
	}
	t.onAlternate = false
	if save {
		t.restore()
	}
}

// sgr sets the colors and the attributes of the text that follows.
func (t *Terminal) sgr() {
	p := &t.parser
	params := p.params
	if len(params) == 0 {
		params = []int{0}
	}
	for i := 0; i < len(params); i++ {
		v := params[i]
		switch {
		case v <= 0:
			t.style = screen.Style{}
		case v == 1:
			t.style.Attr |= screen.Bold
		case v == 2:
			t.style.Attr |= screen.Dim
		case v == 3:
			t.style.Attr |= screen.Italic
		case v == 4:
			t.style.Attr |= screen.Underline
		case v == 7:
			t.style.Attr |= screen.Reverse
		case v == 22:
			t.style.Attr &^= screen.Bold | screen.Dim
		case v == 23:
			t.style.Attr &^= screen.Italic
		case v == 24:
			t.style.Attr &^= screen.Underline
		case v == 27:
			t.style.Attr &^= screen.Reverse
		case v >= 30 && v <= 37:
			t.style.Fg = screen.Index(uint8(v - 30))
		case v >= 40 && v <= 47:
			t.style.Bg = screen.Index(uint8(v - 40))
		case v >= 90 && v <= 97:
			t.style.Fg = screen.Index(uint8(v - 90 + 8))
		case v >= 100 && v <= 107:
			t.style.Bg = screen.Index(uint8(v - 100 + 8))
		case v == 39:
			t.style.Fg = screen.Color{}
		case v == 49:
			t.style.Bg = screen.Color{}
		case v == 38 || v == 48:
			color, used := t.extendedColor(params, p.colon, i)
			i += used
			if used > 0 {
				if v == 38 {
					t.style.Fg = color
				} else {
					t.style.Bg = color
				}
			}
		}
	}
}

// extendedColor reads the colors of the forms 38;5;n and 38;2;r;g;b, and the
// ones with colons. It returns the color and the number of parameters it used
// after the first.
func (t *Terminal) extendedColor(params []int, colon []bool, i int) (screen.Color, int) {
	get := func(k int) int {
		if i+k < len(params) && params[i+k] >= 0 {
			return params[i+k]
		}
		return 0
	}
	if i+1 >= len(params) {
		return screen.Color{}, 0
	}
	switch params[i+1] {
	case 5:
		if i+2 >= len(params) {
			return screen.Color{}, 1
		}
		return screen.Index(uint8(min(get(2), 255))), 2
	case 2:
		skip := 0
		// With colons, an empty color space may come before the three values.
		if i+2 < len(colon) && colon[i+1] && len(params) >= i+6 {
			skip = 1
		}
		if i+4+skip >= len(params) {
			return screen.Color{}, len(params) - 1 - i
		}
		r, g, b := get(2+skip), get(3+skip), get(4+skip)
		return screen.RGB(uint8(min(r, 255)), uint8(min(g, 255)), uint8(min(b, 255))), 4 + skip
	}
	return screen.Color{}, 1
}

// endOSC ends a command with BEL.
func (t *Terminal) endOSC() {
	t.parser.state = ground
	t.endOSCText()
}

// endOSCText runs a command: setting the title is the one that is kept.
func (t *Terminal) endOSCText() {
	text := string(t.parser.text)
	t.parser.text = t.parser.text[:0]
	number, value, found := strings.Cut(text, ";")
	if found && (number == "0" || number == "2") {
		t.title = strings.ToValidUTF8(value, "")
	}
}
