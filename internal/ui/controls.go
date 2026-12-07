package ui

import (
	"strings"
	"unicode/utf8"

	"github.com/adrianptr/apcode/internal/input"
	"github.com/adrianptr/apcode/internal/screen"
	"github.com/adrianptr/apcode/internal/width"
)

// Label is a line or a paragraph of text.
type Label struct {
	Text      string
	Secondary bool // Whether to use the style of secondary text.
}

// Draw shows the text, wrapped to the width of the canvas.
func (l *Label) Draw(c Canvas) {
	style := c.Base()
	if l.Secondary {
		style = c.Secondary()
	}
	w, h := c.Size()
	for y, line := range Wrap(l.Text, w) {
		if y >= h {
			break
		}
		c.Text(0, y, line, style)
	}
}

// focusStyle returns the style of a control.
func focusStyle(c Canvas, focused bool) screen.Style {
	if focused {
		return c.Theme().Selection
	}
	return c.Base()
}

// buttonLabel is the smallest number of cells of the label of a button, so that
// short labels give buttons of the same size.
const buttonLabel = 6

// Button runs an action when pressed.
type Button struct {
	Label   string
	OnPress func()

	// hot is one more than the byte index of the letter that presses the
	// button in a dialog or a poll, or zero.
	hot int
}

// Width returns the number of cells taken by the button.
func (b *Button) Width() int {
	return max(width.String(b.Label), buttonLabel) + 2
}

// Draw shows the label centered on the background of the button.
func (b *Button) Draw(c Canvas) {
	c = c.Sub(Rect{W: b.Width(), H: 1}.Intersect(c.Bounds()))
	style, accel := c.Theme().Button, c.Theme().ButtonAccel
	if c.Interactive(b) {
		style, accel = c.Theme().ButtonFocused, c.Theme().ButtonFocusedAccel
	}

	space := b.Width() - width.String(b.Label)
	left := space / 2
	c.Text(0, 0, strings.Repeat(" ", left)+b.Label+strings.Repeat(" ", space-left), style)

	if at := b.hot - 1; at >= 0 && at < len(b.Label) {
		_, n := utf8.DecodeRuneInString(b.Label[at:])
		c.Text(left+width.String(b.Label[:at]), 0, b.Label[at:at+n], accel)
	}
}

// setHotkeys gives each button of a window its own letter.
func setHotkeys(buttons []*Button) {
	labels := make([]string, len(buttons))
	for i, b := range buttons {
		labels[i] = b.Label
	}
	for i, at := range accelerators(labels) {
		buttons[i].hot = at + 1
	}
}

// pressHotkey presses the button whose letter is k.
func pressHotkey(k input.Key, buttons []*Button) bool {
	if k.Code != input.KeyRune || k.Mod&^(input.Alt|input.Shift) != 0 {
		return false
	}
	for _, b := range buttons {
		if accelerates(b.Label, b.hot-1, k.Rune) {
			if b.OnPress != nil {
				b.OnPress()
			}
			return true
		}
	}
	return false
}

// Handle presses the button with enter, space or a click.
func (b *Button) Handle(ev input.Event) bool {
	if _, click := isClick(ev); !click && !isKey(ev, input.KeyEnter) && !isSpace(ev) {
		return false
	}
	if b.OnPress != nil {
		b.OnPress()
	}
	return true
}

// Hints describes the keys of the button.
func (b *Button) Hints() []Hint {
	return []Hint{{"enter", "press"}}
}

// Checkbox is an option that is on or off.
type Checkbox struct {
	Label    string
	Checked  bool
	OnChange func(bool)
}

// Width returns the number of cells taken by the check box.
func (b *Checkbox) Width() int {
	return width.String(b.Label) + 4
}

// Draw shows the check box as "[x] label".
func (b *Checkbox) Draw(c Canvas) {
	c = c.Sub(Rect{W: b.Width(), H: 1}.Intersect(c.Bounds()))
	mark := "[ ] "
	if b.Checked {
		mark = "[x] "
	}
	w, _ := c.Size()
	c.Text(0, 0, mark+Ellipsis(b.Label, max(w-len(mark), 0)), focusStyle(c, c.Interactive(b)))
}

// Handle toggles the check box with space or a click.
func (b *Checkbox) Handle(ev input.Event) bool {
	if _, click := isClick(ev); !click && !isSpace(ev) {
		return false
	}
	b.Checked = !b.Checked
	if b.OnChange != nil {
		b.OnChange(b.Checked)
	}
	return true
}

// Hints describes the keys of the check box.
func (b *Checkbox) Hints() []Hint {
	return []Hint{{"space", "toggle"}}
}

// RadioGroup is a choice of one option among several.
type RadioGroup struct {
	Options    []string
	Selected   int
	Horizontal bool // Whether the options are on one line.
	OnChange   func(int)

	starts []int // The column of each option, when horizontal.
}

// Draw shows each option as "(*) label" or "( ) label".
func (g *RadioGroup) Draw(c Canvas) {
	focused := c.Interactive(g)
	g.starts = g.starts[:0]

	x := 0
	w, _ := c.Size()
	for i, option := range g.Options {
		mark := "( ) "
		if i == g.Selected {
			mark = "(*) "
		}
		style := focusStyle(c, focused && i == g.Selected)
		if g.Horizontal {
			g.starts = append(g.starts, x)
			x += c.Text(x, 0, mark+Ellipsis(option, max(w-x-len(mark), 0)), style) + 2
		} else {
			c.Text(0, i, mark+Ellipsis(option, max(w-len(mark), 0)), style)
		}
	}
}

// Handle moves the choice with the arrows, or with a click.
func (g *RadioGroup) Handle(ev input.Event) bool {
	previous, next := input.KeyUp, input.KeyDown
	if g.Horizontal {
		previous, next = input.KeyLeft, input.KeyRight
	}

	choice := g.Selected
	switch m, click := isClick(ev); {
	case click && g.Horizontal:
		for i, x := range g.starts {
			if m.X >= x {
				choice = i
			}
		}
	case click:
		choice = m.Y
	case isKey(ev, previous):
		choice--
	case isKey(ev, next):
		choice++
	case isSpace(ev):
		return true
	default:
		return false
	}

	// At the ends the key is not used, so that the focus can move on.
	if choice < 0 || choice >= len(g.Options) {
		return false
	}
	if choice != g.Selected {
		g.Selected = choice
		if g.OnChange != nil {
			g.OnChange(choice)
		}
	}
	return true
}

// Hints describes the keys of the group.
func (g *RadioGroup) Hints() []Hint {
	if g.Horizontal {
		return []Hint{{"left/right", "choose"}}
	}
	return []Hint{{"up/down", "choose"}}
}
