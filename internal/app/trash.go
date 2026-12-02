package app

import (
	"fmt"
	"path/filepath"

	"github.com/aptecstudio/apcode/internal/files"
	"github.com/aptecstudio/apcode/internal/i18n"
	"github.com/aptecstudio/apcode/internal/ui"
)

// trashDialog lists what was moved to the ApCode trash, to restore it or to
// delete it. Nothing leaves the trash by itself.
func (a *App) trashDialog() {
	entries, err := files.List(a.store.Trash())
	switch {
	case err != nil:
		a.report(err)
		return
	case len(entries) == 0:
		a.ui.Message(i18n.T("trash.title"), i18n.T("trash.empty"))
		return
	}

	list := &ui.List{}
	for _, e := range entries {
		list.Items = append(list.Items, fmt.Sprintf("%s  %-20s %s",
			e.Time.Format("2006-01-02 15:04"), filepath.Base(e.Origin), filepath.Dir(e.Origin)))
	}
	d := &ui.Dialog{Title: i18n.T("trash.title"), Width: 76, Height: min(len(entries), 12) + 6,
		Body: &ui.Frame{Body: list}}

	selected := func() files.Trashed {
		return entries[list.Selected]
	}
	restore := func() {
		d.Close()
		a.trashOperation(func() error { return files.Restore(selected()) })
	}
	list.OnActivate = func(int) { restore() }
	d.Buttons = []*ui.Button{
		{Label: i18n.T("trash.restore"), OnPress: restore},
		{Label: i18n.T("button.delete"), OnPress: func() {
			e := selected()
			d.Close()
			a.confirm(i18n.T("trash.delete_title"), i18n.T("trash.delete_text", e.Origin), i18n.T("button.delete"), true,
				func() { a.trashOperation(func() error { return files.Purge(e) }) })
		}},
		{Label: i18n.T("trash.empty_button"), OnPress: func() {
			d.Close()
			text := i18n.T("trash.empty_text", len(entries))
			a.confirm(i18n.T("trash.empty_title"), text, i18n.T("trash.empty_button"), true, func() {
				a.trashOperation(func() error {
					for _, e := range entries {
						if err := files.Purge(e); err != nil {
							return err
						}
					}
					return nil
				})
			})
		}},
		{Label: i18n.T("button.close"), OnPress: d.Close},
	}
	a.ui.Open(d)
}

// trashOperation changes the trash in the background, then shows the result.
func (a *App) trashOperation(run func() error) {
	a.background(func() func() {
		err := run()
		return func() {
			if err != nil {
				a.report(err)
			}
			a.refresh()
		}
	})
}
