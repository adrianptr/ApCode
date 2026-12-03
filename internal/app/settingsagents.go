package app

import (
	"fmt"
	"slices"

	"github.com/aptecstudio/apcode/internal/editor"
	"github.com/aptecstudio/apcode/internal/i18n"
	"github.com/aptecstudio/apcode/internal/settings"
	"github.com/aptecstudio/apcode/internal/ui"
)

// agentsSection lists the profiles of the agents, and changes them.
type agentsSection struct {
	list                           *ui.List
	add, edit, remove, makeDefault *ui.Button
	setKey, forgetKey              *ui.Button
}

func newAgentsSection(s *settingsDialog) *agentsSection {
	a := &agentsSection{list: &ui.List{}}
	a.add = &ui.Button{OnPress: func() { a.openProfile(s, -1) }}
	a.edit = &ui.Button{OnPress: func() { a.openProfile(s, a.list.Selected) }}
	a.remove = &ui.Button{OnPress: func() { a.deleteProfile(s) }}
	a.makeDefault = &ui.Button{OnPress: func() {
		if i := a.list.Selected; i >= 0 && i < len(s.g.Agents.Profiles) {
			s.g.Agents.Default = s.g.Agents.Profiles[i].Name
			a.refresh(s)
		}
	}}
	selected := func() (settings.Profile, bool) {
		i := a.list.Selected
		if i < 0 || i >= len(s.g.Agents.Profiles) {
			return settings.Profile{}, false
		}
		return s.g.Agents.Profiles[i], true
	}
	a.setKey = &ui.Button{OnPress: func() {
		if p, ok := selected(); ok {
			if p.CredentialsEnv == "" {
				s.a.ui.Message(i18n.T("key.title", p.Name), i18n.T("key.no_variable", p.Name))
				return
			}
			s.a.askKey(p, func(string, bool) {})
		}
	}}
	a.forgetKey = &ui.Button{OnPress: func() {
		if p, ok := selected(); ok {
			s.a.forgetKey(p)
		}
	}}
	a.list.OnActivate = func(i int) { a.openProfile(s, i) }
	return a
}

func (a *agentsSection) title() string { return i18n.T("settings.section.agents") }

// refresh writes the list again.
func (a *agentsSection) refresh(s *settingsDialog) {
	selected := a.list.Selected
	a.list.Items = a.list.Items[:0]
	for _, p := range s.g.Agents.Profiles {
		mark := " "
		if p.Name == s.g.Agents.Default {
			mark = "*"
		}
		a.list.Items = append(a.list.Items, fmt.Sprintf("%s %s (%s)", mark, p.Name, p.Backend))
	}
	a.list.Select(selected)
}

func (a *agentsSection) load(s *settingsDialog) {
	a.add.Label = i18n.T("settings.agents.add")
	a.edit.Label = i18n.T("settings.agents.edit")
	a.remove.Label = i18n.T("button.delete")
	a.makeDefault.Label = i18n.T("settings.agents.default")
	a.setKey.Label = i18n.T("settings.agents.set_key")
	a.forgetKey.Label = i18n.T("settings.agents.forget_key")
	a.refresh(s)
}

func (a *agentsSection) apply(*settingsDialog) error { return nil }

func (a *agentsSection) draw(s *settingsDialog, c ui.Canvas) {
	w, h := c.Size()
	if len(s.g.Agents.Profiles) == 0 {
		c.Text(0, 0, i18n.T("settings.agents.none"), c.Secondary())
	} else {
		(&ui.Frame{Body: a.list}).Draw(c.Sub(ui.Rect{W: w, H: max(h-3, 0)}))
	}
	for row, buttons := range [][]*ui.Button{{a.add, a.edit, a.remove, a.makeDefault}, {a.setKey, a.forgetKey}} {
		x := 0
		for _, b := range buttons {
			b.Draw(c.Sub(ui.Rect{X: x, Y: max(h-2+row, 0), W: b.Width(), H: 1}))
			x += b.Width() + 1
		}
	}
}

// deleteProfile removes the selected profile, after asking.
func (a *agentsSection) deleteProfile(s *settingsDialog) {
	i := a.list.Selected
	if i < 0 || i >= len(s.g.Agents.Profiles) {
		return
	}
	name := s.g.Agents.Profiles[i].Name
	s.a.confirm(i18n.T("button.delete"), i18n.T("profile.delete_text", name), i18n.T("button.delete"), true, func() {
		s.g.Agents.Profiles = slices.Delete(s.g.Agents.Profiles, i, i+1)
		if s.g.Agents.Default == name {
			s.g.Agents.Default = ""
		}
		a.refresh(s)
	})
}

// openProfile opens the window of a profile: a new one for a negative index.
func (a *agentsSection) openProfile(s *settingsDialog, index int) {
	profile := settings.Profile{
		Backend: settings.BackendHTTP, Protocol: settings.ProtocolAnthropic, OnLimit: settings.LimitStop,
		Permissions: settings.DefaultPermissions(),
	}
	title := i18n.T("profile.title_new")
	if index >= 0 && index < len(s.g.Agents.Profiles) {
		profile, title = s.g.Agents.Profiles[index], i18n.T("profile.title_edit")
	} else {
		index = -1
	}
	p := newProfileDialog(s, profile)
	p.dialog.Title = title
	p.onOK = func(result settings.Profile) error {
		for i, other := range s.g.Agents.Profiles {
			if i != index && other.Name == result.Name {
				return fmt.Errorf("%s", i18n.T("settings.error.duplicate", "profile.name", result.Name))
			}
		}
		if index < 0 {
			s.g.Agents.Profiles = append(s.g.Agents.Profiles, result)
		} else {
			// A renamed default stays the default.
			if s.g.Agents.Default == s.g.Agents.Profiles[index].Name {
				s.g.Agents.Default = result.Name
			}
			s.g.Agents.Profiles[index] = result
		}
		a.refresh(s)
		return nil
	}
	s.a.ui.Open(p.dialog)
}

// profileDialog is the window where a profile is written.
type profileDialog struct {
	s       *settingsDialog
	dialog  *ui.Dialog
	message ui.Label
	onOK    func(settings.Profile) error

	name, model, target, credentials *ui.TextField
	backend, protocol, onLimit       *ui.RadioGroup
	prompt                           *editor.Editor
	permissions                      [5]*ui.RadioGroup
	tokens, seconds, steps           number
}

var (
	backends  = []string{settings.BackendHTTP, settings.BackendProcess}
	policies  = []string{settings.Deny, settings.Ask, settings.Allow}
	protocols = []string{settings.ProtocolAnthropic, settings.ProtocolOpenAI}
	onLimits  = []string{settings.LimitStop, settings.LimitWait}
)

func newProfileDialog(s *settingsDialog, p settings.Profile) *profileDialog {
	a := s.a
	d := &profileDialog{
		s:           s,
		name:        a.newField(p.Name),
		model:       a.newField(p.Model),
		credentials: a.newField(p.CredentialsEnv),
		backend:     &ui.RadioGroup{Horizontal: true, Options: []string{i18n.T("profile.http"), i18n.T("profile.process")}},
		protocol:    &ui.RadioGroup{Horizontal: true, Options: []string{i18n.T("profile.anthropic"), i18n.T("profile.openai")}},
		onLimit:     &ui.RadioGroup{Horizontal: true, Options: []string{i18n.T("profile.limit_stop"), i18n.T("profile.limit_wait")}},
		prompt:      a.newTextBox(),
		tokens:      a.newNumber(p.Limits.MaxTokens),
		seconds:     a.newNumber(p.Limits.TimeoutSeconds),
		steps:       a.newNumber(p.Limits.MaxSteps),
	}
	d.message.Secondary = true
	d.backend.Selected = max(slicesIndex(backends, p.Backend), 0)
	d.protocol.Selected = max(slicesIndex(protocols, p.Protocol), 0)
	d.onLimit.Selected = max(slicesIndex(onLimits, p.OnLimit), 0)
	d.target = a.newField(p.Endpoint)
	if p.Backend == settings.BackendProcess {
		d.target.SetText(p.Command)
	}
	d.prompt.Reset(p.SystemPrompt)
	d.prompt.Keys = nil
	current := [5]string{p.Permissions.Read, p.Permissions.Write, p.Permissions.Run, p.Permissions.Network, p.Permissions.Outside}
	for i := range d.permissions {
		d.permissions[i] = &ui.RadioGroup{Horizontal: true, Selected: max(slicesIndex(policies, current[i]), 0),
			Options: []string{i18n.T("profile.deny"), i18n.T("profile.ask"), i18n.T("profile.allow")}}
	}
	d.dialog = &ui.Dialog{Width: 72, Height: 27, Body: d}
	d.dialog.Buttons = []*ui.Button{
		{Label: i18n.T("button.ok"), OnPress: d.ok},
		{Label: i18n.T("button.cancel"), OnPress: d.dialog.Close},
	}
	return d
}

// result reads the widgets as a profile.
func (d *profileDialog) result() (settings.Profile, error) {
	tokens, err := d.tokens.value("limits.max_tokens")
	if err != nil {
		return settings.Profile{}, err
	}
	seconds, err := d.seconds.value("limits.timeout_seconds")
	if err != nil {
		return settings.Profile{}, err
	}
	steps, err := d.steps.value("limits.max_steps")
	if err != nil {
		return settings.Profile{}, err
	}
	p := settings.Profile{
		Name:           d.name.Text(),
		Backend:        backends[d.backend.Selected],
		Protocol:       protocols[d.protocol.Selected],
		OnLimit:        onLimits[d.onLimit.Selected],
		Model:          d.model.Text(),
		CredentialsEnv: d.credentials.Text(),
		SystemPrompt:   d.prompt.Text(),
		Permissions: settings.Permissions{
			Read: policies[d.permissions[0].Selected], Write: policies[d.permissions[1].Selected],
			Run: policies[d.permissions[2].Selected], Network: policies[d.permissions[3].Selected],
			Outside: policies[d.permissions[4].Selected],
		},
		Limits: settings.Limits{MaxTokens: tokens, TimeoutSeconds: seconds, MaxSteps: steps},
	}
	if p.Backend == settings.BackendHTTP {
		p.Endpoint = d.target.Text()
	} else {
		p.Command = d.target.Text()
	}
	return p, nil
}

func (d *profileDialog) ok() {
	p, err := d.result()
	if err == nil {
		if problems := settings.ValidateProfile(p); len(problems) > 0 {
			err = problems[0]
		}
	}
	if err == nil {
		err = d.onOK(p)
	}
	if err != nil {
		d.message.Text = err.Error()
		return
	}
	d.dialog.Close()
}

// Draw shows the fields of the profile.
func (d *profileDialog) Draw(c ui.Canvas) {
	w, _ := c.Size()
	const labelWidth = 16
	field := max(w-labelWidth, 8)
	row := func(y int, name string, widget ui.Widget, h int) {
		c.Text(0, y, name, c.Base())
		widget.Draw(c.Sub(ui.Rect{X: labelWidth, Y: y, W: field, H: h}))
	}
	row(0, i18n.T("profile.name"), d.name, 1)
	row(1, i18n.T("profile.backend"), d.backend, 1)
	if backends[d.backend.Selected] == settings.BackendHTTP {
		d.protocol.Draw(c.Sub(ui.Rect{X: labelWidth + 22, Y: 1, W: max(field-22, 8), H: 1}))
	}
	row(2, i18n.T("profile.model"), d.model, 1)
	target := i18n.T("profile.endpoint")
	if backends[d.backend.Selected] == settings.BackendProcess {
		target = i18n.T("profile.command")
	}
	row(3, target, d.target, 1)
	row(4, i18n.T("profile.credentials"), d.credentials, 1)
	c.Text(0, 6, i18n.T("profile.prompt"), c.Base())
	d.prompt.Draw(c.Sub(ui.Rect{X: labelWidth, Y: 6, W: field, H: 3}))
	for i, name := range [...]string{
		i18n.T("profile.perm.read"), i18n.T("profile.perm.write"),
		i18n.T("profile.perm.run"), i18n.T("profile.perm.network"), i18n.T("profile.perm.outside"),
	} {
		row(10+i, name, d.permissions[i], 1)
	}
	row(15, i18n.T("profile.on_limit"), d.onLimit, 1)
	y := 16
	c.Text(0, y, i18n.T("profile.limits"), c.Base())
	x := labelWidth
	for _, l := range []struct {
		name string
		n    number
	}{{i18n.T("profile.max_tokens"), d.tokens}, {i18n.T("profile.timeout"), d.seconds}, {i18n.T("profile.steps"), d.steps}} {
		x += c.Text(x, y, l.name+" ", c.Base())
		l.n.Draw(c.Sub(ui.Rect{X: x, Y: y, W: 8, H: 1}))
		x += 10
	}
	d.message.Draw(c.Sub(ui.Rect{Y: y + 2, W: w, H: 2}))
}
