package app

import (
	"fmt"
	"slices"

	"github.com/aptecstudio/apcode/internal/history"
	"github.com/aptecstudio/apcode/internal/i18n"
	"github.com/aptecstudio/apcode/internal/state"
	"github.com/aptecstudio/apcode/internal/ui"
)

// reopenConversation opens a saved conversation in a new panel, which starts
// its agent with the first message.
func (a *App) reopenConversation(p *project, e history.Entry) {
	profile, ok := a.config.Agents.Profile(e.Profile)
	if !ok {
		a.ui.Message(i18n.T("history.title"), i18n.T("history.no_profile", e.Profile))
		return
	}
	for _, g := range p.agents {
		if g.log.ID() == e.ID {
			a.ui.Focus(g.input)
			return
		}
	}
	before := len(p.agents)
	p.reopenAgents([]state.AgentRef{{Profile: profile.Name, Conversation: e.ID}})
	if len(p.agents) == before {
		return
	}
	p.hideBottom = false
	p.arrange()
	a.ui.Focus(p.agents[len(p.agents)-1].input)
}

// historyDialog lists the saved conversations of a project that are not open,
// to open again or to delete.
func (a *App) historyDialog(p *project) {
	list := &ui.List{}
	var entries []history.Entry
	load := func() {
		all, err := p.history.List()
		if err != nil {
			a.report(err)
		}
		entries = entries[:0]
		list.Items = list.Items[:0]
		for _, e := range all {
			if slices.ContainsFunc(p.agents, func(g *agentPanel) bool { return g.log.ID() == e.ID }) {
				continue
			}
			entries = append(entries, e)
			list.Items = append(list.Items, fmt.Sprintf("%s  %s  %s", e.Updated.Local().Format("2006-01-02 15:04"), e.Profile, e.First))
		}
		list.Select(list.Selected)
	}
	load()

	selected := func() (history.Entry, bool) {
		i := list.Selected
		if i < 0 || i >= len(entries) {
			return history.Entry{}, false
		}
		return entries[i], true
	}
	var d *ui.Dialog
	open := func() {
		if e, ok := selected(); ok {
			d.Close()
			a.reopenConversation(p, e)
		}
	}
	list.OnActivate = func(int) { open() }
	empty := &ui.Label{Text: i18n.T("history.none"), Secondary: true}
	d = &ui.Dialog{
		Title: i18n.T("history.title"), Width: 90, Height: 20,
		Body: bodyFunc(func(c ui.Canvas) {
			if len(entries) == 0 {
				empty.Draw(c)
				return
			}
			(&ui.Frame{Body: list}).Draw(c)
		}),
	}
	d.Buttons = []*ui.Button{
		{Label: i18n.T("history.open"), OnPress: open},
		{Label: i18n.T("button.delete"), OnPress: func() {
			e, ok := selected()
			if !ok {
				return
			}
			// A button closes the dialog, so it is opened again after the question.
			d.Close()
			reopen := func() {
				load()
				a.ui.Open(d)
				a.ui.Focus(list)
			}
			a.confirm(i18n.T("history.title"), i18n.T("history.delete_text", e.First), i18n.T("button.delete"), true, func() {
				if err := p.history.Delete(e.ID); err != nil {
					a.report(err)
				}
				reopen()
			})
		}},
		{Label: i18n.T("button.close"), OnPress: d.Close},
	}
	a.ui.Open(d)
	a.ui.Focus(list)
}

// bodyFunc makes a widget of a function.
type bodyFunc func(ui.Canvas)

func (f bodyFunc) Draw(c ui.Canvas) { f(c) }
