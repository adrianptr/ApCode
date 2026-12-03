package editor

import (
	"math/rand"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/aptecstudio/apcode/internal/input"
	"github.com/aptecstudio/apcode/internal/keymap"
	"github.com/aptecstudio/apcode/internal/screen"
	"github.com/aptecstudio/apcode/internal/syntax"
	"github.com/aptecstudio/apcode/internal/ui"
)

type harness struct {
	t      *testing.T
	e      *Editor
	u      *ui.UI
	buf    *screen.Buffer
	cursor screen.Cursor
}

func newHarness(t *testing.T, text string, w, h int) *harness {
	var keys keymap.Map
	keys.Add(Copy, "copy", false, "ctrl+c")
	keys.Add(Cut, "cut", false, "ctrl+x")
	keys.Add(Paste, "paste", false, "ctrl+v")
	keys.Add(Undo, "undo", false, "ctrl+z")
	keys.Add(Redo, "redo", false, "ctrl+y")
	keys.Add(SelectAll, "select all", false, "ctrl+a")

	e := New(text, nil)
	e.Lookup = func(k input.Key) (keymap.Command, bool) {
		b, ok := keys.Lookup(k)
		return b.Command, ok
	}
	s := &harness{t: t, e: e, u: ui.New(e), buf: screen.NewBuffer(w, h)}
	s.draw()
	return s
}

func (s *harness) draw() {
	s.cursor = s.u.Draw(s.buf)
}

func (s *harness) press(keys ...string) {
	s.t.Helper()
	for _, name := range keys {
		k, err := keymap.Parse(name)
		if err != nil {
			s.t.Fatal(err)
		}
		s.u.Handle(k)
		s.draw()
	}
}

func (s *harness) typeText(text string) {
	for _, r := range text {
		s.u.Handle(input.Key{Code: input.KeyRune, Rune: r})
		s.draw()
	}
}

func (s *harness) mouse(x, y int, action input.Action, mod input.Mod) {
	s.u.Handle(input.Mouse{X: x, Y: y, Button: input.ButtonLeft, Action: action, Mod: mod})
	s.draw()
}

func (s *harness) rows() []string {
	w, h := s.buf.Size()
	rows := make([]string, h)
	for y := range rows {
		var b strings.Builder
		for x := range w {
			b.WriteString(s.buf.Cell(x, y).Text)
		}
		rows[y] = strings.TrimRight(b.String(), " ")
	}
	return rows
}

func (s *harness) text(want string) {
	s.t.Helper()
	if got := s.e.Text(); got != want {
		s.t.Fatalf("text = %q, want %q", got, want)
	}
}

func (s *harness) at(line, column int) {
	s.t.Helper()
	if l, c := s.e.Position(); l != line || c != column {
		s.t.Fatalf("position = %d:%d, want %d:%d", l, c, line, column)
	}
}

func TestTypingAndUndo(t *testing.T) {
	s := newHarness(t, "", 30, 5)
	if s.e.Modified() {
		t.Fatal("a new editor is not modified")
	}

	s.typeText("one two")
	s.press("enter")
	s.typeText("x")
	s.text("one two\nx")
	s.at(2, 2)

	// A word is undone at a time.
	s.press("ctrl+z", "ctrl+z")
	s.text("one two")
	s.press("ctrl+z")
	s.text("one ")
	s.press("ctrl+z")
	s.text("")
	if s.e.Modified() {
		t.Error("undoing everything must give the saved text")
	}
	s.press("ctrl+z", "ctrl+y", "ctrl+y")
	s.text("one two")
	s.at(1, 8)
}

func TestSavedState(t *testing.T) {
	s := newHarness(t, "a", 30, 5)
	s.press("end")
	s.typeText("b")
	s.e.MarkSaved()
	s.typeText("c")
	if !s.e.Modified() {
		t.Fatal("typing after a save must modify")
	}
	s.press("ctrl+z")
	s.text("ab")
	if s.e.Modified() {
		t.Error("undo to the saved text must not be modified")
	}
	s.press("ctrl+z")
	if !s.e.Modified() {
		t.Error("undo beyond the saved text modifies it")
	}
	s.e.MarkModified()
	s.press("ctrl+y")
	if !s.e.Modified() {
		t.Error("after MarkModified nothing is saved")
	}
}

func TestMovement(t *testing.T) {
	s := newHarness(t, "  func main() {\n\ta漢e\u0301b\n\nend", 40, 6)

	s.press("end")
	s.at(1, 16)
	s.press("home")
	s.at(1, 3)
	s.press("home")
	s.at(1, 1)
	s.press("ctrl+right", "ctrl+right")
	s.at(1, 12)
	s.press("ctrl+left")
	s.at(1, 8)

	// Characters with combining marks are one step.
	s.press("down", "home", "right", "right") // Home skips the tab.
	s.at(2, 4)
	s.press("right")
	s.at(2, 6)
	s.press("left")
	s.at(2, 4)

	// The column on the screen is kept across a short line.
	s.press("ctrl+home", "end", "down", "down", "down")
	s.at(4, 4)
	s.press("up", "up", "up")
	s.at(1, 16)
	s.press("up")
	s.at(1, 1)
	s.press("ctrl+end", "down")
	s.at(4, 4)

	s.e.GoTo(99, 99)
	s.at(4, 4)
	s.e.GoTo(2, 3)
	s.at(2, 3)
}

func TestSelectionAndClipboard(t *testing.T) {
	s := newHarness(t, "alpha beta\ngamma\n", 30, 6)

	s.press("ctrl+shift+right", "ctrl+c", "end", "ctrl+v")
	s.text("alpha betaalpha\ngamma\n")
	s.press("ctrl+z", "home", "shift+right", "shift+right")
	if s.e.Selected() != "al" {
		t.Fatalf("selected %q", s.e.Selected())
	}
	s.typeText("A")
	s.text("Apha beta\ngamma\n")

	// Without a selection, the whole line.
	s.press("ctrl+x")
	s.text("gamma\n")
	s.press("ctrl+v", "ctrl+v")
	s.text("Apha beta\nApha beta\ngamma\n")

	s.press("ctrl+a", "backspace")
	s.text("")
	s.press("ctrl+z")
	s.u.Handle(input.Paste{Text: "x\r\ny"})
	s.text("x\ny")

	s.press("shift+up")
	s.press("left")
	s.at(1, 2)
}

func TestDeletion(t *testing.T) {
	s := newHarness(t, "one two\nthree", 30, 5)

	s.press("end", "ctrl+backspace")
	s.text("one \nthree")
	s.press("delete")
	s.text("one three")
	s.press("home", "ctrl+delete")
	s.text(" three")
	s.press("backspace")
	s.text(" three")
	s.press("end", "delete", "backspace")
	s.text(" thre")
}

func TestIndentation(t *testing.T) {
	s := newHarness(t, "if a:\n    b\n    c\n", 30, 6)
	if s.e.IndentTabs || s.e.IndentWidth != 4 {
		t.Fatalf("indent = %t %d", s.e.IndentTabs, s.e.IndentWidth)
	}

	// Enter keeps the indentation, and backspace removes a step.
	s.e.GoTo(2, 6)
	s.press("enter")
	s.at(3, 5)
	s.press("backspace")
	s.at(3, 1)
	s.press("tab")
	s.typeText("d")
	s.text("if a:\n    b\n    d\n    c\n")

	s.press("ctrl+home", "shift+down", "shift+down", "tab")
	s.text("    if a:\n        b\n    d\n    c\n")
	s.at(3, 1)
	s.press("shift+tab")
	s.text("if a:\n    b\n    d\n    c\n")
	s.press("ctrl+z")
	s.text("    if a:\n        b\n    d\n    c\n")

	for _, tt := range []struct {
		text string
		tabs bool
		size int
	}{
		{"a\n\tb\n", true, 4},
		{"a:\n  b:\n    c\n  d\n", false, 2},
		{"/*\n * x\n */\n", true, 4},
		{"", true, 4},
	} {
		if tabs, size := detectIndent(tt.text, nil); tabs != tt.tabs || (!tabs && size != tt.size) {
			t.Errorf("detectIndent(%q) = %t, %d", tt.text, tabs, size)
		}
	}
}

func TestSearch(t *testing.T) {
	s := newHarness(t, "Ab ab\nxx\nab AB", 30, 6)
	ab := Search{Pattern: "ab"}
	find := func(backwards bool, line, column int) {
		t.Helper()
		if ok, err := s.e.Find(ab, backwards); !ok || err != nil {
			t.Fatal("not found", err)
		}
		s.at(line, column)
	}
	count := func(q Search, want int) {
		t.Helper()
		if n, err := s.e.Count(q); n != want || err != nil {
			t.Errorf("Count(%+v) = %d, %v, want %d", q, n, err, want)
		}
	}

	find(false, 1, 3)
	find(false, 1, 6)
	find(false, 3, 3)
	find(false, 3, 6)
	find(false, 1, 3) // Around the end.
	find(true, 3, 6)
	find(true, 3, 3)
	count(ab, 4)
	count(Search{Pattern: "ab", MatchCase: true}, 2)
	count(Search{Pattern: "zz"}, 0)
	if ok, _ := s.e.Find(Search{Pattern: "zz"}, false); ok {
		t.Error("found a missing text")
	}

	s.e.GoTo(1, 1)
	if ok, _ := s.e.Replace(ab, "z"); ok {
		t.Error("nothing is selected yet")
	}
	if ok, _ := s.e.Replace(ab, "z"); !ok {
		t.Error("the selected match was not replaced")
	}
	s.text("z ab\nxx\nab AB")

	if n, _ := s.e.ReplaceAll(ab, "abab"); n != 3 {
		t.Errorf("replaced %d", n)
	}
	s.text("z abab\nxx\nabab abab")
	s.press("ctrl+z")
	s.text("z ab\nxx\nab AB")
}

func TestRegexpSearch(t *testing.T) {
	s := newHarness(t, "a=1\nb=22\n\nC=x", 30, 6)
	pair := Search{Pattern: `^(\w+)=(\d+)$`, Regexp: true}

	if n, err := s.e.Count(pair); n != 2 || err != nil {
		t.Fatalf("Count = %d, %v", n, err)
	}
	if n, _ := s.e.Count(Search{Pattern: "c", Regexp: true}); n != 1 {
		t.Error("the case must be ignored")
	}
	if n, _ := s.e.Count(Search{Pattern: "x*", Regexp: true, MatchCase: true}); n != 1 {
		t.Error("empty matches must be ignored")
	}
	s.e.Find(pair, false)
	if ok, _ := s.e.Replace(pair, "$2:${1}"); !ok {
		t.Fatal("not replaced")
	}
	s.text("1:a\nb=22\n\nC=x")
	if n, _ := s.e.ReplaceAll(pair, "$2:$1"); n != 1 {
		t.Errorf("replaced %d", n)
	}
	s.text("1:a\n22:b\n\nC=x")

	bad := Search{Pattern: "(", Regexp: true}
	if _, err := s.e.Find(bad, false); err != ErrExpression {
		t.Errorf("Find = %v", err)
	}
	if _, err := s.e.ReplaceAll(bad, ""); err != ErrExpression {
		t.Errorf("ReplaceAll = %v", err)
	}
}

func TestMultipleClicks(t *testing.T) {
	at := time.Unix(0, 0)
	defer func() { now = time.Now }()
	now = func() time.Time { return at }

	s := newHarness(t, "one two_2.three\nnext", 30, 5)
	click := func(x int, after time.Duration, want string) {
		t.Helper()
		at = at.Add(after)
		s.mouse(5+x, 0, input.Press, 0)
		s.mouse(5+x, 0, input.Release, 0)
		if got := s.e.Selected(); got != want {
			t.Errorf("selected %q, want %q", got, want)
		}
	}
	click(6, time.Second, "")
	click(6, 100*time.Millisecond, "two_2")
	click(6, 100*time.Millisecond, "one two_2.three\n")
	click(6, 100*time.Millisecond, "")
	click(9, time.Second, "")
	click(9, 100*time.Millisecond, ".")
	// Too late for a double click.
	click(1, time.Second, "")
	click(1, time.Second, "")
}

// TestPlainLayout checks that the short cut for ASCII agrees with the rest.
func TestPlainLayout(t *testing.T) {
	text := strings.Repeat("abcdefghij", 300)
	l := newLayout(text, 4)
	if l.count != len(text) || l.width != len(text) || len(l.marks) != 3 {
		t.Fatalf("layout %d %d %d", l.count, l.width, len(l.marks))
	}
	if g := l.at(2500); g.start != 2500 || g.col != 2500 || g.text != "a" {
		t.Errorf("at = %+v", g)
	}
	if rows := l.wrap(1000); !slices.Equal(rows, []int{0, 1000, 2000}) {
		t.Errorf("rows = %v", rows)
	}
	if rows := newLayout("", 4).wrap(10); !slices.Equal(rows, []int{0}) {
		t.Errorf("rows of an empty line = %v", rows)
	}
}

// TestLongLine checks the layout of a line longer than a chunk.
func TestLongLine(t *testing.T) {
	line := strings.Repeat("ab漢\te\u0301 ", 2000)
	l := newLayout(line, 4)

	col, at := 0, 0
	for i := range l.count {
		g := l.at(i)
		if g.col != col || g.start != at || l.indexAtByte(g.start) != i || l.indexAtColumn(g.col) != i {
			t.Fatalf("character %d: %+v, expected byte %d, column %d", i, g, at, col)
		}
		col, at = col+g.width, g.end
	}
	if col != l.width || at != len(line) || l.indexAtByte(at) != l.count || l.indexAtColumn(col+9) != l.count {
		t.Errorf("end: column %d of %d, byte %d of %d", col, l.width, at, len(line))
	}

	s := newHarness(t, line, 40, 3)
	s.press("end")
	s.at(1, 2000*7+1)
	s.press("left", "left", "left", "home")
	s.at(1, 1)
}

func TestScrolling(t *testing.T) {
	var lines []string
	for range 100 {
		lines = append(lines, "line")
	}
	s := newHarness(t, strings.Join(lines, "\n")+strings.Repeat("x", 50), 20, 5)

	s.press("ctrl+end")
	if s.e.view.top != 95 || s.cursor.Y != 4 || s.e.view.left == 0 {
		t.Fatalf("top %d, cursor %+v, left %d", s.e.view.top, s.cursor, s.e.view.left)
	}
	s.press("home", "pgup")
	s.at(96, 1)
	s.press("ctrl+home")
	if s.e.view.top != 0 || s.cursor.Y != 0 || s.cursor.X != 5 {
		t.Fatalf("top %d, cursor %+v", s.e.view.top, s.cursor)
	}

	// The wheel moves the view and not the cursor.
	s.u.Handle(input.Mouse{Button: input.WheelDown})
	s.draw()
	s.at(1, 1)
	if s.e.view.top != 3 || s.cursor.Visible {
		t.Errorf("top %d, cursor %+v", s.e.view.top, s.cursor)
	}
}

func TestWrap(t *testing.T) {
	s := newHarness(t, "abcdefghijklmnop\nz", 15, 5)
	s.e.Wrap = true
	s.draw()

	// The text area is ten columns wide, with one kept for the cursor.
	want := []string{"  1  abcdefghi", "     jklmnop", "  2  z"}
	if got := s.rows()[:3]; strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("rows = %q", got)
	}
	s.press("right", "down")
	s.at(1, 11)
	s.press("down")
	s.at(2, 2)
	s.press("up", "up")
	s.at(1, 2)
	s.press("end")
	if s.cursor.Y != 1 || s.cursor.X != 12 {
		t.Errorf("cursor %+v", s.cursor)
	}
}

func TestMouse(t *testing.T) {
	s := newHarness(t, "hello world\nsecond\tx\n", 30, 5)

	s.mouse(5+6, 0, input.Press, 0)
	s.mouse(5+6, 0, input.Release, 0)
	s.at(1, 7)
	if _, _, ok := s.e.Selection(); ok {
		t.Fatal("a click does not select")
	}

	s.mouse(5, 0, input.Press, 0)
	s.mouse(5+5, 0, input.Drag, 0)
	s.mouse(5+5, 0, input.Release, 0)
	if s.e.Selected() != "hello" {
		t.Fatalf("selected %q", s.e.Selected())
	}
	s.mouse(5+3, 1, input.Press, input.Shift)
	if s.e.Selected() != "hello world\nsec" {
		t.Fatalf("selected %q", s.e.Selected())
	}

	// A click inside a tab goes to the tab, and below the text to the end.
	s.mouse(5+7, 1, input.Press, 0)
	s.at(2, 7)
	s.mouse(7, 4, input.Press, 0)
	s.at(3, 1)
}

func TestHighlight(t *testing.T) {
	s := newHarness(t, "x /*\ny\n*/ z", 30, 5)
	s.e.lang = syntax.ForFile("a.go", "")
	s.draw()
	comment := s.buf.Cell(5, 1).Style
	plain := s.buf.Cell(8, 2).Style
	if comment.Fg == plain.Fg {
		t.Fatal("the comment is not highlighted")
	}

	// Removing the start of the comment changes the following lines.
	s.press("end", "backspace", "backspace")
	if got := s.buf.Cell(5, 1).Style.Fg; got != plain.Fg {
		t.Errorf("line 2 is still a comment: %+v", got)
	}
}

func TestReset(t *testing.T) {
	s := newHarness(t, "a\nbb\nccc", 30, 5)
	s.e.GoTo(3, 3)
	s.typeText("x")
	s.e.Reset("a\nbb\nccc\nd")
	s.at(3, 4)
	if s.e.Modified() {
		t.Error("a reloaded text is not modified")
	}
	s.press("ctrl+z")
	s.text("a\nbb\nccc\nd")
}

// TestRandomKeys checks that no sequence of keys breaks the editor, and that
// undoing everything gives the first text again.
func TestRandomKeys(t *testing.T) {
	const first = "alpha\n\tbeta 漢e\u0301\n\n    gamma delta\r\nz"
	keys := []string{
		"a", "space", "é", "enter", "tab", "shift+tab", "backspace", "delete",
		"left", "right", "up", "down", "shift+left", "shift+down", "shift+up", "home",
		"end", "pgdn", "pgup", "ctrl+left", "ctrl+right", "ctrl+backspace", "ctrl+delete",
		"ctrl+home", "ctrl+end", "ctrl+x", "ctrl+v", "ctrl+c", "ctrl+z", "ctrl+y",
		"ctrl+a", "esc",
	}
	random := rand.New(rand.NewSource(7))
	for round := range 40 {
		s := newHarness(t, first, 12+random.Intn(20), 1+random.Intn(6))
		s.e.Wrap = round%2 == 0
		for range 300 {
			s.press(keys[random.Intn(len(keys))])
		}
		for s.e.Modified() && len(s.e.undo) > 0 {
			s.e.Undo()
		}
		s.text(first)
	}
}

func BenchmarkDrawLargeFile(b *testing.B) {
	e := New(strings.Repeat("func f() { return \"text\" } // comment\n", 40000),
		syntax.ForFile("a.go", ""))
	u := ui.New(e)
	buf := screen.NewBuffer(120, 40)
	u.Draw(buf)
	e.GoTo(20000, 1)
	for b.Loop() {
		e.Insert("x")
		u.Draw(buf)
	}
}

func TestVeryLongLineWrapped(t *testing.T) {
	text := "short\n" + strings.Repeat("0123456789", longLine/10+1) + "\nlast"
	s := newHarness(t, text, 15, 5)
	if s.e.Wrap {
		t.Fatal("Wrap is set")
	}
	s.draw()

	// Only the line that is too long is wrapped, even without Wrap.
	if rows := len(s.e.rows(0)); rows != 1 {
		t.Errorf("short line: %d rows", rows)
	}
	if rows := len(s.e.rows(1)); rows < 1000 {
		t.Errorf("long line: %d rows", rows)
	}
	if s.e.OnLongLine() {
		t.Error("the cursor is on the short line")
	}
	s.press("down")
	if !s.e.OnLongLine() {
		t.Error("the cursor is on the long line")
	}
	s.draw()
	if got := s.rows()[1]; got != "  2  012345678" {
		t.Errorf("first row of the long line = %q", got)
	}
	// Down moves by one screen row, inside the long line.
	s.press("down")
	if !s.e.OnLongLine() {
		t.Error("the cursor left the long line")
	}
	s.e.moveTo(s.e.buf.Len(), false)
	if s.e.OnLongLine() {
		t.Error("the cursor is on the last line")
	}
}

func TestSearchWholeWords(t *testing.T) {
	s := newHarness(t, "cat concat cat_x cat.\n_cat Cat", 30, 4)
	count := func(q Search, want int) {
		t.Helper()
		if n, err := s.e.Count(q); n != want || err != nil {
			t.Errorf("Count(%+v) = %d, %v, want %d", q, n, err, want)
		}
	}
	count(Search{Pattern: "cat"}, 6)
	count(Search{Pattern: "cat", WholeWord: true}, 3)
	count(Search{Pattern: "cat", WholeWord: true, MatchCase: true}, 2)
	count(Search{Pattern: "cat", WholeWord: true, Regexp: true}, 3)
	// A side that is not a word character has no limit.
	count(Search{Pattern: "cat.", WholeWord: true}, 1)
	count(Search{Pattern: ".", WholeWord: true}, 1)
	// The replacement keeps the longer words.
	if n, _ := s.e.ReplaceAll(Search{Pattern: "cat", WholeWord: true}, "dog"); n != 3 {
		t.Errorf("replaced %d", n)
	}
	s.text("dog concat cat_x dog.\n_cat dog")
}

func TestSearchAcrossLines(t *testing.T) {
	s := newHarness(t, "one\ntwo\nthree\ntwo\nfour", 30, 6)
	lines := Search{Pattern: "one\ntwo"}
	if ok, err := s.e.Find(lines, false); !ok || err != nil {
		t.Fatal("not found", err)
	}
	if got := s.e.Selected(); got != "one\ntwo" {
		t.Errorf("selected %q", got)
	}
	if ok, _ := s.e.Replace(lines, "1+2"); !ok {
		t.Error("the match was not replaced")
	}
	s.text("1+2\nthree\ntwo\nfour")

	// In an expression, ^ and $ are the limits of the lines, and \s skips
	// line breaks.
	pairs := Search{Pattern: `^three\s+two$`, Regexp: true}
	if n, _ := s.e.Count(pairs); n != 1 {
		t.Errorf("Count = %d", n)
	}
	if n, _ := s.e.ReplaceAll(Search{Pattern: `(\w+)\n(\w+)`, Regexp: true}, "$2 $1"); n != 2 {
		t.Errorf("replaced %d", n)
	}
	s.text("1+three 2\nfour two")
	if n, _ := s.e.ReplaceAll(Search{Pattern: " "}, "\n"); n != 2 {
		t.Errorf("replaced %d", n)
	}
	s.text("1+three\n2\nfour\ntwo")
}

func TestVeryLongLineCountsCharacters(t *testing.T) {
	// Each character takes three bytes: the limit is on the characters.
	text := strings.Repeat("漢", longLine) + "\n" + strings.Repeat("漢", longLine+1) + "\n" +
		strings.Repeat("a", longLine) + "\n" + strings.Repeat("a", longLine+1)
	s := newHarness(t, text, 15, 5)
	for line, want := range []bool{false, true, false, true} {
		if got := s.e.isLong(line); got != want {
			t.Errorf("line %d: isLong = %t, want %t", line, got, want)
		}
	}
}

// largeText makes a text of lines lines, like the code of a big file.
func largeText(lines int) string {
	var b strings.Builder
	for i := range lines {
		b.WriteString("func f")
		b.WriteString(strings.Repeat("x", i%7))
		b.WriteString("() int { return 1 } // comment\n")
	}
	return b.String()
}

func BenchmarkSearchLargeFile(b *testing.B) {
	e := New(largeText(500000), nil)
	b.Run("find", func(b *testing.B) {
		for b.Loop() {
			e.GoTo(1, 1)
			if ok, _ := e.Find(Search{Pattern: "return 1 } // comment", MatchCase: true}, false); !ok {
				b.Fatal("not found")
			}
		}
	})
	b.Run("count", func(b *testing.B) {
		for b.Loop() {
			if n, _ := e.Count(Search{Pattern: "fxx"}); n == 0 {
				b.Fatal("no matches")
			}
		}
	})
	b.Run("count regexp", func(b *testing.B) {
		for b.Loop() {
			if n, _ := e.Count(Search{Pattern: `f(x+)\(`, Regexp: true}); n == 0 {
				b.Fatal("no matches")
			}
		}
	})
	b.Run("replace all", func(b *testing.B) {
		for b.Loop() {
			e := New(largeText(100000), nil)
			e.ReplaceAll(Search{Pattern: "comment"}, "note")
			e.Undo()
		}
	})
}

func BenchmarkReplaceAll(b *testing.B) {
	for b.Loop() {
		e := New(largeText(20000), nil)
		e.ReplaceAll(Search{Pattern: "comment"}, "note")
	}
}

func TestBulkReplaceMatchesTheSlowWay(t *testing.T) {
	text := largeText(2000)
	for _, s := range []Search{
		{Pattern: "comment"}, {Pattern: "f(x*)\\(", Regexp: true}, {Pattern: "xx", MatchCase: true, WholeWord: false},
	} {
		with := "[$1]"
		if !s.Regexp {
			with = "<>"
		}
		fast := New(text, nil)
		fast.moveTo(len(text)/2, false)
		n, err := fast.ReplaceAll(s, with)
		if err != nil || n <= bulkReplace {
			t.Fatalf("%+v: replaced %d, %v: the case needs more matches than the limit", s, n, err)
		}
		// The same replacement, one match at a time.
		slow := New(text, nil)
		m, _ := s.compile()
		found := m.find(text)
		slow.begin()
		for _, x := range slices.Backward(found) {
			slow.replace(x[0], x[1], m.replacement(text, x, with))
		}
		slow.end()
		if fast.Text() != slow.Text() {
			t.Fatalf("%+v: the texts differ", s)
		}
		// One undo brings everything back, and redo does it again.
		fast.Undo()
		if fast.Text() != text {
			t.Fatalf("%+v: undo did not restore the text", s)
		}
		fast.Redo()
		if fast.Text() != slow.Text() {
			t.Fatalf("%+v: redo differs", s)
		}
	}
	// Few matches keep the careful way, and none is none.
	e := New("a b a", nil)
	if n, _ := e.ReplaceAll(Search{Pattern: "a"}, "x"); n != 2 || e.Text() != "x b x" {
		t.Errorf("%d %q", n, e.Text())
	}
	if n, _ := e.ReplaceAll(Search{Pattern: "zzz"}, "x"); n != 0 {
		t.Errorf("replaced %d", n)
	}
}

func TestNextMatchAndCounting(t *testing.T) {
	e := New("one two\nthree two\nfour Two", nil)
	cases := []struct {
		s     Search
		from  int
		start int
	}{
		{Search{Pattern: "two", MatchCase: true}, 0, 4},
		{Search{Pattern: "two", MatchCase: true}, 5, 14},
		{Search{Pattern: "two"}, 15, 23},
		{Search{Pattern: "two", WholeWord: true, MatchCase: true}, 0, 4},
		{Search{Pattern: "t(w|h)", Regexp: true, MatchCase: true}, 5, 8},
		{Search{Pattern: "^t", Regexp: true, MatchCase: true}, 1, 8},
		{Search{Pattern: `\btwo$`, Regexp: true}, 0, 4},
	}
	for _, c := range cases {
		m, _ := c.s.compile()
		got := m.next(e.Text(), c.from)
		if got == nil || got[0] != c.start {
			t.Errorf("%+v from %d: got %v, want start %d", c.s, c.from, got, c.start)
		}
	}
	m, _ := Search{Pattern: "none"}.compile()
	if m.next(e.Text(), 0) != nil || m.next(e.Text(), 999) != nil {
		t.Error("a match from nowhere")
	}
	// Find goes forward from the selection, and around the end.
	s := Search{Pattern: "two"}
	e.Find(s, false)
	e.Find(s, false)
	e.Find(s, false)
	if got := e.Selected(); got != "Two" {
		t.Errorf("third find: %q", got)
	}
	e.Find(s, false)
	if start, _, _ := e.Selection(); start != 4 {
		t.Errorf("around the end: %d", start)
	}
	e.Find(s, true)
	if start, _, _ := e.Selection(); start != 23 {
		t.Errorf("backwards around: %d", start)
	}

	// Counting stops at the limit.
	big := New(strings.Repeat("ab\n", 5000), nil)
	for _, search := range []Search{{Pattern: "ab"}, {Pattern: "a(b)", Regexp: true}, {Pattern: "AB", MatchCase: true}} {
		n, more, err := big.CountUpTo(search, 100)
		want := 100
		if search.MatchCase {
			want = 0
		}
		if err != nil || n != want || more != (want == 100) {
			t.Errorf("%+v: %d %t %v", search, n, more, err)
		}
	}
	if n, more, _ := big.CountUpTo(Search{Pattern: "ab"}, 10000); n != 5000 || more {
		t.Errorf("all: %d %t", n, more)
	}
	if _, _, err := big.CountUpTo(Search{Pattern: "(", Regexp: true}, 10); err == nil {
		t.Error("a bad expression")
	}
	if n, _, _ := big.CountUpTo(Search{}, 10); n != 0 {
		t.Errorf("empty pattern: %d", n)
	}
}

func TestTextIsKeptUntilItChanges(t *testing.T) {
	e := New("abc", nil)
	first := e.Text()
	e.Insert("x")
	if e.Text() == first || e.Text() != "xabc" {
		t.Errorf("text %q", e.Text())
	}
	e.Undo()
	if e.Text() != "abc" {
		t.Errorf("after undo %q", e.Text())
	}
	e.Reset("new")
	if e.Text() != "new" {
		t.Errorf("after reset %q", e.Text())
	}
}

func TestCandidateSkipsKeepTheMatches(t *testing.T) {
	// The skipping of the fast searches must not lose a match that the slow
	// comparison would find, whatever the case or the first character.
	texts := []string{"Kelvin Kelvin kelvin", "ÁRBOL árbol", "x1 X1 1x", "end"}
	for _, text := range texts {
		for _, pattern := range []string{"k", "K", "elvin", "árb", "ÁRB", "1", "x1", "z"} {
			for _, matchCase := range []bool{true, false} {
				m, _ := Search{Pattern: pattern, MatchCase: matchCase}.compile()
				var slow [][]int
				for i := 0; i < len(text); {
					if end, ok := matchAt(text, i, pattern, matchCase); ok {
						slow = append(slow, []int{i, end})
						i = end
						continue
					}
					_, n := utf8.DecodeRuneInString(text[i:])
					i += n
				}
				if got := m.find(text); !slices.EqualFunc(got, slow, slices.Equal[[]int]) {
					t.Errorf("%q in %q (case %t): got %v, want %v", pattern, text, matchCase, got, slow)
				}
			}
		}
	}
}
