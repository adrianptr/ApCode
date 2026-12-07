package app

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/adrianptr/apcode/internal/bridge"
	"github.com/adrianptr/apcode/internal/cli"
	"github.com/adrianptr/apcode/internal/i18n"
	"github.com/adrianptr/apcode/internal/pty"
	"github.com/adrianptr/apcode/internal/ui"
)

// agentState says whether an agent can take a message of another one. Only
// what the agent signals is trusted.
type agentState int

const (
	agentUnknown agentState = iota // The agent never said what it does.
	agentReady                     // It finished its turn and waits for a prompt.
	agentWorking                   // It is working, or asks a question.
	agentTouched                   // The user typed after it finished.
)

// cliAgent is what a terminal that runs a command line agent knows about it.
type cliAgent struct {
	name    string // The name in the project, which the agents use.
	spec    string // The name of the agent in the menu, kept in the session.
	token   string // Tells the requests of this agent from the others.
	state   agentState
	queue   []agentMessage
	draft   bool // Whether the user typed since the last enter.
	chain   int  // Messages typed since the user last typed here.
	asking  bool // Whether a window asks to deliver a message.
	later   bool // Whether the user put the delivery off.
	resumed bool // Whether it was asked to resume a conversation.
	started time.Time
}

// agentSpec is an agent that can be started.
type agentSpec struct {
	name    string
	command string // The command line.
}

// agentSpecs lists the agents that can be started: the known ones that are
// installed, and the commands of the user.
func (a *App) agentSpecs() []agentSpec {
	var specs []agentSpec
	for _, t := range cli.Known {
		if _, err := a.lookPath(t.Program); err == nil {
			specs = append(specs, agentSpec{t.Name, t.Program})
		}
	}
	for _, c := range a.config.Agents.Commands {
		specs = append(specs, agentSpec{c.Name, c.Command})
	}
	return specs
}

func (a *App) agentSpec(name string) (agentSpec, bool) {
	specs := a.agentSpecs()
	i := slices.IndexFunc(specs, func(s agentSpec) bool { return s.name == name })
	if i < 0 {
		return agentSpec{}, false
	}
	return specs[i], true
}

// kind returns the known agent that a command runs, or an empty text.
func (s agentSpec) kind() string {
	if fields := pty.SplitCommand(s.command); len(fields) > 0 {
		return cli.Kind(fields[0])
	}
	return ""
}

// agentsArea draws the agents of a project side by side, or a message when
// there is no panel at all.
type agentsArea struct {
	p *project
}

// Draw shows the agents, each in its own frame.
func (r *agentsArea) Draw(c ui.Canvas) {
	p := r.p
	if len(p.panels) == 0 {
		p.placeholder.text = i18n.T("agents.none", p.app.ui.Keys.Label(cmdNewAgent), p.app.ui.Keys.Label(cmdNewTerminal))
		(&ui.Frame{Title: i18n.T("pane.agents"), Body: p.placeholder}).Draw(c)
		return
	}
	drawPanels(c, p.agents)
}

// terminalsArea draws the terminals of a project side by side, in a row of the
// full width of the window.
type terminalsArea struct {
	p *project
}

// Draw shows the terminals, each in its own frame.
func (r *terminalsArea) Draw(c ui.Canvas) {
	drawPanels(c, r.p.terminals)
}

// drawPanels draws panels side by side, each in its own frame.
func drawPanels(c ui.Canvas, panels []*terminalPanel) {
	w, h := c.Size()
	const gap = 1
	n := len(panels)
	if n == 0 {
		return
	}
	each := (w - gap*(n-1)) / n
	x := 0
	for i, g := range panels {
		width := each
		if i == n-1 {
			width = w - x
		}
		g.drain()
		(&ui.Frame{Title: g.panelTitle(), Body: g}).Draw(c.Sub(ui.Rect{X: x, W: max(width, 0), H: h}))
		x += width + gap
	}
}

// arrange shows the rows of the bottom area that have something to show: the
// agents above, the terminals below. Hiding the area hides both.
func (p *project) arrange() {
	p.agentsPane.Hidden = p.hideBottom || (len(p.agents) == 0 && len(p.terminals) > 0)
	p.terminalsPane.Hidden = p.hideBottom || len(p.terminals) == 0
}

// removePanel takes a panel out of the row, and moves the focus to a neighbor
// or to the empty section.
func (p *project) removePanel(g *terminalPanel) {
	i := slices.Index(p.panels, g)
	if i < 0 {
		return
	}
	p.panels = slices.Delete(p.panels, i, i+1)
	p.arrange()
	if len(p.panels) == 0 {
		p.app.ui.Focus(p.placeholder)
		return
	}
	p.app.ui.Focus(p.panels[min(i, len(p.panels)-1)])
}

// stopPanels stops the programs of all the panels of the bottom row.
func (p *project) stopPanels() {
	for _, g := range p.panels {
		g.stop()
	}
}

// activeAgent returns the agent that the commands of the menu act on: the one
// that has the focus, or else the last one that had it.
func (p *project) activeAgent() *terminalPanel {
	focused := p.app.ui.Focused()
	for _, g := range p.agents {
		if focused == ui.Handler(g) {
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

// freeName returns the name of a new agent, numbered when another one of the
// project has it.
func (p *project) freeName(base string) string {
	name := base
	for n := 2; slices.ContainsFunc(p.agents, func(g *terminalPanel) bool { return g.agent.name == name }); n++ {
		name = fmt.Sprintf("%s %d", base, n)
	}
	return name
}

// bridge returns the server that the programs of the agents talk to, starting
// it the first time.
func (a *App) bridge() (*bridge.Server, error) {
	if a.server == nil {
		server, err := bridge.Listen(a.request)
		if err != nil {
			return nil, err
		}
		a.server = server
	}
	return a.server, nil
}

// launchAgent runs the command of an agent in a pseudo terminal. The panel is
// not added to the project.
func (a *App) launchAgent(p *project, spec agentSpec, name string, resume bool) (*terminalPanel, error) {
	fields := pty.SplitCommand(spec.command)
	if len(fields) == 0 {
		return nil, errors.New(i18n.T("settings.error.required", "command"))
	}
	program, err := a.lookPath(fields[0])
	if err != nil {
		return nil, err
	}
	server, err := a.bridge()
	if err != nil {
		return nil, err
	}
	self, err := os.Executable()
	if err != nil {
		return nil, err
	}
	random := make([]byte, 16)
	rand.Read(random)
	token := hex.EncodeToString(random)
	launch, err := cli.Prepare(cli.Options{
		Program: program, Args: fields[1:], Dir: filepath.Join(server.Dir, token),
		Self: self, Socket: server.Socket, Token: token, Resume: resume,
	})
	if err != nil {
		return nil, err
	}
	g, err := a.spawn(p, pty.Options{Command: program, Args: launch.Args, Dir: p.root, Env: append(os.Environ(), launch.Env...)})
	if err != nil {
		return nil, err
	}
	g.agent = &cliAgent{name: name, spec: spec.name, token: token, resumed: resume && spec.kind() != "", started: time.Now()}
	go g.read()
	return g, nil
}

// addAgent starts an agent and adds its panel to the project.
func (a *App) addAgent(p *project, spec agentSpec, resume bool) (*terminalPanel, error) {
	g, err := a.launchAgent(p, spec, p.freeName(spec.name), resume)
	if err != nil {
		return nil, err
	}
	p.agents = append(p.agents, g)
	p.panels = append(p.panels, g)
	p.lastAgent = g
	return g, nil
}

// startAgent opens the panel of a new agent, and gives it the focus.
func (a *App) startAgent(p *project, spec agentSpec) {
	g, err := a.addAgent(p, spec, false)
	if err != nil {
		a.report(err)
		return
	}
	p.hideBottom = false
	p.arrange()
	a.ui.Focus(g)
}

// restartAgent replaces the program of a panel with a new one. It resumes the
// conversation when no other agent of the project runs the same program,
// because the program resumes the last one of the folder.
func (a *App) restartAgent(p *project, g *terminalPanel, resume bool) {
	spec, ok := a.agentSpec(g.agent.spec)
	if !ok {
		a.report(errors.New(i18n.T("agents.gone", g.agent.spec)))
		return
	}
	if resume {
		resume = !slices.ContainsFunc(p.agents, func(o *terminalPanel) bool {
			other, ok := a.agentSpec(o.agent.spec)
			return o != g && ok && other.kind() == spec.kind()
		})
	}
	next, err := a.launchAgent(p, spec, g.agent.name, resume)
	if err != nil {
		a.report(err)
		return
	}
	next.agent.queue = g.agent.queue
	focused := a.ui.Focused() == ui.Handler(g)
	g.stop()
	if i := slices.Index(p.agents, g); i >= 0 {
		p.agents[i] = next
	}
	if i := slices.Index(p.panels, g); i >= 0 {
		p.panels[i] = next
	}
	if p.lastAgent == g {
		p.lastAgent = next
	}
	if focused {
		a.ui.Focus(next)
	}
}

// newAgent starts the default agent, or lets the user choose one, or says that
// there is none.
func (a *App) newAgent() {
	p := a.current()
	if p == nil {
		return
	}
	specs := a.agentSpecs()
	switch {
	case len(specs) == 0:
		a.ui.Message(i18n.T("agents.not_found_title"), i18n.T("agents.not_found"),
			&ui.Button{Label: i18n.T("button.ok")},
			&ui.Button{Label: i18n.T("menu.settings"), OnPress: func() { a.settingsDialog(6) }})
	case len(specs) == 1:
		a.startAgent(p, specs[0])
	default:
		if def, ok := a.agentSpec(a.config.Agents.Default); ok {
			a.startAgent(p, def)
			return
		}
		a.ui.ContextMenu(4, 2, a.newAgentItems(specs))
	}
}

// newAgentItems lists a menu item for each agent that can be started.
func (a *App) newAgentItems(specs []agentSpec) []ui.MenuItem {
	var items []ui.MenuItem
	for _, spec := range specs {
		items = append(items, ui.MenuItem{
			Label:    i18n.T("agents.new_item", spec.name),
			Disabled: func() bool { return a.current() == nil },
			Run: func() {
				if p := a.current(); p != nil {
					a.startAgent(p, spec)
				}
			},
		})
	}
	return items
}

// closeAgent stops the agent of a panel and removes the panel, after asking
// when it is still running.
func (a *App) closeAgent(p *project, g *terminalPanel) {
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
		p.removePanel(g)
	}
	if g.exited {
		remove()
		return
	}
	a.confirm(i18n.T("agents.close_title"), i18n.T("agents.close_text", strings.TrimSpace(g.agent.name)), i18n.T("button.close"), true, remove)
}

// agentItems lists the entries of the Agents menu.
func (a *App) agentItems() []ui.MenuItem {
	active := func() *terminalPanel {
		if p := a.current(); p != nil {
			return p.activeAgent()
		}
		return nil
	}
	noAgent := func() bool { return active() == nil }
	act := func(run func(*project, *terminalPanel)) func() {
		return func() {
			if g := active(); g != nil {
				run(a.current(), g)
			}
		}
	}
	items := a.newAgentItems(a.agentSpecs())
	if len(items) == 0 {
		items = []ui.MenuItem{{Label: i18n.T("agents.new"), Command: cmdNewAgent, Run: a.newAgent}}
	}
	return append(items,
		ui.MenuItem{Separator: true},
		ui.MenuItem{
			Label:    i18n.T("agents.deliver"),
			Disabled: func() bool { g := active(); return g == nil || g.exited || len(g.agent.queue) == 0 },
			Run:      act(func(_ *project, g *terminalPanel) { a.askDelivery(g) }),
		},
		ui.MenuItem{Label: i18n.T("agents.restart"), Disabled: noAgent, Run: act(func(p *project, g *terminalPanel) { a.restartAgent(p, g, true) })},
		ui.MenuItem{Label: i18n.T("agents.close"), Disabled: noAgent, Run: act(func(p *project, g *terminalPanel) { a.closeAgent(p, g) })},
	)
}
