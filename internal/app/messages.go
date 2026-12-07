package app

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/adrianptr/apcode/internal/bridge"
	"github.com/adrianptr/apcode/internal/i18n"
	"github.com/adrianptr/apcode/internal/notes"
	"github.com/adrianptr/apcode/internal/ui"
	"github.com/adrianptr/apcode/internal/vt"
)

// agentMessage is a message of an agent that waits to be typed for another one.
type agentMessage struct {
	from string
	text string
}

const (
	// maxMessageText is the largest message between agents, in bytes.
	maxMessageText = 8000
	// maxQueue is how many messages may wait for one agent.
	maxQueue = 20
	// chainLimit is how many messages are typed for an agent without the user
	// typing there. The next one asks, so that two agents cannot go on forever.
	chainLimit = 10
	// quietTime is how long the user must not have typed before a window opens
	// by itself, so that what is being typed does not press its buttons.
	quietTime = 2 * time.Second
	// submitDelay separates a message from the enter that sends it, because a
	// program may take an enter that comes at once as part of the paste.
	submitDelay = 300 * time.Millisecond
	// requestTimeout is how long a request of an agent waits for the interface.
	requestTimeout = 8 * time.Second
)

// post runs a function in the goroutine of the interface. The tests have no
// loop, so there the functions wait in a queue until flush runs them.
func (a *App) post(f func()) {
	if !a.inline {
		a.ui.Post(f)
		return
	}
	a.queueMu.Lock()
	a.queue = append(a.queue, f)
	a.queueMu.Unlock()
}

// flush runs the functions that were posted, in a test.
func (a *App) flush() {
	for {
		a.queueMu.Lock()
		queue := a.queue
		a.queue = nil
		a.queueMu.Unlock()
		if len(queue) == 0 {
			return
		}
		for _, f := range queue {
			f()
		}
	}
}

// after posts a function when some time has passed. In a test it does not
// wait.
func (a *App) after(d time.Duration, f func()) {
	if a.inline {
		a.post(f)
		return
	}
	time.AfterFunc(d, func() { a.post(f) })
}

// request answers a program of an agent. It is called from the goroutine of
// the connection.
func (a *App) request(r bridge.Request) bridge.Response {
	answer := make(chan bridge.Response, 1)
	a.post(func() {
		text, err := a.serve(r)
		if err != nil {
			answer <- bridge.Response{Error: err.Error()}
			return
		}
		answer <- bridge.Response{Text: text}
	})
	select {
	case response := <-answer:
		return response
	case <-time.After(requestTimeout):
		return bridge.Response{Error: "ApCode is busy"}
	}
}

// agentByToken finds the panel of an agent, and its project.
func (a *App) agentByToken(token string) (*project, *terminalPanel) {
	for _, p := range a.projects {
		for _, g := range p.agents {
			if g.agent.token == token {
				return p, g
			}
		}
	}
	return nil, nil
}

// serve does what an agent asks. The texts of the answers are read by the
// agents, so they are not translated.
func (a *App) serve(r bridge.Request) (string, error) {
	p, g := a.agentByToken(r.Agent)
	if g == nil {
		return "", errors.New("this agent is not open in ApCode")
	}
	switch r.Op {
	case bridge.OpDone:
		g.agent.state, g.agent.later = agentReady, false
		if g.agent.draft {
			g.agent.state = agentTouched
		}
		a.deliver(g)
		return "", nil
	case bridge.OpBusy:
		g.agent.state = agentWorking
		return "", nil
	case bridge.OpAgents:
		lines := []string{"You are " + g.agent.name + "."}
		for _, other := range p.agents {
			if other != g && !other.exited {
				lines = append(lines, "- "+other.agent.name)
			}
		}
		if len(lines) == 1 {
			lines = append(lines, "There is no other agent open in this project.")
		}
		return strings.Join(lines, "\n"), nil
	case bridge.OpSend:
		return a.send(p, g, r.To, r.Text)
	case bridge.OpReadNotes:
		text, err := notes.Read(p.root)
		if err == nil && text == "" {
			text = "There are no notes yet."
		}
		return text, err
	case bridge.OpWriteNotes:
		if err := notes.Write(p.root, r.Text); err != nil {
			return "", err
		}
		return "The notes were saved.", nil
	}
	return "", errors.New("unknown request")
}

// send queues a message of an agent for another agent of its project.
func (a *App) send(p *project, from *terminalPanel, to, text string) (string, error) {
	i := slices.IndexFunc(p.agents, func(g *terminalPanel) bool {
		return g != from && !g.exited && strings.EqualFold(g.agent.name, strings.TrimSpace(to))
	})
	if i < 0 {
		return "", fmt.Errorf("there is no agent named %q: use list_agents", to)
	}
	g := p.agents[i]
	text = printable(text)
	switch {
	case text == "":
		return "", errors.New("the message is empty")
	case len(text) > maxMessageText:
		return "", fmt.Errorf("the message is too long: at most %d bytes", maxMessageText)
	case len(g.agent.queue) >= maxQueue:
		return "", fmt.Errorf("too many messages are waiting for %s", g.agent.name)
	}
	g.agent.queue = append(g.agent.queue, agentMessage{from.agent.name, text})
	a.deliver(g)
	return "The message will reach " + g.agent.name + " when it is free. Do not wait for it.", nil
}

// printable removes the control characters of a text, except line breaks and
// tabs, so that a message cannot act on the terminal that receives it.
func printable(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if r != '\n' && r != '\t' && (unicode.IsControl(r) || r == unicode.ReplacementChar) {
			return -1
		}
		return r
	}, text))
}

// deliver types the next message of an agent when it is ready, waits while it
// works, and asks the user when it cannot tell.
func (a *App) deliver(g *terminalPanel) {
	s := g.agent
	switch {
	case len(s.queue) == 0 || g.exited || s.asking:
	case s.state == agentReady && s.chain < chainLimit:
		a.typeMessage(g)
	case s.state != agentWorking && !s.later:
		if a.ui.Modal() || a.ui.Idle() < a.quiet {
			a.after(quietTime, func() { a.deliver(g) })
			return
		}
		a.askDelivery(g)
	}
}

// askDelivery shows the next message of an agent, and types it when the user
// says so. Enter alone puts it off.
func (a *App) askDelivery(g *terminalPanel) {
	s := g.agent
	if len(s.queue) == 0 || s.asking {
		return
	}
	s.asking = true
	m := s.queue[0]
	const textWidth, rows = 46, 8
	lines := ui.Wrap(m.text, textWidth)
	if len(lines) > rows {
		lines = append(lines[:rows], "...")
	}
	putOff := func() { s.asking, s.later = false, true }
	d := a.ui.Message(i18n.T("agents.message_title", s.name),
		i18n.T("agents.message_text", m.from, strings.Join(lines, "\n"), s.name),
		&ui.Button{Label: i18n.T("agents.message_deliver"), OnPress: func() {
			s.asking, s.later, s.chain = false, false, 0
			if !g.exited {
				a.typeMessage(g)
				a.deliver(g)
			}
		}},
		&ui.Button{Label: i18n.T("agents.message_later"), OnPress: putOff},
		&ui.Button{Label: i18n.T("button.discard"), OnPress: func() {
			s.asking, s.later = false, false
			if len(s.queue) > 0 {
				s.queue = s.queue[1:]
			}
			a.deliver(g)
		}})
	d.OnCancel = putOff
	d.Default = 1
	a.ui.Focus(d.Buttons[1])
}

// typeMessage writes the next message in the terminal of an agent, as a paste
// followed by enter.
func (a *App) typeMessage(g *terminalPanel) {
	s := g.agent
	if len(s.queue) == 0 {
		return
	}
	m := s.queue[0]
	s.queue = s.queue[1:]
	s.chain++
	if s.state != agentUnknown {
		s.state = agentWorking
	}
	text := fmt.Sprintf("Message from the agent %q in ApCode: %s", m.from, m.text)
	bracketed := g.term.BracketedPaste()
	if !bracketed {
		// Each line break would send a part of the message.
		text = strings.ReplaceAll(text, "\n", " ")
	}
	g.back = 0
	g.proc.Write(vt.EncodePaste(text, bracketed))
	a.after(submitDelay, func() {
		if !g.exited {
			g.proc.Write([]byte("\r"))
		}
	})
}
