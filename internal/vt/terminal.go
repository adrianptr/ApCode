// Package vt is a terminal emulator. It reads the bytes that a program writes
// to a terminal, with their escape sequences, and keeps what the screen shows
// as a grid of cells, with a history of the lines that scrolled off. It also
// turns keys into the bytes that a program expects. It does not run anything:
// the bytes come from, and go to, a pseudo terminal.
package vt

import (
	"github.com/aptecstudio/apcode/internal/screen"
	"github.com/aptecstudio/apcode/internal/width"
)

// Terminal is the screen of a terminal.
type Terminal struct {
	cols, rows int

	// The two screens: the normal one, and the alternate one that full screen
	// programs use.
	normal, alternate [][]screen.Cell
	onAlternate       bool
	history           [][]screen.Cell
	maxHistory        int

	x, y    int  // The cursor.
	pending bool // Whether the cursor is after the last column, waiting to wrap.
	style   screen.Style
	top     int // The scroll region: the first and last rows.
	bottom  int
	tabs    []bool
	saved   savedCursor

	// Modes.
	autoWrap       bool
	origin         bool
	insert         bool
	cursorVisible  bool
	appCursor      bool
	bracketedPaste bool
	graphics       bool // Whether the line drawing character set is on.

	title string
	reply []byte

	parser parser
}

// savedCursor is what the sequences that save the cursor keep.
type savedCursor struct {
	x, y     int
	pending  bool
	style    screen.Style
	origin   bool
	graphics bool
}

// New returns a blank terminal of a size, which keeps up to history lines that
// scrolled off.
func New(cols, rows, history int) *Terminal {
	t := &Terminal{maxHistory: max(history, 0), autoWrap: true, cursorVisible: true}
	t.resize(max(cols, 1), max(rows, 1), false)
	t.top, t.bottom = 0, t.rows-1
	t.reset()
	return t
}

// blankRow returns a row of blank cells. The background of the current style
// fills it, as in other terminals.
func (t *Terminal) blankRow() []screen.Cell {
	row := make([]screen.Cell, t.cols)
	for i := range row {
		row[i] = t.blank()
	}
	return row
}

func (t *Terminal) blank() screen.Cell {
	return screen.Cell{Text: " ", Style: screen.Style{Bg: t.style.Bg}}
}

// grid returns the screen that is shown.
func (t *Terminal) grid() [][]screen.Cell {
	if t.onAlternate {
		return t.alternate
	}
	return t.normal
}

// reset puts the terminal back as it was made.
func (t *Terminal) reset() {
	t.style = screen.Style{}
	t.x, t.y, t.pending = 0, 0, false
	t.top, t.bottom = 0, t.rows-1
	t.autoWrap, t.origin, t.insert, t.cursorVisible = true, false, false, true
	t.appCursor, t.bracketedPaste, t.graphics = false, false, false
	t.saved = savedCursor{}
	t.onAlternate = false
	t.normal, t.alternate = t.newGrid(), t.newGrid()
	t.tabs = make([]bool, t.cols)
	for i := 8; i < t.cols; i += 8 {
		t.tabs[i] = true
	}
}

func (t *Terminal) newGrid() [][]screen.Cell {
	g := make([][]screen.Cell, t.rows)
	for i := range g {
		g[i] = t.blankRow()
	}
	return g
}

// Size returns the number of columns and rows.
func (t *Terminal) Size() (cols, rows int) {
	return t.cols, t.rows
}

// Resize changes the size. The text stays where it is, with no rewrapping:
// lines that no longer fit are cut, and when there are fewer rows the top ones
// go to the history, so that the cursor stays in view.
func (t *Terminal) Resize(cols, rows int) {
	cols, rows = max(cols, 1), max(rows, 1)
	if cols == t.cols && rows == t.rows {
		return
	}
	t.resize(cols, rows, true)
}

func (t *Terminal) resize(cols, rows int, keep bool) {
	oldCols := t.cols
	t.cols, t.rows = cols, rows
	if !keep {
		t.normal, t.alternate = t.newGrid(), t.newGrid()
		return
	}
	for _, g := range [][][]screen.Cell{t.normal, t.alternate} {
		for i := range g {
			g[i] = fitRow(g[i], cols)
		}
	}
	// With fewer rows on the normal screen, the cursor stays in view by letting
	// the top rows go to the history. The alternate screen is drawn again by
	// the program, so its bottom rows just go away.
	for len(t.normal) > rows {
		if t.y >= rows && !t.onAlternate {
			t.pushHistory(t.normal[0])
			t.normal = t.normal[1:]
			t.y--
		} else {
			t.normal = t.normal[:len(t.normal)-1]
		}
	}
	for len(t.normal) < rows {
		t.normal = append(t.normal, t.blankRow())
	}
	t.alternate = t.alternate[:min(len(t.alternate), rows)]
	for len(t.alternate) < rows {
		t.alternate = append(t.alternate, t.blankRow())
	}
	t.top, t.bottom = 0, rows-1
	t.x = min(t.x, cols-1)
	t.y = min(max(t.y, 0), rows-1)
	t.pending = false
	tabs := make([]bool, cols)
	copy(tabs, t.tabs)
	for i := oldCols; i < cols; i++ {
		tabs[i] = i%8 == 0 && i > 0
	}
	t.tabs = tabs
	for i := range t.history {
		t.history[i] = fitRow(t.history[i], cols)
	}
}

func fitRow(row []screen.Cell, cols int) []screen.Cell {
	if len(row) >= cols {
		return row[:cols]
	}
	for len(row) < cols {
		row = append(row, screen.Cell{Text: " "})
	}
	return row
}

// pushHistory keeps a line that scrolled off the top of the normal screen.
func (t *Terminal) pushHistory(row []screen.Cell) {
	if t.maxHistory == 0 {
		return
	}
	t.history = append(t.history, append([]screen.Cell(nil), row...))
	if extra := len(t.history) - t.maxHistory; extra > 0 {
		t.history = append(t.history[:0], t.history[extra:]...)
	}
}

// HistoryLines returns the number of lines that scrolled off.
func (t *Terminal) HistoryLines() int {
	return len(t.history)
}

// Cell returns the cell at column x and row y of the view, where back is how
// many lines the view is scrolled up into the history.
func (t *Terminal) Cell(x, y, back int) screen.Cell {
	if x < 0 || y < 0 || x >= t.cols || y >= t.rows {
		return screen.Cell{}
	}
	if t.onAlternate {
		return t.alternate[y][x]
	}
	line := len(t.history) + y - max(min(back, len(t.history)), 0)
	if line < len(t.history) {
		row := t.history[line]
		if x < len(row) {
			return row[x]
		}
		return screen.Cell{Text: " "}
	}
	return t.normal[line-len(t.history)][x]
}

// Cursor returns the position of the cursor, and whether it is shown.
func (t *Terminal) Cursor() (x, y int, visible bool) {
	return min(t.x, t.cols-1), t.y, t.cursorVisible
}

// Title returns the title that the program set.
func (t *Terminal) Title() string {
	return t.title
}

// Alternate reports whether the alternate screen is shown, which has no
// history.
func (t *Terminal) Alternate() bool {
	return t.onAlternate
}

// ApplicationCursor reports whether the arrows are sent in their application
// form.
func (t *Terminal) ApplicationCursor() bool {
	return t.appCursor
}

// BracketedPaste reports whether a paste is wrapped in marks.
func (t *Terminal) BracketedPaste() bool {
	return t.bracketedPaste
}

// Replies returns what the terminal answers to the questions of the program,
// such as the position of the cursor, and forgets it. It must be written to
// the program.
func (t *Terminal) Replies() []byte {
	r := t.reply
	t.reply = nil
	return r
}

// Write reads the output of the program.
func (t *Terminal) Write(p []byte) (int, error) {
	for _, b := range p {
		t.feed(b)
	}
	return len(p), nil
}

// put writes a character at the cursor.
func (t *Terminal) put(r rune) {
	if t.graphics {
		r = lineDrawing(r)
	}
	w := width.Rune(r)
	if w == 0 {
		// A combining mark joins the character before the cursor.
		x, y := t.x, t.y
		if !t.pending {
			x--
		}
		for x > 0 && t.grid()[y][x].Text == "" {
			x--
		}
		if x >= 0 && len(t.grid()[y][x].Text) < 32 {
			t.grid()[y][x].Text += string(r)
		}
		return
	}
	if t.pending && t.autoWrap {
		t.x, t.pending = 0, false
		t.lineFeed()
	}
	if t.x+w > t.cols {
		if !t.autoWrap {
			t.x = t.cols - w
		} else {
			t.x = 0
			t.lineFeed()
		}
	}
	row := t.grid()[t.y]
	if t.insert {
		for i := t.cols - 1; i >= t.x+w; i-- {
			row[i] = row[i-w]
		}
	}
	// Overwriting half of a wide character blanks the other half.
	t.clearWide(t.y, t.x)
	if w == 2 {
		t.clearWide(t.y, t.x+1)
	}
	row[t.x] = screen.Cell{Text: string(r), Style: t.style}
	if w == 2 {
		row[t.x+1] = screen.Cell{Style: t.style}
	}
	t.x += w
	if t.x >= t.cols {
		t.x = t.cols - 1
		t.pending = true
	}
}

// clearWide blanks the other half of a wide character that a cell is part of.
func (t *Terminal) clearWide(y, x int) {
	row := t.grid()[y]
	switch {
	case row[x].Text == "" && x > 0:
		row[x-1] = t.blank()
		row[x] = t.blank()
	case x+1 < t.cols && row[x+1].Text == "" && width.String(row[x].Text) == 2:
		row[x] = t.blank()
		row[x+1] = t.blank()
	}
}

// lineFeed moves down a row, scrolling at the bottom of the region.
func (t *Terminal) lineFeed() {
	switch {
	case t.y == t.bottom:
		t.scrollUp(1)
	case t.y < t.rows-1:
		t.y++
	}
}

// reverseLineFeed moves up a row, scrolling down at the top of the region.
func (t *Terminal) reverseLineFeed() {
	switch {
	case t.y == t.top:
		t.scrollDown(1)
	case t.y > 0:
		t.y--
	}
}

// scrollUp moves the lines of the region up, and blanks the new ones at the
// bottom. The lines that leave the top of the whole screen are kept.
func (t *Terminal) scrollUp(n int) {
	g := t.grid()
	n = min(n, t.bottom-t.top+1)
	for i := 0; i < n; i++ {
		if t.top == 0 && !t.onAlternate {
			t.pushHistory(g[0])
		}
		copy(g[t.top:t.bottom], g[t.top+1:t.bottom+1])
		g[t.bottom] = t.blankRow()
	}
}

func (t *Terminal) scrollDown(n int) {
	g := t.grid()
	n = min(n, t.bottom-t.top+1)
	for i := 0; i < n; i++ {
		copy(g[t.top+1:t.bottom+1], g[t.top:t.bottom])
		g[t.top] = t.blankRow()
	}
}

// moveTo puts the cursor at a position, inside the screen, or inside the
// region when the origin mode is on.
func (t *Terminal) moveTo(x, y int) {
	if t.origin {
		y = min(max(y+t.top, t.top), t.bottom)
	} else {
		y = min(max(y, 0), t.rows-1)
	}
	t.x, t.y, t.pending = min(max(x, 0), t.cols-1), y, false
}

// eraseRow blanks cells of a row, from a column up to, not including, another.
func (t *Terminal) eraseRow(y, from, to int) {
	row := t.grid()[y]
	from, to = max(from, 0), min(to, t.cols)
	if from < to {
		t.clearWide(y, from)
		if to-1 < t.cols {
			t.clearWide(y, to-1)
		}
	}
	for x := from; x < to; x++ {
		row[x] = t.blank()
	}
}

// lineDrawing maps the characters of the DEC line drawing set to the ones of
// Unicode.
func lineDrawing(r rune) rune {
	const set = "◆▒␉␌␍␊°±␤␋┘┐┌└┼⎺⎻─⎼⎽├┤┴┬│≤≥π≠£·"
	if r >= '`' && r <= '~' {
		runes := []rune(set)
		if i := int(r - '`'); i < len(runes) {
			return runes[i]
		}
	}
	return r
}
