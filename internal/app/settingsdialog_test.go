package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aptecstudio/apcode/internal/settings"
	"github.com/aptecstudio/apcode/internal/state"
	"github.com/aptecstudio/apcode/internal/theme"
)

func TestSettingsEditor(t *testing.T) {
	h := start(t)
	d := h.open("README.md")
	h.press("f9", "down")
	h.expect("Editor", "All projects", "This project", "[ ] Auto Save", "[ ] Soft Wrap",
		"Automatic", "Spaces per level", "Width of a tab")

	// Without a project, the options are those of the user. Soft wrap and the
	// width of a tab apply to the open editors when the window is closed.
	h.press("tab", "tab", "tab", "space")
	h.press("tab", "tab", "tab", "ctrl+a")
	h.typeText("8")
	h.press("alt+o")
	h.reject("Width of a tab")
	if o := h.a.config.Editor; !o.SoftWrap || o.TabWidth != 8 || o.AutoSave {
		t.Fatalf("editor %+v", o)
	}
	if !d.edit.Wrap || d.edit.TabWidth != 8 {
		t.Errorf("wrap %t, tab width %d", d.edit.Wrap, d.edit.TabWidth)
	}
	if c, _, _ := h.store.Config(); c.Editor.TabWidth != 8 || !c.Editor.SoftWrap {
		t.Errorf("file %+v", c.Editor)
	}

	// For this project, only what differs from the options of the user is kept.
	h.press("f9", "down", "tab", "right")
	h.expect("A project keeps only the values that differ from", "yours.", "[x] Soft Wrap")
	h.press("tab", "space", "tab", "space")
	h.press("alt+o")
	p := h.a.current()
	if p.config.Editor.AutoSave == nil || !*p.config.Editor.AutoSave || p.config.Editor.SoftWrap == nil || *p.config.Editor.SoftWrap {
		t.Fatalf("project %+v", p.config.Editor)
	}
	if p.config.Editor.TabWidth != nil || p.config.Editor.Indent != nil {
		t.Errorf("a value that is the same was kept: %+v", p.config.Editor)
	}
	if d.edit.Wrap {
		t.Error("the project turned soft wrap off")
	}
	if !h.a.config.Editor.SoftWrap || h.a.config.Editor.AutoSave {
		t.Errorf("the user options changed: %+v", h.a.config.Editor)
	}
	data, err := os.ReadFile(filepath.Join(h.root, ".apcode", "config.json"))
	if err != nil || strings.Contains(string(data), "tab_width") || !strings.Contains(string(data), `"auto_save": true`) {
		t.Errorf("project file %s, %v", data, err)
	}
	// The key that toggles soft wrap follows the project that sets it.
	h.press("alt+z")
	if !d.edit.Wrap || p.config.Editor.SoftWrap == nil || !*p.config.Editor.SoftWrap {
		t.Errorf("alt+z: wrap %t, project %+v", d.edit.Wrap, p.config.Editor)
	}
}

func TestSettingsValidation(t *testing.T) {
	h := start(t)
	h.press("f9", "down", "tab", "tab", "tab", "tab", "tab", "tab", "ctrl+a")
	h.typeText("0")
	h.press("alt+o")
	h.expect("Settings", "editor.tab_width must be a number from 1 to 16.")
	if h.a.config.Editor.TabWidth != 4 {
		t.Fatalf("a value that is not valid was kept: %+v", h.a.config.Editor)
	}
	h.press("ctrl+a")
	h.typeText("abc")
	h.press("alt+a")
	h.expect("editor.tab_width must be a whole number.")
	h.press("ctrl+a")
	h.typeText("2")
	h.press("alt+a")
	h.expect("The settings were applied.")
	if h.a.config.Editor.TabWidth != 2 {
		t.Errorf("tab width %d", h.a.config.Editor.TabWidth)
	}
	// Cancel keeps nothing.
	h.press("ctrl+a")
	h.typeText("9")
	h.press("alt+c")
	h.reject("Width of a tab")
	if h.a.config.Editor.TabWidth != 2 {
		t.Errorf("tab width %d", h.a.config.Editor.TabWidth)
	}
}

func TestSettingsAppearanceAndGit(t *testing.T) {
	h := start(t)
	h.press("f9", "down", "down")
	h.expect("Theme", "(*) Blue", "( ) Black", "[x] Show the Project Bar")
	h.press("tab", "down", "tab", "space")
	h.press("alt+o")
	if h.a.ui.Theme() != theme.Black || h.a.config.Appearance.Theme != theme.Black {
		t.Fatalf("theme %q", h.a.ui.Theme())
	}
	if !h.a.hideBar || h.a.config.Appearance.ProjectBar {
		t.Errorf("project bar: hidden %t, setting %t", h.a.hideBar, h.a.config.Appearance.ProjectBar)
	}
	h.reject("Projects  ")

	h.press("f9", "down", "down", "down", "down")
	h.expect("Read the repository every (seconds)", "Commits in the history", "(*) Ask")
	h.press("tab", "ctrl+a")
	h.typeText("5")
	h.press("tab", "ctrl+a")
	h.typeText("20")
	h.press("tab", "down", "down")
	h.press("alt+o")
	g := h.a.config.Git
	if g.RefreshSeconds != 5 || g.History != 20 || g.Diverged != settings.PullRebase {
		t.Errorf("git %+v", g)
	}
	if h.a.tickSeconds.Load() != 5 {
		t.Errorf("timer %d", h.a.tickSeconds.Load())
	}

	// The same menu entry that the bar has.
	h.press("alt+s")
	h.expect("General", "Editor", "Appearance", "Keybindings", "Git", "Agents")
	h.press("esc")
}

func TestSettingsKeybindings(t *testing.T) {
	h := start(t)
	h.open("README.md")
	h.press("f9", "down", "down", "down")
	h.expect("Keybindings", "ctrl+q", "<Change>", "<Reset >", "<Reset All>")

	keys := h.section(3).(*keysSection)
	index := -1
	for i, b := range keys.commands {
		if b.Command == cmdFind {
			index = i
		}
	}
	keys.list.Select(index)
	h.press("tab", "enter")
	h.expect("Change Key", `Press the new key for "find".`)

	// A key that is typed, or that another command has, is refused.
	h.press("a")
	h.expect("This key cannot be used for a command.")
	h.press("ctrl+s")
	h.expect(`ctrl+s is already the key of "save".`)
	h.press("ctrl+e")
	h.reject("Change Key")
	h.expect("* find")
	h.press("alt+o")
	if got := h.a.ui.Keys.Label(cmdFind); got != "ctrl+e" {
		t.Fatalf("label = %q", got)
	}
	if c, _, _ := h.store.Config(); len(c.Keys) != 1 || c.Keys["find"][0] != "ctrl+e" {
		t.Errorf("keys %v", c.Keys)
	}

	// The new key works, and the old one does not.
	h.press("ctrl+f")
	h.reject("Find and Replace")
	h.press("ctrl+e")
	h.expect("Find and Replace")
	h.press("esc")
	h.press("alt+e")
	h.expect("ctrl+e")

	// The menus show it, and escape leaves the window without changes.
	h.press("esc", "f9", "down", "down", "down")
	keys = h.section(3).(*keysSection)
	keys.list.Select(index)
	h.press("tab", "enter", "esc")
	h.reject("Change Key")
	h.press("tab", "tab", "tab", "enter")
	if len(h.a.settings.g.Keys) != 0 {
		t.Errorf("not reset: %v", h.a.settings.g.Keys)
	}
	h.press("alt+o")
	if got := h.a.ui.Keys.Label(cmdFind); got != "ctrl+f" {
		t.Errorf("label = %q", got)
	}
	if c, _, _ := h.store.Config(); len(c.Keys) != 0 {
		t.Errorf("keys %v", c.Keys)
	}
}

func TestSettingsKeysInTheFile(t *testing.T) {
	store := state.Store{Dir: t.TempDir()}
	config := `{"keys": {"find": ["ctrl+e"], "nope": ["f2"], "save": ["ctrl+q"], "replace": ["ctrl+nope"]}}`
	if err := os.WriteFile(filepath.Join(store.Dir, "config.json"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	h := newHarness(t, store, newProjectDir(t, "demo"))
	// What is valid is used, and each problem is told.
	if got := h.a.ui.Keys.Label(cmdFind); got != "ctrl+e" {
		t.Errorf("find = %q", got)
	}
	if got := h.a.ui.Keys.Label(cmdSave); got != "ctrl+s" {
		t.Errorf("save = %q", got)
	}
	h.expect(`keys for "nope"`, `The keys of "save" were not used`, `already the key of "quit"`, `The keys of "replace" were not used`)
}

func TestSettingsAgents(t *testing.T) {
	h := start(t)
	h.press("f9", "down", "down", "down", "down", "down", "down")
	h.expect("Agents", "No profiles yet.", "< Add  >", "< Edit >", "<Delete>", "<Make Default>")

	// A profile with an address that is not valid is refused, and stays open.
	h.press("tab", "enter")
	h.expect("New Profile", "Name", "Backend", "Anthropic", "OpenAI", "Model", "Endpoint", "Key variable", "System prompt",
		"Read files", "Write files", "Run commands", "Network", "At usage limit", "Wait and Continue", "Limits", "Tokens", "Seconds", "Steps")
	h.typeText("web")
	h.press("tab", "tab", "tab")
	h.typeText("a-model")
	h.press("tab")
	h.typeText("example.org")
	h.press("alt+o")
	h.expect("New Profile", "profile.endpoint must be a web address that starts with http:// or")

	// A secret is not a name of a variable.
	h.press("ctrl+a")
	h.typeText("https://example.org/v1")
	h.press("tab")
	h.typeText("sk-secret-value")
	h.press("alt+o")
	h.expect("profile.credentials_env must be the name of an environment", "variable, such as MY_API_KEY, not the key itself.")
	h.reject("sk-secret-value must")
	h.press("ctrl+a")
	h.typeText("MY_KEY")
	h.press("tab")
	h.typeText("Be brief.")
	// Write files: deny. Run commands: allow.
	h.press("tab", "tab", "left", "tab", "right")
	h.press("tab", "tab", "tab", "tab", "tab", "ctrl+a")
	h.typeText("30")
	h.press("alt+o")
	h.reject("New Profile")
	h.expect("web (http)")
	h.reject("* web")
	profiles := h.a.settings.g.Agents.Profiles
	if len(profiles) != 1 || h.a.settings.g.Agents.Default != "" {
		t.Fatalf("profiles %+v", profiles)
	}

	// The first profile can be made the default.
	h.press("tab", "tab", "tab", "enter")
	if h.a.settings.g.Agents.Default != "web" {
		t.Errorf("default = %q", h.a.settings.g.Agents.Default)
	}
	h.expect("* web (http)")
	h.press("alt+o")
	p := h.a.config.Agents.Profiles
	if len(p) != 1 {
		t.Fatalf("saved %+v", p)
	}
	want := settings.Profile{
		Name: "web", Backend: settings.BackendHTTP, Model: "a-model", Endpoint: "https://example.org/v1",
		Protocol: settings.ProtocolAnthropic, OnLimit: settings.LimitStop,
		CredentialsEnv: "MY_KEY", SystemPrompt: "Be brief.",
		Permissions: settings.Permissions{Read: settings.Allow, Write: settings.Deny, Run: settings.Allow, Network: settings.Deny, Outside: settings.Ask},
		Limits:      settings.Limits{MaxTokens: 0, TimeoutSeconds: 30},
	}
	if p[0] != want {
		t.Errorf("profile %+v\nwant %+v", p[0], want)
	}
	if h.a.config.Agents.Default != "web" {
		t.Errorf("default = %q", h.a.config.Agents.Default)
	}
	// The key is never written, only the name of its variable.
	data, _ := os.ReadFile(filepath.Join(h.store.Dir, "config.json"))
	if !strings.Contains(string(data), `"credentials_env": "MY_KEY"`) || strings.Contains(string(data), "sk-secret") {
		t.Errorf("config %s", data)
	}
}

func TestSettingsProblemsAtStart(t *testing.T) {
	store := state.Store{Dir: t.TempDir()}
	config := `{"editor": {"tab_width": 99}, "git": {"diverged": "never"},
		"agents": {"profiles": [{"name": "web", "backend": "http", "model": "m", "endpoint": "https://example.org", "api_key": "abc"}]}}`
	if err := os.WriteFile(filepath.Join(store.Dir, "config.json"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	root := newProjectDir(t, "demo")
	if err := os.MkdirAll(filepath.Join(root, ".apcode"), 0o755); err != nil {
		t.Fatal(err)
	}
	project := `{"editor": {"indent": "mixed", "auto_save": true}}`
	if err := os.WriteFile(filepath.Join(root, ".apcode", "config.json"), []byte(project), 0o600); err != nil {
		t.Fatal(err)
	}

	h := newHarness(t, store, root)
	// The program starts with the usual values, and tells what was wrong: first
	// for the project, which was opened last, then for the user.
	h.expect("The settings of demo are not valid", "editor.indent must be one of: auto, tabs,")
	h.press("enter")
	h.expect("Some settings are not valid", "editor.tab_width must be a number from 1 to 16.",
		"git.diverged must be one of: ask, merge, rebase.", "agents.profiles[0].api_key must not hold a", "secret. Keep the key in an environment variable")
	h.press("enter")
	if h.a.config.Editor.TabWidth != 4 || h.a.config.Git.Diverged != settings.PullAsk {
		t.Errorf("settings %+v", h.a.config)
	}
	p := h.a.current()
	if p.config.Editor.AutoSave == nil || !*p.config.Editor.AutoSave || h.a.config.Effective(p.config).Indent != settings.IndentAuto {
		t.Errorf("project %+v", p.config)
	}
	// The profile is kept, without the secret, and saving writes no secret.
	if len(h.a.config.Agents.Profiles) != 1 {
		t.Fatalf("profiles %+v", h.a.config.Agents.Profiles)
	}
	h.set(func(g *settings.Global) { g.Editor.TabWidth = 3 })
	if data, _ := os.ReadFile(filepath.Join(store.Dir, "config.json")); strings.Contains(string(data), "abc") || strings.Contains(string(data), "api_key") {
		t.Errorf("config %s", data)
	}
}
