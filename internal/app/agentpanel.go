package app

import (
	"fmt"
	"slices"
	"strings"

	"github.com/aptecstudio/apcode/internal/activity"
	"github.com/aptecstudio/apcode/internal/agent"
	"github.com/aptecstudio/apcode/internal/editor"
	"github.com/aptecstudio/apcode/internal/history"
	"github.com/aptecstudio/apcode/internal/i18n"
	"github.com/aptecstudio/apcode/internal/input"
	"github.com/aptecstudio/apcode/internal/settings"
	"github.com/aptecstudio/apcode/internal/ui"
)

// agentStatus says what an agent is doing.
type agentStatus int

const (
	agentReady   agentStatus = iota // Waiting for a message.
	agentWorking                    // Answering.
	agentStopped                    // Not running.
	agentIdle                       // Opened again with its conversation, and not started.
)

// agentPanel is the panel of one agent: its conversation, and the box where
// the user writes the next message. The agent runs in the background, and tells
// what it does with events.
type agentPanel struct {
	p       *project
	profile settings.Profile
	agent   agent.Agent // Nil when the agent could not start or has stopped.
	conv    agent.Conversation
	input   *editor.Editor
	view    *transcript
	status  agentStatus
	turn    int  // The number of the last message sent.
	closing bool // Whether the panel is being closed, so that the end of the agent is expected.
	height  int  // The rows of the conversation, as last drawn.
	calls   int  // The tool calls so far, to number the ones of a new agent.
	// eventBase is the number of the calls before the current agent, so that the
	// calls of its events do not meet those of an agent that ran before.
	eventBase int
	log       *history.Log // Where the conversation is kept.
	saved     int          // How many messages are in the file.
	lazy      bool         // Whether the agent starts with the first message.
	// pendingText is a message that waits for the agent to start, and pendingBox
	// says that it came from the box, which keeps it until then.
	pendingText string
	pendingBox  bool
	logged      map[int]bool // The calls of the agent that are in the activity log.
}

func (a *App) newAgentPanel(p *project, profile settings.Profile) *agentPanel {
	g := &agentPanel{p: p, profile: profile, input: a.newTextBox(), log: p.history.New(profile.Name)}
	g.view = &transcript{g: g}
	g.input.Keys = []ui.Hint{{Key: "enter", Text: "send"}, {Key: "alt+enter", Text: "new line"}}
	g.input.Submit = func(bool) { g.send() }
	// The panel takes the keys that scroll, cancel and close before the box.
	g.input.Before = g.HandleKey
	return g
}

// start runs the agent of the profile. When it cannot, the panel says why, and
// the agent can be started again with Restart.
func (g *agentPanel) start() {
	a := g.p.app
	key, ok := a.keyFor(g.profile)
	if ok {
		g.launch(key)
		return
	}
	// The key is asked for in a window, and the agent starts when it is given.
	g.agent, g.status = nil, agentStopped
	g.conv.Add(agent.Note, i18n.T("key.needed", g.profile.Name, g.profile.CredentialsEnv))
	a.askKey(g.profile, func(key string, ok bool) {
		if ok && g.agent == nil && !g.closing && slices.Contains(g.p.agents, g) {
			g.launch(key)
			return
		}
		g.pendingText = ""
	})
}

// launch starts the agent with its key.
func (g *agentPanel) launch(key string) {
	g.eventBase = g.calls
	set, err := g.newToolSet()
	var ag agent.Agent
	if err == nil {
		env := agent.Env{Tools: set, Root: g.p.root, Key: key, HideEnv: g.p.app.otherKeyVariables(g.profile)}
		for _, m := range g.conv.Messages() {
			if m.Role == agent.User || m.Role == agent.Assistant {
				env.History = append(env.History, m)
			}
		}
		ag, err = agent.New(g.profile, env)
	}
	if err != nil {
		g.agent, g.status, g.pendingText = nil, agentStopped, ""
		g.conv.Add(agent.Note, err.Error())
		g.record(false)
		return
	}
	g.agent, g.status = ag, agentReady
	g.pump(ag)
	g.p.record(g.profile.Name, activity.Agent, i18n.T("activity.started"))
	// A message that waited for the agent to start goes now.
	if text := g.pendingText; text != "" {
		g.pendingText = ""
		g.submit(text, g.pendingBox)
	}
}

// pump hands the events of an agent to the interface. The tests have no loop
// to post to, so there the events are taken when the panel is drawn.
func (g *agentPanel) pump(ag agent.Agent) {
	a := g.p.app
	if a.inline {
		return
	}
	go func() {
		for ev := range ag.Events() {
			a.ui.Post(func() {
				if g.agent == ag {
					g.handle(ev)
				}
			})
		}
		a.ui.Post(func() {
			if g.agent == ag {
				g.ended()
			}
		})
	}()
}

// drain takes the events that are waiting, when there is no loop to post them.
func (g *agentPanel) drain() {
	if !g.p.app.inline {
		return
	}
	for g.agent != nil {
		select {
		case ev, ok := <-g.agent.Events():
			if !ok {
				g.ended()
				return
			}
			g.handle(ev)
		default:
			return
		}
	}
}

// handle shows an event of the agent. The events of a turn that was cancelled
// arrive late, and are left out.
func (g *agentPanel) handle(ev agent.Event) {
	if ev.Kind != agent.Info && ev.Turn != g.turn {
		return
	}
	switch ev.Kind {
	case agent.Text:
		g.conv.Append(ev.Text)
	case agent.Done:
		g.conv.Close()
		g.status = agentReady
	case agent.Error:
		text := ev.Text
		if ev.Err != nil {
			text = ev.Err.Error()
		}
		g.conv.Add(agent.Note, text)
		g.status = agentReady
	case agent.Info:
		g.conv.Add(agent.Note, ev.Text)
	case agent.Activity:
		call := g.eventBase + ev.Call
		g.calls = max(g.calls, call)
		g.conv.Activity(call, ev.Title, ev.Text, ev.State)
		if ev.State != agent.ToolRunning && !g.logged[call] {
			if g.logged == nil {
				g.logged = map[int]bool{}
			}
			g.logged[call] = true
			g.p.record(g.profile.Name, activity.Tool, toolDetail(ev.Title, ev.Text, ev.State))
		}
	}
	g.record(false)
}

// ended handles an agent that stopped by itself.
func (g *agentPanel) ended() {
	if g.closing || g.status == agentStopped {
		return
	}
	g.agent, g.status = nil, agentStopped
	g.conv.Add(agent.Note, i18n.T("agents.stopped_note"))
	g.record(false)
}

// send gives the message in the box to the agent.
func (g *agentPanel) send() {
	g.submit(strings.TrimSpace(g.input.Text()), true)
}

// submit gives a message to the agent. A message from the box empties it when it
// is sent; one from another agent does not touch the box. It reports whether
// the message went, or is waiting for the agent to start.
func (g *agentPanel) submit(text string, fromBox bool) bool {
	switch {
	case text == "":
		return false
	case g.lazy:
		// The agent starts now, and the message goes when it is ready.
		g.lazy, g.pendingText, g.pendingBox = false, text, fromBox
		g.start()
		return true
	case g.agent == nil:
		g.conv.Add(agent.Note, i18n.T("agents.not_running"))
		return false
	case g.status == agentWorking:
		g.conv.Add(agent.Note, i18n.T("agents.busy"))
		return false
	}
	g.turn++
	g.conv.Add(agent.User, text)
	g.record(false)
	if err := g.agent.Send(g.turn, text); err != nil {
		g.conv.Add(agent.Note, err.Error())
		return false
	}
	if fromBox {
		g.input.Reset("")
	}
	g.status = agentWorking
	g.view.scroll = 0
	return true
}

// cancel stops the answer in progress. What the agent still sends for it is
// left out.
func (g *agentPanel) cancel() {
	if g.agent == nil || g.status != agentWorking {
		return
	}
	g.agent.Cancel()
	g.turn++
	g.conv.Close()
	g.conv.Add(agent.Note, i18n.T("agents.cancelled"))
	g.status = agentReady
	g.record(false)
}

// stop ends the agent.
func (g *agentPanel) stop() {
	g.closing = true
	if g.agent != nil {
		g.agent.Stop()
		g.p.record(g.profile.Name, activity.Agent, i18n.T("activity.stopped"))
	}
	g.agent = nil
	g.record(true)
}

// restart stops the agent and starts it again, keeping the conversation.
func (g *agentPanel) restart() {
	g.stop()
	g.closing = false
	g.lazy, g.pendingText = false, ""
	g.turn++
	g.conv.Close()
	g.start()
	if g.agent != nil {
		g.conv.Add(agent.Note, i18n.T("agents.restarted"))
	}
}

// toolDetail says in a line what a tool call did, for the activity log.
func toolDetail(title, text string, state int) string {
	if state == agent.ToolFailed && text != "" {
		return title + ": " + text
	}
	return title
}

// record keeps in the file the messages that are settled: a complete answer, a
// note, a block of a tool that ended. An answer that is arriving, or a tool that
// runs, holds back what comes after it. With force, everything is kept, as when
// the panel closes.
func (g *agentPanel) record(force bool) {
	msgs := g.conv.Messages()
	for g.saved < len(msgs) {
		m := msgs[g.saved]
		if !force {
			arriving := m.Role == agent.Assistant && g.saved == len(msgs)-1 && g.conv.Writing()
			if arriving || m.Role == agent.Tool && m.State == agent.ToolRunning {
				return
			}
		}
		if m.Role == agent.Tool && m.State == agent.ToolRunning {
			m.State = agent.ToolFailed
		}
		if err := g.log.Append(m); err != nil {
			// The conversation goes on, and the user hears of it once.
			g.saved = len(msgs)
			g.p.app.report(err)
			return
		}
		g.saved++
	}
}

// statusWord names what the agent is doing.
func (g *agentPanel) statusWord() string {
	switch g.status {
	case agentWorking:
		return i18n.T("agents.status.working")
	case agentStopped:
		return i18n.T("agents.status.stopped")
	case agentIdle:
		return i18n.T("agents.status.idle")
	}
	return i18n.T("agents.status.ready")
}

// panelTitle is the title of the frame of the panel.
func (g *agentPanel) panelTitle() string {
	return fmt.Sprintf("%s (%s)", g.profile.Name, g.statusWord())
}

// focusTarget is the box where the message is written.
func (g *agentPanel) focusTarget() ui.Handler {
	return g.input
}

// Draw shows the conversation above the box of the message.
func (g *agentPanel) Draw(c ui.Canvas) {
	g.drain()
	w, h := c.Size()
	if h < 3 || w < 4 {
		return
	}
	rows := min(3, h-2)
	view := h - rows - 1
	g.height = view
	c = c.WithScope(g)
	g.view.Draw(c.Sub(ui.Rect{W: w, H: view}))
	c.Text(0, view, strings.Repeat("─", w), c.Theme().Dim)
	g.input.Placeholder = i18n.T("agents.message")
	g.input.Draw(c.Sub(ui.Rect{Y: view + 1, W: w, H: rows}))
	if c.Focused(g.input) {
		g.p.lastAgent = g
	}
}

// HandleKey cancels with escape, closes with ctrl+w, and scrolls the
// conversation with the page keys, and with the arrows while the box is empty.
func (g *agentPanel) HandleKey(k input.Key) bool {
	switch {
	case k == input.Key{Code: input.KeyEscape}:
		if g.status != agentWorking {
			return false
		}
		g.cancel()
	case k == input.Key{Code: input.KeyRune, Rune: 'w', Mod: input.Ctrl}:
		g.p.app.closeAgent(g.p, g)
	case k.Mod == 0 && k.Code == input.KeyPageUp:
		g.view.scrollBy(max(g.height-1, 1))
	case k.Mod == 0 && k.Code == input.KeyPageDown:
		g.view.scrollBy(-max(g.height-1, 1))
	case k.Mod == 0 && k.Code == input.KeyUp && g.input.Text() == "":
		g.view.scrollBy(1)
	case k.Mod == 0 && k.Code == input.KeyDown && g.input.Text() == "":
		g.view.scrollBy(-1)
	default:
		return false
	}
	return true
}

// Hints describes the keys of the panel.
func (g *agentPanel) Hints() []ui.Hint {
	return []ui.Hint{{Key: "esc", Text: "cancel"}, {Key: "ctrl+w", Text: "close"}, {Key: "pgup/pgdn", Text: "scroll"}}
}

// transcript shows the messages of a conversation, wrapped to its width, with
// the newest at the bottom.
type transcript struct {
	g      *agentPanel
	scroll int // The rows between the bottom of the conversation and what is shown.

	lines    []transcriptLine
	width    int
	revision int
	name     string
}

type lineKind int

const (
	labelLine lineKind = iota
	textLine
	noteLine
	addedLine
	removedLine
)

type transcriptLine struct {
	text string
	kind lineKind
}

// layout wraps the conversation to a width, and keeps the result until the
// conversation or the width changes.
func (t *transcript) layout(width int) []transcriptLine {
	conv := &t.g.conv
	if t.lines != nil && t.width == width && t.revision == conv.Revision() && t.name == t.g.profile.Name {
		return t.lines
	}
	t.lines = t.lines[:0]
	for i, m := range conv.Messages() {
		if i > 0 {
			t.lines = append(t.lines, transcriptLine{})
		}
		if m.Role == agent.Tool {
			t.lines = append(t.lines, toolLines(m, width)...)
			continue
		}
		kind, label := textLine, t.g.profile.Name
		switch m.Role {
		case agent.User:
			label = i18n.T("agents.you")
		case agent.Note:
			kind, label = noteLine, i18n.T("agents.note")
		}
		t.lines = append(t.lines, transcriptLine{label, labelLine})
		for _, line := range ui.Wrap(m.Text, max(width-2, 1)) {
			t.lines = append(t.lines, transcriptLine{"  " + line, kind})
		}
	}
	if t.lines == nil {
		t.lines = []transcriptLine{}
	}
	t.width, t.revision, t.name = width, conv.Revision(), t.g.profile.Name
	return t.lines
}

// toolBody is the most rows that the block of a tool shows: the last ones.
const toolBody = 12

// toolLines draws the block of a tool: what it does, how it is going, and the
// end of its text. A change is shown with its added and removed lines in color.
func toolLines(m agent.Message, width int) []transcriptLine {
	state := i18n.T("agents.status.call_running")
	switch m.State {
	case agent.ToolDone:
		state = i18n.T("agents.status.call_done")
	case agent.ToolFailed:
		state = i18n.T("agents.status.call_failed")
	}
	title := ui.Ellipsis(m.Title, max(width-len(state)-4, 1))
	lines := []transcriptLine{{title + " (" + state + ")", labelLine}}
	coloured := false
	for _, prefix := range []string{"edit ", "write ", "delete "} {
		coloured = coloured || strings.HasPrefix(m.Title, prefix)
	}
	var body []transcriptLine
	for _, row := range strings.Split(strings.TrimRight(m.Text, "\n"), "\n") {
		if m.Text == "" {
			break
		}
		kind := noteLine
		switch {
		case coloured && strings.HasPrefix(row, "+"):
			kind = addedLine
		case coloured && strings.HasPrefix(row, "-"):
			kind = removedLine
		}
		for _, part := range ui.Wrap(row, max(width-2, 1)) {
			body = append(body, transcriptLine{"  " + part, kind})
		}
	}
	if len(body) > toolBody {
		body = append([]transcriptLine{{"  ...", noteLine}}, body[len(body)-toolBody:]...)
	}
	return append(lines, body...)
}

// scrollBy moves the view up by a number of rows, or down when it is negative.
func (t *transcript) scrollBy(rows int) {
	t.scroll = max(t.scroll+rows, 0)
}

// Draw shows the rows at the bottom, or those that were scrolled to.
func (t *transcript) Draw(c ui.Canvas) {
	c.Clickable(t)
	w, h := c.Size()
	lines := t.layout(w)
	t.scroll = min(t.scroll, max(len(lines)-h, 0))
	first := max(len(lines)-h-t.scroll, 0)
	th := c.Theme()
	for y := 0; y < h && first+y < len(lines); y++ {
		line := lines[first+y]
		style := c.Base()
		switch line.kind {
		case labelLine:
			style = th.Bright
		case noteLine:
			style = th.Dim
		case addedLine:
			style = th.Added
		case removedLine:
			style = th.Removed
		}
		c.Text(0, y, line.text, style)
	}
}

// Handle scrolls with the wheel of the mouse.
func (t *transcript) Handle(ev input.Event) bool {
	m, ok := ev.(input.Mouse)
	if !ok {
		return false
	}
	switch m.Button {
	case input.WheelUp:
		t.scrollBy(3)
	case input.WheelDown:
		t.scrollBy(-3)
	default:
		return false
	}
	return true
}
