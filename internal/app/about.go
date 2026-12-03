package app

import (
	"github.com/aptecstudio/apcode/internal/i18n"
	"github.com/aptecstudio/apcode/internal/input"
	"github.com/aptecstudio/apcode/internal/ui"
	"github.com/aptecstudio/apcode/internal/version"
)

// about opens the window with the version of ApCode and its changelog.
func (a *App) about() {
	v := &aboutView{}
	d := &ui.Dialog{Title: i18n.T("about.title"), Width: 76, Height: 24, Body: v}
	d.Buttons = []*ui.Button{{Label: i18n.T("button.ok"), OnPress: d.Close}}
	a.ui.Open(d)
	a.ui.Focus(v)
}

// aboutView shows the name, the version and the changelog, which scrolls.
type aboutView struct {
	scroll int
	height int
	rows   int // The rows of the text, as last wrapped.
}

// lines returns the text of the window, wrapped to a width.
func (v *aboutView) lines(width int) []string {
	var lines []string
	text := func(s string) {
		lines = append(lines, ui.Wrap(s, width)...)
	}
	text(version.String())
	text(i18n.T("about.text"))
	lines = append(lines, "")
	text(i18n.T("about.changelog"))
	for _, r := range version.Changelog {
		lines = append(lines, "")
		text(r.Version + " (" + r.Date + ")")
		for _, c := range r.Changes {
			for i, l := range ui.Wrap(c, max(width-2, 1)) {
				prefix := "  "
				if i == 0 {
					prefix = "- "
				}
				lines = append(lines, prefix+l)
			}
		}
	}
	return lines
}

// Draw shows the rows that fit, with marks when there are more.
func (v *aboutView) Draw(c ui.Canvas) {
	w, h := c.Size()
	v.height = h
	// The text takes the focus, so that the keys scroll it.
	c.Interactive(v)
	lines := v.lines(max(w-2, 10))
	v.rows = len(lines)
	v.scroll = max(min(v.scroll, len(lines)-h), 0)
	for y := 0; y < h && v.scroll+y < len(lines); y++ {
		c.Text(0, y, lines[v.scroll+y], c.Base())
	}
	if len(lines) > h {
		c.Text(w-1, 0, "^", c.Secondary())
		c.Text(w-1, h-1, "v", c.Secondary())
	}
}

// HandleKey scrolls the text.
func (v *aboutView) HandleKey(k input.Key) bool {
	if k.Mod != 0 {
		return false
	}
	page := max(v.height-1, 1)
	switch k.Code {
	case input.KeyUp:
		v.scroll = max(v.scroll-1, 0)
	case input.KeyDown:
		v.scroll++
	case input.KeyPageUp:
		v.scroll = max(v.scroll-page, 0)
	case input.KeyPageDown:
		v.scroll += page
	case input.KeyHome:
		v.scroll = 0
	case input.KeyEnd:
		v.scroll = v.rows
	default:
		return false
	}
	return true
}

// Handle scrolls with the keys and the wheel.
func (v *aboutView) Handle(ev input.Event) bool {
	if k, ok := ev.(input.Key); ok {
		return v.HandleKey(k)
	}
	m, ok := ev.(input.Mouse)
	if !ok {
		return false
	}
	switch m.Button {
	case input.WheelUp:
		v.scroll = max(v.scroll-3, 0)
	case input.WheelDown:
		v.scroll += 3
	default:
		return false
	}
	return true
}

// Hints describes the keys of the window.
func (v *aboutView) Hints() []ui.Hint {
	return []ui.Hint{{Key: "up/down", Text: "scroll"}, {Key: "pgup/pgdn", Text: "scroll"}}
}
