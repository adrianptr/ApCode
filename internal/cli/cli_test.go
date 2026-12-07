package cli

import (
	"os"
	"slices"
	"strings"
	"testing"
)

func TestKind(t *testing.T) {
	for program, want := range map[string]string{
		"claude": Claude, "/usr/local/bin/codex": Codex, "Gemini.CMD": Gemini,
		"copilot.exe": Copilot, "opencode": OpenCode, "sh": "", "claude-x": "",
	} {
		if got := Kind(program); got != want {
			t.Errorf("Kind(%q) = %q, want %q", program, got, want)
		}
	}
}

func TestPrepare(t *testing.T) {
	gemini, version := systemGeminiSettings, firstVersion
	t.Cleanup(func() { systemGeminiSettings, firstVersion = gemini, version })
	systemGeminiSettings = func() bool { return false }
	firstVersion = func(string) bool { return true }
	t.Setenv("OPENCODE_CONFIG_CONTENT", "")

	prepare := func(program string, resume bool) (Launch, string) {
		t.Helper()
		dir := t.TempDir()
		l, err := Prepare(Options{Program: program, Args: []string{"--mine"}, Dir: dir, Self: "/opt/it's/apcode", Socket: "/s", Token: "tok", Resume: resume})
		if err != nil {
			t.Fatal(err)
		}
		all := strings.Join(append(slices.Clone(l.Args), l.Env...), "\n")
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			data, _ := os.ReadFile(dir + "/" + e.Name())
			all += "\n" + string(data)
		}
		if len(l.Args) == 0 || l.Args[0] != "--mine" {
			t.Errorf("%s: the arguments of the user are lost: %q", program, l.Args)
		}
		return l, all
	}

	for _, tt := range []struct {
		program string
		signals bool
		resume  []string
		want    []string
	}{
		{Claude, true, []string{"--continue"}, []string{"--mcp-config", "--settings", `"Stop"`, "mcp__apcode__send_message"}},
		{Codex, true, []string{"resume", "--last"}, []string{`mcp_servers.apcode.command="/opt/it's/apcode"`, "notify=[", `tools.send_message.approval_mode="approve"`}},
		{Gemini, true, []string{"--resume", "latest"}, []string{"GEMINI_CLI_SYSTEM_SETTINGS_PATH=", `"AfterAgent"`, `"mcpServers"`}},
		{Copilot, false, []string{"--continue"}, []string{"--additional-mcp-config", "--allow-tool=apcode(list_agents)"}},
		{OpenCode, false, []string{"--continue"}, []string{`OPENCODE_CONFIG_CONTENT={"mcp":{"apcode":{`}},
	} {
		l, all := prepare(tt.program, true)
		if !l.MCP || l.Signals != tt.signals {
			t.Errorf("%s: MCP %v, signals %v", tt.program, l.MCP, l.Signals)
		}
		for _, w := range append(tt.want, tt.resume...) {
			if !strings.Contains(all, w) {
				t.Errorf("%s: no %q in\n%s", tt.program, w, all)
			}
		}
		// Writing the notes always asks the user.
		if strings.Contains(all, "apcode(write_notes)") || strings.Contains(all, "__write_notes") || strings.Contains(all, "tools.write_notes") {
			t.Errorf("%s: write_notes is allowed in advance", tt.program)
		}
		if _, all := prepare(tt.program, false); strings.Contains(all, tt.resume[0]+"\n") {
			t.Errorf("%s: resumes without being asked", tt.program)
		}
	}

	if l, _ := prepare("sh", true); l.MCP || l.Signals || len(l.Args) != 1 || len(l.Env) != 0 {
		t.Errorf("another program: %+v", l)
	}
	// The settings of the system of Gemini are never replaced.
	systemGeminiSettings = func() bool { return true }
	if l, _ := prepare(Gemini, false); l.MCP || len(l.Env) != 0 {
		t.Errorf("gemini with settings of the system: %+v", l)
	}
	firstVersion = func(string) bool { return false }
	if _, all := prepare(OpenCode, false); !strings.Contains(all, `{"mcp":{"servers":{"apcode"`) {
		t.Errorf("opencode 2: %s", all)
	}
}

func TestShellLine(t *testing.T) {
	if got := shellLine([]string{"/it's/a b", "x"}); !strings.Contains(got, "a b") {
		t.Errorf("%s", got)
	}
}
