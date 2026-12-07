package app

import (
	"errors"
	"fmt"
	"slices"

	"github.com/adrianptr/apcode/internal/cli"
	"github.com/adrianptr/apcode/internal/i18n"
	"github.com/adrianptr/apcode/internal/settings"
	"github.com/adrianptr/apcode/internal/ui"
)

// agentsSection lists the command line agents: the known ones, then the
// commands of the user, which can be changed.
type agentsSection struct {
	list                           *ui.List
	add, edit, remove, makeDefault *ui.Button
}

func newAgentsSection(s *settingsDialog) *agentsSection {
	a := &agentsSection{list: &ui.List{}}
	a.add = &ui.Button{OnPress: func() { a.openCommand(s, -1) }}
	a.edit = &ui.Button{OnPress: func() {
		if i := a.command(s); i >= 0 {
			a.openCommand(s, i)
		}
	}}
	a.remove = &ui.Button{OnPress: func() { a.deleteCommand(s) }}
	a.makeDefault = &ui.Button{OnPress: func() {
		if names := agentNames(s.g.Agents); a.list.Selected >= 0 && a.list.Selected < len(names) {
			s.g.Agents.Default = names[a.list.Selected]
			a.refresh(s)
		}
	}}
	a.list.OnActivate = func(int) {
		if i := a.command(s); i >= 0 {
			a.openCommand(s, i)
		}
	}
	return a
}

// agentNames lists the names of the rows of the section.
func agentNames(agents settings.Agents) []string {
	var names []string
	for _, t := range cli.Known {
		names = append(names, t.Name)
	}
	for _, c := range agents.Commands {
		names = append(names, c.Name)
	}
	return names
}

// command returns the index of the selected command of the user, or -1 when a
// known agent is selected.
func (a *agentsSection) command(s *settingsDialog) int {
	i := a.list.Selected - len(cli.Known)
	if i < 0 || i >= len(s.g.Agents.Commands) {
		return -1
	}
	return i
}

func (a *agentsSection) title() string { return i18n.T("settings.section.agents") }

// refresh writes the list again.
func (a *agentsSection) refresh(s *settingsDialog) {
	selected := a.list.Selected
	a.list.Items = a.list.Items[:0]
	for i, name := range agentNames(s.g.Agents) {
		mark := " "
		if name == s.g.Agents.Default {
			mark = "*"
		}
		var detail string
		if i < len(cli.Known) {
			detail = cli.Known[i].Program
			if _, err := s.a.lookPath(detail); err != nil {
				detail = i18n.T("agents.status.not_found")
			}
		} else {
			detail = s.g.Agents.Commands[i-len(cli.Known)].Command
		}
		a.list.Items = append(a.list.Items, fmt.Sprintf("%s %s (%s)", mark, name, detail))
	}
	a.list.Select(selected)
}

func (a *agentsSection) load(s *settingsDialog) {
	a.add.Label = i18n.T("settings.agents.add")
	a.edit.Label = i18n.T("settings.agents.edit")
	a.remove.Label = i18n.T("button.delete")
	a.makeDefault.Label = i18n.T("settings.agents.default")
	a.refresh(s)
}

func (a *agentsSection) apply(*settingsDialog) error { return nil }

func (a *agentsSection) draw(_ *settingsDialog, c ui.Canvas) {
	w, h := c.Size()
	(&ui.Frame{Body: a.list}).Draw(c.Sub(ui.Rect{W: w, H: max(h-2, 0)}))
	x := 0
	for _, b := range []*ui.Button{a.add, a.edit, a.remove, a.makeDefault} {
		b.Draw(c.Sub(ui.Rect{X: x, Y: max(h-1, 0), W: b.Width(), H: 1}))
		x += b.Width() + 1
	}
}

// deleteCommand removes the selected command, after asking.
func (a *agentsSection) deleteCommand(s *settingsDialog) {
	i := a.command(s)
	if i < 0 {
		return
	}
	name := s.g.Agents.Commands[i].Name
	s.a.confirm(i18n.T("button.delete"), i18n.T("settings.agents.delete_text", name), i18n.T("button.delete"), true, func() {
		s.g.Agents.Commands = slices.Delete(s.g.Agents.Commands, i, i+1)
		if s.g.Agents.Default == name {
			s.g.Agents.Default = ""
		}
		a.refresh(s)
	})
}

// openCommand opens the window of a command: a new one for a negative index.
func (a *agentsSection) openCommand(s *settingsDialog, index int) {
	var current settings.Command
	title := i18n.T("settings.agents.title_new")
	if index >= 0 {
		current, title = s.g.Agents.Commands[index], i18n.T("settings.agents.title_edit")
	}
	name, command := s.a.newField(current.Name), s.a.newField(current.Command)
	problem := &ui.Label{}
	d := &ui.Dialog{
		Title: title, Width: dialogWidth, Height: 14,
		Body: stack{
			{&ui.Label{Text: i18n.T("settings.agents.name")}, 1},
			{name, 3},
			{&ui.Label{Text: i18n.T("settings.agents.command")}, 1},
			{command, 3},
			{problem, 2},
		},
	}
	accept := func() error {
		next := settings.Command{Name: name.Text(), Command: command.Text()}
		trial := s.g.Agents
		trial.Commands = slices.Clone(trial.Commands)
		if index < 0 {
			trial.Commands = append(trial.Commands, next)
		} else {
			trial.Commands[index] = next
			// A renamed default stays the default.
			if trial.Default == current.Name {
				trial.Default = next.Name
			}
		}
		g := settings.Defaults()
		g.Agents = trial
		if problems := g.Validate(); len(problems) > 0 {
			return errors.Join(problems...)
		}
		s.g.Agents = trial
		a.refresh(s)
		return nil
	}
	d.Buttons = []*ui.Button{
		{Label: i18n.T("button.ok"), OnPress: func() {
			if err := accept(); err != nil {
				problem.Text = err.Error()
				return
			}
			d.Close()
		}},
		{Label: i18n.T("button.cancel"), OnPress: d.Close},
	}
	s.a.ui.Open(d)
}
