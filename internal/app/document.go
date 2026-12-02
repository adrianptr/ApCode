package app

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"time"

	"github.com/aptecstudio/apcode/internal/editor"
	"github.com/aptecstudio/apcode/internal/i18n"
	"github.com/aptecstudio/apcode/internal/input"
	"github.com/aptecstudio/apcode/internal/keymap"
	"github.com/aptecstudio/apcode/internal/syntax"
	"github.com/aptecstudio/apcode/internal/textfile"
	"github.com/aptecstudio/apcode/internal/ui"
)

// autoSaveDelay is how long a file must be left alone before it is saved
// automatically.
const autoSaveDelay = time.Second

// document is a file open in a tab. When it cannot be edited, edit is nil and
// message says why.
type document struct {
	app     *App
	rel     string // The path from the root of the project, with slashes.
	path    string
	edit    *editor.Editor
	message *placeholder

	format textfile.Format
	stamp  textfile.Stamp // The content that was read or written last.
	// The state of the file on the disk, to notice changes cheaply.
	modTime time.Time
	size    int64

	deleted  bool
	conflict bool // Whether the file changed while the text was modified.
	changed  time.Time
	autoFail bool // Whether the last automatic save failed.
	draft    draftState

	// diff is set for a tab that shows differences instead of a file.
	diff *diffSpec
	// commit is set for the tab where the message of a commit is written.
	commit bool
}

func openDocument(a *App, rel, path string) *document {
	d := &document{app: a, rel: rel, path: path}
	d.load()
	return d
}

// load reads the file, replacing what the document holds.
func (d *document) load() {
	d.note()
	text, format, stamp, err := textfile.Read(d.path)
	d.deleted, d.conflict, d.autoFail = false, false, false
	if err != nil {
		reason := err.Error()
		var path *fs.PathError
		if errors.As(err, &path) {
			reason = i18n.T("document.cannot_read", reason)
		}
		d.edit, d.message = nil, &placeholder{text: reason}
		return
	}
	d.format, d.stamp, d.message = format, stamp, nil
	if d.edit != nil {
		d.edit.Reset(text)
		return
	}

	d.newEditor(text)
}

// newEditor gives the document an editor of text.
func (d *document) newEditor(text string) {
	first, _, _ := strings.Cut(text, "\n")
	e := editor.New(text, syntax.ForFile(d.path, first))
	applyOptions(e, d.app.editorOptions(d))
	e.Clipboard = &d.app.clipboard
	d.newLookup(e)
	e.OnChange = func() { d.changed = time.Now() }
	d.edit = e
}

// newLookup lets the editor read the keymap.
func (d *document) newLookup(e *editor.Editor) {
	e.Lookup = func(k input.Key) (keymap.Command, bool) {
		b, ok := d.app.ui.Keys.Lookup(k)
		return b.Command, ok
	}
}

// note records the time and the size of the file on the disk.
func (d *document) note() {
	if info, err := os.Stat(d.path); err == nil {
		d.modTime, d.size = info.ModTime(), info.Size()
	}
}

// handler returns the widget of the document that takes the focus.
func (d *document) handler() ui.Handler {
	if d.edit != nil {
		return d.edit
	}
	return d.message
}

func (d *document) widget() ui.Widget {
	return d.handler()
}

func (d *document) modified() bool {
	return d.edit != nil && d.edit.Modified()
}

// refresh notices what other programs did to the file. A file with no unsaved
// change is read again; otherwise the user decides when saving.
func (d *document) refresh() {
	// Differences are read with the state of the repository.
	if d.diff != nil {
		return
	}
	info, err := os.Stat(d.path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		// The content stays, and saving creates the file again.
		d.deleted = true
		return
	case err != nil:
		return
	case !d.deleted && info.ModTime().Equal(d.modTime) && info.Size() == d.size:
		return
	}

	if d.modified() {
		d.note()
		stamp, err := textfile.Current(d.path)
		d.deleted = false
		d.conflict = err != nil || stamp != d.stamp
		return
	}
	if stamp, err := textfile.Current(d.path); err == nil && stamp == d.stamp && d.edit != nil {
		d.note()
		d.deleted = false
		return
	}
	d.load()
}

// onDisk reports whether the file still holds what was read or written last.
// A missing file counts as unchanged, because nothing would be lost.
func (d *document) onDisk() (bool, error) {
	stamp, err := textfile.Current(d.path)
	if errors.Is(err, fs.ErrNotExist) {
		return true, nil
	}
	return stamp == d.stamp, err
}

// write saves the text, whatever the disk holds.
func (d *document) write() error {
	stamp, err := textfile.Write(d.path, d.edit.Text(), d.format)
	if err != nil {
		return err
	}
	d.stamp = stamp
	d.edit.MarkSaved()
	d.deleted, d.conflict, d.autoFail = false, false, false
	d.note()
	d.draft.held = false
	d.dropDraft()
	return nil
}

// needsSave reports whether saving would change the disk.
func (d *document) needsSave() bool {
	return d.edit != nil && (d.edit.Modified() || d.deleted)
}

// autoSave saves the file when that cannot destroy anything. It never
// overwrites a change made by another program, nor creates a deleted file.
func (d *document) autoSave(now time.Time, delay time.Duration) {
	if !d.modified() || d.deleted || d.conflict || now.Sub(d.changed) < delay {
		return
	}
	same, err := d.onDisk()
	switch {
	case err == nil && !same:
		d.conflict = true
		return
	case err == nil:
		err = d.write()
	}
	// The same failure is reported only once.
	if err != nil && !d.autoFail {
		d.autoFail = true
		d.app.report(fmt.Errorf("%s: %w", i18n.T("document.not_saved", d.rel), err))
	}
}

// status describes the file for the status bar.
func (d *document) status() string {
	if d.edit == nil {
		return ""
	}
	line, column := d.edit.Position()
	position := i18n.T("status.position", line, column)
	// The warning takes the place of the format, to fit in the bar.
	if d.conflict {
		return i18n.T("status.changed_on_disk") + "  " + position
	}
	if d.diff != nil {
		return position + "  " + i18n.T("status.read_only")
	}
	if d.edit.OnLongLine() {
		return position + "  " + i18n.T("status.long_line")
	}
	text := fmt.Sprintf("%s  %s  %s", position, d.format.Encoding, d.format.EOL())
	if lang := d.edit.Language(); lang != nil {
		text += "  " + lang.Name
	}
	return text
}
