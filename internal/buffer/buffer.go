// Package buffer is a text buffer built on a piece table. The text is UTF-8,
// and lines end with "\n".
package buffer

import (
	"io"
	"slices"
	"strings"
)

// source is an array of bytes that only grows, with the position of every line
// break in it.
type source struct {
	data     []byte
	newlines []int
}

func (s *source) add(text string) {
	base := len(s.data)
	s.data = append(s.data, text...)
	for i := 0; ; {
		n := strings.IndexByte(text[i:], '\n')
		if n < 0 {
			return
		}
		i += n + 1
		s.newlines = append(s.newlines, base+i-1)
	}
}

// breaks returns the number of line breaks between two positions.
func (s *source) breaks(start, end int) int {
	a, _ := slices.BinarySearch(s.newlines, start)
	b, _ := slices.BinarySearch(s.newlines, end)
	return b - a
}

// piece is a part of a source.
type piece struct {
	src        *source
	start, end int
	breaks     int
}

func newPiece(s *source, start, end int) piece {
	return piece{s, start, end, s.breaks(start, end)}
}

// Buffer is an editable text. The zero value is an empty buffer.
type Buffer struct {
	added  source
	pieces []piece

	// The offset and the line at which each piece starts, computed again
	// after a change.
	offsets []int
	lines   []int
	length  int
	breaks  int
	version uint64 // Changes with every insertion and deletion.
}

// New returns a buffer that holds text.
func New(text string) *Buffer {
	b := &Buffer{}
	if text != "" {
		original := &source{}
		original.add(text)
		b.pieces = []piece{newPiece(original, 0, len(text))}
	}
	b.index()
	return b
}

func (b *Buffer) index() {
	b.offsets, b.lines = b.offsets[:0], b.lines[:0]
	b.length, b.breaks = 0, 0
	for _, p := range b.pieces {
		b.offsets = append(b.offsets, b.length)
		b.lines = append(b.lines, b.breaks)
		b.length += p.end - p.start
		b.breaks += p.breaks
	}
}

// Version returns a number that is different after every change of the text,
// for what is kept from it.
func (b *Buffer) Version() uint64 {
	return b.version
}

// Len returns the number of bytes.
func (b *Buffer) Len() int {
	return b.length
}

// Lines returns the number of lines. A text that ends with a line break has an
// empty last line, and an empty text has one line.
func (b *Buffer) Lines() int {
	return b.breaks + 1
}

// find returns the index of the piece that holds the byte at offset.
func (b *Buffer) find(offset int) int {
	i, found := slices.BinarySearch(b.offsets, offset)
	if !found {
		i--
	}
	return i
}

// split makes offset the boundary between two pieces, and returns the index of
// the piece that starts there.
func (b *Buffer) split(offset int) int {
	if offset >= b.length {
		return len(b.pieces)
	}
	i := b.find(offset)
	at := offset - b.offsets[i]
	if at == 0 {
		return i
	}
	p := b.pieces[i]
	b.pieces[i] = newPiece(p.src, p.start, p.start+at)
	b.pieces = slices.Insert(b.pieces, i+1, newPiece(p.src, p.start+at, p.end))
	b.index()
	return i + 1
}

func (b *Buffer) clamp(offset int) int {
	return max(min(offset, b.length), 0)
}

// Insert adds text at offset.
func (b *Buffer) Insert(offset int, text string) {
	if text == "" {
		return
	}
	b.version++
	i := b.split(b.clamp(offset))
	start := len(b.added.data)
	b.added.add(text)

	// Text typed after the previous insertion extends its piece.
	if i > 0 && b.pieces[i-1].src == &b.added && b.pieces[i-1].end == start {
		b.pieces[i-1] = newPiece(&b.added, b.pieces[i-1].start, len(b.added.data))
	} else {
		b.pieces = slices.Insert(b.pieces, i, newPiece(&b.added, start, len(b.added.data)))
	}
	b.index()
}

// Delete removes n bytes starting at offset.
func (b *Buffer) Delete(offset, n int) {
	offset = b.clamp(offset)
	end := b.clamp(offset + max(n, 0))
	if end == offset {
		return
	}
	b.version++
	i := b.split(offset)
	j := b.split(end)
	b.pieces = slices.Delete(b.pieces, i, j)
	b.index()
}

// Slice returns the text between two offsets.
func (b *Buffer) Slice(start, end int) string {
	start, end = b.clamp(start), b.clamp(end)
	if end <= start {
		return ""
	}
	var s strings.Builder
	s.Grow(end - start)
	for i := b.find(start); i < len(b.pieces) && b.offsets[i] < end; i++ {
		p := b.pieces[i]
		from := p.start + max(start-b.offsets[i], 0)
		to := min(p.end, p.start+end-b.offsets[i])
		s.Write(p.src.data[from:to])
	}
	return s.String()
}

// String returns the whole text.
func (b *Buffer) String() string {
	return b.Slice(0, b.length)
}

// WriteTo writes the whole text to w.
func (b *Buffer) WriteTo(w io.Writer) (int64, error) {
	var total int64
	for _, p := range b.pieces {
		n, err := w.Write(p.src.data[p.start:p.end])
		total += int64(n)
		if err != nil {
			return total, err
		}
	}
	return total, nil
}

// LineStart returns the offset of the first byte of a line, counted from zero.
func (b *Buffer) LineStart(line int) int {
	switch {
	case line <= 0:
		return 0
	case line > b.breaks:
		return b.length
	}
	// The wanted break is the one before the line.
	i, _ := slices.BinarySearch(b.lines, line)
	i--
	p := b.pieces[i]
	first, _ := slices.BinarySearch(p.src.newlines, p.start)
	at := p.src.newlines[first+line-b.lines[i]-1]
	return b.offsets[i] + at - p.start + 1
}

// LineEnd returns the offset after the last byte of a line, without its line
// break.
func (b *Buffer) LineEnd(line int) int {
	if line >= b.breaks {
		return b.length
	}
	return b.LineStart(line+1) - 1
}

// Line returns the text of a line, without its line break.
func (b *Buffer) Line(line int) string {
	return b.Slice(b.LineStart(line), b.LineEnd(line))
}

// LineOf returns the line that holds the offset.
func (b *Buffer) LineOf(offset int) int {
	offset = b.clamp(offset)
	if offset == b.length {
		return b.breaks
	}
	i := b.find(offset)
	p := b.pieces[i]
	return b.lines[i] + p.src.breaks(p.start, p.start+offset-b.offsets[i])
}
