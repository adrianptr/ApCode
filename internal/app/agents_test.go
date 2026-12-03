package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode"

	"github.com/aptecstudio/apcode/internal/agent"
	"github.com/aptecstudio/apcode/internal/settings"
	"github.com/aptecstudio/apcode/internal/tools"
	"github.com/aptecstudio/apcode/internal/version"
)

// fakeAgent is an agent that the test drives: it says nothing until it is told.
type fakeAgent struct {
	profile   settings.Profile
	events    chan agent.Event
	sent      []string
	turn      int
	cancelled int
	stopped   bool
	failSend  error
	tools     *tools.Set
	key       string
	history   []agent.Message
}

func (f *fakeAgent) Send(turn int, text string) error {
	if f.failSend != nil {
		return f.failSend
	}
	f.turn = turn
	f.sent = append(f.sent, text)
	return nil
}
func (f *fakeAgent) Cancel()                    { f.cancelled++ }
func (f *fakeAgent) Events() <-chan agent.Event { return f.events }
func (f *fakeAgent) Stop() {
	if !f.stopped {
		f.stopped = true
		close(f.events)
	}
}

// say sends an event of the current turn.
func (f *fakeAgent) say(kind agent.Kind, text string) {
	f.events <- agent.Event{Turn: f.turn, Kind: kind, Text: text}
}

// fakeBackend makes the backend of the profiles available, and returns the
// agents that it starts.
func fakeBackend(t *testing.T) *[]*fakeAgent {
	t.Helper()
	var started []*fakeAgent
	restore := agent.Register(settings.BackendHTTP, func(p settings.Profile, env agent.Env) (agent.Agent, error) {
		f := &fakeAgent{profile: p, events: make(chan agent.Event, 64), tools: env.Tools, key: env.Key, history: env.History}
		started = append(started, f)
		return f, nil
	})
	t.Cleanup(restore)
	return &started
}

// profiles gives the user profiles with the given names, the first of them the
// default.
func (h *harness) profiles(names ...string) {
	h.t.Helper()
	h.set(func(g *settings.Global) {
		g.Agents = settings.Agents{}
		for _, name := range names {
			g.Agents.Profiles = append(g.Agents.Profiles, settings.Profile{
				Name: name, Backend: settings.BackendHTTP, Protocol: settings.ProtocolOpenAI, Model: "m",
				OnLimit: settings.LimitStop, Endpoint: "https://example.org",
				Permissions: settings.DefaultPermissions(),
			})
		}
		if len(names) > 0 {
			g.Agents.Default = names[0]
		}
	})
	// The panels of the agents are made taller, to show a conversation.
	for range 8 {
		h.press("alt+shift+up")
	}
}

func TestAgentConversation(t *testing.T) {
	started := fakeBackend(t)
	h := start(t)
	h.expect("Nothing here. Press f4 for a new agent or f5 for a new terminal.")
	h.profiles("web")

	h.press("f4")
	if len(*started) != 1 {
		t.Fatalf("agents started: %d", len(*started))
	}
	ag := (*started)[0]
	h.expect("web (ready)", "Message")
	if h.a.ui.Focused() != h.a.current().agents[0].input {
		t.Fatalf("focus = %T", h.a.ui.Focused())
	}

	// Enter sends the message, alt+enter goes to a new line, and a blank
	// message is not sent.
	h.press("enter")
	if len(ag.sent) != 0 {
		t.Fatal("a blank message was sent")
	}
	h.typeText("hello")
	h.press("alt+enter")
	h.typeText("agent")
	h.press("enter")
	if len(ag.sent) != 1 || ag.sent[0] != "hello\nagent" {
		t.Fatalf("sent %q", ag.sent)
	}
	h.expect("web (answering)", "You", "hello", "agent")
	if h.a.current().agents[0].input.Text() != "" {
		t.Error("the box kept the message")
	}

	// The answer arrives in pieces, then it is done. While it arrives, another
	// message is not sent.
	ag.say(agent.Text, "Hi ")
	ag.say(agent.Text, "there")
	h.draw()
	h.expect("web (answering)", "Hi there")
	h.typeText("more")
	h.press("enter")
	h.expect("The agent is still answering.")
	if len(ag.sent) != 1 {
		t.Errorf("sent %q", ag.sent)
	}
	ag.say(agent.Done, "")
	h.draw()
	h.expect("web (ready)")
	h.press("enter")
	if len(ag.sent) != 2 || ag.sent[1] != "more" {
		t.Fatalf("sent %q", ag.sent)
	}

	// An error ends the answer, and the agent can be asked again.
	ag.say(agent.Error, "the service is down")
	h.draw()
	h.expect("Note", "the service is down", "web (ready)")
}

func TestAgentCancel(t *testing.T) {
	started := fakeBackend(t)
	h := start(t)
	h.profiles("web")
	h.press("f4")
	ag := (*started)[0]

	// Escape does nothing while the agent is not answering.
	h.press("esc")
	if ag.cancelled != 0 {
		t.Fatal("cancelled with nothing to cancel")
	}
	h.typeText("long task")
	h.press("enter")
	oldTurn := ag.turn
	ag.say(agent.Text, "working")
	h.draw()
	h.press("esc")
	h.expect("The response was cancelled.", "web (ready)")
	if ag.cancelled != 1 {
		t.Errorf("cancelled %d times", ag.cancelled)
	}

	// What the agent still says for the cancelled turn is left out.
	ag.events <- agent.Event{Turn: oldTurn, Kind: agent.Text, Text: "LATE WORDS"}
	ag.events <- agent.Event{Turn: oldTurn, Kind: agent.Done}
	h.draw()
	h.reject("LATE WORDS")
	h.typeText("next")
	h.press("enter")
	ag.say(agent.Text, "fresh answer")
	h.draw()
	h.expect("fresh answer", "web (answering)")
}

func TestAgentPanels(t *testing.T) {
	started := fakeBackend(t)
	h := start(t)
	h.profiles("web", "local")
	p := h.a.current()

	// The default profile starts without asking, and a second panel goes next
	// to the first one.
	h.press("f4", "f4")
	if len(*started) != 2 || len(p.agents) != 2 {
		t.Fatalf("started %d, panels %d", len(*started), len(p.agents))
	}
	h.expect("web (ready)")
	if p.agents[1].profile.Name != "web" {
		t.Errorf("profile %q", p.agents[1].profile.Name)
	}
	rows := strings.Split(h.text(), "\n")
	count := 0
	for _, row := range rows {
		count += strings.Count(row, "web (ready)")
	}
	if count != 2 {
		t.Errorf("two panels are not side by side:\n%s", h.text())
	}

	// A profile can be chosen from the menu, and f6 visits every panel.
	h.press("alt+a")
	h.expect("New Agent: web", "New Agent: local", "Cancel Response", "Restart", "Close Agent")
	h.press("e")
	h.expect("local (ready)")
	if len(p.agents) != 3 || p.agents[2].profile.Name != "local" {
		t.Fatalf("agents %d", len(p.agents))
	}
	seen := map[any]bool{}
	for range 6 {
		h.press("f6")
		seen[h.a.ui.Focused()] = true
	}
	for _, g := range p.agents {
		if !seen[any(g.input)] {
			t.Errorf("f6 did not reach %s", g.profile.Name)
		}
	}

	// Without a default profile, f4 asks which one.
	h.set(func(g *settings.Global) { g.Agents.Default = "" })
	h.press("f4")
	h.expect("New Agent: web", "New Agent: local")
	h.press("esc")
	if len(p.agents) != 3 {
		t.Errorf("agents %d", len(p.agents))
	}
}

func TestAgentCloseAndRestart(t *testing.T) {
	started := fakeBackend(t)
	h := start(t)
	h.profiles("web")
	p := h.a.current()
	h.press("f4")
	ag := (*started)[0]

	// Restart gives a new agent, and keeps the conversation.
	h.typeText("first")
	h.press("enter")
	ag.say(agent.Text, "answer")
	ag.say(agent.Done, "")
	h.draw()
	h.press("alt+a", "r")
	h.expect("The agent was restarted.", "answer")
	if len(*started) != 2 || !ag.stopped {
		t.Fatalf("started %d, old stopped %t", len(*started), ag.stopped)
	}
	ag = (*started)[1]

	// Closing an agent that is answering asks first.
	h.typeText("again")
	h.press("enter")
	h.press("ctrl+w")
	h.expect("Close Agent", "web is still answering.")
	h.press("enter")
	if len(p.agents) != 1 || ag.stopped {
		t.Fatal("enter closed the agent")
	}
	h.press("ctrl+w", "c")
	if len(p.agents) != 0 || !ag.stopped {
		t.Fatalf("agents %d, stopped %t", len(p.agents), ag.stopped)
	}
	h.expect("Nothing here.")
	if h.a.ui.Focused() != any(p.agentPanel) {
		t.Errorf("focus = %T", h.a.ui.Focused())
	}

	// An agent that is not answering closes at once, and so does the project.
	h.press("f4")
	ag = (*started)[2]
	h.a.closeProject()
	h.draw()
	if !ag.stopped {
		t.Error("closing the project left the agent running")
	}
}

func TestAgentWithoutBackend(t *testing.T) {
	h := start(t)
	h.press("f4")
	// With no profile, the settings open on the agents.
	h.expect("Settings", "No profiles yet.")
	h.press("esc")

	h.profiles("web")
	h.press("f4")
	h.expect("web (stopped)", `The agent backend "http" is not available yet.`)
	// The agent cannot be written to, and Restart tries again.
	h.typeText("hello")
	h.press("enter")
	h.expect("The agent is not running.")
	restore := agent.Register(settings.BackendHTTP, func(settings.Profile, agent.Env) (agent.Agent, error) {
		return &fakeAgent{events: make(chan agent.Event, 8)}, nil
	})
	defer restore()
	h.press("alt+a", "r")
	h.expect("web (ready)", "The agent was restarted.")
}

func TestAgentScroll(t *testing.T) {
	started := fakeBackend(t)
	h := start(t)
	h.profiles("web")
	h.press("f4")
	ag := (*started)[0]
	h.typeText("start")
	h.press("enter")
	var b strings.Builder
	for i := range 60 {
		b.WriteString("line number ")
		b.WriteString(strings.Repeat("x", i%3))
		b.WriteString(string(rune('A' + i%26)))
		b.WriteString("\n")
	}
	ag.say(agent.Text, b.String()+"THE END")
	ag.say(agent.Done, "")
	h.draw()
	// The newest rows are shown, and the page keys go back up.
	h.expect("THE END")
	h.reject("You")
	for range 12 {
		h.press("pgup")
	}
	h.reject("THE END")
	h.press("end")
	for range 12 {
		h.press("pgdn")
	}
	h.expect("THE END")

	// The arrows scroll while the box is empty, and move the cursor otherwise.
	h.press("up", "up")
	h.reject("THE END")
	h.typeText("a")
	h.press("down")
	h.reject("THE END")
	h.press("backspace")
	h.press("down", "down")
	h.expect("THE END")
}

func TestHelp(t *testing.T) {
	h := start(t)
	h.press("f1")
	h.expect("Help", "First steps", "Projects", "Editor", "Find and replace", "Git", "Agents", "Terminals", "Settings", "Shortcuts",
		"ApCode is a code editor with a text interface")
	// The keys in the text are the ones that are bound.
	h.expect("Press f10 to open the menu bar and ctrl+o to open")
	h.press("down")
	h.expect("A project is a folder.")
	// Long pages scroll, and the shortcuts are the last page.
	for range 4 {
		h.press("down")
	}
	h.expect("An agent is an AI that works in the project.") // The agents page.
	h.press("pgdn")
	h.reject("An agent is an AI that works in the project.")
	h.press("pgup")
	h.expect("An agent is an AI that works in the project.")
	h.press("down", "down", "down")
	h.expect("ctrl+q")
	h.press("esc")
	h.reject("Find and replace")

	// A key that was changed shows changed, and the menu opens the shortcuts.
	h.set(func(g *settings.Global) { g.Keys = map[string][]string{"open project": {"ctrl+p"}} })
	h.press("f1")
	h.expect("ctrl+p to open a project folder")
	h.press("esc")
	h.press("alt+h")
	h.expect("Contents", "Shortcuts", "About")
	h.press("esc")
	h.a.helpAt(len(h.a.helpTopics()) - 1)
	h.draw()
	h.expect("quit")
	h.press("esc")
}

func TestUserGuideIsUpToDate(t *testing.T) {
	want, err := GuideMarkdown()
	if err != nil {
		t.Fatal(err)
	}
	have, err := os.ReadFile(filepath.Join("..", "..", "docs", "USER_GUIDE.md"))
	if err != nil || string(have) != want {
		t.Errorf("docs/USER_GUIDE.md is not up to date: run go run ./cmd/devtool guide (%v)", err)
	}
	for _, text := range []string{"# ApCode user guide", "## Agents", "## Shortcuts", "```text"} {
		if !strings.Contains(want, text) {
			t.Errorf("the guide lacks %q", text)
		}
	}
	// No page is written in capitals.
	for _, line := range strings.Split(want, "\n") {
		if len(line) > 8 && strings.ToUpper(line) == line && strings.ContainsFunc(line, unicode.IsLetter) && !strings.HasPrefix(line, "```") {
			t.Errorf("line in capitals: %q", line)
		}
	}
}

func TestAboutShowsTheChangelog(t *testing.T) {
	v := &aboutView{}
	var text strings.Builder
	for _, l := range v.lines(1000) {
		text.WriteString(l + "\n")
	}
	for _, want := range []string{version.String(), "Changelog", version.Changelog[0].Version, version.Changelog[0].Changes[0]} {
		if !strings.Contains(text.String(), want) {
			t.Errorf("the About window lacks %q", want)
		}
	}
}
