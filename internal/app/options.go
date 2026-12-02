package app

import (
	"errors"
	"slices"
	"strings"

	"github.com/aptecstudio/apcode/internal/editor"
	"github.com/aptecstudio/apcode/internal/i18n"
	"github.com/aptecstudio/apcode/internal/keymap"
	"github.com/aptecstudio/apcode/internal/settings"
	"github.com/aptecstudio/apcode/internal/theme"
)

// saveConfig writes the settings of the user, and reports a failure.
func (a *App) saveConfig() {
	if err := a.store.SaveConfig(a.config); err != nil {
		a.report(err)
	}
}

// applyKeys gives the commands the keys that the settings say, and returns a
// problem for each one that cannot be used. A command that is not known, or a
// key that is not valid or that another command has, keeps its usual keys.
func (a *App) applyKeys() []error {
	var problems []error
	names := make([]string, 0, len(a.config.Keys))
	for name := range a.config.Keys {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		cmd := keymap.Command(name)
		if _, ok := a.ui.Keys.Binding(cmd); !ok {
			problems = append(problems, errors.New(i18n.T("keys.unknown_command", name)))
			continue
		}
		if err := a.ui.Keys.Rebind(cmd, a.config.Keys[name]...); err != nil {
			a.ui.Keys.Reset(cmd)
			var conflict *keymap.ConflictError
			if errors.As(err, &conflict) {
				err = errors.New(i18n.T("keys.conflict", conflict.Key.String(), commandTitle(conflict.Title), commandTitle(a.title(cmd))))
			}
			problems = append(problems, errors.New(i18n.T("keys.cannot_use", name, err.Error())))
		}
	}
	return problems
}

// title returns the description of a command, as it was registered.
func (a *App) title(cmd keymap.Command) string {
	if b, ok := a.ui.Keys.Binding(cmd); ok {
		return b.Title
	}
	return string(cmd)
}

// commandTitle returns a title of a command in the current language.
func commandTitle(title string) string {
	return i18n.Word("hint", title)
}

// nextTheme switches the theme, and remembers it.
func (a *App) nextTheme() {
	name := theme.Next(a.ui.Theme())
	a.ui.SetTheme(name)
	a.config.Appearance.Theme = name
	a.saveConfig()
}

// toggleProjectBar shows or hides the bar of the projects, and remembers it.
func (a *App) toggleProjectBar() {
	a.hideBar = !a.hideBar
	a.config.Appearance.ProjectBar = !a.hideBar
	a.saveConfig()
}

// projectOf returns the project that a document belongs to: the one that has
// it in a tab, or else the one whose folder holds its file.
func (a *App) projectOf(d *document) *project {
	for _, p := range a.projects {
		if slices.Contains(p.docs, d) {
			return p
		}
	}
	best := (*project)(nil)
	for _, p := range a.projects {
		if d.path != "" && strings.HasPrefix(d.path, p.root+"/") && (best == nil || len(p.root) > len(best.root)) {
			best = p
		}
	}
	return best
}

// editorOptions returns the options of the editor for a document: those of the
// user, changed by the settings of its project.
func (a *App) editorOptions(d *document) settings.Editor {
	if p := a.projectOf(d); p != nil {
		return a.config.Effective(p.config)
	}
	if p := a.current(); p != nil {
		return a.config.Effective(p.config)
	}
	return a.config.Editor
}

// applyOptions gives an editor the options of the settings.
func applyOptions(e *editor.Editor, o settings.Editor) {
	e.Wrap = o.SoftWrap
	e.TabWidth = o.TabWidth
	switch o.Indent {
	case settings.IndentTabs:
		e.IndentTabs = true
	case settings.IndentSpaces:
		e.IndentTabs, e.IndentWidth = false, o.IndentWidth
	default:
		e.AutoIndent()
	}
}

// applyEditorOptions gives every open editor the options of the settings, after
// they changed.
func (a *App) applyEditorOptions() {
	for _, d := range a.documents() {
		if d.edit != nil && d.diff == nil && !d.commit {
			applyOptions(d.edit, a.editorOptions(d))
		} else if d.edit != nil {
			d.edit.Wrap = a.editorOptions(d).SoftWrap
		}
	}
}

// toggleWrap switches soft wrapping for the active project. The setting is the
// one of the project when it has its own, and the one of the user otherwise.
func (a *App) toggleWrap() {
	p := a.current()
	if p != nil && p.config.Editor.SoftWrap != nil {
		wrap := !*p.config.Editor.SoftWrap
		p.config.Editor.SoftWrap = &wrap
		a.applyEditorOptions()
		if err := a.store.SaveProjectConfig(p.root, p.config); err != nil {
			a.report(err)
		}
		return
	}
	a.config.Editor.SoftWrap = !a.config.Editor.SoftWrap
	a.applyEditorOptions()
	a.saveConfig()
}

// applyGitOptions makes the timer and the panels follow the options of git.
func (a *App) applyGitOptions() {
	a.tickSeconds.Store(int64(a.config.Git.RefreshSeconds))
	select {
	case a.retick <- struct{}{}:
	default:
	}
	a.refreshGit()
}
