package screen

import (
	"unicode"

	"github.com/aptecstudio/apcode/internal/width"
)

// Attr is a set of text attributes.
type Attr uint8

// The text attributes.
const (
	Bold Attr = 1 << iota
	Dim
	Italic
	Underline
	Reverse
)

// Style is the appearance of a cell. The zero value uses the default colors of
// the terminal.
type Style struct {
	Fg, Bg Color
	Attr   Attr
}

// maxCombining is the largest number of bytes kept in a cell, so that a long
// run of combining marks cannot grow without limit.
const maxCombining = 32

// Cell is one position of the screen.
type Cell struct {
	// Text is a character followed by its combining marks. It is empty in
	// the second cell of a wide character.
	Text  string
	Style Style
}

var blank = Cell{Text: " "}

// Buffer is a grid of cells.
type Buffer struct {
	width, height int
	cells         []Cell
}

// NewBuffer returns a blank buffer of the given size.
func NewBuffer(w, h int) *Buffer {
	b := &Buffer{}
	b.Resize(w, h)
	return b
}

// Size returns the width and height of the buffer.
func (b *Buffer) Size() (w, h int) {
	return b.width, b.height
}

// Resize changes the size of the buffer and clears it.
func (b *Buffer) Resize(w, h int) {
	b.width, b.height = max(w, 0), max(h, 0)
	b.cells = make([]Cell, b.width*b.height)
	b.Fill(0, 0, b.width, b.height, Style{})
}

// Cell returns the cell at column x and row y. Outside the buffer it returns
// the zero value.
func (b *Buffer) Cell(x, y int) Cell {
	if !b.contains(x, y) {
		return Cell{}
	}
	return b.cells[y*b.width+x]
}

// Fill blanks a rectangle using the given style. The parts outside the buffer
// are ignored.
func (b *Buffer) Fill(x, y, w, h int, style Style) {
	for row := max(y, 0); row < min(y+h, b.height); row++ {
		for col := max(x, 0); col < min(x+w, b.width); col++ {
			b.put(col, row, " ", 1, style)
		}
	}
}

// SetRune writes one character and returns the number of cells it takes.
func (b *Buffer) SetRune(x, y int, r rune, style Style) int {
	return b.SetString(x, y, string(r), style)
}

// SetString writes s starting at column x of row y, and returns the number of
// cells it takes, including the part that does not fit.
//
// Control characters are never sent to the terminal: each one is shown as
// U+FFFD, so that the content of a file cannot send escape sequences.
func (b *Buffer) SetString(x, y int, s string, style Style) int {
	col := x
	last := -1 // Column of the last character written.
	for _, r := range s {
		if unicode.IsControl(r) {
			r = unicode.ReplacementChar
		}

		w := width.Rune(r)
		if w == 0 {
			if b.contains(last, y) {
				c := &b.cells[y*b.width+last]
				if len(c.Text) < maxCombining {
					c.Text += string(r)
				}
			}
			continue
		}

		last = -1
		switch {
		case b.contains(col, y) && b.contains(col+w-1, y):
			b.put(col, y, string(r), w, style)
			last = col
		default:
			// A wide character cut by an edge leaves blank cells.
			for i := range w {
				if b.contains(col+i, y) {
					b.put(col+i, y, " ", 1, style)
				}
			}
		}
		col += w
	}
	return col - x
}

func (b *Buffer) contains(x, y int) bool {
	return x >= 0 && x < b.width && y >= 0 && y < b.height
}

// put stores a character that fits inside the row.
func (b *Buffer) put(x, y int, text string, w int, style Style) {
	row := b.cells[y*b.width : (y+1)*b.width]
	b.split(row, x)
	b.split(row, x+w)

	row[x] = Cell{Text: text, Style: style}
	if w == 2 {
		row[x+1] = Cell{Style: style}
	}
}

// split blanks both halves of a wide character that crosses the boundary
// before column x, because one of them is about to be overwritten.
func (b *Buffer) split(row []Cell, x int) {
	if x <= 0 || x >= len(row) || row[x].Text != "" {
		return
	}
	row[x-1].Text = " "
	row[x].Text = " "
}

// Restyle changes the style of a cell and keeps its text. Both halves of a
// wide character are changed together.
func (b *Buffer) Restyle(x, y int, style Style) {
	if !b.contains(x, y) {
		return
	}
	row := b.cells[y*b.width : (y+1)*b.width]
	if row[x].Text == "" && x > 0 {
		x--
	}
	row[x].Style = style
	if x+1 < len(row) && row[x+1].Text == "" {
		row[x+1].Style = style
	}
}
