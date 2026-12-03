package app

import (
	"context"
	"fmt"
	"html"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aptecstudio/apcode/internal/agent"
	"github.com/aptecstudio/apcode/internal/screen"
	"github.com/aptecstudio/apcode/internal/settings"
	"github.com/aptecstudio/apcode/internal/state"
	"github.com/aptecstudio/apcode/internal/tools"
)

// TestScreenshots draws the program in a few typical situations and writes each
// screen as an SVG file, for the screenshots of the README. It runs only when
// the variable APCODE_SCREENSHOTS holds a folder:
//
//	APCODE_SCREENSHOTS=/tmp/shots go test -run TestScreenshots ./internal/app
//	rsvg-convert -w 1400 /tmp/shots/main-blue.svg -o docs/screenshots/main-blue.png
//
// The scenes use a made up project, and agents that say what the test wrote.
func TestScreenshots(t *testing.T) {
	out := os.Getenv("APCODE_SCREENSHOTS")
	if out == "" {
		t.Skip("set APCODE_SCREENSHOTS to a folder to write the screenshots")
	}
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	started := fakeBackend(t)
	t.Cleanup(agent.Register(settings.BackendProcess, func(p settings.Profile, _ agent.Env) (agent.Agent, error) {
		return &fakeAgent{profile: p, events: make(chan agent.Event, 8)}, nil
	}))
	root := sampleProject(t)
	h := newHarness(t, state.Store{Dir: t.TempDir()}, root)
	h.buf = screen.NewBuffer(132, 50)
	h.set(func(g *settings.Global) {
		g.Terminal.Shell = `sh -c "printf '$ go test ./...\nok  \tinventory/api\t0.412s\nok  \tinventory/store\t0.208s\n$ '; cat"`
		g.Agents = settings.Agents{Default: "claude", Profiles: []settings.Profile{
			{Name: "claude", Backend: settings.BackendHTTP, Protocol: settings.ProtocolAnthropic, Model: "claude-sonnet-5-5",
				OnLimit: settings.LimitWait, CredentialsEnv: "ANTHROPIC_API_KEY", Permissions: settings.DefaultPermissions()},
			{Name: "reviewer", Backend: settings.BackendProcess, Command: "claude-agent-acp", OnLimit: settings.LimitStop,
				Permissions: settings.DefaultPermissions()},
		}}
	})
	t.Setenv("ANTHROPIC_API_KEY", "not-a-real-key")

	p := h.a.current()
	h.open("handler.go")
	h.a.ui.Focus(p.document().handler())
	p.document().edit.GoTo(24, 1)

	// Two agents, with a conversation that shows the tools at work.
	h.press("f4")
	main := (*started)[0]
	for _, m := range []struct {
		role agent.Role
		text string
	}{
		{agent.User, "Add paging to the list handler, with limit and offset, and keep the old behavior without them."},
		{agent.Assistant, "I will look at the handler and its test first."},
	} {
		p.agents[0].conv.Add(m.role, m.text)
	}
	p.agents[0].conv.Activity(1, "read handler.go", "", agent.ToolDone)
	p.agents[0].conv.Activity(2, "edit handler.go", "@@ -21,7 +21,14 @@\n func (h *Handler) list(w http.ResponseWriter, r *http.Request) {\n-\titems := h.store.All()\n+\tlimit, offset := paging(r)\n+\titems := h.store.Page(limit, offset)\n \twriteJSON(w, http.StatusOK, items)\n }", agent.ToolDone)
	p.agents[0].conv.Activity(3, "$ go test ./...", "ok  \tinventory/api\t0.412s", agent.ToolDone)
	p.agents[0].conv.Add(agent.Assistant, "Done: the handler takes limit and offset, with 50 and 0 as defaults, and the tests pass.")
	p.agents[0].record(true)
	_ = main
	other, _ := h.a.config.Agents.Profile("reviewer")
	h.a.startAgent(p, other)
	p.agents[1].conv.Add(agent.User, "Task from claude:\n\nReview the paging change in handler.go for off by one errors.")
	p.agents[1].conv.Add(agent.Assistant, "Reading the change now.")
	p.agents[1].conv.Activity(1, "read handler.go", "", agent.ToolDone)
	p.agents[1].conv.Activity(2, "search offset", "", agent.ToolRunning)
	p.agents[1].status = agentWorking
	// The agents get more rows, and the terminal fewer.
	for range 9 {
		h.a.heighten(1)
	}
	h.press("f5")
	p.terminalsPane.Size = 7
	h.waitFor("ok  ")
	h.a.ui.Focus(p.document().handler())
	h.a.refreshGit()
	h.draw()
	shoot(t, h, filepath.Join(out, "main-blue.svg"))

	h.press("ctrl+t")
	shoot(t, h, filepath.Join(out, "main-black.svg"))
	h.press("ctrl+t")

	// A change that an agent proposes, for the user to apply or reject.
	set := main.tools
	c := h.callTool(set, "edit_file", map[string]any{
		"path": "store.go", "old_text": "func (s *Store) All() []Item {", "new_text": "// All returns every item, in the order they were added.\nfunc (s *Store) All() []Item {",
	})
	h.pumpUntilText("Review Change")
	shoot(t, h, filepath.Join(out, "review.svg"))
	h.press("esc")
	h.finish(c)

	// The settings, on the agents.
	h.press("f9", "down", "down", "down", "down", "down", "down")
	h.press("tab", "enter")
	h.expect("Edit Profile")
	shoot(t, h, filepath.Join(out, "settings.svg"))
	h.press("esc", "esc")
	_ = context.Background
	_ = tools.ErrDenied
}

// sampleProject makes a small Go project with a git history and some changes.
func sampleProject(t *testing.T) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), "inventory-api")
	files := map[string]string{
		"go.mod":          "module inventory\n\ngo 1.26\n",
		"README.md":       "# inventory-api\n\nA small HTTP service for a stock of items.\n",
		"main.go":         "package main\n\nimport (\n\t\"log\"\n\t\"net/http\"\n)\n\nfunc main() {\n\th := NewHandler(NewStore())\n\tlog.Fatal(http.ListenAndServe(\":8080\", h))\n}\n",
		"store.go":        "package main\n\n// Item is a product in the stock.\ntype Item struct {\n\tID    int    `json:\"id\"`\n\tName  string `json:\"name\"`\n\tCount int    `json:\"count\"`\n}\n\n// Store keeps the items in memory.\ntype Store struct {\n\titems []Item\n}\n\n// NewStore makes an empty store.\nfunc NewStore() *Store { return &Store{} }\n\nfunc (s *Store) All() []Item {\n\treturn s.items\n}\n",
		"handler.go":      "package main\n\nimport (\n\t\"encoding/json\"\n\t\"net/http\"\n)\n\n// Handler serves the items of a store.\ntype Handler struct {\n\tstore *Store\n}\n\n// NewHandler makes the handler of a store.\nfunc NewHandler(s *Store) http.Handler {\n\th := &Handler{store: s}\n\tmux := http.NewServeMux()\n\tmux.HandleFunc(\"/items\", h.list)\n\treturn mux\n}\n\nfunc writeJSON(w http.ResponseWriter, status int, v any) {\n\tw.Header().Set(\"Content-Type\", \"application/json\")\n\tw.WriteHeader(status)\n\tjson.NewEncoder(w).Encode(v)\n}\n\nfunc (h *Handler) list(w http.ResponseWriter, r *http.Request) {\n\titems := h.store.All()\n\twriteJSON(w, http.StatusOK, items)\n}\n",
		"handler_test.go": "package main\n\nimport \"testing\"\n\nfunc TestList(t *testing.T) {\n\tif NewHandler(NewStore()) == nil {\n\t\tt.Fatal(\"no handler\")\n\t}\n}\n",
		"docs/api.md":     "# API\n\n`GET /items` lists the items.\n",
		".gitignore":      "/inventory\n.apcode/\n",
	}
	for name, text := range files {
		full := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=Dev", "-c", "user.email=dev@example.org", "-c", "commit.gpgsign=false"}, args...)...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git("init", "-q", "-b", "main")
	git("add", ".")
	git("commit", "-q", "-m", "Add the first handler")
	os.WriteFile(filepath.Join(root, "store.go"), []byte(files["store.go"]+"\n// Page returns a part of the items.\nfunc (s *Store) Page(limit, offset int) []Item {\n\treturn s.items\n}\n"), 0o644)
	os.WriteFile(filepath.Join(root, "paging.go"), []byte("package main\n"), 0o644)
	return root
}

// shoot writes the screen as an SVG. Each cell is a rectangle of its background
// and, when it holds a character, a text placed on the grid, so that the frames
// of boxes join as they do in a terminal.
func shoot(t *testing.T, h *harness, path string) {
	t.Helper()
	h.draw()
	const cw, ch, size = 10.35, 20.0, 17.2
	w, hgt := h.buf.Size()
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" width="%.0f" height="%.0f" viewBox="0 0 %.2f %.2f">`+"\n", float64(w)*cw, float64(hgt)*ch, float64(w)*cw, float64(hgt)*ch)
	fmt.Fprintf(&b, `<rect width="100%%" height="100%%" fill="#000000"/>`+"\n")
	fmt.Fprintf(&b, `<g font-family="DejaVu Sans Mono, monospace" font-size="%.1f">`+"\n", size)
	colour := func(c screen.Color, fallback string) string {
		if r, g, bl, ok := c.Components(); ok {
			return fmt.Sprintf("#%02x%02x%02x", r, g, bl)
		}
		return fallback
	}
	for y := range hgt {
		// Runs of the same background are one rectangle.
		for x := 0; x < w; {
			style := h.buf.Cell(x, y).Style
			bg, fg := colour(style.Bg, "#000000"), colour(style.Fg, "#aaaaaa")
			if style.Attr&screen.Reverse != 0 {
				bg, fg = fg, bg
			}
			end := x + 1
			for end < w {
				next := h.buf.Cell(end, y).Style
				nbg := colour(next.Bg, "#000000")
				if next.Attr&screen.Reverse != 0 {
					nbg = colour(next.Fg, "#aaaaaa")
				}
				if nbg != bg {
					break
				}
				end++
			}
			if bg != "#000000" {
				fmt.Fprintf(&b, `<rect x="%.2f" y="%d" width="%.2f" height="%d" fill="%s"/>`+"\n", float64(x)*cw, y*int(ch), float64(end-x)*cw+0.6, int(ch)+1, bg)
			}
			x = end
		}
		for x := range w {
			cell := h.buf.Cell(x, y)
			if cell.Text == "" || cell.Text == " " {
				continue
			}
			fg := colour(cell.Style.Fg, "#aaaaaa")
			if cell.Style.Attr&screen.Reverse != 0 {
				fg = colour(cell.Style.Bg, "#000000")
			}
			weight := ""
			if cell.Style.Attr&screen.Bold != 0 {
				weight = ` font-weight="bold"`
			}
			if cell.Style.Attr&screen.Dim != 0 {
				weight += ` opacity="0.6"`
			}
			fmt.Fprintf(&b, `<text x="%.2f" y="%.2f" fill="%s"%s xml:space="preserve">%s</text>`+"\n",
				float64(x)*cw, float64(y)*ch+ch*0.78, fg, weight, html.EscapeString(cell.Text))
		}
	}
	b.WriteString("</g>\n</svg>\n")
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}
