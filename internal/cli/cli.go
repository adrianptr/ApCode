// Package cli knows the official command line agents: how to start each one
// with the MCP server of ApCode, how it says that it finished a turn, and how
// it resumes a conversation. Everything is given for one run, with arguments,
// environment variables and files of its own: the settings of the user and the
// files of the project are never changed.
package cli

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/adrianptr/apcode/internal/bridge"
	"github.com/adrianptr/apcode/internal/mcp"
)

// Tool is a command line agent that ApCode knows.
type Tool struct {
	Name    string // The name shown to the user.
	Program string // The program to run.
}

// The programs of the known agents.
const (
	Claude   = "claude"
	Codex    = "codex"
	Gemini   = "gemini"
	Copilot  = "copilot"
	OpenCode = "opencode"
)

// Known lists the agents that ApCode knows, in the order of the menu.
var Known = []Tool{
	{"Claude Code", Claude},
	{"Codex", Codex},
	{"Gemini", Gemini},
	{"Copilot", Copilot},
	{"OpenCode", OpenCode},
}

// Kind returns the program of the known agent that a command runs, or an empty
// text for another program. A command of the user that runs a known agent, with
// other arguments, gets the same treatment.
func Kind(program string) string {
	name := strings.ToLower(filepath.Base(program))
	for _, ext := range []string{".exe", ".cmd", ".bat"} {
		name = strings.TrimSuffix(name, ext)
	}
	for _, t := range Known {
		if name == t.Program {
			return name
		}
	}
	return ""
}

// Options says what to start.
type Options struct {
	Program string   // The program, as found on the system.
	Args    []string // The arguments of the user.
	Dir     string   // A private folder for the files of this run.
	Self    string   // The program of ApCode.
	Socket  string   // The socket of ApCode.
	Token   string   // The token of the agent.
	Resume  bool     // Whether to resume the last conversation of the folder.
}

// Launch is how to start an agent.
type Launch struct {
	Args []string
	Env  []string // Variables to add to the environment, as "NAME=value".
	// MCP reports whether the agent gets the tools to talk to the others.
	MCP bool
	// Signals reports whether the agent is expected to say when it finishes a
	// turn.
	Signals bool
}

// Prepare returns how to start a program. A program that is not a known agent
// is started with the arguments of the user only.
func Prepare(o Options) (Launch, error) {
	args := append([]string(nil), o.Args...)
	server := []string{"mcp", "--socket", o.Socket, "--agent", o.Token}
	hook := func(event string) []string {
		return []string{o.Self, "hook", "--socket", o.Socket, "--agent", o.Token, "--event", event}
	}

	switch Kind(o.Program) {
	case Claude:
		mcpFile, err := writeJSON(o.Dir, "mcp.json", object{
			"mcpServers": object{mcp.Name: object{"type": "stdio", "command": o.Self, "args": server}},
		})
		if err != nil {
			return Launch{}, err
		}
		run := func(event string) []object {
			return []object{{"type": "command", "command": shellLine(hook(event))}}
		}
		settings, err := writeJSON(o.Dir, "settings.json", object{"hooks": object{
			"Stop":             []object{{"hooks": run(bridge.OpDone)}},
			"UserPromptSubmit": []object{{"hooks": run(bridge.OpBusy)}},
			"Notification":     []object{{"matcher": "permission_prompt", "hooks": run(bridge.OpBusy)}},
		}})
		if err != nil {
			return Launch{}, err
		}
		allowed := make([]string, len(mcp.Harmless))
		for i, name := range mcp.Harmless {
			allowed[i] = "mcp__" + mcp.Name + "__" + name
		}
		if o.Resume {
			args = append(args, "--continue")
		}
		args = append(args, "--mcp-config", mcpFile, "--settings", settings, "--allowedTools", strings.Join(allowed, ","))
		return Launch{Args: args, MCP: true, Signals: true}, nil

	case Codex:
		set := func(key string, value any) {
			// The values of TOML that are used here are written as in JSON.
			data, _ := json.Marshal(value)
			args = append(args, "-c", key+"="+string(data))
		}
		prefix := "mcp_servers." + mcp.Name
		set(prefix+".command", o.Self)
		set(prefix+".args", server)
		for _, name := range mcp.Harmless {
			set(prefix+".tools."+name+".approval_mode", "approve")
		}
		// Codex adds the description of the turn as one more argument.
		set("notify", hook(bridge.OpDone))
		if o.Resume {
			args = append(args, "resume", "--last")
		}
		return Launch{Args: args, MCP: true, Signals: true}, nil

	case Gemini:
		if o.Resume {
			args = append(args, "--resume", "latest")
		}
		// The only way to add settings for one run is to take the place of the
		// settings of the system, so it is not done when there are some.
		if systemGeminiSettings() {
			return Launch{Args: args}, nil
		}
		run := func(event string) []object {
			return []object{{"matcher": "*", "hooks": []object{{"type": "command", "name": mcp.Name + "-" + event, "command": shellLine(hook(event))}}}}
		}
		file, err := writeJSON(o.Dir, "gemini.json", object{
			"mcpServers": object{mcp.Name: object{"command": o.Self, "args": server}},
			"hooks":      object{"BeforeAgent": run(bridge.OpBusy), "AfterAgent": run(bridge.OpDone)},
		})
		if err != nil {
			return Launch{}, err
		}
		return Launch{Args: args, Env: []string{"GEMINI_CLI_SYSTEM_SETTINGS_PATH=" + file}, MCP: true, Signals: true}, nil

	case Copilot:
		file, err := writeJSON(o.Dir, "mcp.json", object{
			"mcpServers": object{mcp.Name: object{"type": "local", "command": o.Self, "args": server, "tools": []string{"*"}}},
		})
		if err != nil {
			return Launch{}, err
		}
		allowed := make([]string, len(mcp.Harmless))
		for i, name := range mcp.Harmless {
			allowed[i] = mcp.Name + "(" + name + ")"
		}
		if o.Resume {
			args = append(args, "--continue")
		}
		args = append(args, "--additional-mcp-config", "@"+file, "--allow-tool="+strings.Join(allowed, ","))
		return Launch{Args: args, MCP: true}, nil

	case OpenCode:
		// The first version and the later ones write the servers differently.
		first := firstVersion(o.Program)
		if o.Resume && first {
			args = append(args, "--continue")
		}
		if os.Getenv("OPENCODE_CONFIG_CONTENT") != "" {
			return Launch{Args: args}, nil
		}
		entry := object{"type": "local", "command": append([]string{o.Self}, server...)}
		servers := object{mcp.Name: entry}
		if !first {
			servers = object{"servers": servers}
		}
		data, err := json.Marshal(object{"mcp": servers})
		if err != nil {
			return Launch{}, err
		}
		return Launch{Args: args, Env: []string{"OPENCODE_CONFIG_CONTENT=" + string(data)}, MCP: true}, nil
	}
	return Launch{Args: args}, nil
}

type object = map[string]any

func writeJSON(dir, name string, value any) (string, error) {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	file := filepath.Join(dir, name)
	return file, os.WriteFile(file, data, 0o600)
}

// shellLine joins the words of a command for the shell that runs the hooks.
func shellLine(words []string) string {
	quoted := make([]string, len(words))
	for i, w := range words {
		if runtime.GOOS == "windows" {
			quoted[i] = `"` + w + `"`
		} else {
			quoted[i] = "'" + strings.ReplaceAll(w, "'", `'\''`) + "'"
		}
	}
	return strings.Join(quoted, " ")
}

// systemGeminiSettings reports whether Gemini already has settings of the
// system, which an administrator may rely on. The tests replace it.
var systemGeminiSettings = func() bool {
	if os.Getenv("GEMINI_CLI_SYSTEM_SETTINGS_PATH") != "" {
		return true
	}
	file := "/etc/gemini-cli/settings.json"
	switch runtime.GOOS {
	case "darwin":
		file = "/Library/Application Support/GeminiCli/settings.json"
	case "windows":
		file = `C:\ProgramData\gemini-cli\settings.json`
	}
	_, err := os.Stat(file)
	return err == nil
}

// firstVersion reports whether the program of OpenCode is of version 0 or 1.
// When it does not say, it is taken to be.
var firstVersion = func(program string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, program, "--version").Output()
	if err != nil {
		return true
	}
	major, _, _ := strings.Cut(strings.TrimPrefix(strings.TrimSpace(string(out)), "v"), ".")
	return major == "0" || major == "1" || len(major) == 0 || major[0] < '0' || major[0] > '9'
}
