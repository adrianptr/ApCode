package app

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/adrianptr/apcode/internal/bridge"
	"github.com/adrianptr/apcode/internal/notes"
	"github.com/adrianptr/apcode/internal/settings"
)

// agentHarness starts a project whose default agent is a program that shows
// what is typed to it.
func agentHarness(t *testing.T) *harness {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("these tests run a Unix shell")
	}
	h := start(t)
	program := filepath.Join(t.TempDir(), "fake")
	if err := os.WriteFile(program, []byte("#!/bin/sh\necho started\nexec cat\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	h.set(func(g *settings.Global) {
		g.Terminal.Shell = "sh"
		g.Agents = settings.Agents{Default: "fake", Commands: []settings.Command{{Name: "fake", Command: program}}}
	})
	return h
}

// ask makes the request that a program of an agent makes.
func (h *harness) ask(g *terminalPanel, r bridge.Request) string {
	h.t.Helper()
	r.Agent = g.agent.token
	text, err := h.a.serve(r)
	if err != nil {
		h.t.Fatalf("%s: %v", r.Op, err)
	}
	return text
}

// twoAgents opens two agents, and leaves the focus out of them.
func twoAgents(t *testing.T) (h *harness, first, second *terminalPanel) {
	t.Helper()
	h = agentHarness(t)
	p := h.a.current()
	spec, _ := h.a.agentSpec("fake")
	h.a.startAgent(p, spec)
	h.a.startAgent(p, spec)
	h.a.ui.Focus(p.tree)
	h.waitFor("started")
	return h, p.agents[0], p.agents[1]
}

func TestAgentMessageToAReadyAgent(t *testing.T) {
	h, first, second := twoAgents(t)
	if list := h.ask(first, bridge.Request{Op: bridge.OpAgents}); !strings.Contains(list, "You are fake.") || !strings.Contains(list, "- fake 2") {
		t.Errorf("agents:\n%s", list)
	}
	// An agent that finished its turn gets the message at once, with no window.
	h.ask(second, bridge.Request{Op: bridge.OpDone})
	h.ask(first, bridge.Request{Op: bridge.OpSend, To: "FAKE 2", Text: "write \x1b[201~ the tests"})
	h.a.flush()
	h.reject("Message for")
	h.waitFor("Message from the agent")
	if second.agent.state != agentWorking || len(second.agent.queue) != 0 {
		t.Errorf("state %d, queue %d", second.agent.state, len(second.agent.queue))
	}

	// While it works, the next one waits for the end of its turn.
	h.ask(first, bridge.Request{Op: bridge.OpSend, To: "fake 2", Text: "second"})
	h.draw()
	h.reject("Message for")
	h.expect("messages waiting: 1")
	h.ask(second, bridge.Request{Op: bridge.OpDone})
	if len(second.agent.queue) != 0 {
		t.Error("the message still waits")
	}
}

func TestAgentMessageAsksWhenItCannotTell(t *testing.T) {
	h, first, second := twoAgents(t)
	h.ask(first, bridge.Request{Op: bridge.OpSend, To: "fake 2", Text: "hello"})
	h.draw()
	h.expect("Message for fake 2", "From fake:", "hello")
	// Enter alone puts it off.
	h.press("enter")
	h.reject("Message for")
	if len(second.agent.queue) != 1 {
		t.Fatalf("queue %d", len(second.agent.queue))
	}
	h.a.askDelivery(second)
	h.draw()
	h.press("d")
	h.waitFor("Message from the agent")
	if len(second.agent.queue) != 0 {
		t.Error("the message still waits")
	}
}

func TestAgentMessageAfterTyping(t *testing.T) {
	h, first, second := twoAgents(t)
	h.ask(second, bridge.Request{Op: bridge.OpDone})
	h.a.ui.Focus(second)
	h.draw()
	h.typeText("draft")
	h.a.ui.Focus(h.a.current().tree)
	h.ask(first, bridge.Request{Op: bridge.OpSend, To: "fake 2", Text: "hello"})
	h.draw()
	h.expect("Message for fake 2")
}

func TestAgentMessageAfterADraftWrittenDuringATurn(t *testing.T) {
	h, first, second := twoAgents(t)
	h.ask(second, bridge.Request{Op: bridge.OpBusy})
	h.a.ui.Focus(second)
	h.draw()
	h.typeText("draft")
	h.a.ui.Focus(h.a.current().tree)
	h.ask(first, bridge.Request{Op: bridge.OpSend, To: "fake 2", Text: "hello"})
	h.ask(second, bridge.Request{Op: bridge.OpDone})
	h.draw()
	h.expect("Message for fake 2")
}

func TestAgentMessageChainLimit(t *testing.T) {
	h, first, second := twoAgents(t)
	for range chainLimit {
		h.ask(second, bridge.Request{Op: bridge.OpDone})
		h.ask(first, bridge.Request{Op: bridge.OpSend, To: "fake 2", Text: "again"})
	}
	h.draw()
	h.reject("Message for")
	h.ask(second, bridge.Request{Op: bridge.OpDone})
	h.ask(first, bridge.Request{Op: bridge.OpSend, To: "fake 2", Text: "once more"})
	h.draw()
	h.expect("Message for fake 2")
}

func TestAgentRequests(t *testing.T) {
	h, first, _ := twoAgents(t)
	for _, r := range []bridge.Request{
		{Op: bridge.OpSend, To: "fake", Text: "to itself"},
		{Op: bridge.OpSend, To: "nobody", Text: "x"},
		{Op: bridge.OpSend, To: "fake 2", Text: "\x1b\x07"},
		{Op: bridge.OpSend, To: "fake 2", Text: strings.Repeat("x", maxMessageText+1)},
		{Op: "other"},
	} {
		r.Agent = first.agent.token
		if _, err := h.a.serve(r); err == nil {
			t.Errorf("%s %q was accepted", r.Op, r.To)
		}
	}
	if _, err := h.a.serve(bridge.Request{Agent: "unknown", Op: bridge.OpAgents}); err == nil {
		t.Error("an unknown agent was answered")
	}
	h.ask(first, bridge.Request{Op: bridge.OpWriteNotes, Text: "use tabs"})
	if got := h.ask(first, bridge.Request{Op: bridge.OpReadNotes}); got != "use tabs" {
		t.Errorf("notes %q", got)
	}
	if got, err := notes.Read(h.root); got != "use tabs" || err != nil {
		t.Errorf("file %q, %v", got, err)
	}
}

func TestAgentsOfASession(t *testing.T) {
	h, _, _ := twoAgents(t)
	session := h.a.current().session()
	if len(session.Agents) != 2 || session.Agents[0].Tool != "fake" {
		t.Fatalf("session %+v", session.Agents)
	}
	if err := h.store.SaveSession(h.root, session); err != nil {
		t.Fatal(err)
	}
	again := newHarness(t, h.store, h.root)
	// The settings name the command, so the agents start again.
	if p := again.a.current(); len(p.agents) != 2 || p.agents[1].agent.name != "fake 2" {
		t.Fatalf("agents %d", len(p.agents))
	}
}

func TestNoAgentFound(t *testing.T) {
	h := start(t)
	h.press("f4")
	h.expect("No Agent Found", "No command line agent was found.")
}
