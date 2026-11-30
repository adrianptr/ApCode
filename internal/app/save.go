package app

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/aptecstudio/apcode/internal/textfile"
	"github.com/aptecstudio/apcode/internal/ui"
)

// save writes a document, asking what to do when something would be lost.
// Then is called after a successful save, or after a choice that makes it
// useless; it may be nil.
func (a *App) save(d *document, then func()) {
	done := func() {
		// Saving may have created the file again.
		if p := a.current(); p != nil {
			p.tree.refresh()
		}
		a.updateTabs()
		a.refreshGit()
		if then != nil {
			then()
		}
	}
	if !d.needsSave() {
		done()
		return
	}

	same, err := d.onDisk()
	switch {
	case err != nil:
		a.report(err)
	case !same:
		d.conflict = true
		a.conflictDialog(d, done)
	default:
		a.write(d, done)
	}
}

func (a *App) write(d *document, done func()) {
	// A text that the encoding of the file cannot hold may become UTF-8.
	if _, err := textfile.Encode(d.edit.Text(), d.format); err != nil {
		a.ui.Message("Encoding", err.Error()+"\n\nSave the file as UTF-8?",
			&ui.Button{Label: "Save as UTF-8", OnPress: func() {
				d.format.Encoding = textfile.UTF8
				a.write(d, done)
			}},
			&ui.Button{Label: "Cancel"})
		return
	}
	if err := d.write(); err != nil {
		a.report(err)
		return
	}
	done()
}

// conflictDialog asks what to do with a file changed by another program.
func (a *App) conflictDialog(d *document, done func()) {
	dialog := a.ui.Message("File Changed",
		d.rel+" changed on disk after you opened it.\n\nOverwrite it with your text, or reload it and lose your changes?",
		&ui.Button{Label: "Overwrite", OnPress: func() { a.write(d, done) }},
		&ui.Button{Label: "Reload", OnPress: func() {
			d.load()
			d.dropDraft()
			done()
		}},
		&ui.Button{Label: "Cancel"})
	// Nothing is lost by pressing enter at once.
	dialog.Default = 2
	a.ui.Focus(dialog.Buttons[2])
}

// saveAll saves the documents one after the other, then calls then. It stops
// when the user cancels.
func (a *App) saveAll(docs []*document, then func()) {
	if len(docs) == 0 {
		if then != nil {
			then()
		}
		return
	}
	a.save(docs[0], func() { a.saveAll(docs[1:], then) })
}

// documents returns the files open in every project.
func (a *App) documents() []*document {
	var docs []*document
	for _, p := range a.projects {
		docs = append(docs, p.docs...)
	}
	return docs
}

// autoSave saves the modified files, when the user asked for it.
func (a *App) autoSave(delay time.Duration) {
	if !a.config.AutoSave {
		return
	}
	now := time.Now()
	for _, d := range a.documents() {
		d.autoSave(now, delay)
	}
	a.updateTabs()
}

// confirmClose runs proceed, which discards the documents, after asking about
// their unsaved changes.
func (a *App) confirmClose(docs []*document, proceed func()) {
	a.autoSave(0)
	docs = slices.DeleteFunc(slices.Clone(docs), func(d *document) bool { return !d.modified() })
	if len(docs) == 0 {
		proceed()
		return
	}
	if a.asking {
		return
	}

	text := "Save the changes to " + docs[0].rel + "?"
	save := "Save"
	if len(docs) > 1 {
		names := make([]string, 0, 5)
		for i, d := range docs {
			if i == 4 {
				names = append(names, "...")
				break
			}
			names = append(names, d.rel)
		}
		text = fmt.Sprintf("%d files have unsaved changes:\n%s", len(docs), strings.Join(names, "\n"))
		save = "Save All"
	}

	answer := func(run func()) func() {
		return func() {
			a.asking = false
			if run != nil {
				run()
			}
		}
	}
	d := a.ui.Message("Unsaved Changes", text,
		&ui.Button{Label: save, OnPress: answer(func() { a.saveAll(docs, proceed) })},
		&ui.Button{Label: "Discard", OnPress: answer(func() {
			for _, d := range docs {
				d.discard()
			}
			proceed()
		})},
		&ui.Button{Label: "Cancel", OnPress: answer(nil)})
	d.OnCancel = answer(nil)
	a.asking = true
}

// quit leaves the program, unless the user wants to keep some changes.
func (a *App) quit() {
	a.confirmClose(a.documents(), a.ui.Quit)
}
