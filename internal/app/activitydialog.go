package app

import (
	"fmt"

	"github.com/aptecstudio/apcode/internal/i18n"
	"github.com/aptecstudio/apcode/internal/ui"
)

// activityShown is how many events the window shows.
const activityShown = 500

// activityDialog shows the log of what the agents of a project did, the newest
// event first.
func (a *App) activityDialog(p *project) {
	events, err := p.log.Recent(activityShown)
	if err != nil {
		a.report(err)
	}
	list := &ui.List{}
	for _, e := range events {
		list.Items = append(list.Items, fmt.Sprintf("%s  %-10s %-10s %s",
			e.Time.Local().Format("01-02 15:04:05"), ui.Ellipsis(e.Agent, 10), e.Kind, e.Detail))
	}
	empty := &ui.Label{Text: i18n.T("activity.none"), Secondary: true}
	d := &ui.Dialog{
		Title: i18n.T("activity.title"), Width: 100, Height: 24,
		Body: bodyFunc(func(c ui.Canvas) {
			if len(events) == 0 {
				empty.Draw(c)
				return
			}
			(&ui.Frame{Body: list}).Draw(c)
		}),
	}
	d.Buttons = []*ui.Button{{Label: i18n.T("button.close"), OnPress: d.Close}}
	a.ui.Open(d)
	a.ui.Focus(list)
}

// sendToAgent writes a message of the user to another agent of the project: it
// asks which agent when there are several, then what to say.
func (a *App) sendToAgent(p *project) {
	from := p.activeAgent()
	var items []ui.MenuItem
	add := func(name string, target *agentPanel) {
		items = append(items, ui.MenuItem{Label: i18n.T("agents.send_item", name), Run: func() { a.promptForAgent(p, name, target) }})
	}
	for _, g := range p.agents {
		if g != from {
			add(g.profile.Name, g)
		}
	}
	if len(items) == 0 {
		a.ui.Message(i18n.T("agents.send_title"), i18n.T("agents.send_none"))
		return
	}
	a.ui.ContextMenu(4, 2, items)
}

func (a *App) promptForAgent(p *project, name string, target *agentPanel) {
	a.prompt(i18n.T("agents.send_title"), i18n.T("agents.send_label", name), "", func(text string) error {
		if target.status == agentWorking {
			return fmt.Errorf("%s", i18n.T("agents.handoff_busy", name))
		}
		target.submit(text, false)
		return nil
	})
}
