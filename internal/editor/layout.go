package editor

import (
	"slices"
	"unicode"
	"unicode/utf8"

	"github.com/aptecstudio/apcode/internal/width"
)

// chunkGlyphs is the number of characters laid out together. Only the parts of
// a very long line that are looked at are kept in detail.
const chunkGlyphs = 1024

// glyph is a character of a line as shown on the screen.
type glyph struct {
	start, end int // The bytes in the line.
	col, width int // The columns, counted from the start of the line.
	text       string
}

// combines reports whether r is drawn together with the character before it.
func combines(r rune) bool {
	return r != '\t' && !unicode.IsControl(r) && width.Rune(r) == 0
}

// spaces is what a tab is shown with.
const spaces = "                "

// shape returns the character that starts at byte i of a line, on column col.
func shape(line string, i, col, tabWidth int) glyph {
	c := line[i]
	// Printable ASCII not followed by a combining mark is the common case.
	if c >= 0x20 && c < 0x7F && (i+1 == len(line) || line[i+1] < 0x80) {
		return glyph{i, i + 1, col, 1, line[i : i+1]}
	}

	r, _ := utf8.DecodeRuneInString(line[i:])
	g := glyph{start: i, end: clusterEnd(line, i), col: col}
	switch {
	case r == '\t':
		g.width = min(tabWidth-col%tabWidth, len(spaces))
		g.text = spaces[:g.width]
	case r == '\r':
		// The end of a line in a file with mixed endings.
		g.width, g.text = 1, "␍"
	case unicode.IsControl(r) || combines(r):
		g.width, g.text = 1, string(unicode.ReplacementChar)
	default:
		g.width, g.text = width.Rune(r), line[i:g.end]
	}
	return g
}

// mark is where a chunk of a line starts.
type mark struct {
	start, col int
}

// plain reports whether a text is printable ASCII, without tabs.
func plain(text string) bool {
	for i := range len(text) {
		if text[i] < 0x20 || text[i] >= 0x7F {
			return false
		}
	}
	return true
}

// lineLayout places the characters of a line on columns.
type lineLayout struct {
	text  string
	tab   int
	marks []mark // One for every chunk.
	count int    // The number of characters.
	width int    // The number of columns.

	chunks map[int][]glyph
	wraps  []int // The first character of every wrapped row.
	limit  int   // The width that wraps was computed for.
}

func newLayout(text string, tabWidth int) *lineLayout {
	l := &lineLayout{text: text, tab: tabWidth}
	if plain(text) {
		// Bytes, characters and columns are the same.
		l.count, l.width = len(text), len(text)
		for i := 0; i < len(text); i += chunkGlyphs {
			l.marks = append(l.marks, mark{i, i})
		}
		return l
	}
	for i := 0; i < len(text); {
		if l.count%chunkGlyphs == 0 {
			l.marks = append(l.marks, mark{i, l.width})
		}
		g := shape(text, i, l.width, tabWidth)
		i = g.end
		l.width += g.width
		l.count++
	}
	return l
}

// at returns the character at index i.
func (l *lineLayout) at(i int) glyph {
	n := i / chunkGlyphs
	chunk, ok := l.chunks[n]
	if !ok {
		chunk = make([]glyph, 0, min(chunkGlyphs, l.count-n*chunkGlyphs))
		at, col := l.marks[n].start, l.marks[n].col
		for len(chunk) < cap(chunk) {
			g := shape(l.text, at, col, l.tab)
			chunk = append(chunk, g)
			at, col = g.end, col+g.width
		}
		if l.chunks == nil {
			l.chunks = make(map[int][]glyph)
		}
		l.chunks[n] = chunk
	}
	return chunk[i%chunkGlyphs]
}

// column returns the column of the character at index i, or of the end of the
// line.
func (l *lineLayout) column(i int) int {
	if i < l.count {
		return l.at(i).col
	}
	return l.width
}

// search returns the index of the first character that done accepts, given
// that it accepts all those that follow, or the number of characters. The
// first argument of before says whether a chunk starts before the wanted one.
func (l *lineLayout) search(before func(mark) bool, done func(glyph) bool) int {
	n, _ := slices.BinarySearchFunc(l.marks, true, func(m mark, _ bool) int {
		if before(m) {
			return -1
		}
		return 1
	})
	for i := max(n-1, 0) * chunkGlyphs; i < l.count; i++ {
		if done(l.at(i)) {
			return i
		}
	}
	return l.count
}

// indexAtByte returns the index of the character that holds a byte, or the
// number of characters.
func (l *lineLayout) indexAtByte(at int) int {
	return l.search(
		func(m mark) bool { return m.start <= at },
		func(g glyph) bool { return at < g.end })
}

// indexAtColumn returns the index of the character that covers a column, or
// the number of characters.
func (l *lineLayout) indexAtColumn(col int) int {
	return l.search(
		func(m mark) bool { return m.col <= col },
		func(g glyph) bool { return col < g.col+g.width })
}

// wrap returns the index of the first character of every row of at most limit
// columns.
func (l *lineLayout) wrap(limit int) []int {
	if l.limit == limit && l.wraps != nil {
		return l.wraps
	}
	rows := []int{0}
	from, col, index := 0, 0, 0
	// A line with as many columns as bytes and characters is cut evenly.
	even := l.width == len(l.text) && l.count == len(l.text)
	for i := limit; even && i < l.count; i += limit {
		rows = append(rows, i)
	}
	for i := 0; !even && i < len(l.text); index++ {
		g := shape(l.text, i, col, l.tab)
		if g.col+g.width-from > limit && index > rows[len(rows)-1] {
			rows = append(rows, index)
			from = g.col
		}
		i, col = g.end, col+g.width
	}
	l.wraps, l.limit = rows, limit
	return rows
}

// columns returns the width of a text on the screen.
func columns(text string, tabWidth int) int {
	return newLayout(text, tabWidth).width
}
