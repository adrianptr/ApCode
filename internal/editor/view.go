package editor

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/aptecstudio/apcode/internal/input"
	"github.com/aptecstudio/apcode/internal/keymap"
	"github.com/aptecstudio/apcode/internal/screen"
	"github.com/aptecstudio/apcode/internal/syntax"
	"github.com/aptecstudio/apcode/internal/ui"
	"github.com/aptecstudio/apcode/internal/width"
)

const (
	// The largest text and line that are highlighted.
	maxHighlight     = 2 << 20
	maxHighlightLine = 10000

	maxCached = 256
)

// glyph is a character of a line as shown on the screen.
type glyph struct {
	start, end int // The bytes in the line.
	col, width int // The columns, counted from the start of the line.
	text       string
}

// view is what the editor shows.
type view struct {
	top, sub    int // The first line shown, and its first wrapped row.
	left        int // The first column shown, without wrapping.
	width       int // The size of the text area in the last frame.
	height      int
	gutter      int
	follow      bool // Whether the cursor must be made visible.
	cache       map[int][]glyph
	states      []syntax.State // The state at the start of each line.
	cachedWidth int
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

// combines reports whether r is drawn together with the character before it.
func combines(r rune) bool {
	return r != '\t' && !unicode.IsControl(r) && width.Rune(r) == 0
}

// layout places the characters of a line on columns.
func layout(line string, tabWidth int) []glyph {
	glyphs := make([]glyph, 0, len(line))
	col := 0
	for i := 0; i < len(line); {
		r, n := utf8.DecodeRuneInString(line[i:])
		g := glyph{start: i, end: clusterEnd(line, i), col: col}
		switch {
		case r == '\t':
			g.width = tabWidth - col%tabWidth
			g.text = strings.Repeat(" ", g.width)
		case r == '\r':
			// The end of a line in a file with mixed endings.
			g.width, g.text = 1, "␍"
		case unicode.IsControl(r) || combines(r):
			g.width, g.text = 1, string(unicode.ReplacementChar)
		default:
			g.width, g.text = width.Rune(r), line[i:g.end]
			g.end = max(g.end, i+n)
		}
		glyphs = append(glyphs, g)
		col += g.width
		i = g.end
	}
	return glyphs
}

// columns returns the width of a text on the screen.
func columns(text string, tabWidth int) int {
	g := layout(text, tabWidth)
	if len(g) == 0 {
		return 0
	}
	return g[len(g)-1].col + g[len(g)-1].width
}

func (e *Editor) glyphs(line int) []glyph {
	if g, ok := e.view.cache[line]; ok {
		return g
	}
	if e.view.cache == nil || len(e.view.cache) >= maxCached {
		e.view.cache = make(map[int][]glyph)
	}
	g := layout(e.buf.Line(line), e.TabWidth)
	e.view.cache[line] = g
	return g
}

// rows returns the index of the first glyph of every screen row of a line.
func (e *Editor) rows(line int) []int {
	starts := []int{0}
	if !e.Wrap {
		return starts
	}
	// One column is left for the cursor at the end of a row.
	limit := max(e.view.width-1, 2)
	from := 0
	glyphs := e.glyphs(line)
	for i, g := range glyphs {
		if g.col+g.width-from > limit && i > starts[len(starts)-1] {
			starts = append(starts, i)
			from = g.col
		}
	}
	return starts
}

// column returns the column of the glyph at index i, or of the end of line.
func column(glyphs []glyph, i int) int {
	switch {
	case i < len(glyphs):
		return glyphs[i].col
	case len(glyphs) == 0:
		return 0
	}
	last := glyphs[len(glyphs)-1]
	return last.col + last.width
}

// locate returns the line, the wrapped row, the glyph and the column inside
// the row of an offset.
func (e *Editor) locate(offset int) (line, row, index, x int) {
	line = e.buf.LineOf(offset)
	at := offset - e.buf.LineStart(line)
	glyphs := e.glyphs(line)
	index = len(glyphs)
	for i, g := range glyphs {
		if at < g.end {
			index = i
			break
		}
	}
	starts := e.rows(line)
	for i, s := range starts {
		if index >= s {
			row = i
		}
	}
	x = column(glyphs, index) - column(glyphs, starts[row])
	return line, row, index, x
}

// offsetAt returns the offset of the character at column x of a screen row.
func (e *Editor) offsetAt(line, row, x int) int {
	glyphs := e.glyphs(line)
	starts := e.rows(line)
	row = max(min(row, len(starts)-1), 0)
	end := len(glyphs)
	if row+1 < len(starts) {
		// The last character of a wrapped row, not the first of the next.
		end = starts[row+1] - 1
	}
	i := starts[row]
	base := column(glyphs, i)
	for i < end && column(glyphs, i+1)-base <= x {
		i++
	}
	if i < len(glyphs) {
		return e.buf.LineStart(line) + glyphs[i].start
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
	case e.Wrap:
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
			spans, spansOf = e.spans(line, e.buf.Line(line)), line
		}

		back := th.Screen
		number := th.LineNumber
		if line == cursorLine {
			back = th.CurrentLine
			number.Fg = th.Bright.Fg
			c.Fill(ui.Rect{Y: y, W: w, H: 1}, back)
			number.Bg = back.Bg
		}
		if row == 0 {
			c.Text(0, y, fmt.Sprintf("%*d", v.gutter-2, line+1), number)
		}

		i := starts[row]
		last := len(glyphs)
		if row+1 < len(starts) {
			last = starts[row+1]
		}
		origin := column(glyphs, i) + v.left
		span := 0
		for ; i < last; i++ {
			g := glyphs[i]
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
			text.Text(column(glyphs, len(glyphs))-origin, y, " ", th.Selection)
		}

		if focused && line == cursorLine && row == cursorRow {
			text.SetCursor(cursorX-v.left, y)
		}
		if row+1 < len(starts) {
			row++
		} else {
			line, row = line+1, 0
		}
	}
}

// pointed returns the offset under the mouse.
func (e *Editor) pointed(x, y int) int {
	v := &e.view
	line, row, left := e.step(v.top, v.sub, y)
	if left > 0 {
		return e.buf.Len()
	}
	return e.offsetAt(line, row, max(x-v.gutter, 0)+v.left)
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
		e.moveTo(e.pointed(m.X, m.Y), m.Mod&input.Shift != 0)
		// A drag selects from here.
		if m.Mod&input.Shift == 0 {
			e.anchor = e.cursor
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
	case k.Code == input.KeyEnter:
		e.newline()
	case k.Code == input.KeyBackspace:
		e.backspace()
	case k.Code == input.KeyDelete:
		if !selected {
			end = e.next(e.cursor)
		}
		e.replace(start, end, "")
	case k.Code == input.KeyTab && e.ReadOnly:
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
	if e.ReadOnly {
		return []ui.Hint{{Key: "ctrl+f", Text: "find"}, {Key: "ctrl+w", Text: "close"},
			{Key: "f6", Text: "next section"}}
	}
	return []ui.Hint{{Key: "ctrl+s", Text: "save"}, {Key: "ctrl+f", Text: "find"},
		{Key: "ctrl+z", Text: "undo"}, {Key: "f6", Text: "next section"}}
}
