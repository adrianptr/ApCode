package vt

import (
	"strings"
	"testing"

	"github.com/aptecstudio/apcode/internal/input"
	"github.com/aptecstudio/apcode/internal/screen"
)

// write feeds text to a terminal.
func write(t *Terminal, s string) {
	t.Write([]byte(s))
}

// rows returns the screen as text, one string per row without the blanks at
// the end.
func rows(t *Terminal) []string {
	var out []string
	cols, n := t.Size()
	for y := range n {
		var b strings.Builder
		for x := range cols {
			b.WriteString(t.Cell(x, y, 0).Text)
		}
		out = append(out, strings.TrimRight(b.String(), " "))
	}
	return out
}

func check(t *testing.T, term *Terminal, want ...string) {
	t.Helper()
	got := rows(term)
	for i, w := range want {
		if i >= len(got) || got[i] != w {
			t.Fatalf("screen:\n%s\nwant row %d = %q", strings.Join(got, "\n"), i, w)
		}
	}
}

func TestPlainText(t *testing.T) {
	term := New(10, 4, 100)
	write(term, "hello\r\nworld")
	check(t, term, "hello", "world")
	if x, y, v := term.Cursor(); x != 5 || y != 1 || !v {
		t.Errorf("cursor %d,%d %t", x, y, v)
	}
	// A line that is too long wraps, and the next character starts the new
	// row, not the end of the old one.
	write(term, "\r\n0123456789AB")
	check(t, term, "hello", "world", "0123456789", "AB")
	if x, y, _ := term.Cursor(); x != 2 || y != 3 {
		t.Errorf("cursor %d,%d", x, y)
	}
	// Backspace, tab and bell.
	write(term, "\rX\bY\tZ\a")
	check(t, term, "hello", "world", "0123456789", "YB      Z")
}

func TestScrollAndHistory(t *testing.T) {
	term := New(8, 3, 5)
	for _, line := range []string{"one", "two", "three", "four", "five"} {
		write(term, line+"\r\n")
	}
	check(t, term, "four", "five", "")
	if term.HistoryLines() != 3 {
		t.Fatalf("history %d", term.HistoryLines())
	}
	// The history is reached by scrolling the view up.
	var seen []string
	for y := range 3 {
		var b strings.Builder
		for x := range 8 {
			b.WriteString(term.Cell(x, y, 3).Text)
		}
		seen = append(seen, strings.TrimSpace(b.String()))
	}
	if strings.Join(seen, ",") != "one,two,three" {
		t.Errorf("history rows %v", seen)
	}
	// The history is kept to its size.
	for i := range 10 {
		write(term, strings.Repeat("x", i)+"\r\n")
	}
	if term.HistoryLines() != 5 {
		t.Errorf("history %d", term.HistoryLines())
	}
}

func TestColors(t *testing.T) {
	term := New(20, 2, 0)
	write(term, "\x1b[1;31mR\x1b[0m \x1b[38;5;200mA\x1b[48;2;1;2;3mB\x1b[0mC\x1b[7;4mD\x1b[m")
	cell := func(x int) screen.Cell { return term.Cell(x, 0, 0) }
	if c := cell(0); c.Text != "R" || c.Style.Fg != screen.Red || c.Style.Attr != screen.Bold {
		t.Errorf("red: %+v", c)
	}
	if c := cell(1); c.Style != (screen.Style{}) {
		t.Errorf("reset: %+v", c)
	}
	if c := cell(2); c.Style.Fg != screen.Index(200) {
		t.Errorf("256: %+v", c)
	}
	if c := cell(3); c.Style.Bg != screen.RGB(1, 2, 3) || c.Style.Fg != screen.Index(200) {
		t.Errorf("rgb: %+v", c)
	}
	if c := cell(4); c.Style != (screen.Style{}) {
		t.Errorf("after reset: %+v", c)
	}
	if c := cell(5); c.Style.Attr != screen.Reverse|screen.Underline {
		t.Errorf("attributes: %+v", c)
	}
	// Colors with colons, the bright ones and the default ones.
	write(term, "\r\n\x1b[38:2::9:8:7mX\x1b[92;101mY\x1b[39;49mZ")
	if c := term.Cell(0, 1, 0); c.Style.Fg != screen.RGB(9, 8, 7) {
		t.Errorf("colon rgb: %+v", c)
	}
	if c := term.Cell(1, 1, 0); c.Style.Fg != screen.Index(10) || c.Style.Bg != screen.Index(9) {
		t.Errorf("bright: %+v", c)
	}
	if c := term.Cell(2, 1, 0); c.Style != (screen.Style{}) {
		t.Errorf("default: %+v", c)
	}
}

func TestCursorAndErase(t *testing.T) {
	term := New(10, 5, 0)
	write(term, "\x1b[2;3Hab\x1b[A^\x1b[2B_\x1b[3D<\x1b[1;1HTOP")
	check(t, term, "TOP ^", "  ab", "   < _", "", "")
	term = New(10, 3, 0)
	write(term, "0123456789\x1b[1;5H\x1b[K")
	check(t, term, "0123")
	write(term, "\x1b[1;3H\x1b[1K")
	check(t, term, "   3")
	write(term, "\x1b[2K")
	check(t, term, "")
	write(term, "\x1b[Habc\r\ndef\r\nghi\x1b[2;2H\x1b[J")
	check(t, term, "abc", "d", "")
	write(term, "\x1b[2J\x1b[H")
	check(t, term, "", "", "")
	// Characters: insert, delete and erase.
	write(term, "abcdef\x1b[1;3H\x1b[2@")
	check(t, term, "ab  cdef")
	write(term, "\x1b[2P")
	check(t, term, "abcdef")
	write(term, "\x1b[1;2H\x1b[3X")
	check(t, term, "a   ef")
	// Save and restore, and the position that the terminal reports.
	write(term, "\x1b[2;5H\x1b7\x1b[1;1H\x1b8\x1b[6n")
	if got := string(term.Replies()); got != "\x1b[2;5R" {
		t.Errorf("reply %q", got)
	}
	if got := term.Replies(); len(got) != 0 {
		t.Errorf("the reply stayed: %q", got)
	}
	write(term, "\x1b[c")
	if got := string(term.Replies()); !strings.HasPrefix(got, "\x1b[?") {
		t.Errorf("attributes reply %q", got)
	}
}

func TestScrollRegion(t *testing.T) {
	term := New(6, 5, 10)
	write(term, "1\r\n2\r\n3\r\n4\r\n5")
	// The middle three rows scroll, and the others stay.
	write(term, "\x1b[2;4r\x1b[4;1H\n")
	check(t, term, "1", "3", "4", "", "5")
	if term.HistoryLines() != 0 {
		t.Errorf("a region kept history: %d", term.HistoryLines())
	}
	write(term, "\x1b[2;1H\x1bM")
	check(t, term, "1", "", "3", "4", "5")
	// Lines are inserted and deleted inside the region.
	write(term, "\x1b[2;1H\x1b[L")
	check(t, term, "1", "", "", "3", "5")
	write(term, "\x1b[M")
	check(t, term, "1", "", "3", "", "5")
	write(term, "\x1b[r")
	write(term, "\x1b[5;1H\n")
	check(t, term, "", "3", "", "5")
}

func TestAlternateScreen(t *testing.T) {
	term := New(8, 3, 10)
	write(term, "shell\x1b[2;3H")
	write(term, "\x1b[?1049h")
	if !term.Alternate() {
		t.Fatal("not on the alternate screen")
	}
	check(t, term, "", "", "")
	write(term, "\x1b[Hvim")
	check(t, term, "vim")
	write(term, "\x1b[?1049l")
	check(t, term, "shell")
	// The cursor comes back, and what the program drew did not scroll into
	// the history.
	if x, y, _ := term.Cursor(); x != 2 || y != 1 {
		t.Errorf("cursor %d,%d", x, y)
	}
	write(term, "\x1b[?1049h\n\n\n\n\n\x1b[?1049l")
	if term.HistoryLines() != 0 {
		t.Errorf("history %d", term.HistoryLines())
	}
}

func TestModes(t *testing.T) {
	term := New(4, 2, 0)
	write(term, "\x1b[?25l")
	if _, _, visible := term.Cursor(); visible {
		t.Error("the cursor is shown")
	}
	write(term, "\x1b[?25h\x1b[?1h\x1b[?2004h")
	if _, _, visible := term.Cursor(); !visible || !term.ApplicationCursor() || !term.BracketedPaste() {
		t.Error("modes not set")
	}
	// Without wrapping, the last character is overwritten.
	write(term, "\x1b[?7labcdef")
	check(t, term, "abcf")
	write(term, "\x1b[?7h\x1b[2J\x1b[Hab\x1b[4hX\x1b[4l")
	check(t, term, "abX")
	write(term, "\x1b[?1l\x1b[?2004l")
	if term.ApplicationCursor() || term.BracketedPaste() {
		t.Error("modes not cleared")
	}
	write(term, "\x1bc")
	check(t, term, "", "")
}

func TestCharacters(t *testing.T) {
	term := New(6, 3, 0)
	// A wide character takes two cells, and one that does not fit wraps.
	write(term, "a漢b")
	if c := term.Cell(1, 0, 0); c.Text != "漢" {
		t.Errorf("wide: %+v", c)
	}
	if c := term.Cell(2, 0, 0); c.Text != "" {
		t.Errorf("second cell of a wide character: %+v", c)
	}
	write(term, "\r\n12345漢")
	check(t, term, "a漢b", "12345", "漢")
	// A combining mark joins the character before it.
	term = New(6, 2, 0)
	write(term, "éx")
	if c := term.Cell(0, 0, 0); c.Text != "é" {
		t.Errorf("combining: %q", c.Text)
	}
	// UTF-8 split between two writes, and bytes that are not valid.
	term = New(6, 2, 0)
	write(term, "\xe2\x82")
	write(term, "\xacok\xff\xc3(")
	check(t, term, "€ok��(")
	// The line drawing set.
	term = New(6, 2, 0)
	write(term, "\x1b(0lqk\x1b(Bq")
	check(t, term, "┌─┐q")
}

func TestSequencesThatAreSkipped(t *testing.T) {
	term := New(20, 2, 0)
	write(term, "a\x1b]0;the title\x07b\x1b]2;second\x1b\\c")
	check(t, term, "abc")
	if term.Title() != "second" {
		t.Errorf("title %q", term.Title())
	}
	// Strings of other kinds and sequences that are not known leave the text
	// alone.
	write(term, "\x1bP1$r0m\x1b\\d\x1b[?9999z\x1b[>c\x1b[1;2;3;4yZ\x1b[999999999999Ae")
	check(t, term, "abcdZe")
	// A cancelled sequence, and one that is cut by a control character.
	write(term, "\x1b[3\x18f\x1b[2\rg")
	check(t, term, "abcdZef")
	write(term, "h")
	check(t, term, "hbcdZef")
}

func TestResize(t *testing.T) {
	term := New(6, 3, 10)
	write(term, "one\r\ntwo\r\nthree")
	term.Resize(4, 2)
	// The top row went to the history, so the cursor stays in view.
	check(t, term, "two", "thre")
	if term.HistoryLines() != 1 {
		t.Errorf("history %d", term.HistoryLines())
	}
	term.Resize(8, 4)
	check(t, term, "two", "thre", "", "")
	if x, y, _ := term.Cursor(); y != 1 || x > 3 {
		t.Errorf("cursor %d,%d", x, y)
	}
	write(term, "\x1b[1;1H\tX")
	check(t, term, "two    X", "thre")
	if cols, n := term.Size(); cols != 8 || n != 4 {
		t.Errorf("size %d,%d", cols, n)
	}
	term.Resize(8, 4)
}

func TestEncodeKey(t *testing.T) {
	for _, tt := range []struct {
		key  input.Key
		app  bool
		want string
	}{
		{input.Key{Code: input.KeyRune, Rune: 'a'}, false, "a"},
		{input.Key{Code: input.KeyRune, Rune: '€'}, false, "€"},
		{input.Key{Code: input.KeyRune, Rune: 'c', Mod: input.Ctrl}, false, "\x03"},
		{input.Key{Code: input.KeyRune, Rune: 'x', Mod: input.Alt}, false, "\x1bx"},
		{input.Key{Code: input.KeyRune, Rune: ' ', Mod: input.Ctrl}, false, "\x00"},
		{input.Key{Code: input.KeyRune, Rune: '[', Mod: input.Ctrl}, false, "\x1b"},
		{input.Key{Code: input.KeyEnter}, false, "\r"},
		{input.Key{Code: input.KeyTab}, false, "\t"},
		{input.Key{Code: input.KeyTab, Mod: input.Shift}, false, "\x1b[Z"},
		{input.Key{Code: input.KeyBackspace}, false, "\x7f"},
		{input.Key{Code: input.KeyEscape}, false, "\x1b"},
		{input.Key{Code: input.KeyUp}, false, "\x1b[A"},
		{input.Key{Code: input.KeyUp}, true, "\x1bOA"},
		{input.Key{Code: input.KeyLeft, Mod: input.Ctrl}, true, "\x1b[1;5D"},
		{input.Key{Code: input.KeyRight, Mod: input.Shift | input.Alt}, false, "\x1b[1;4C"},
		{input.Key{Code: input.KeyHome}, false, "\x1b[H"},
		{input.Key{Code: input.KeyEnd}, true, "\x1bOF"},
		{input.Key{Code: input.KeyDelete}, false, "\x1b[3~"},
		{input.Key{Code: input.KeyPageUp, Mod: input.Ctrl}, false, "\x1b[5;5~"},
		{input.Key{Code: input.KeyF1}, false, "\x1bOP"},
		{input.Key{Code: input.KeyF4, Mod: input.Shift}, false, "\x1b[1;2S"},
		{input.Key{Code: input.KeyF5}, false, "\x1b[15~"},
		{input.Key{Code: input.KeyF12}, false, "\x1b[24~"},
	} {
		if got := string(EncodeKey(tt.key, tt.app)); got != tt.want {
			t.Errorf("%v (application %t) = %q, want %q", tt.key, tt.app, got, tt.want)
		}
	}
	if got := string(EncodePaste("a\nb", false)); got != "a\rb" {
		t.Errorf("paste %q", got)
	}
	if got := string(EncodePaste("a\nb", true)); got != "\x1b[200~a\nb\x1b[201~" {
		t.Errorf("bracketed paste %q", got)
	}
}
