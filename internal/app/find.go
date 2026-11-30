package app

import (
	"fmt"
	"strings"

	"github.com/aptecstudio/apcode/internal/input"
	"github.com/aptecstudio/apcode/internal/ui"
)

// findBar searches and replaces in the active file. It stays below the text.
type findBar struct {
	p         *project
	open      bool
	replacing bool

	query, replacement *ui.TextField
	matchCase          *ui.Checkbox
	message            ui.Label
	next, previous     *ui.Button
	replace, all       *ui.Button
}

func newFindBar(p *project) *findBar {
	f := &findBar{
		p:           p,
		query:       ui.NewTextField(""),
		replacement: ui.NewTextField(""),
		matchCase:   &ui.Checkbox{Label: "Match Case"},
		message:     ui.Label{Secondary: true},
	}
	f.next = &ui.Button{Label: "Next", OnPress: func() { f.find(false) }}
	f.previous = &ui.Button{Label: "Previous", OnPress: func() { f.find(true) }}
	f.replace = &ui.Button{Label: "Replace", OnPress: f.replaceOne}
	f.all = &ui.Button{Label: "All", OnPress: f.replaceAll}
	return f
}

// show opens the bar, with the selected text as the query.
func (f *findBar) show(replacing bool) {
	d := f.p.document()
	if d == nil || d.edit == nil {
		return
	}
	if selected := d.edit.Selected(); selected != "" && !strings.Contains(selected, "\n") {
		f.query.SetText(selected)
	}
	f.open, f.replacing = true, replacing
	f.message.Text = ""
	f.p.app.ui.Focus(f.query)
}

func (f *findBar) close() {
	f.open = false
	if d := f.p.document(); d != nil {
		f.p.app.ui.Focus(d.handler())
	}
}

// height is the number of rows of the bar, with the line above it.
func (f *findBar) height() int {
	switch {
	case !f.open:
		return 0
	case f.replacing:
		return 4
	}
	return 3
}

// find selects the next or the previous occurrence.
func (f *findBar) find(backwards bool) {
	d := f.p.document()
	query := f.query.Text()
	if d == nil || d.edit == nil || query == "" {
		return
	}
	if !d.edit.Find(query, f.matchCase.Checked, backwards) {
		f.message.Text = "Not found"
		return
	}
	f.message.Text = fmt.Sprintf("Matches: %d", d.edit.Count(query, f.matchCase.Checked))
}

func (f *findBar) replaceOne() {
	d := f.p.document()
	if d == nil || d.edit == nil || f.query.Text() == "" {
		return
	}
	d.edit.Replace(f.query.Text(), f.replacement.Text(), f.matchCase.Checked)
	f.message.Text = fmt.Sprintf("Matches: %d", d.edit.Count(f.query.Text(), f.matchCase.Checked))
}

func (f *findBar) replaceAll() {
	d := f.p.document()
	if d == nil || d.edit == nil || f.query.Text() == "" {
		return
	}
	n := d.edit.ReplaceAll(f.query.Text(), f.replacement.Text(), f.matchCase.Checked)
	f.message.Text = fmt.Sprintf("Replaced: %d", n)
}

// Draw shows the fields and the buttons.
func (f *findBar) Draw(c ui.Canvas) {
	w, _ := c.Size()
	c = c.WithScope(f)
	c.Text(0, 0, strings.Repeat("─", w), c.Theme().Dim)

	const label = 9
	// Both rows reserve the same space, so that the fields are aligned.
	buttons := max(f.next.Width()+f.previous.Width(), f.replace.Width()+f.all.Width()) + 2
	row := func(y int, name string, field *ui.TextField, first, second *ui.Button) {
		c.Text(0, y, name, c.Base())
		fieldWidth := max(w-label-buttons, 4)
		field.Draw(c.Sub(ui.Rect{X: label, Y: y, W: fieldWidth, H: 1}))
		x := label + fieldWidth + 1
		first.Draw(c.Sub(ui.Rect{X: x, Y: y, W: first.Width(), H: 1}))
		second.Draw(c.Sub(ui.Rect{X: x + first.Width() + 1, Y: y, W: second.Width(), H: 1}))
	}

	row(1, "Find", f.query, f.next, f.previous)
	y := 2
	if f.replacing {
		row(2, "Replace", f.replacement, f.replace, f.all)
		y++
	}
	f.matchCase.Draw(c.Sub(ui.Rect{X: label, Y: y, W: f.matchCase.Width(), H: 1}))
	x := label + f.matchCase.Width() + 2
	f.message.Draw(c.Sub(ui.Rect{X: x, Y: y, W: max(w-x, 0), H: 1}))
}

// HandleKey searches with enter and closes the bar with escape.
func (f *findBar) HandleKey(k input.Key) bool {
	switch k {
	case input.Key{Code: input.KeyEnter}:
		if f.replacing && f.p.app.ui.Focused() == ui.Handler(f.replacement) {
			f.replaceOne()
		} else {
			f.find(false)
		}
	case input.Key{Code: input.KeyEnter, Mod: input.Shift}:
		f.find(true)
	case input.Key{Code: input.KeyEscape}:
		f.close()
	default:
		return false
	}
	return true
}

// Hints describes the keys of the bar.
func (f *findBar) Hints() []ui.Hint {
	return []ui.Hint{{Key: "enter", Text: "next"}, {Key: "esc", Text: "close"}, {Key: "tab", Text: "move"}}
}
