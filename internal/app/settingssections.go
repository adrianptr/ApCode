package app

import (
	"strings"

	"github.com/aptecstudio/apcode/internal/i18n"
	"github.com/aptecstudio/apcode/internal/settings"
	"github.com/aptecstudio/apcode/internal/ui"
)

// label writes a line of text, and returns the row after it.
func label(c ui.Canvas, y int, text string) int {
	c.Text(0, y, text, c.Base())
	return y + 1
}

// note writes secondary text, wrapped, and returns the row after it.
func note(c ui.Canvas, y int, text string) int {
	w, _ := c.Size()
	lines := ui.Wrap(text, max(w, 1))
	for i, line := range lines {
		c.Text(0, y+i, line, c.Secondary())
	}
	return y + len(lines)
}

// generalSection holds the language, and where the session of the project is
// kept.
type generalSection struct {
	language *ui.RadioGroup
	codes    []string
	install  *ui.Button
	session  *ui.Checkbox
}

func newGeneralSection(s *settingsDialog) *generalSection {
	g := &generalSection{language: &ui.RadioGroup{}, session: &ui.Checkbox{}}
	g.install = &ui.Button{OnPress: func() { s.a.installLanguageDialog(func() { g.reload(s) }) }}
	return g
}

func (g *generalSection) title() string { return i18n.T("settings.section.general") }

// reload lists the languages again, after a pack was installed.
func (g *generalSection) reload(s *settingsDialog) {
	choices := s.a.languageChoices()
	g.codes = g.codes[:0]
	g.language.Options = g.language.Options[:0]
	g.language.Selected = 0
	for i, c := range choices {
		g.codes = append(g.codes, c.code)
		g.language.Options = append(g.language.Options, c.label)
		if c.code == s.g.Language {
			g.language.Selected = i
		}
	}
}

func (g *generalSection) load(s *settingsDialog) {
	g.install.Label = i18n.T("language.install")
	g.session.Label = i18n.T("project_settings.session")
	g.session.Checked = s.proj.SessionInProject
	g.reload(s)
}

func (g *generalSection) apply(s *settingsDialog) error {
	if g.language.Selected < len(g.codes) {
		s.g.Language = g.codes[g.language.Selected]
	}
	if s.p != nil {
		s.proj.SessionInProject = g.session.Checked
	}
	return nil
}

func (g *generalSection) draw(s *settingsDialog, c ui.Canvas) {
	w, _ := c.Size()
	y := label(c, 0, i18n.T("settings.language"))
	g.language.Draw(c.Sub(ui.Rect{Y: y, W: w, H: len(g.language.Options)}))
	y += len(g.language.Options) + 1
	g.install.Draw(c.Sub(ui.Rect{Y: y, W: g.install.Width(), H: 1}))
	y += 2
	if s.p != nil {
		y = label(c, y, i18n.T("project_settings.project", s.p.name))
		g.session.Draw(c.Sub(ui.Rect{Y: y, W: g.session.Width(), H: 1}))
		note(c.Sub(ui.Rect{Y: y + 1, W: w, H: 3}), 0, i18n.T("project_settings.gitignore"))
	}
}

// editorSection holds the options of the editor, for all the projects or for
// the active one.
type editorSection struct {
	scope       *ui.RadioGroup
	autoSave    *ui.Checkbox
	softWrap    *ui.Checkbox
	indent      *ui.RadioGroup
	indentWidth number
	tabWidth    number
	current     int // The scope that the widgets show: 0 for the user, 1 for the project.
}

var indentModes = []string{settings.IndentAuto, settings.IndentTabs, settings.IndentSpaces}

func newEditorSection(s *settingsDialog) *editorSection {
	e := &editorSection{
		scope:       &ui.RadioGroup{Horizontal: true},
		autoSave:    &ui.Checkbox{},
		softWrap:    &ui.Checkbox{},
		indent:      &ui.RadioGroup{Horizontal: true},
		indentWidth: s.a.newNumber(0),
		tabWidth:    s.a.newNumber(0),
	}
	e.scope.OnChange = func(i int) {
		// The widgets go back to the settings before they show the other ones.
		if err := e.store(s); err != nil {
			e.scope.Selected = e.current
			s.message.Text = err.Error()
			return
		}
		e.current = i
		e.show(s)
		s.message.Text = ""
	}
	return e
}

func (e *editorSection) title() string { return i18n.T("settings.section.editor") }

func (e *editorSection) load(s *settingsDialog) {
	e.scope.Options = []string{i18n.T("settings.scope_all"), i18n.T("settings.scope_project")}
	e.autoSave.Label = i18n.T("settings.auto_save")
	e.softWrap.Label = i18n.T("settings.soft_wrap")
	e.indent.Options = []string{i18n.T("settings.indent_auto"), i18n.T("settings.indent_tabs"), i18n.T("settings.indent_spaces")}
	e.current, e.scope.Selected = 0, 0
	e.show(s)
}

// show puts in the widgets the options of the scope that is chosen. For a
// project, those are the options of the user, changed by the project.
func (e *editorSection) show(s *settingsDialog) {
	o := s.g.Editor
	if e.current == 1 {
		o = s.g.Effective(s.proj)
	}
	e.autoSave.Checked, e.softWrap.Checked = o.AutoSave, o.SoftWrap
	e.indent.Selected = max(slicesIndex(indentModes, o.Indent), 0)
	e.indentWidth.SetText(itoa(o.IndentWidth))
	e.tabWidth.SetText(itoa(o.TabWidth))
}

// store puts the widgets in the options of the scope that is chosen. A project
// keeps only what differs from the options of the user.
func (e *editorSection) store(s *settingsDialog) error {
	indentWidth, err := e.indentWidth.value("editor.indent_width")
	if err != nil {
		return err
	}
	tabWidth, err := e.tabWidth.value("editor.tab_width")
	if err != nil {
		return err
	}
	o := settings.Editor{
		AutoSave: e.autoSave.Checked, SoftWrap: e.softWrap.Checked,
		Indent: indentModes[e.indent.Selected], IndentWidth: indentWidth, TabWidth: tabWidth,
	}
	if e.current == 0 {
		s.g.Editor = o
		return nil
	}
	base := s.g.Editor
	var p settings.ProjectEditor
	if o.AutoSave != base.AutoSave {
		p.AutoSave = &o.AutoSave
	}
	if o.SoftWrap != base.SoftWrap {
		p.SoftWrap = &o.SoftWrap
	}
	if o.Indent != base.Indent {
		p.Indent = &o.Indent
	}
	if o.IndentWidth != base.IndentWidth {
		p.IndentWidth = &o.IndentWidth
	}
	if o.TabWidth != base.TabWidth {
		p.TabWidth = &o.TabWidth
	}
	s.proj.Editor = p
	return nil
}

func (e *editorSection) apply(s *settingsDialog) error {
	return e.store(s)
}

func (e *editorSection) draw(s *settingsDialog, c ui.Canvas) {
	w, _ := c.Size()
	y := 0
	if s.p != nil {
		e.scope.Draw(c.Sub(ui.Rect{W: w, H: 1}))
		y = 2
	}
	e.autoSave.Draw(c.Sub(ui.Rect{Y: y, W: e.autoSave.Width(), H: 1}))
	e.softWrap.Draw(c.Sub(ui.Rect{Y: y + 1, W: e.softWrap.Width(), H: 1}))
	y = label(c, y+3, i18n.T("settings.indent"))
	e.indent.Draw(c.Sub(ui.Rect{Y: y, W: w, H: 1}))
	y += 2
	y = numberRow(c, y, i18n.T("settings.indent_width"), e.indentWidth)
	y = numberRow(c, y, i18n.T("settings.tab_width"), e.tabWidth)
	if s.p != nil {
		note(c.Sub(ui.Rect{Y: y + 1, W: w, H: 3}), 0, i18n.T("settings.project_note"))
	}
}

// numberRow shows a number field with its name on the left, and returns the
// row after it.
func numberRow(c ui.Canvas, y int, name string, n number) int {
	text := name + " "
	x := c.Text(0, y, text, c.Base())
	n.Draw(c.Sub(ui.Rect{X: x, Y: y, W: 7, H: 1}))
	return y + 1
}

// appearanceSection holds the theme, and the bar of the projects.
type appearanceSection struct {
	theme      *ui.RadioGroup
	names      []string
	projectBar *ui.Checkbox
}

func newAppearanceSection(*settingsDialog) *appearanceSection {
	return &appearanceSection{theme: &ui.RadioGroup{}, projectBar: &ui.Checkbox{}}
}

func (a *appearanceSection) title() string { return i18n.T("settings.section.appearance") }

func (a *appearanceSection) load(s *settingsDialog) {
	var words []string
	a.names, words = themeNames()
	a.theme.Options = words
	a.theme.Selected = max(slicesIndex(a.names, s.g.Appearance.Theme), 0)
	a.projectBar.Label = i18n.T("settings.project_bar")
	a.projectBar.Checked = s.g.Appearance.ProjectBar
}

func (a *appearanceSection) apply(s *settingsDialog) error {
	s.g.Appearance.Theme = a.names[a.theme.Selected]
	s.g.Appearance.ProjectBar = a.projectBar.Checked
	return nil
}

func (a *appearanceSection) draw(_ *settingsDialog, c ui.Canvas) {
	w, _ := c.Size()
	y := label(c, 0, i18n.T("settings.theme"))
	a.theme.Draw(c.Sub(ui.Rect{Y: y, W: w, H: len(a.theme.Options)}))
	y += len(a.theme.Options) + 1
	a.projectBar.Draw(c.Sub(ui.Rect{Y: y, W: a.projectBar.Width(), H: 1}))
}

// gitSection holds the options of the git panel.
type gitSection struct {
	refresh  number
	history  number
	diverged *ui.RadioGroup
}

var pullModes = []string{settings.PullAsk, settings.PullMerge, settings.PullRebase}

func newGitSection(s *settingsDialog) *gitSection {
	return &gitSection{refresh: s.a.newNumber(0), history: s.a.newNumber(0), diverged: &ui.RadioGroup{}}
}

func (g *gitSection) title() string { return i18n.T("settings.section.git") }

func (g *gitSection) load(s *settingsDialog) {
	g.refresh.SetText(itoa(s.g.Git.RefreshSeconds))
	g.history.SetText(itoa(s.g.Git.History))
	g.diverged.Options = []string{i18n.T("settings.git.ask"), i18n.T("button.merge"), i18n.T("button.rebase")}
	g.diverged.Selected = max(slicesIndex(pullModes, s.g.Git.Diverged), 0)
}

func (g *gitSection) apply(s *settingsDialog) error {
	refresh, err := g.refresh.value("git.refresh_seconds")
	if err != nil {
		return err
	}
	history, err := g.history.value("git.history")
	if err != nil {
		return err
	}
	s.g.Git = settings.Git{RefreshSeconds: refresh, History: history, Diverged: pullModes[g.diverged.Selected]}
	return nil
}

func (g *gitSection) draw(_ *settingsDialog, c ui.Canvas) {
	w, _ := c.Size()
	y := numberRow(c, 0, i18n.T("settings.git.refresh"), g.refresh)
	y = numberRow(c, y, i18n.T("settings.git.history"), g.history)
	y = label(c, y+1, i18n.T("settings.git.diverged"))
	g.diverged.Draw(c.Sub(ui.Rect{Y: y, W: w, H: len(g.diverged.Options)}))
}

// terminalSection holds the options of the integrated terminal.
type terminalSection struct {
	shell      *ui.TextField
	scrollback number
	start      *ui.RadioGroup
}

var startFolders = []string{settings.StartProject, settings.StartHome}

func newTerminalSection(s *settingsDialog) *terminalSection {
	return &terminalSection{shell: s.a.newField(""), scrollback: s.a.newNumber(0), start: &ui.RadioGroup{}}
}

func (t *terminalSection) title() string { return i18n.T("settings.section.terminal") }

func (t *terminalSection) load(s *settingsDialog) {
	t.shell.SetText(s.g.Terminal.Shell)
	t.scrollback.SetText(itoa(s.g.Terminal.Scrollback))
	t.start.Options = []string{i18n.T("settings.terminal.project"), i18n.T("settings.terminal.home")}
	t.start.Selected = max(slicesIndex(startFolders, s.g.Terminal.StartIn), 0)
}

func (t *terminalSection) apply(s *settingsDialog) error {
	scrollback, err := t.scrollback.value("terminal.scrollback")
	if err != nil {
		return err
	}
	s.g.Terminal = settings.Terminal{
		Shell: strings.TrimSpace(t.shell.Text()), Scrollback: scrollback, StartIn: startFolders[t.start.Selected],
	}
	return nil
}

func (t *terminalSection) draw(_ *settingsDialog, c ui.Canvas) {
	w, _ := c.Size()
	y := label(c, 0, i18n.T("settings.terminal.shell"))
	t.shell.Draw(c.Sub(ui.Rect{Y: y, W: w, H: 1}))
	y = numberRow(c, y+2, i18n.T("settings.terminal.scrollback"), t.scrollback)
	y = label(c, y+1, i18n.T("settings.terminal.start"))
	t.start.Draw(c.Sub(ui.Rect{Y: y, W: w, H: len(t.start.Options)}))
	note(c.Sub(ui.Rect{Y: y + len(t.start.Options) + 1, W: w, H: 3}), 0, i18n.T("settings.terminal.note"))
}
