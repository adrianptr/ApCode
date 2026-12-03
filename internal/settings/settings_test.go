package settings

import (
	"slices"
	"strings"
	"testing"
)

func TestDefaultsAreValid(t *testing.T) {
	if problems := Defaults().Validate(); len(problems) > 0 {
		t.Errorf("problems %v", problems)
	}
	if problems := (Project{}).Validate(); len(problems) > 0 {
		t.Errorf("project problems %v", problems)
	}
}

func TestParseEmptyAndMigrate(t *testing.T) {
	g, problems := Parse(nil)
	if len(problems) > 0 || g.Editor.TabWidth != 4 || !g.Appearance.ProjectBar || g.Git.History != 50 {
		t.Errorf("defaults: %+v, %v", g, problems)
	}

	// The file of the first versions has the options of the editor at the top.
	g, problems = Parse([]byte(`{"auto_save": true, "soft_wrap": true, "language": "it"}`))
	if len(problems) > 0 || !g.Editor.AutoSave || !g.Editor.SoftWrap || g.Language != "it" {
		t.Errorf("migrated: %+v, %v", g, problems)
	}
	// With the new section, the old names are not read again.
	g, _ = Parse([]byte(`{"auto_save": true, "editor": {"soft_wrap": true, "indent": "auto", "indent_width": 2, "tab_width": 8}}`))
	if g.Editor.AutoSave || !g.Editor.SoftWrap || g.Editor.IndentWidth != 2 || g.Editor.TabWidth != 8 {
		t.Errorf("new form: %+v", g.Editor)
	}
	// What the file leaves out is the usual value.
	if g.Git.RefreshSeconds != 2 {
		t.Errorf("git %+v", g.Git)
	}

	if _, problems := Parse([]byte(`{`)); len(problems) != 1 || !strings.Contains(problems[0].Error(), "JSON") {
		t.Errorf("problems %v", problems)
	}
}

func TestNormalize(t *testing.T) {
	g, problems := Parse([]byte(`{
		"language": "Italian!",
		"appearance": {"theme": "purple", "project_bar": true},
		"editor": {"indent": "mixed", "indent_width": 0, "tab_width": 99},
		"git": {"refresh_seconds": 0, "history": 5000, "diverged": "never"}
	}`))
	if len(problems) != 8 {
		t.Errorf("%d problems: %v", len(problems), problems)
	}
	want := Defaults()
	want.Appearance.ProjectBar = true
	if g.Language != "" || g.Appearance.Theme != want.Appearance.Theme || g.Editor != want.Editor || g.Git != want.Git {
		t.Errorf("not normalized: %+v", g)
	}
	// Each problem names the setting.
	text := ""
	for _, p := range problems {
		text += p.Error() + "\n"
	}
	for _, name := range []string{"language", "appearance.theme", "editor.indent ", "editor.indent_width", "editor.tab_width", "git.refresh_seconds", "git.history", "git.diverged"} {
		if !strings.Contains(text, name) {
			t.Errorf("%s is not named in:\n%s", name, text)
		}
	}
	// The same problems are found without changing anything.
	bad := Defaults()
	bad.Editor.TabWidth = 0
	if problems := bad.Validate(); len(problems) != 1 || bad.Editor.TabWidth != 0 {
		t.Errorf("Validate: %v, %+v", problems, bad.Editor)
	}
}

func profile(name string) Profile {
	return Profile{
		Name: name, Backend: BackendHTTP, Protocol: ProtocolOpenAI, Model: "a-model", Endpoint: "https://example.org/v1",
		OnLimit: LimitStop, Permissions: DefaultPermissions(),
	}
}

func TestProfiles(t *testing.T) {
	g := Defaults()
	g.Agents = Agents{Default: "web", Profiles: []Profile{profile("web"), {
		Name: "local", Backend: BackendProcess, Command: "agent --stdio", CredentialsEnv: "MY_KEY_2", OnLimit: LimitWait,
		Permissions: DefaultPermissions(), Limits: Limits{MaxTokens: 1000, TimeoutSeconds: 60, MaxSteps: 20},
	}}}
	if problems := g.Validate(); len(problems) > 0 {
		t.Fatalf("problems %v", problems)
	}

	for name, change := range map[string]func(*Profile){
		"name":        func(p *Profile) { p.Name = " " },
		"long name":   func(p *Profile) { p.Name = strings.Repeat("a", MaxName+1) },
		"backend":     func(p *Profile) { p.Backend = "ftp" },
		"endpoint":    func(p *Profile) { p.Endpoint = "example.org" },
		"protocol":    func(p *Profile) { p.Protocol = "soap" },
		"no model":    func(p *Profile) { p.Model = " " },
		"on limit":    func(p *Profile) { p.OnLimit = "sometimes" },
		"no host":     func(p *Profile) { p.Endpoint = "https://" },
		"user":        func(p *Profile) { p.Endpoint = "https://me:pw@example.org" },
		"key in url":  func(p *Profile) { p.Endpoint = "https://example.org/v1?key=abc" },
		"command":     func(p *Profile) { p.Backend, p.Command = BackendProcess, "" },
		"env":         func(p *Profile) { p.CredentialsEnv = "sk-abc123" },
		"env space":   func(p *Profile) { p.CredentialsEnv = "MY KEY" },
		"permission":  func(p *Profile) { p.Permissions.Run = "sometimes" },
		"limit":       func(p *Profile) { p.Limits.MaxSteps = -1 },
		"long prompt": func(p *Profile) { p.SystemPrompt = strings.Repeat("x", MaxSystemPrompt+1) },
	} {
		t.Run(name, func(t *testing.T) {
			g := Defaults()
			p := profile("web")
			change(&p)
			g.Agents.Profiles = []Profile{p}
			if len(g.Validate()) == 0 {
				t.Error("accepted")
			}
		})
	}

	// The official address and the usual protocol are used when they are left out.
	g = Defaults()
	g.Agents.Profiles = []Profile{profile("web")}
	g.Agents.Profiles[0].Endpoint = ""
	if problems := g.Validate(); len(problems) > 0 {
		t.Errorf("an empty endpoint: %v", problems)
	}
	if parsed, _ := Parse([]byte(`{"agents": {"profiles": [{"name": "a", "backend": "http", "model": "m"}]}}`)); parsed.Agents.Profiles[0].Protocol != ProtocolOpenAI || parsed.Agents.Profiles[0].OnLimit != LimitStop {
		t.Errorf("defaults %+v", parsed.Agents.Profiles)
	}

	// A profile that cannot be used is dropped when the file is read, and the
	// others stay. A duplicate name and a default that is missing are reported.
	g, problems := Parse([]byte(`{"agents": {"default": "gone", "profiles": [
		{"name": "ok", "backend": "http", "model": "m", "endpoint": "https://example.org"},
		{"name": "ok", "backend": "http", "model": "m", "endpoint": "https://example.org"},
		{"name": "bad", "backend": "http", "model": "m", "endpoint": "nope"},
		{"name": "odd", "backend": "http", "model": "m", "endpoint": "https://example.org", "permissions": {"read": "maybe"}}
	]}}`))
	names := []string{}
	for _, p := range g.Agents.Profiles {
		names = append(names, p.Name)
	}
	if !slices.Equal(names, []string{"ok", "odd"}) || g.Agents.Default != "" || len(problems) != 4 {
		t.Errorf("profiles %v, default %q, problems %v", names, g.Agents.Default, problems)
	}
	// A permission that is not valid becomes the careful one.
	if odd, _ := g.Agents.Profile("odd"); odd.Permissions.Read != Ask {
		t.Errorf("permissions %+v", odd.Permissions)
	}
}

func TestSecrets(t *testing.T) {
	// A secret in the file is reported, never read, and never written back.
	g, problems := Parse([]byte(`{"agents": {"profiles": [
		{"name": "web", "backend": "http", "model": "m", "endpoint": "https://example.org", "api_key": "abc", "Token": "x"}
	]}}`))
	if len(problems) != 2 {
		t.Errorf("problems %v", problems)
	}
	for _, p := range problems {
		if !strings.Contains(p.Error(), "agents.profiles[0].") || strings.Contains(p.Error(), "abc") {
			t.Errorf("problem %q", p)
		}
	}
	if len(g.Agents.Profiles) != 1 {
		t.Fatalf("profiles %+v", g.Agents.Profiles)
	}

	p := profile("web")
	if key, err := Secret(p); key != "" || err != nil {
		t.Errorf("no credentials: %q, %v", key, err)
	}
	p.CredentialsEnv = "APCODE_TEST_KEY"
	if _, err := Secret(p); err == nil || !strings.Contains(err.Error(), "APCODE_TEST_KEY") {
		t.Errorf("unset: %v", err)
	}
	t.Setenv("APCODE_TEST_KEY", "")
	if _, err := Secret(p); err == nil {
		t.Error("an empty variable was accepted")
	}
	t.Setenv("APCODE_TEST_KEY", "value")
	if key, err := Secret(p); key != "value" || err != nil {
		t.Errorf("set: %q, %v", key, err)
	}
}

func TestProject(t *testing.T) {
	g := Defaults()
	g.Editor.SoftWrap = true
	p, problems := ParseProject([]byte(`{"session_in_project": true,
		"editor": {"auto_save": true, "indent": "tabs", "tab_width": 8}}`))
	if len(problems) > 0 || !p.SessionInProject {
		t.Fatalf("%+v, %v", p, problems)
	}
	e := g.Effective(p)
	if !e.AutoSave || !e.SoftWrap || e.Indent != IndentTabs || e.TabWidth != 8 || e.IndentWidth != 4 {
		t.Errorf("effective %+v", e)
	}
	// An option that is not set follows the user, and one set to false wins.
	off := false
	e = g.Effective(Project{Editor: ProjectEditor{SoftWrap: &off}})
	if e.SoftWrap {
		t.Error("the project option was ignored")
	}
	if got := g.Effective(Project{}); got != g.Editor {
		t.Errorf("effective %+v", got)
	}

	// A value that is not valid is dropped, and the others stay.
	p, problems = ParseProject([]byte(`{"editor": {"indent": "x", "tab_width": 40, "auto_save": true}}`))
	if len(problems) != 2 || p.Editor.AutoSave == nil || g.Effective(p).TabWidth != 4 {
		t.Errorf("%+v, %v", p, problems)
	}
}

func TestTerminalSettings(t *testing.T) {
	g := Defaults()
	if g.Terminal.Scrollback != 5000 || g.Terminal.StartIn != StartProject || g.Terminal.Shell != "" {
		t.Errorf("defaults %+v", g.Terminal)
	}
	g, problems := Parse([]byte(`{"terminal": {"shell": "pwsh.exe", "scrollback": 200, "start_in": "home"}}`))
	if len(problems) > 0 || g.Terminal != (Terminal{Shell: "pwsh.exe", Scrollback: 200, StartIn: StartHome}) {
		t.Errorf("terminal %+v, %v", g.Terminal, problems)
	}
	g, problems = Parse([]byte(`{"terminal": {"shell": "a\nb", "scrollback": 999999, "start_in": "moon"}}`))
	if len(problems) != 3 || g.Terminal != Defaults().Terminal {
		t.Errorf("terminal %+v, %v", g.Terminal, problems)
	}
	text := ""
	for _, p := range problems {
		text += p.Error() + "\n"
	}
	for _, name := range []string{"terminal.shell", "terminal.scrollback", "terminal.start_in"} {
		if !strings.Contains(text, name) {
			t.Errorf("%s is not named in:\n%s", name, text)
		}
	}
	long := Defaults()
	long.Terminal.Shell = strings.Repeat("x", MaxCommand+1)
	if problems := long.Validate(); len(problems) != 1 {
		t.Errorf("problems %v", problems)
	}
}
