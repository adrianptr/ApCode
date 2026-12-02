package ui

import (
	"github.com/aptecstudio/apcode/internal/i18n"
	"github.com/aptecstudio/apcode/internal/input"
	"github.com/aptecstudio/apcode/internal/width"
)

// attacher is an overlay that needs to know the UI that shows it.
type attacher interface {
	attach(u *UI)
}

// Dialog is a modal window centered on the screen. Escape closes it, and
// enter presses the default button when the focused widget does not use it.
type Dialog struct {
	Title    string
	Width    int // The size, made smaller on a small screen.
	Height   int
	Body     Widget
	Buttons  []*Button
	Default  int    // The index of the button pressed by enter.
	OnCancel func() // Called when the dialog is closed with escape.

	ui *UI
}

func (d *Dialog) attach(u *UI) {
	d.ui = u
}

// Close removes the dialog from the screen.
func (d *Dialog) Close() {
	if d.ui != nil {
		d.ui.Close(d)
	}
}

// Bounds centers the dialog.
func (d *Dialog) Bounds(w, h int) Rect {
	dw, dh := min(d.Width, w-4), min(d.Height, h-3)
	dw, dh = max(dw, 0), max(dh, 0)
	return Rect{X: (w - dw) / 2, Y: max((h-dh)/2, 1), W: dw, H: dh}
}

// Draw shows the frame, the title, the body and the buttons.
func (d *Dialog) Draw(c Canvas) {
	c = c.OnDialog()
	w, h := c.Size()
	c.Clear(c.Base())
	c.LineBox(c.Bounds().Inset(1, 0), c.Base())
	if d.Title != "" {
		title := " " + Ellipsis(d.Title, max(w-6, 0)) + " "
		c.Text((w-width.String(title))/2, 0, title, c.Base())
	}

	body := c.Bounds().Inset(3, 1)
	if len(d.Buttons) > 0 {
		body.H = max(body.H-2, 0)
	}
	if d.Body != nil {
		d.Body.Draw(c.Sub(body))
	}

	if len(d.Buttons) > 0 {
		c.separator(1, h-3, w-2, c.Base())
	}
	setHotkeys(d.Buttons)

	total := 0
	for _, b := range d.Buttons {
		total += b.Width() + 2
	}
	x := max((w-total+2)/2, 2)
	for _, b := range d.Buttons {
		b.Draw(c.Sub(Rect{X: x, Y: h - 2, W: b.Width(), H: 1}))
		x += b.Width() + 2
	}
}

// HandleKey closes the dialog or presses the default button.
func (d *Dialog) HandleKey(k input.Key) bool {
	switch {
	case isKey(k, input.KeyEscape):
		d.Close()
		if d.OnCancel != nil {
			d.OnCancel()
		}
	case isKey(k, input.KeyEnter) && d.Default >= 0 && d.Default < len(d.Buttons):
		if press := d.Buttons[d.Default].OnPress; press != nil {
			press()
		}
	default:
		return pressHotkey(k, d.Buttons)
	}
	return true
}

// Hints describes the keys of the dialog.
func (d *Dialog) Hints() []Hint {
	return []Hint{{"tab", "next"}, {"shift+tab", "previous"}, {"esc", "close"}}
}

// Message opens a dialog with a text and buttons. Every button closes the
// dialog and then runs its action. With no buttons, there is an "Ok" one.
func (u *UI) Message(title, text string, buttons ...*Button) *Dialog {
	if len(buttons) == 0 {
		buttons = []*Button{{Label: i18n.T("button.ok")}}
	}
	const textWidth = 48
	d := &Dialog{
		Title:  title,
		Width:  textWidth + 6,
		Height: len(Wrap(text, textWidth)) + 4,
		Body:   &Label{Text: text},
	}
	for _, b := range buttons {
		action := b.OnPress
		d.Buttons = append(d.Buttons, &Button{Label: b.Label, OnPress: func() {
			d.Close()
			if action != nil {
				action()
			}
		}})
	}
	u.Open(d)
	return d
}
