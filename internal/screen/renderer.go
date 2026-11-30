package screen

import (
	"io"
	"strconv"
)

const (
	beginSync  = "\x1b[?2026h"
	endSync    = "\x1b[?2026l"
	hideCursor = "\x1b[?25l"
	showCursor = "\x1b[?25h"
	resetStyle = "\x1b[0m"
)

// Cursor is the position and visibility of the text cursor.
type Cursor struct {
	X, Y    int
	Visible bool
}

// Renderer draws buffers on a terminal. It remembers what is on the screen and
// sends only the differences.
type Renderer struct {
	out    io.Writer
	level  Level
	shown  []Cell
	width  int
	height int
	cursor Cursor
	valid  bool // Whether shown matches the terminal.
	frame  []byte
}

// NewRenderer returns a renderer that writes to out.
func NewRenderer(out io.Writer, level Level) *Renderer {
	return &Renderer{out: out, level: level}
}

// SetLevel changes the color level and redraws everything on the next call to
// Render.
func (r *Renderer) SetLevel(level Level) {
	r.level = level
	r.Invalidate()
}

// Invalidate makes the next call to Render redraw the whole screen.
func (r *Renderer) Invalidate() {
	r.valid = false
}

// Render makes the terminal show b and the cursor. It writes the whole frame
// with a single call, inside a synchronized update.
func (r *Renderer) Render(b *Buffer, cursor Cursor) error {
	if b.width != r.width || b.height != r.height {
		r.width, r.height = b.width, b.height
		r.shown = make([]Cell, len(b.cells))
		r.valid = false
	}
	cursor.Visible = cursor.Visible && b.contains(cursor.X, cursor.Y)

	r.frame = append(r.frame[:0], beginSync+hideCursor...)
	empty := len(r.frame)
	if !r.valid {
		r.frame = append(r.frame, resetStyle+"\x1b[2J"...)
	}

	var style Style
	styled := false // Whether style is the one active in the terminal.
	atX, atY := -1, -1
	for y := range b.height {
		for x := range b.width {
			i := y*b.width + x
			c := b.cells[i]
			if r.valid && c == r.shown[i] && !r.widthChanged(b, x, y) {
				continue
			}
			if c.Text == "" {
				continue // The second half of a wide character.
			}

			if x != atX || y != atY {
				r.moveTo(x, y)
			}
			if !styled || c.Style != style {
				r.setStyle(c.Style)
				style, styled = c.Style, true
			}
			r.frame = append(r.frame, c.Text...)

			// Terminals disagree on the width of some characters, so the
			// position is only trusted after plain ASCII.
			atX, atY = -1, -1
			if len(c.Text) == 1 {
				atX, atY = x+1, y
			}
		}
	}

	if len(r.frame) == empty && r.valid && cursor == r.cursor {
		return nil
	}
	if styled {
		r.frame = append(r.frame, resetStyle...)
	}
	if cursor.Visible {
		r.moveTo(cursor.X, cursor.Y)
		r.frame = append(r.frame, showCursor...)
	}
	r.frame = append(r.frame, endSync...)

	if _, err := r.out.Write(r.frame); err != nil {
		r.valid = false
		return err
	}
	copy(r.shown, b.cells)
	r.cursor = cursor
	r.valid = true
	return nil
}

// widthChanged reports whether the character at x became wide or narrow,
// which requires drawing it again even when its text is the same.
func (r *Renderer) widthChanged(b *Buffer, x, y int) bool {
	if x+1 >= b.width {
		return false
	}
	i := y*b.width + x + 1
	return (b.cells[i].Text == "") != (r.shown[i].Text == "")
}

func (r *Renderer) moveTo(x, y int) {
	r.frame = append(r.frame, "\x1b["...)
	r.frame = strconv.AppendInt(r.frame, int64(y+1), 10)
	r.frame = append(r.frame, ';')
	r.frame = strconv.AppendInt(r.frame, int64(x+1), 10)
	r.frame = append(r.frame, 'H')
}

func (r *Renderer) setStyle(s Style) {
	r.frame = append(r.frame, "\x1b[0"...)
	for i, code := range []string{";1", ";2", ";3", ";4", ";7"} {
		if s.Attr&(1<<i) != 0 {
			r.frame = append(r.frame, code...)
		}
	}
	r.setColor(s.Fg.convert(r.level), 30)
	r.setColor(s.Bg.convert(r.level), 40)
	r.frame = append(r.frame, 'm')
}

// setColor appends the parameters of a color. The base is 30 for the
// foreground and 40 for the background.
func (r *Renderer) setColor(c Color, base int) {
	param := func(v int) {
		r.frame = append(r.frame, ';')
		r.frame = strconv.AppendInt(r.frame, int64(v), 10)
	}
	switch {
	case c.kind == kindDefault:
	case c.kind == kindRGB:
		param(base + 8)
		param(2)
		param(int(c.r))
		param(int(c.g))
		param(int(c.b))
	case c.r < 8:
		param(base + int(c.r))
	case c.r < 16:
		param(base + 60 + int(c.r) - 8)
	default:
		param(base + 8)
		param(5)
		param(int(c.r))
	}
}
