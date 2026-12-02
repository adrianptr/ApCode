package app

import (
	"github.com/aptecstudio/apcode/internal/i18n"
	"github.com/aptecstudio/apcode/internal/input"
	"github.com/aptecstudio/apcode/internal/ui"
	"github.com/aptecstudio/apcode/internal/width"
)

// workspace is the main screen: the project bar above the active project.
type workspace struct {
	app *App
}

// Draw shows the project bar and the project.
func (s *workspace) Draw(c ui.Canvas) {
	w, h := c.Size()
	top := 0
	if !s.app.hideBar && h > 0 {
		s.app.bar.Draw(c.Sub(ui.Rect{W: w, H: 1}))
		top = 1
	}
	body := c.Sub(ui.Rect{Y: top, W: w, H: max(h-top, 0)})
	p := s.app.current()
	if p == nil {
		(&ui.Label{Text: i18n.T("screen.no_project", s.app.ui.Keys.Label(cmdOpenProject)), Secondary: true}).Draw(body)
		return
	}
	p.rows.Draw(body)
}

// projectBar lists the open projects. A click switches to one.
type projectBar struct {
	app *App

	first int       // The first project shown.
	spans []ui.Rect // The place of each project shown.
	open  ui.Rect
}

// barTitle and barOpen are the texts at the two ends of the project bar.
func barTitle() string { return " " + i18n.T("bar.projects") + "  " }

func barOpen() string { return " + " + i18n.T("bar.open") + " " }

// Draw shows the names of the projects.
func (b *projectBar) Draw(c ui.Canvas) {
	w, _ := c.Size()
	th := c.Theme()
	c.Clear(th.Input)
	c.Clickable(b)

	dim := th.Input
	dim.Fg = th.Menu.Bg
	x := c.Text(0, 0, barTitle(), dim)

	// Scroll so that the active project is visible.
	names := make([]string, len(b.app.projects))
	for i, p := range b.app.projects {
		names[i] = " " + p.name + " "
	}
	room := w - x - width.String(barOpen())
	b.first = max(min(b.first, b.app.active), 0)
	for ; b.first < b.app.active; b.first++ {
		used := 0
		for i := b.first; i <= b.app.active; i++ {
			used += width.String(names[i]) + 1
		}
		if used <= room {
			break
		}
	}

	b.spans = make([]ui.Rect, len(names))
	for i := b.first; i < len(names) && x < w; i++ {
		style := th.Input
		if i == b.app.active {
			style = th.Selection
		}
		n := c.Text(x, 0, ui.Ellipsis(names[i], max(w-x, 0)), style)
		b.spans[i] = ui.Rect{X: x, W: n, H: 1}
		x += n + 1
	}
	b.open = ui.Rect{X: x, W: c.Text(x, 0, barOpen(), dim), H: 1}
}

// Handle switches to the clicked project.
func (b *projectBar) Handle(ev input.Event) bool {
	m, ok := ev.(input.Mouse)
	if !ok || m.Action != input.Press || m.Button != input.ButtonLeft {
		return false
	}
	if b.open.Contains(m.X, m.Y) {
		b.app.openDialog()
	}
	for i, r := range b.spans {
		if r.Contains(m.X, m.Y) {
			b.app.activate(i)
		}
	}
	return true
}
