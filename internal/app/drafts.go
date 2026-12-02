package app

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"time"

	"github.com/aptecstudio/apcode/internal/i18n"
	"github.com/aptecstudio/apcode/internal/state"
	"github.com/aptecstudio/apcode/internal/textfile"
	"github.com/aptecstudio/apcode/internal/ui"
)

const (
	// A large text is not copied more often than this.
	largeDraft      = 4 << 20
	largeDraftDelay = 30 * time.Second
)

// draftState tells what a document has in the drafts.
type draftState struct {
	path     string // The file of the draft written, or empty.
	revision int    // The revision of the text written.
	time     time.Time
	held     bool // Whether a draft waits for the answer of the user.
}

// syncDraft makes the draft of the document match its unsaved changes. With
// force, a large text is copied even if it was copied a moment ago.
func (d *document) syncDraft(force bool) {
	if d.draft.held {
		return
	}
	// The message of a commit is never recovered.
	if d.commit {
		d.dropDraft()
		return
	}
	if !d.modified() || d.draft.path != "" && d.draft.path != d.path {
		d.dropDraft()
	}
	if !d.modified() || d.draft.path != "" && d.draft.revision == d.edit.Revision() {
		return
	}

	text := d.edit.Text()
	if !force && len(text) > largeDraft && time.Since(d.draft.time) < largeDraftDelay {
		return
	}
	err := d.app.store.SaveDraft(state.Draft{
		Path:   d.path,
		Text:   text,
		Format: d.format,
		Base:   d.stamp.Sum[:],
		Time:   time.Now(),
	})
	if err != nil {
		// The same failure is reported only once.
		if !d.app.draftFailed {
			d.app.draftFailed = true
			d.app.report(fmt.Errorf("%s: %w", i18n.T("drafts.cannot_write"), err))
		}
		return
	}
	d.draft = draftState{path: d.path, revision: d.edit.Revision(), time: time.Now()}
}

// dropDraft removes the draft written for the document.
func (d *document) dropDraft() {
	if d.draft.path == "" {
		return
	}
	if err := d.app.store.RemoveDraft(d.draft.path); err == nil {
		d.draft = draftState{}
	}
}

// discard gives up the unsaved changes of a document that is being closed.
func (d *document) discard() {
	d.dropDraft()
	d.draft.held = true
}

func (a *App) syncDrafts(force bool) {
	for _, d := range a.documents() {
		d.syncDraft(force)
	}
}

// offerDrafts asks, for every draft left in a project, whether to recover it.
func (a *App) offerDrafts(p *project) {
	drafts, err := a.store.Drafts(p.root)
	if err != nil {
		a.report(fmt.Errorf("%s: %w", i18n.T("drafts.cannot_read"), err))
	}
	for _, draft := range drafts {
		a.offerDraft(p, draft)
	}
}

func (a *App) offerDraft(p *project, draft state.Draft) {
	rel, err := filepath.Rel(p.root, draft.Path)
	if err != nil {
		return
	}
	rel = filepath.ToSlash(rel)

	text, format, _, readErr := textfile.Read(draft.Path)
	missing := errors.Is(readErr, fs.ErrNotExist)
	switch {
	case readErr == nil && text == draft.Text && format == draft.Format:
		// The changes reached the disk anyway.
		a.removeDraft(draft.Path)
		return
	case readErr != nil && !missing:
		// The draft is kept until the file can be read again.
		a.report(fmt.Errorf("%s: %w", i18n.T("drafts.cannot_open", rel), readErr))
		return
	}

	i := slices.IndexFunc(p.docs, func(d *document) bool { return d.rel == rel })
	if i < 0 {
		p.docs = append(p.docs, openDocument(a, rel, draft.Path))
		i = len(p.docs) - 1
		p.updateTabs()
	}
	d := p.docs[i]
	d.draft.held = true

	dialog := a.ui.Message(i18n.T("drafts.recover_title"),
		i18n.T("drafts.recover_text", rel, draft.Time.Format("2006-01-02 15:04")),
		&ui.Button{Label: i18n.T("drafts.recover"), OnPress: func() { a.recover(p, d, draft) }},
		&ui.Button{Label: i18n.T("button.discard"), OnPress: func() {
			d.draft.held = false
			a.removeDraft(draft.Path)
			if d.edit == nil {
				p.closeTab(slices.Index(p.docs, d))
			}
		}})
	// Closing the window must not lose anything.
	dialog.OnCancel = func() { a.recover(p, d, draft) }
}

// recover puts the text of a draft in its document, as a change that can be
// undone.
func (a *App) recover(p *project, d *document, draft state.Draft) {
	if d.edit == nil {
		// The file does not exist any more.
		d.newEditor("")
		d.message, d.format, d.deleted = nil, draft.Format, true
	}
	d.edit.SelectAll()
	d.edit.Insert(draft.Text)
	d.edit.GoTo(1, 1)
	d.changed = time.Now()
	d.format = draft.Format
	// Saving asks first if the file changed since the draft was made.
	var base textfile.Stamp
	copy(base.Sum[:], draft.Base)
	if base != d.stamp {
		d.stamp = base
		d.conflict = !d.deleted
	}
	d.draft = draftState{path: draft.Path, revision: -1}
	d.syncDraft(true)
	p.selectTab(slices.Index(p.docs, d))
	a.ui.Focus(d.handler())
	p.updateTabs()
}

func (a *App) removeDraft(path string) {
	if err := a.store.RemoveDraft(path); err != nil {
		a.report(err)
	}
}
