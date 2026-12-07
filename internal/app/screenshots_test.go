package app

import (
	"fmt"
	"html"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/adrianptr/apcode/internal/screen"
	"github.com/adrianptr/apcode/internal/settings"
	"github.com/adrianptr/apcode/internal/state"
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
	root := sampleProject(t)
	h := newHarness(t, state.Store{Dir: t.TempDir()}, root)
	h.buf = screen.NewBuffer(132, 50)
	// The agents are made up: programs that print what an agent could show.
	programs := t.TempDir()
	h.a.lookPath = func(name string) (string, error) { return exec.LookPath(filepath.Join(programs, name)) }
	agent := func(name, lines string) string {
		file := filepath.Join(programs, name)
		if err := os.WriteFile(file, []byte("#!/bin/sh\nprintf '"+lines+"'\ncat >/dev/null\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		return name
	}
	h.set(func(g *settings.Global) {
		g.Terminal.Shell = `sh -c "printf '$ go test ./...\nok  \tinventory/api\t0.412s\nok  \tinventory/store\t0.208s\n$ '; cat"`
		g.Agents = settings.Agents{Default: "builder", Commands: []settings.Command{
			{Name: "builder", Command: agent("builder", `> Add paging to the list handler, with limit and offset.\n\nI will look at the handler and its test first.\n\n  read handler.go\n  edit handler.go\n  go test ./...\n\nDone: the handler takes limit and offset, and the tests pass.\n\n> `)},
			{Name: "reviewer", Command: agent("reviewer", `> Review the paging change in handler.go.\n\nReading the change now.\n\n  read handler.go\n\n> `)},
		}}
	})

	p := h.a.current()
	h.open("handler.go")
	h.a.ui.Focus(p.document().handler())
	p.document().edit.GoTo(24, 1)

	h.press("f4")
	other, _ := h.a.agentSpec("reviewer")
	h.a.startAgent(p, other)
	// The agents get more rows, and the terminal fewer.
	for range 9 {
		h.a.heighten(1)
	}
	h.press("f6")
	h.a.ui.Focus(p.tree)
	h.press("f5")
	p.terminalsPane.Size = 7
	h.waitFor("ok  ")
	h.waitFor("Done:")
	h.waitFor("Reading the change")
	h.a.ui.Focus(p.document().handler())
	h.a.refreshGit()
	h.draw()
	shoot(t, h, filepath.Join(out, "main-black.svg"))

	h.press("ctrl+t")
	shoot(t, h, filepath.Join(out, "main-blue.svg"))
	h.press("ctrl+t")

	// A message that waits for the user to deliver it.
	if _, err := h.a.send(p, p.agents[0], "reviewer", "I added paging to handler.go. Please look for off by one errors."); err != nil {
		t.Fatal(err)
	}
	h.draw()
	h.expect("Message for reviewer")
	shoot(t, h, filepath.Join(out, "message.svg"))
	h.press("esc")

	// The settings, on the agents.
	h.press("f9", "down", "down", "down", "down", "down", "down")
	shoot(t, h, filepath.Join(out, "settings.svg"))
	h.press("esc")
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
