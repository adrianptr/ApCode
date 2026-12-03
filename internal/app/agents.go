package app

import (
	"slices"

	"github.com/aptecstudio/apcode/internal/i18n"
	"github.com/aptecstudio/apcode/internal/settings"
	"github.com/aptecstudio/apcode/internal/ui"
)

// agentsArea draws the panels of the agents of a project side by side, or a
// message when there is none.
type agentsArea struct {
	p *project
}

// Draw shows the panels, each in its own frame.
func (r *agentsArea) Draw(c ui.Canvas) {
	p := r.p
	w, h := c.Size()
	if len(p.agents) == 0 {
		p.agentPanel.text = i18n.T("agents.none", p.app.ui.Keys.Label(cmdNewAgent))
		(&ui.Frame{Title: i18n.T("pane.agents"), Body: p.agentPanel}).Draw(c)
		return
	}
	const gap = 1
	n := len(p.agents)
	each := (w - gap*(n-1)) / n
	x := 0
	for i, g := range p.agents {
		width := each
		if i == n-1 {
			width = w - x
		}
		g.drain()
		(&ui.Frame{Title: g.title(), Body: g}).Draw(c.Sub(ui.Rect{X: x, W: max(width, 0), H: h}))
		x += width + gap
	}
}

// activeAgent returns the agent that the commands of the menu act on: the one
// that has the focus, or else the last one that had it.
func (p *project) activeAgent() *agentPanel {
	focused := p.app.ui.Focused()
	for _, g := range p.agents {
		if focused == ui.Handler(g.input) {
			return g
		}
	}
	if slices.Contains(p.agents, p.lastAgent) {
		return p.lastAgent
	}
	if len(p.agents) > 0 {
		return p.agents[len(p.agents)-1]
	}
	return nil
}

// stopAgents stops every agent of the project.
func (p *project) stopAgents() {
	for _, g := range p.agents {
		g.stop()
	}
}

// startAgent opens the panel of a new agent, and gives it the focus.
func (a *App) startAgent(p *project, profile settings.Profile) {
	g := a.newAgentPanel(p, profile)
	g.start()
	p.agents = append(p.agents, g)
	p.lastAgent = g
	p.agentsPane.Hidden = false
	a.ui.Focus(g.input)
}

// newAgent starts an agent from the default profile, or lets the user choose a
// profile, or opens the settings when there is none.
func (a *App) newAgent() {
	p := a.current()
	if p == nil {
		return
	}
	profiles := a.config.Agents.Profiles
	switch {
	case len(profiles) == 0:
		a.settingsDialog(5)
	case len(profiles) == 1:
		a.startAgent(p, profiles[0])
	default:
		if def, ok := a.config.Agents.Profile(a.config.Agents.Default); ok {
			a.startAgent(p, def)
			return
		}
		a.ui.ContextMenu(4, 2, a.newAgentItems())
	}
}

// newAgentItems lists a menu item for each profile.
func (a *App) newAgentItems() []ui.MenuItem {
	var items []ui.MenuItem
	for _, profile := range a.config.Agents.Profiles {
		items = append(items, ui.MenuItem{
			Label: i18n.T("agents.new_item", profile.Name),
			Run: func() {
				if p := a.current(); p != nil {
					a.startAgent(p, profile)
				}
			},
		})
	}
	return items
}

// closeAgent stops the agent of a panel and removes the panel, after asking
// when the agent is answering.
func (a *App) closeAgent(p *project, g *agentPanel) {
	remove := func() {
		g.stop()
		i := slices.Index(p.agents, g)
		if i < 0 {
			return
		}
		p.agents = slices.Delete(p.agents, i, i+1)
		if p.lastAgent == g {
			p.lastAgent = nil
		}
		// The focus goes to the next panel, or to the empty section.
		switch {
		case len(p.agents) == 0:
			a.ui.Focus(p.agentPanel)
		default:
			a.ui.Focus(p.agents[min(i, len(p.agents)-1)].input)
		}
	}
	if g.status != agentWorking {
		remove()
		return
	}
	a.confirm(i18n.T("agents.close_title"), i18n.T("agents.close_text", g.profile.Name), i18n.T("button.close"), true, remove)
}

// agentItems lists the entries of the Agents menu.
func (a *App) agentItems() []ui.MenuItem {
	noProject := func() bool { return a.current() == nil }
	noAgent := func() bool {
		p := a.current()
		return p == nil || p.activeAgent() == nil
	}
	notWorking := func() bool {
		p := a.current()
		if p == nil {
			return true
		}
		g := p.activeAgent()
		return g == nil || g.status != agentWorking
	}
	act := func(run func(*project, *agentPanel)) func() {
		return func() {
			if p := a.current(); p != nil {
				if g := p.activeAgent(); g != nil {
					run(p, g)
				}
			}
		}
	}
	var items []ui.MenuItem
	profiles := a.config.Agents.Profiles
	for _, profile := range profiles {
		items = append(items, ui.MenuItem{
			Label: i18n.T("agents.new_item", profile.Name), Disabled: noProject,
			Run: func() {
				if p := a.current(); p != nil {
					a.startAgent(p, profile)
				}
			},
		})
	}
	if len(profiles) == 0 {
		items = append(items, ui.MenuItem{Label: i18n.T("agents.new"), Command: cmdNewAgent, Disabled: noProject, Run: a.newAgent})
	}
	return append(items,
		ui.MenuItem{Separator: true},
		ui.MenuItem{Label: i18n.T("agents.cancel"), Disabled: notWorking, Run: act(func(_ *project, g *agentPanel) { g.cancel() })},
		ui.MenuItem{Label: i18n.T("agents.restart"), Disabled: noAgent, Run: act(func(_ *project, g *agentPanel) { g.restart() })},
		ui.MenuItem{Label: i18n.T("agents.close"), Disabled: noAgent, Run: act(func(p *project, g *agentPanel) { a.closeAgent(p, g) })},
	)
}
