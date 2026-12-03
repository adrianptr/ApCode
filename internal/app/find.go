package app

import (
	"github.com/aptecstudio/apcode/internal/editor"
	"github.com/aptecstudio/apcode/internal/i18n"
	"github.com/aptecstudio/apcode/internal/input"
	"github.com/aptecstudio/apcode/internal/keymap"
	"github.com/aptecstudio/apcode/internal/ui"
	"github.com/aptecstudio/apcode/internal/width"
)

// finder searches and replaces in the active file, in a dialog that stays open
// until it is closed. The fields keep what was written in them between uses.
type finder struct {
	p      *project
	dialog *ui.Dialog

	query, replacement *editor.Editor
	matchCase          *ui.Checkbox
	wholeWord          *ui.Checkbox
	expression         *ui.Checkbox
	message            ui.Label
}

// The size of the dialog, and of its fields.
const (
	findWidth  = 64
	findHeight = 16
	findLabel  = 9 // The least width of the names of the fields.
	findLines  = 3 // The rows of each field.
)

// newTextBox returns an editor used as a text box of several lines.
func (a *App) newTextBox() *editor.Editor {
	e := editor.New("", nil)
	e.Plain, e.Wrap = true, true
	e.Clipboard = &a.clipboard
	e.Lookup = func(k input.Key) (keymap.Command, bool) {
		b, ok := a.ui.Keys.Lookup(k)
		return b.Command, ok
	}
	e.Keys = []ui.Hint{{Key: "enter", Text: "new line"}, {Key: "tab", Text: "move"}}
	return e
}

// translate writes the labels of the options in the current language.
func (f *finder) translate() {
	f.matchCase.Label = i18n.T("find.match_case")
	f.wholeWord.Label = i18n.T("find.whole_word")
	f.expression.Label = i18n.T("find.regexp")
}

func newFinder(p *project) *finder {
	f := &finder{
		p:           p,
		query:       p.app.newTextBox(),
		replacement: p.app.newTextBox(),
		matchCase:   &ui.Checkbox{},
		wholeWord:   &ui.Checkbox{},
		expression:  &ui.Checkbox{},
		message:     ui.Label{Secondary: true},
	}
	// Enter searches, and replaces from the field of the replacement.
	f.query.Submit = func(backwards bool) { f.find(backwards) }
	f.replacement.Submit = func(backwards bool) {
		if backwards {
			f.find(true)
		} else {
			f.replaceOne()
		}
	}
	for _, box := range []*editor.Editor{f.query, f.replacement} {
		box.Keys = []ui.Hint{{Key: "enter", Text: "find"}, {Key: "alt+enter", Text: "new line"}, {Key: "tab", Text: "move"}}
	}
	return f
}

// show opens the dialog, with the selected text as the query. It starts in the
// field of what to look for, or in the one of its replacement.
func (f *finder) show(replacing bool) {
	d := f.p.document()
	if d == nil || d.edit == nil {
		return
	}
	if selected := d.edit.Selected(); selected != "" && len(selected) <= maxQuery {
		f.query.Reset(selected)
	}
	f.query.SelectAll()
	f.message.Text = ""

	dialog := &ui.Dialog{
		Title:  i18n.T("find.title"),
		Width:  findWidth,
		Height: findHeight,
		Body:   f,
	}
	dialog.Buttons = []*ui.Button{
		{Label: i18n.T("find.next"), OnPress: func() { f.find(false) }},
		{Label: i18n.T("find.previous"), OnPress: func() { f.find(true) }},
		{Label: i18n.T("find.replace"), OnPress: f.replaceOne},
		{Label: i18n.T("find.all"), OnPress: f.replaceAll},
		{Label: i18n.T("button.close"), OnPress: dialog.Close},
	}
	f.dialog = dialog
	f.p.app.ui.Open(dialog)
	if replacing {
		f.p.app.ui.Focus(f.replacement)
	} else {
		f.p.app.ui.Focus(f.query)
	}
}

// maxQuery is the longest selection that becomes the query.
const maxQuery = 1000

// close closes the dialog, if it is open.
func (f *finder) close() {
	if f.dialog != nil {
		f.dialog.Close()
		f.dialog = nil
	}
}

// target returns the file to search and what to look for.
func (f *finder) target() (*document, editor.Search, bool) {
	d := f.p.document()
	s := editor.Search{
		Pattern:   f.query.Text(),
		MatchCase: f.matchCase.Checked,
		WholeWord: f.wholeWord.Checked,
		Regexp:    f.expression.Checked,
	}
	return d, s, d != nil && d.edit != nil && s.Pattern != ""
}

// maxCounted is how many matches are counted: a count of a large file that goes
// on stops there.
const maxCounted = 10000

// matches reports how many matches there are.
func (f *finder) matches(d *document, s editor.Search) {
	n, more, err := d.edit.CountUpTo(s, maxCounted)
	if err != nil {
		f.message.Text = err.Error()
		return
	}
	if more {
		f.message.Text = i18n.T("find.many", maxCounted)
		return
	}
	f.message.Text = i18n.T("find.matches", n)
}

// find selects the next or the previous match.
func (f *finder) find(backwards bool) {
	d, search, ok := f.target()
	if !ok {
		return
	}
	switch found, err := d.edit.Find(search, backwards); {
	case err != nil:
		f.message.Text = err.Error()
	case !found:
		f.message.Text = i18n.T("find.not_found")
	default:
		f.matches(d, search)
	}
}

func (f *finder) replaceOne() {
	d, search, ok := f.target()
	if !ok {
		return
	}
	if _, err := d.edit.Replace(search, f.replacement.Text()); err != nil {
		f.message.Text = err.Error()
		return
	}
	f.matches(d, search)
}

func (f *finder) replaceAll() {
	d, search, ok := f.target()
	if !ok {
		return
	}
	n, err := d.edit.ReplaceAll(search, f.replacement.Text())
	if err != nil {
		f.message.Text = err.Error()
		return
	}
	f.message.Text = i18n.T("find.replaced", n)
}

// Draw shows the fields, the options and the result of the last action.
func (f *finder) Draw(c ui.Canvas) {
	w, _ := c.Size()
	c = c.WithScope(f)
	// The names take the room that their translation needs.
	names := [2]string{i18n.T("find.field_find"), i18n.T("find.field_replace")}
	label := max(findLabel, width.String(names[0])+1, width.String(names[1])+1)
	field := max(w-label, 4)

	c.Text(0, 0, names[0], c.Base())
	f.query.Draw(c.Sub(ui.Rect{X: label, W: field, H: findLines}))
	y := findLines + 1
	c.Text(0, y, names[1], c.Base())
	f.replacement.Draw(c.Sub(ui.Rect{X: label, Y: y, W: field, H: findLines}))
	y += findLines + 1
	for _, box := range []*ui.Checkbox{f.matchCase, f.wholeWord, f.expression} {
		box.Draw(c.Sub(ui.Rect{X: label, Y: y, W: box.Width(), H: 1}))
		y++
	}
	f.message.Draw(c.Sub(ui.Rect{X: label, Y: y, W: field, H: 1}))
}

// HandleKey searches with f3 and shift+f3, wherever the focus is in the dialog.
// Enter on a check box presses the default button, which finds the next match.
func (f *finder) HandleKey(k input.Key) bool {
	switch k {
	case input.Key{Code: input.KeyF3}:
		f.find(false)
	case input.Key{Code: input.KeyF3, Mod: input.Shift}:
		f.find(true)
	default:
		return false
	}
	return true
}

// Hints describes the keys of the dialog.
func (f *finder) Hints() []ui.Hint {
	return []ui.Hint{{Key: "f3", Text: "next"}, {Key: "shift+f3", Text: "previous"}, {Key: "esc", Text: "close"}}
}
