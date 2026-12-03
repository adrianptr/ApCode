package app

import (
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/aptecstudio/apcode/internal/i18n"
	"github.com/aptecstudio/apcode/internal/settings"
	"github.com/aptecstudio/apcode/internal/theme"
	"github.com/aptecstudio/apcode/internal/ui"
)

// The size of the window of the settings, and the width of its list.
const (
	settingsWidth  = 78
	settingsHeight = 25
	settingsList   = 18
)

// formSection is one section of the settings: its widgets, and how they read
// and write the copies of the settings that the window edits.
type formSection interface {
	title() string
	// load puts the settings in the widgets.
	load(s *settingsDialog)
	// apply puts the widgets in the settings, and returns the first problem.
	apply(s *settingsDialog) error
	draw(s *settingsDialog, c ui.Canvas)
}

// settingsDialog is the window of the settings: the sections on the left, and
// the options of the chosen one on the right. It changes copies of the
// settings, which are kept with Ok or Apply.
type settingsDialog struct {
	a *App
	p *project // The active project, or nil.

	g    settings.Global  // The settings of the user, being edited.
	proj settings.Project // The settings of the project, being edited.

	list     *ui.List
	frame    *ui.Frame
	sections []formSection
	message  ui.Label
	dialog   *ui.Dialog
}

// clone returns a copy of the settings that shares nothing with them.
func cloneGlobal(g settings.Global) settings.Global {
	g.Agents.Profiles = slices.Clone(g.Agents.Profiles)
	if g.Keys != nil {
		keys := make(map[string][]string, len(g.Keys))
		for name, k := range g.Keys {
			keys[name] = slices.Clone(k)
		}
		g.Keys = keys
	}
	return g
}

// number is a text field that holds a whole number.
type number struct {
	*ui.TextField
}

func (a *App) newNumber(v int) number {
	return number{a.newField(strconv.Itoa(v))}
}

// value returns the number, or an error that names the setting.
func (n number) value(setting string) (int, error) {
	v, err := strconv.Atoi(strings.TrimSpace(n.Text()))
	if err != nil {
		return 0, errors.New(i18n.T("settings.error.number", setting))
	}
	return v, nil
}

// settingsDialog opens the settings, on the section with the given index.
func (a *App) settingsDialog(section int) {
	s := &settingsDialog{a: a, p: a.current(), g: cloneGlobal(a.config)}
	if s.p != nil {
		s.proj = s.p.config
	}
	s.message.Secondary = true
	s.sections = []formSection{
		newGeneralSection(s), newEditorSection(s), newAppearanceSection(s),
		newKeysSection(s), newGitSection(s), newTerminalSection(s), newAgentsSection(s),
	}
	s.list = &ui.List{Selected: max(min(section, len(s.sections)-1), 0)}
	for _, sec := range s.sections {
		s.list.Items = append(s.list.Items, sec.title())
		sec.load(s)
	}
	s.frame = &ui.Frame{Body: s.list}
	s.list.OnSelect = func(int) { s.message.Text = "" }

	d := &ui.Dialog{
		Title:  i18n.T("settings.title"),
		Width:  settingsWidth,
		Height: settingsHeight,
		Body:   s,
	}
	closeWindow := func() {
		a.settings = nil
		d.Close()
	}
	d.OnCancel = func() { a.settings = nil }
	d.Buttons = []*ui.Button{
		{Label: i18n.T("button.ok"), OnPress: func() {
			if s.commit() {
				closeWindow()
			}
		}},
		{Label: i18n.T("settings.apply"), OnPress: func() {
			if s.commit() {
				s.message.Text = i18n.T("settings.applied")
			}
		}},
		{Label: i18n.T("button.cancel"), OnPress: closeWindow},
	}
	s.dialog = d
	a.settings = s
	a.ui.Open(d)
}

// Draw shows the list of sections, and the options of the chosen one.
func (s *settingsDialog) Draw(c ui.Canvas) {
	w, h := c.Size()
	s.frame.Draw(c.Sub(ui.Rect{W: settingsList, H: max(h-1, 0)}))
	x := settingsList + 2
	s.sections[s.list.Selected].draw(s, c.Sub(ui.Rect{X: x, W: max(w-x, 0), H: max(h-1, 0)}))
	s.message.Draw(c.Sub(ui.Rect{Y: max(h-1, 0), W: w, H: 1}))
}

// commit reads the widgets, checks the settings, and keeps and applies them.
// It reports whether that worked, and otherwise shows what is wrong.
func (s *settingsDialog) commit() bool {
	for _, sec := range s.sections {
		if err := sec.apply(s); err != nil {
			s.message.Text = err.Error()
			return false
		}
	}
	problems := append(s.g.Validate(), s.proj.Validate()...)
	if len(problems) > 0 {
		s.message.Text = problems[0].Error()
		return false
	}
	if err := s.a.applySettings(s.p, s.g, s.proj); err != nil {
		s.message.Text = err.Error()
		return false
	}
	return true
}

// applySettings keeps new settings and puts them to use: the language, the
// theme, the keys, the editors and the git panel.
func (a *App) applySettings(p *project, g settings.Global, proj settings.Project) error {
	previous := a.config
	pack, err := chooseLanguage(a, g.Language)
	if err != nil {
		return err
	}
	if err := a.store.SaveConfig(g); err != nil {
		return err
	}
	a.config = g
	if p != nil {
		moved := p.config.SessionInProject != proj.SessionInProject
		p.config = proj
		if err := a.store.SaveProjectConfig(p.root, proj); err != nil {
			return err
		}
		if moved {
			if err := a.store.SaveSession(p.root, p.session()); err != nil {
				return err
			}
			a.changed(p, p.tree.selection().rel)
		}
	}

	a.ui.SetTheme(g.Appearance.Theme)
	a.hideBar = !g.Appearance.ProjectBar
	// The keys go back to the usual ones, then the settings change them.
	for _, b := range a.ui.Keys.Bindings() {
		a.ui.Keys.Reset(b.Command)
	}
	if problems := a.applyKeys(); len(problems) > 0 {
		a.report(&problemsError{problems: problems})
	}
	if previous.Language != g.Language || i18n.Code() != codeOf(pack) {
		a.applyLanguage(pack)
	}
	a.applyEditorOptions()
	a.applyGitOptions()
	a.updateMenu()
	return nil
}

// themeNames returns the names of the themes, and the words that show them.
func themeNames() ([]string, []string) {
	names := []string{theme.Blue, theme.Black}
	words := make([]string, len(names))
	for i, n := range names {
		words[i] = themeName(n)
	}
	return names, words
}

// slicesIndex returns the index of a value in a list, or -1.
func slicesIndex(list []string, v string) int {
	return slices.Index(list, v)
}

// itoa writes a number.
func itoa(n int) string {
	return strconv.Itoa(n)
}
