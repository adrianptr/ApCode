package settings

import (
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

func TestAgentCommands(t *testing.T) {
	g := Defaults()
	g.Agents = Agents{Default: "Codex", Commands: []Command{{Name: "local", Command: "claude --model x"}}}
	if problems := g.Validate(); len(problems) > 0 {
		t.Fatalf("problems %v", problems)
	}

	for name, command := range map[string]Command{
		"no name":      {" ", "x"},
		"long name":    {strings.Repeat("a", MaxName+1), "x"},
		"no command":   {"a", " "},
		"long command": {"a", strings.Repeat("x", MaxCommand+1)},
		"two lines":    {"a", "x\ny"},
		"known name":   {"Codex", "x"},
	} {
		g := Defaults()
		g.Agents.Commands = []Command{command}
		if len(g.Validate()) == 0 {
			t.Errorf("%s: accepted", name)
		}
	}

	// A command that cannot be used is dropped when the file is read. The
	// profiles of an older version are ignored.
	g, problems := Parse([]byte(`{"agents": {"profiles": [{"name": "old"}], "commands": [
		{"name": "a", "command": "x"}, {"name": "a", "command": "y"}, {"name": "b", "command": ""}]}}`))
	if len(g.Agents.Commands) != 1 || len(problems) != 2 {
		t.Errorf("commands %+v, problems %v", g.Agents.Commands, problems)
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
