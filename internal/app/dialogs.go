package app

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/aptecstudio/apcode/internal/files"
	"github.com/aptecstudio/apcode/internal/state"
	"github.com/aptecstudio/apcode/internal/ui"
)

const dialogWidth = 58

// stack places widgets one below the other, each with its own height.
type stack []struct {
	widget ui.Widget
	height int
}

// Draw shows the widgets that fit.
func (s stack) Draw(c ui.Canvas) {
	w, h := c.Size()
	y := 0
	for _, item := range s {
		if y >= h {
			break
		}
		item.widget.Draw(c.Sub(ui.Rect{Y: y, W: w, H: min(item.height, h-y)}))
		y += item.height
	}
}

// prompt asks for a line of text. The dialog stays open, showing the error,
// while accept fails.
func (a *App) prompt(title, label, initial string, accept func(string) error) {
	field := ui.NewTextField(initial)
	problem := &ui.Label{}
	d := &ui.Dialog{
		Title:  title,
		Width:  dialogWidth,
		Height: 10,
		Body: stack{
			{&ui.Label{Text: label}, 1},
			{field, 3},
			{problem, 2},
		},
	}
	d.Buttons = []*ui.Button{
		{Label: "Ok", OnPress: func() {
			// The dialog is closed first, so that accept can move the focus
			// and open other windows.
			d.Close()
			if err := accept(field.Text()); err != nil {
				problem.Text = err.Error()
				a.ui.Open(d)
				a.ui.Focus(field)
			}
		}},
		{Label: "Cancel", OnPress: d.Close},
	}
	a.ui.Open(d)
}

// checkName accepts the name of a single file or folder.
func checkName(name string) error {
	if name == "." || name == ".." || strings.ContainsAny(name, "/"+string(filepath.Separator)) ||
		!filepath.IsLocal(name) {
		return errors.New("This is not a valid name.")
	}
	return nil
}

// folder returns the folder where new entries go: the selected one, or the one
// of the selected file.
func (p *project) folder() string {
	n := p.tree.selection()
	if n.dir {
		return n.rel
	}
	return strings.TrimPrefix(path.Dir(n.rel), ".")
}

// changed shows the result of a file operation.
func (a *App) changed(p *project, rel string) {
	p.refresh()
	p.tree.reveal(rel)
	a.refreshGit()
}

func (a *App) newFileDialog() {
	a.newDialog("New File", files.CreateFile, true)
}

func (a *App) newFolderDialog() {
	a.newDialog("New Folder", files.CreateDir, false)
}

func (a *App) newDialog(title string, create func(string) error, open bool) {
	p := a.current()
	if p == nil {
		return
	}
	dir := p.folder()
	label := fmt.Sprintf("Name, inside %s/", path.Join(p.name, dir))
	a.prompt(title, label, "", func(name string) error {
		if err := checkName(name); err != nil {
			return err
		}
		rel := path.Join(dir, name)
		if err := create(p.tree.full(rel)); err != nil {
			return err
		}
		a.changed(p, rel)
		if open {
			p.openFile(rel)
		}
		return nil
	})
}

// selected returns the node that a file operation changes. The root of the
// project cannot be changed.
func (a *App) selected() (*project, *node, bool) {
	p := a.current()
	if p == nil {
		return nil, nil, false
	}
	n := p.tree.selection()
	if n == p.tree.root {
		a.ui.Message("Not Allowed", "Select a file or a folder inside the project.")
		return nil, nil, false
	}
	return p, n, true
}

// move changes the path of a node, from rel to target.
func (a *App) move(p *project, rel, target string) error {
	if err := files.Move(p.tree.full(rel), p.tree.full(target)); err != nil {
		return err
	}
	p.renamed(rel, target)
	a.changed(p, target)
	return nil
}

func (a *App) renameDialog() {
	p, n, ok := a.selected()
	if !ok {
		return
	}
	rel := n.rel
	a.prompt("Rename", "New name of "+n.name, n.name, func(name string) error {
		if err := checkName(name); err != nil {
			return err
		}
		return a.move(p, rel, path.Join(path.Dir(rel), name))
	})
}

func (a *App) moveDialog() {
	p, n, ok := a.selected()
	if !ok {
		return
	}
	rel, name := n.rel, n.name
	a.prompt("Move", "New path, from the root of the project", rel, func(target string) error {
		local := filepath.FromSlash(target)
		if !filepath.IsLocal(local) {
			return errors.New("The path must stay inside the project.")
		}
		target = filepath.ToSlash(filepath.Clean(local))
		// A folder as target means moving into it.
		if info, err := os.Lstat(p.tree.full(target)); err == nil && info.IsDir() && target != rel {
			target = path.Join(target, name)
		}
		if target == rel {
			return nil
		}
		return a.move(p, rel, target)
	})
}

func (a *App) deleteDialog() {
	p, n, ok := a.selected()
	if !ok {
		return
	}
	rel := n.rel
	what := "the file " + n.name
	if n.dir {
		what = "the folder " + n.name + " and everything in it"
	}
	for _, d := range p.docs {
		if d.modified() && within(rel, d.rel) {
			what += ". Unsaved changes stay open in their tabs"
			break
		}
	}
	permanently := &ui.Checkbox{Label: "Delete Permanently"}
	d := &ui.Dialog{
		Title:  "Delete",
		Width:  dialogWidth,
		Height: 11,
		Body: stack{
			{&ui.Label{Text: "Delete " + what + "?"}, 2},
			{permanently, 2},
			{&ui.Label{Text: "Without this option it goes to the ApCode trash.", Secondary: true}, 2},
		},
		Default: 1,
	}
	cancel := &ui.Button{Label: "Cancel", OnPress: d.Close}
	d.Buttons = []*ui.Button{
		{Label: "Delete", OnPress: func() {
			d.Close()
			a.remove(p, rel, permanently.Checked)
		}},
		cancel,
	}
	a.ui.Open(d)
	// Nothing is deleted by pressing enter at once.
	a.ui.Focus(cancel)
}

// remove deletes or trashes a path. A large folder takes time, so the work is
// done in the background.
func (a *App) remove(p *project, rel string, permanently bool) {
	full, trash := p.tree.full(rel), a.store.Trash()
	a.background(func() func() {
		var err error
		if permanently {
			err = files.Delete(full)
		} else {
			_, err = files.Trash(full, trash, time.Now())
		}
		return func() {
			if err != nil {
				a.report(err)
			} else {
				p.removed(rel)
			}
			p.refresh()
			a.refreshGit()
		}
	})
}

func (a *App) goToDialog() {
	p := a.current()
	if p == nil || p.document() == nil || p.document().edit == nil {
		return
	}
	d := p.document()
	a.prompt("Go to Line", "Line, or line:column", "", func(s string) error {
		lineText, columnText, hasColumn := strings.Cut(strings.TrimSpace(s), ":")
		line, err := strconv.Atoi(lineText)
		column := 1
		if err == nil && hasColumn {
			column, err = strconv.Atoi(columnText)
		}
		if err != nil {
			return errors.New("Write a number, such as 12 or 12:4.")
		}
		d.edit.GoTo(line, column)
		a.ui.Focus(d.handler())
		return nil
	})
}

func (a *App) editorSettingsDialog() {
	autoSave := &ui.Checkbox{Label: "Auto Save", Checked: a.config.AutoSave}
	softWrap := &ui.Checkbox{Label: "Soft Wrap", Checked: a.config.SoftWrap}
	d := &ui.Dialog{
		Title:  "Editor Settings",
		Width:  dialogWidth,
		Height: 11,
		Body: stack{
			{autoSave, 1},
			{&ui.Label{Text: "Files are saved a moment after you stop typing.", Secondary: true}, 2},
			{softWrap, 1},
			{&ui.Label{Text: "Long lines continue on the next row.", Secondary: true}, 1},
		},
	}
	d.Buttons = []*ui.Button{
		{Label: "Save", OnPress: func() {
			d.Close()
			a.config.AutoSave = autoSave.Checked
			a.setWrap(softWrap.Checked)
		}},
		{Label: "Cancel", OnPress: d.Close},
	}
	a.ui.Open(d)
}

// setWrap changes soft wrapping in every editor, and writes the settings.
func (a *App) setWrap(wrap bool) {
	a.config.SoftWrap = wrap
	for _, d := range a.documents() {
		if d.edit != nil {
			d.edit.Wrap = wrap
		}
	}
	if err := a.store.SaveConfig(a.config); err != nil {
		a.report(err)
	}
}

func (a *App) openDialog() {
	a.prompt("Open Project", "Folder", "", func(folder string) error {
		if folder == "" {
			return errors.New("Write the path of a folder.")
		}
		root, err := resolve(folder)
		if err != nil {
			return err
		}
		if err := a.open(root); err != nil {
			a.report(err)
		}
		return nil
	})
}

func (a *App) settingsDialog() {
	p := a.current()
	if p == nil {
		return
	}
	config, err := a.store.ProjectConfig(p.root)
	if err != nil {
		a.report(err)
		return
	}
	inProject := &ui.Checkbox{Label: "Store the Session in .apcode", Checked: config.SessionInProject}
	d := &ui.Dialog{
		Title:  "Project Settings",
		Width:  dialogWidth,
		Height: 11,
		Body: stack{
			{&ui.Label{Text: "Project: " + p.name}, 2},
			{inProject, 2},
			{&ui.Label{Text: "You may want to add .apcode/ to .gitignore.", Secondary: true}, 2},
		},
	}
	d.Buttons = []*ui.Button{
		{Label: "Save", OnPress: func() {
			d.Close()
			config := state.ProjectConfig{SessionInProject: inProject.Checked}
			err := a.store.SaveProjectConfig(p.root, config)
			if err == nil {
				err = a.store.SaveSession(p.root, p.session())
			}
			if err != nil {
				a.report(err)
			}
			a.changed(p, p.tree.selection().rel)
		}},
		{Label: "Cancel", OnPress: d.Close},
	}
	a.ui.Open(d)
}
