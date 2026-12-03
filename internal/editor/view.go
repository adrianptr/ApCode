package editor

import (
	"fmt"
	"slices"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/aptecstudio/apcode/internal/input"
	"github.com/aptecstudio/apcode/internal/keymap"
	"github.com/aptecstudio/apcode/internal/screen"
	"github.com/aptecstudio/apcode/internal/syntax"
	"github.com/aptecstudio/apcode/internal/ui"
)

const (
	// The largest text and line that are highlighted.
	maxHighlight     = 2 << 20
	maxHighlightLine = 10000

	// longLine is the length of a line, in characters, from which it is always
	// wrapped on the screen.
	longLine = 10000

	maxCached = 256
)

// view is what the editor shows.
type view struct {
	top, sub    int // The first line shown, and its first wrapped row.
	left        int // The first column shown, without wrapping.
	width       int // The size of the text area in the last frame.
	height      int
	gutter      int
	follow      bool // Whether the cursor must be made visible.
	cache       map[int]*lineLayout
	states      []syntax.State // The state at the start of each line.
	cachedWidth int

	clicks         int // How many followed each other.
	clickX, clickY int
	clickTime      time.Time
}

func (v *view) reset() {
	*v = view{width: v.width, height: v.height, follow: true}
}

// changed forgets what depends on the lines from the given one on.
func (v *view) changed(line int) {
	clear(v.cache)
	if len(v.states) > line+1 {
		v.states = v.states[:line+1]
	}
}

func (e *Editor) glyphs(line int) *lineLayout {
	if l, ok := e.view.cache[line]; ok {
		return l
	}
	if e.view.cache == nil || len(e.view.cache) >= maxCached {
		e.view.cache = make(map[int]*lineLayout)
	}
	l := newLayout(e.buf.Line(line), e.TabWidth)
	e.view.cache[line] = l
	return l
}

// unwrapped is the only row of a line that is not wrapped.
var unwrapped = []int{0}

// isLong reports whether a line is too long to be shown on one row. Its length
// is counted in characters. The bytes tell the answer for most lines, because
// a character takes between one and four of them.
func (e *Editor) isLong(line int) bool {
	n := e.buf.LineEnd(line) - e.buf.LineStart(line)
	switch {
	case n <= longLine:
		return false
	case n > longLine*utf8.UTFMax:
		return true
	}
	return utf8.RuneCountInString(e.buf.Line(line)) > longLine
}

// wrapped reports whether a line is broken in rows on the screen: all of them
// are when Wrap is set, and the very long ones always are.
func (e *Editor) wrapped(line int) bool {
	return e.Wrap || e.isLong(line)
}

// leftOf returns the first column shown of a line, which is zero for the lines
// that are wrapped.
func (e *Editor) leftOf(line int) int {
	if e.wrapped(line) {
		return 0
	}
	return e.view.left
}

// OnLongLine reports whether the cursor is on a line that is wrapped because
// of its length, even if Wrap is not set.
func (e *Editor) OnLongLine() bool {
	return e.isLong(e.buf.LineOf(e.cursor))
}

// rows returns the index of the first character of every screen row of a line.
func (e *Editor) rows(line int) []int {
	if !e.wrapped(line) {
		return unwrapped
	}
	// One column is left for the cursor at the end of a row.
	return e.glyphs(line).wrap(max(e.view.width-1, 2))
}

// locate returns the line, the wrapped row, the glyph and the column inside
// the row of an offset.
func (e *Editor) locate(offset int) (line, row, index, x int) {
	line = e.buf.LineOf(offset)
	at := offset - e.buf.LineStart(line)
	glyphs := e.glyphs(line)
	index = glyphs.indexAtByte(at)
	starts := e.rows(line)
	row, found := slices.BinarySearch(starts, index)
	if !found {
		row--
	}
	x = glyphs.column(index) - glyphs.column(starts[row])
	return line, row, index, x
}

// offsetAt returns the offset of the character at column x of a screen row.
func (e *Editor) offsetAt(line, row, x int) int {
	glyphs := e.glyphs(line)
	starts := e.rows(line)
	row = max(min(row, len(starts)-1), 0)
	end := glyphs.count
	if row+1 < len(starts) {
		// The last character of a wrapped row, not the first of the next.
		end = starts[row+1] - 1
	}
	first := starts[row]
	i := max(min(glyphs.indexAtColumn(glyphs.column(first)+x), end), first)
	if i < glyphs.count {
		return e.buf.LineStart(line) + glyphs.at(i).start
	}
	return e.buf.LineEnd(line)
}

// step moves a position by a number of screen rows, stopping at the ends. It
// reports how many rows were left.
func (e *Editor) step(line, row, delta int) (int, int, int) {
	for delta > 0 {
		switch {
		case row+1 < len(e.rows(line)):
			row++
		case line+1 < e.buf.Lines():
			line, row = line+1, 0
		default:
			return line, row, delta
		}
		delta--
	}
	for delta < 0 {
		switch {
		case row > 0:
			row--
		case line > 0:
			line--
			row = len(e.rows(line)) - 1
		default:
			return line, row, delta
		}
		delta++
	}
	return line, row, 0
}

// vertical moves the cursor by a number of screen rows.
func (e *Editor) vertical(delta int, selecting bool) {
	line, row, _, x := e.locate(e.cursor)
	goal := e.goal
	if goal < 0 {
		goal = x
	}
	line, row, left := e.step(line, row, delta)
	offset := e.offsetAt(line, row, goal)
	// Moving past the first or the last row goes to its end.
	if left == delta && delta != 0 {
		offset = 0
		if delta > 0 {
			offset = e.buf.Len()
		}
	}
	e.moveTo(offset, selecting)
	e.goal = goal
}

// scroll moves the view without moving the cursor.
func (e *Editor) scroll(rows int) {
	e.view.top, e.view.sub, _ = e.step(e.view.top, e.view.sub, rows)
	e.view.follow = false
}

// show makes the cursor visible.
func (e *Editor) show() {
	v := &e.view
	line, row, _, x := e.locate(e.cursor)
	switch {
	case line < v.top || line == v.top && row < v.sub:
		v.top, v.sub = line, row
	default:
		// Find the row that puts the cursor at the bottom, and scroll to it
		// when the view is above it.
		top, sub, _ := e.step(line, row, -(v.height - 1))
		if v.top < top || v.top == top && v.sub < sub {
			v.top, v.sub = top, sub
		}
	}

	switch {
	case e.wrapped(line):
		v.left = 0
	case x < v.left:
		v.left = x
	case x >= v.left+v.width:
		v.left = x - v.width + 1
	}
}

func (e *Editor) spans(line int, text string) []syntax.Span {
	if e.lang == nil || e.buf.Len() > maxHighlight || len(text) > maxHighlightLine {
		return nil
	}
	v := &e.view
	if len(v.states) == 0 {
		v.states = append(v.states, 0)
	}
	for i := len(v.states) - 1; i < line; i++ {
		previous := e.buf.Line(i)
		_, next := e.lang.Line(previous[:min(len(previous), maxHighlightLine)], v.states[i])
		v.states = append(v.states, next)
	}
	spans, _ := e.lang.Line(text, v.states[line])
	return spans
}

// Draw shows the line numbers and the text.
func (e *Editor) Draw(c ui.Canvas) {
	w, h := c.Size()
	focused := c.Interactive(e)
	v := &e.view
	v.gutter = max(len(strconv.Itoa(e.buf.Lines())), 3) + 2
	if e.Plain {
		v.gutter = 0
	}
	v.width, v.height = max(w-v.gutter, 1), max(h, 1)
	if v.width != v.cachedWidth {
		v.cachedWidth = v.width
		v.follow = true
	}
	v.top = max(min(v.top, e.buf.Lines()-1), 0)
	v.sub = max(min(v.sub, len(e.rows(v.top))-1), 0)
	if v.follow {
		e.show()
		v.follow = false
	}

	th := c.Theme()
	if e.Plain {
		c.Clear(th.Input)
	}
	text := c.Sub(ui.Rect{X: v.gutter, W: v.width, H: h})
	start, end, selected := e.Selection()
	cursorLine, cursorRow, _, cursorX := e.locate(e.cursor)

	line, row := v.top, v.sub
	var spans []syntax.Span
	spansOf := -1
	for y := range h {
		if line >= e.buf.Lines() {
			break
		}
		base := e.buf.LineStart(line)
		glyphs := e.glyphs(line)
		starts := e.rows(line)
		if spansOf != line {
			spans, spansOf = e.spans(line, glyphs.text), line
		}

		back := th.Screen
		if e.Plain {
			back = th.Input
		}
		number := th.LineNumber
		if line == cursorLine && !e.Plain {
			back = th.CurrentLine
			number.Fg = th.Bright.Fg
			c.Fill(ui.Rect{Y: y, W: w, H: 1}, back)
			number.Bg = back.Bg
		}
		if row == 0 && !e.Plain {
			c.Text(0, y, fmt.Sprintf("%*d", v.gutter-2, line+1), number)
		}

		i := starts[row]
		last := glyphs.count
		if row+1 < len(starts) {
			last = starts[row+1]
		}
		left := e.leftOf(line)
		origin := glyphs.column(i) + left
		span := 0
		// The characters on the left of the view are skipped.
		if left > 0 {
			i = max(i, glyphs.indexAtColumn(origin))
		}
		for ; i < last; i++ {
			g := glyphs.at(i)
			x := g.col - origin
			if x >= v.width {
				break
			}
			if x+g.width <= 0 {
				continue
			}
			style := back
			for span < len(spans) && spans[span].End <= g.start {
				span++
			}
			if span < len(spans) && g.start >= spans[span].Start {
				var kind screen.Style
				switch spans[span].Kind {
				case syntax.Keyword:
					kind = th.Keyword
				case syntax.String:
					kind = th.String
				case syntax.Comment:
					kind = th.Comment
				case syntax.Number:
					kind = th.Number
				case syntax.Added:
					kind = th.Added
				case syntax.Removed:
					kind = th.Removed
				}
				style.Fg = kind.Fg
			}
			if selected && base+g.start >= start && base+g.start < end {
				style = th.Selection
			}
			text.Text(x, y, g.text, style)
		}
		// A selected line break is shown as one cell.
		if lineEnd := e.buf.LineEnd(line); selected && row+1 == len(starts) &&
			start <= lineEnd && end > lineEnd {
			text.Text(glyphs.width-origin, y, " ", th.Selection)
		}

		if focused && line == cursorLine && row == cursorRow {
			text.SetCursor(cursorX-left, y)
		}
		if row+1 < len(starts) {
			row++
		} else {
			line, row = line+1, 0
		}
	}
	if e.Plain && e.buf.Len() == 0 {
		hint := th.Input
		if hint.Bg != th.Dim.Fg {
			hint.Fg = th.Dim.Fg
		}
		text.Text(0, 0, e.Placeholder, hint)
	}
}

// doubleClick is the longest time between the clicks of a double click.
const doubleClick = 400 * time.Millisecond

// now gives the time of the clicks. Tests replace it.
var now = time.Now

// click counts the clicks on the same cell that follow each other closely.
func (e *Editor) click(m input.Mouse) int {
	at := now()
	v := &e.view
	if v.clicks > 0 && v.clicks < 3 && m.X == v.clickX && m.Y == v.clickY &&
		at.Sub(v.clickTime) <= doubleClick && m.Mod == 0 {
		v.clicks++
	} else {
		v.clicks = 1
	}
	v.clickX, v.clickY, v.clickTime = m.X, m.Y, at
	return v.clicks
}

// selectWord selects the word, or the group of similar characters, around
// offset.
func (e *Editor) selectWord(offset int) {
	l := e.buf.LineOf(offset)
	start := e.buf.LineStart(l)
	line := e.buf.Line(l)
	if line == "" {
		return
	}
	at := min(offset-start, len(line)-1)
	for at > 0 && !utf8.RuneStart(line[at]) {
		at--
	}
	r, _ := utf8.DecodeRuneInString(line[at:])
	kind := class(r)
	from, to := at, at
	for from > 0 {
		r, n := utf8.DecodeLastRuneInString(line[:from])
		if class(r) != kind {
			break
		}
		from -= n
	}
	for to < len(line) {
		r, n := utf8.DecodeRuneInString(line[to:])
		if class(r) != kind {
			break
		}
		to += n
	}
	e.moveTo(start+from, false)
	e.moveTo(start+to, true)
}

// selectLine selects the line around offset, with its line break.
func (e *Editor) selectLine(offset int) {
	l := e.buf.LineOf(offset)
	e.moveTo(e.buf.LineStart(l), false)
	e.moveTo(e.buf.LineStart(l+1), true)
}

// pointed returns the offset under the mouse.
func (e *Editor) pointed(x, y int) int {
	v := &e.view
	line, row, left := e.step(v.top, v.sub, y)
	if left > 0 {
		return e.buf.Len()
	}
	return e.offsetAt(line, row, max(x-v.gutter, 0)+e.leftOf(line))
}

func (e *Editor) handleMouse(m input.Mouse) bool {
	switch {
	case m.Button == input.WheelUp:
		e.scroll(-3)
	case m.Button == input.WheelDown:
		e.scroll(3)
	case m.Button == input.WheelLeft:
		e.view.left = max(e.view.left-4, 0)
	case m.Button == input.WheelRight && !e.Wrap:
		e.view.left += 4
	case m.Button != input.ButtonLeft:
		return false
	case m.Action == input.Press && m.X < e.view.gutter:
		e.moveTo(e.pointed(e.view.gutter, m.Y), m.Mod&input.Shift != 0)
	case m.Action == input.Press:
		switch e.click(m) {
		case 2:
			e.selectWord(e.pointed(m.X, m.Y))
		case 3:
			e.selectLine(e.pointed(m.X, m.Y))
		default:
			e.moveTo(e.pointed(m.X, m.Y), m.Mod&input.Shift != 0)
			// A drag selects from here.
			if m.Mod&input.Shift == 0 {
				e.anchor = e.cursor
			}
		}
	case m.Action == input.Drag:
		if m.Y < 0 {
			e.scroll(-1)
		} else if m.Y >= e.view.height {
			e.scroll(1)
		}
		e.moveTo(e.pointed(m.X, max(min(m.Y, e.view.height-1), 0)), true)
	case m.Action == input.Release && e.anchor == e.cursor:
		e.anchor = -1
	}
	return true
}

// Handle edits the text.
func (e *Editor) Handle(ev input.Event) bool {
	switch ev := ev.(type) {
	case input.Paste:
		e.Insert(ev.Text)
		return true
	case input.Mouse:
		return e.handleMouse(ev)
	case input.Key:
		return e.handleKey(ev)
	}
	return false
}

func (e *Editor) handleKey(k input.Key) bool {
	if e.Before != nil && e.Before(k) {
		return true
	}
	if e.Lookup != nil {
		if cmd, ok := e.Lookup(k); ok && e.Run(cmd) {
			return true
		}
	}

	selecting := k.Mod&input.Shift != 0
	start, end, selected := e.Selection()
	page := max(e.view.height-1, 1)
	switch mod := k.Mod &^ input.Shift; {
	case k.Code == input.KeyRune && mod == 0:
		e.typeText(string(k.Rune))
	case mod == input.Ctrl && k.Code == input.KeyLeft:
		e.moveTo(e.previousWord(e.cursor), selecting)
	case mod == input.Ctrl && k.Code == input.KeyRight:
		e.moveTo(e.nextWord(e.cursor), selecting)
	case mod == input.Ctrl && k.Code == input.KeyHome:
		e.moveTo(0, selecting)
	case mod == input.Ctrl && k.Code == input.KeyEnd:
		e.moveTo(e.buf.Len(), selecting)
	case mod == input.Ctrl && k.Code == input.KeyBackspace:
		if !selected {
			start = e.previousWord(e.cursor)
		}
		e.replace(start, end, "")
	case mod == input.Ctrl && k.Code == input.KeyDelete:
		if !selected {
			end = e.nextWord(e.cursor)
		}
		e.replace(start, end, "")
	case mod == input.Alt && k.Code == input.KeyEnter && e.Submit != nil:
		e.Insert("\n")
	case mod != 0:
		return false
	case k.Code == input.KeyLeft && selected && !selecting:
		e.moveTo(start, false)
	case k.Code == input.KeyRight && selected && !selecting:
		e.moveTo(end, false)
	case k.Code == input.KeyLeft:
		e.moveTo(e.previous(e.cursor), selecting)
	case k.Code == input.KeyRight:
		e.moveTo(e.next(e.cursor), selecting)
	case k.Code == input.KeyUp:
		e.vertical(-1, selecting)
	case k.Code == input.KeyDown:
		e.vertical(1, selecting)
	case k.Code == input.KeyPageUp:
		e.scroll(-page)
		e.vertical(-page, selecting)
	case k.Code == input.KeyPageDown:
		e.scroll(page)
		e.vertical(page, selecting)
	case k.Code == input.KeyHome:
		e.moveTo(e.home(), selecting)
	case k.Code == input.KeyEnd:
		e.moveTo(e.buf.LineEnd(e.buf.LineOf(e.cursor)), selecting)
	case k.Code == input.KeyEnter && e.Submit != nil:
		e.Submit(selecting)
	case k.Code == input.KeyEnter:
		e.newline()
	case k.Code == input.KeyBackspace:
		e.backspace()
	case k.Code == input.KeyDelete:
		if !selected {
			end = e.next(e.cursor)
		}
		e.replace(start, end, "")
	case k.Code == input.KeyTab && (e.ReadOnly || e.Plain):
		// The key is left to move the focus.
		return false
	case k.Code == input.KeyTab && selecting:
		e.outdent()
	case k.Code == input.KeyTab:
		e.indent()
	case k.Code == input.KeyEscape && selected:
		e.anchor = -1
	default:
		return false
	}
	return true
}

// Run executes one of the commands of the editor, and reports whether cmd is
// one of them.
func (e *Editor) Run(cmd keymap.Command) bool {
	switch cmd {
	case Copy:
		e.Copy()
	case Cut:
		e.Cut()
	case Paste:
		e.Paste()
	case Undo:
		e.Undo()
	case Redo:
		e.Redo()
	case SelectAll:
		e.SelectAll()
	default:
		return false
	}
	e.view.follow = true
	return true
}

// Hints describes the main keys of the editor.
func (e *Editor) Hints() []ui.Hint {
	if e.Keys != nil {
		return e.Keys
	}
	if e.ReadOnly {
		return []ui.Hint{{Key: "ctrl+f", Text: "find"}, {Key: "ctrl+w", Text: "close"},
			{Key: "f6", Text: "next section"}}
	}
	return []ui.Hint{{Key: "ctrl+s", Text: "save"}, {Key: "ctrl+f", Text: "find"},
		{Key: "ctrl+z", Text: "undo"}, {Key: "f6", Text: "next section"}}
}
