// Package ui is the text user interface framework of ApCode: drawing, widgets,
// layout, focus, menus and dialogs.
package ui

import (
	"strings"
	"unicode"

	"github.com/aptecstudio/apcode/internal/input"
	"github.com/aptecstudio/apcode/internal/screen"
	"github.com/aptecstudio/apcode/internal/theme"
	"github.com/aptecstudio/apcode/internal/width"
)

// Rect is a rectangle of cells.
type Rect struct {
	X, Y, W, H int
}

// Contains reports whether the cell at x and y is inside r.
func (r Rect) Contains(x, y int) bool {
	return x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H
}

// Intersect returns the part shared by two rectangles.
func (r Rect) Intersect(s Rect) Rect {
	x, y := max(r.X, s.X), max(r.Y, s.Y)
	return Rect{
		X: x,
		Y: y,
		W: max(min(r.X+r.W, s.X+s.W)-x, 0),
		H: max(min(r.Y+r.H, s.Y+s.H)-y, 0),
	}
}

// Inset returns r made smaller by dx columns on each side and dy rows at the
// top and at the bottom.
func (r Rect) Inset(dx, dy int) Rect {
	return Rect{r.X + dx, r.Y + dy, max(r.W-2*dx, 0), max(r.H-2*dy, 0)}
}

// Widget is anything that draws itself. The canvas has the size and position
// given to the widget by its container.
type Widget interface {
	Draw(c Canvas)
}

// Handler is a widget that reacts to input. Handle receives key, paste and
// mouse events, with mouse coordinates relative to the widget, and reports
// whether it used the event.
//
// A handler must be comparable, usually a pointer, because it identifies the
// widget that has the focus.
type Handler interface {
	Widget
	Handle(ev input.Event) bool
}

// KeyScope is a container that handles the keys not used by the focused widget
// inside it.
type KeyScope interface {
	HandleKey(k input.Key) bool
}

// region is the area of a handler in the last frame.
type region struct {
	handler   Handler
	origin    Rect // The whole area of the widget.
	visible   Rect // The part that can be clicked.
	focusable bool
	scopes    []KeyScope // From the outermost to the innermost.
}

// frame collects what the widgets of one layer draw.
type frame struct {
	buf     *screen.Buffer
	theme   *theme.Theme
	focus   Handler
	regions []region
	cursor  screen.Cursor
}

// Canvas is the area where a widget draws. Coordinates are relative to its top
// left corner, and nothing is drawn outside it.
type Canvas struct {
	f      *frame
	area   Rect // In screen coordinates.
	clip   Rect // The visible part of area.
	scopes []KeyScope
	dialog bool // Whether the background is that of a dialog.
}

// Size returns the width and height of the canvas.
func (c Canvas) Size() (w, h int) {
	return c.area.W, c.area.H
}

// Origin returns the position of the top left corner of the canvas on the
// screen.
func (c Canvas) Origin() (x, y int) {
	return c.area.X, c.area.Y
}

// Bounds returns the canvas as a rectangle at the origin.
func (c Canvas) Bounds() Rect {
	return Rect{W: c.area.W, H: c.area.H}
}

// Theme returns the current theme.
func (c Canvas) Theme() *theme.Theme {
	return c.f.theme
}

// Sub returns the canvas of a part of this one.
func (c Canvas) Sub(r Rect) Canvas {
	r.X += c.area.X
	r.Y += c.area.Y
	c.area = r
	c.clip = c.clip.Intersect(r)
	return c
}

// OnDialog returns the canvas marked as having a dialog background, which
// changes the styles that widgets choose.
func (c Canvas) OnDialog() Canvas {
	c.dialog = true
	return c
}

// Base returns the style of plain text on the background of the canvas.
func (c Canvas) Base() screen.Style {
	if c.dialog {
		return c.f.theme.Dialog
	}
	return c.f.theme.Screen
}

// Secondary returns the style of secondary text.
func (c Canvas) Secondary() screen.Style {
	if c.dialog {
		return c.f.theme.DialogDim
	}
	return c.f.theme.Dim
}

// Field returns the style of an input field.
func (c Canvas) Field() screen.Style {
	if c.dialog {
		return c.f.theme.DialogInput
	}
	return c.f.theme.Input
}

// Fill blanks a rectangle.
func (c Canvas) Fill(r Rect, style screen.Style) {
	r.X += c.area.X
	r.Y += c.area.Y
	r = r.Intersect(c.clip)
	c.f.buf.Fill(r.X, r.Y, r.W, r.H, style)
}

// Clear blanks the whole canvas.
func (c Canvas) Clear(style screen.Style) {
	c.Fill(c.Bounds(), style)
}

// Text writes s on one line and returns the number of cells it takes,
// including the part that does not fit.
func (c Canvas) Text(x, y int, s string, style screen.Style) int {
	// Control characters, which file names may hold, take one cell.
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return unicode.ReplacementChar
		}
		return r
	}, s)
	total := width.String(s)
	ax, ay := c.area.X+x, c.area.Y+y
	if ay < c.clip.Y || ay >= c.clip.Y+c.clip.H {
		return total
	}

	// Keep only the characters that are entirely visible. A wide character
	// cut by an edge becomes a space.
	var b strings.Builder
	start, col := -1, ax
	end := c.clip.X + c.clip.W
	for _, r := range s {
		w := width.Rune(r)
		if w == 0 {
			if start >= 0 && col <= end {
				b.WriteRune(r)
			}
			continue
		}
		if col+w > c.clip.X && col < end {
			if start < 0 {
				start = max(col, c.clip.X)
			}
			if col >= c.clip.X && col+w <= end {
				b.WriteRune(r)
			} else {
				b.WriteString(strings.Repeat(" ", min(col+w, end)-max(col, c.clip.X)))
			}
		}
		col += w
		if col > end {
			break
		}
	}
	if start >= 0 {
		c.f.buf.SetString(start, ay, b.String(), style)
	}
	return total
}

// border holds the characters of a frame: the corners, from the top left one
// clockwise, then the horizontal and the vertical line.
type border [6]string

var (
	doubleBorder = border{"╔", "╗", "╝", "╚", "═", "║"}
	singleBorder = border{"┌", "┐", "┘", "└", "─", "│"}
)

// Box draws a frame of double lines on the edges of r. It marks the panels of
// the screen and the menus.
func (c Canvas) Box(r Rect, style screen.Style) {
	c.box(r, doubleBorder, style)
}

// LineBox draws a frame of single lines on the edges of r. It marks dialogs
// and the boxes inside them.
func (c Canvas) LineBox(r Rect, style screen.Style) {
	c.box(r, singleBorder, style)
}

func (c Canvas) box(r Rect, b border, style screen.Style) {
	if r.W < 2 || r.H < 2 {
		return
	}
	line := strings.Repeat(b[4], r.W-2)
	c.Text(r.X, r.Y, b[0]+line+b[1], style)
	c.Text(r.X, r.Y+r.H-1, b[3]+line+b[2], style)
	for y := r.Y + 1; y < r.Y+r.H-1; y++ {
		c.Text(r.X, y, b[5], style)
		c.Text(r.X+r.W-1, y, b[5], style)
	}
}

// separator draws a line across a frame of single lines, joined to its sides.
func (c Canvas) separator(x, y, w int, style screen.Style) {
	if w >= 2 {
		c.Text(x, y, "├"+strings.Repeat("─", w-2)+"┤", style)
	}
}

// Shadow darkens the cells below and to the right of r, keeping their text.
func (c Canvas) Shadow(r Rect) {
	r.X += c.area.X
	r.Y += c.area.Y
	shade := func(s Rect) {
		s = s.Intersect(c.clip)
		for y := s.Y; y < s.Y+s.H; y++ {
			for x := s.X; x < s.X+s.W; x++ {
				c.f.buf.Restyle(x, y, c.f.theme.Shadow)
			}
		}
	}
	shade(Rect{r.X + r.W, r.Y + 1, 2, r.H})
	shade(Rect{r.X + 2, r.Y + r.H, r.W - 2, 1})
}

// Focused reports whether h has the focus.
func (c Canvas) Focused(h Handler) bool {
	return c.f.focus == h
}

// Interactive registers the canvas as the area of a widget that can take the
// focus, and reports whether it has it. Widgets are visited by the tab key in
// the order of registration.
func (c Canvas) Interactive(h Handler) bool {
	c.register(h, true)
	return c.Focused(h)
}

// Clickable registers the canvas as the area of a widget that receives the
// mouse but never takes the focus.
func (c Canvas) Clickable(h Handler) {
	c.register(h, false)
}

func (c Canvas) register(h Handler, focusable bool) {
	c.f.regions = append(c.f.regions, region{h, c.area, c.clip, focusable, c.scopes})
}

// WithScope returns a canvas whose widgets pass their unused keys to s.
func (c Canvas) WithScope(s KeyScope) Canvas {
	c.scopes = append(c.scopes[:len(c.scopes):len(c.scopes)], s)
	return c
}

// mark and focusedSince tell a container whether the focus is inside what it
// has just drawn.
func (c Canvas) mark() int {
	return len(c.f.regions)
}

func (c Canvas) focusedSince(mark int) bool {
	for _, r := range c.f.regions[mark:] {
		if r.focusable && r.handler == c.f.focus {
			return true
		}
	}
	return false
}

// SetCursor shows the text cursor at x and y, if that cell is visible.
func (c Canvas) SetCursor(x, y int) {
	ax, ay := c.area.X+x, c.area.Y+y
	if c.clip.Contains(ax, ay) {
		c.f.cursor = screen.Cursor{X: ax, Y: ay, Visible: true}
	}
}
