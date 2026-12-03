package app

import (
	"path/filepath"
	"testing"

	"github.com/aptecstudio/apcode/internal/agent"
	"github.com/aptecstudio/apcode/internal/history"
	"github.com/aptecstudio/apcode/internal/settings"
)

// conversationFiles lists the files of the saved conversations of the project.
func conversationFiles(t *testing.T, h *harness) []string {
	t.Helper()
	files, _ := filepath.Glob(filepath.Join(h.store.Dir, "conversations", "*", "*.jsonl"))
	return files
}

func TestConversationIsKeptAndReopened(t *testing.T) {
	started := fakeBackend(t)
	h := start(t)
	h.profiles("web")
	h.press("f4")
	ag := (*started)[0]
	h.typeText("hello")
	h.press("enter")

	// A conversation is written when its messages are settled: the question at
	// once, the answer when it is complete.
	if len(conversationFiles(t, h)) != 1 {
		t.Fatalf("files %v", conversationFiles(t, h))
	}
	p := h.a.current()
	_, msgs, err := p.history.Resume(p.agents[0].log.ID())
	if err != nil || len(msgs) != 1 {
		t.Fatalf("messages %v, %v", msgs, err)
	}
	ag.say(agent.Text, "Hi ")
	h.draw()
	if _, msgs, _ = p.history.Resume(p.agents[0].log.ID()); len(msgs) != 1 {
		t.Errorf("an answer that is arriving was kept: %v", msgs)
	}
	ag.say(agent.Text, "there")
	ag.say(agent.Done, "")
	h.draw()
	if _, msgs, _ = p.history.Resume(p.agents[0].log.ID()); len(msgs) != 2 || msgs[1].Text != "Hi there" {
		t.Errorf("messages %v", msgs)
	}

	// The program ends, and starts again with the same store.
	if err := h.a.saveSessions(); err != nil {
		t.Fatal(err)
	}
	p.stopPanels()
	h2 := newHarness(t, h.store, h.root)
	p2 := h2.a.current()
	if len(p2.agents) != 1 || p2.agents[0].status != agentIdle || !p2.agents[0].lazy {
		t.Fatalf("agents %d", len(p2.agents))
	}
	if len(*started) != 1 {
		t.Fatal("an agent started when the project opened")
	}
	h2.expect("web (idle)", "hello", "Hi there")

	// The agent starts with the first message, which goes to it, and it gets
	// the conversation as its history.
	h2.a.ui.Focus(p2.agents[0].input)
	h2.typeText("again")
	h2.press("enter")
	if len(*started) != 2 {
		t.Fatalf("started %d", len(*started))
	}
	second := (*started)[1]
	if len(second.sent) != 1 || second.sent[0] != "again" {
		t.Errorf("sent %v", second.sent)
	}
	if len(second.history) != 2 || second.history[0].Text != "hello" || second.history[1].Text != "Hi there" {
		t.Errorf("history %+v", second.history)
	}
	h2.expect("web (answering)", "again")
	// It goes on in the same file.
	if len(conversationFiles(t, h2)) != 1 {
		t.Errorf("files %v", conversationFiles(t, h2))
	}
	if _, msgs, _ = p2.history.Resume(p2.agents[0].log.ID()); len(msgs) != 3 {
		t.Errorf("messages %v", msgs)
	}
}

func TestIdlePanelAndMissingProfile(t *testing.T) {
	started := fakeBackend(t)
	h := start(t)
	h.profiles("web", "other")
	h.press("f4")
	h.typeText("hello")
	h.press("enter")
	(*started)[0].say(agent.Done, "")
	h.draw()
	h.a.saveSessions()
	h.a.current().stopPanels()

	// A profile that is gone is not reopened, and its conversation stays.
	h.set(func(g *settings.Global) { g.Agents.Profiles = g.Agents.Profiles[1:]; g.Agents.Default = "other" })
	h2 := newHarness(t, h.store, h.root)
	if len(h2.a.current().agents) != 0 {
		t.Errorf("agents %d", len(h2.a.current().agents))
	}
	if len(conversationFiles(t, h2)) != 1 {
		t.Error("the conversation was deleted")
	}
}

func TestHistoryWindow(t *testing.T) {
	started := fakeBackend(t)
	h := start(t)
	h.profiles("web")
	h.press("alt+a")
	h.expect("History...")
	h.press("esc")

	h.press("f4")
	h.typeText("first question here")
	h.press("enter")
	(*started)[0].say(agent.Done, "")
	h.draw()
	// An open conversation is not in the list.
	h.press("alt+a", "h")
	h.expect("History", "No saved conversations.")
	h.press("esc")

	// A closed one is kept, and can be opened again.
	h.press("ctrl+w")
	h.draw()
	if len(h.a.current().agents) != 0 {
		t.Fatal("the panel is still open")
	}
	h.press("alt+a", "h")
	h.expect("History", "web  first question here", "Open", "Delete")
	h.press("enter")
	p := h.a.current()
	if len(p.agents) != 1 || !p.agents[0].lazy {
		t.Fatalf("agents %d", len(p.agents))
	}
	h.expect("web (idle)", "first question here")

	// Deleting asks first, and removes the file.
	h.press("ctrl+w")
	h.press("alt+a", "h", "tab", "tab", "enter")
	h.expect("Delete the conversation that starts with first", "question here? It cannot be recovered.")
	h.press("tab", "enter")
	if len(conversationFiles(t, h)) != 0 {
		t.Errorf("files %v", conversationFiles(t, h))
	}
	h.expect("History", "No saved conversations.")
}

func TestPanelWithoutMessagesLeavesNothing(t *testing.T) {
	fakeBackend(t)
	h := start(t)
	h.profiles("web")
	h.press("f4")
	h.press("ctrl+w")
	if len(conversationFiles(t, h)) != 0 {
		t.Errorf("files %v", conversationFiles(t, h))
	}
	if !history.ValidID(h.a.current().history.New("x").ID()) {
		t.Error("an identifier that is not valid")
	}
}
