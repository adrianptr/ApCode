// Package settings is the model of the configuration of ApCode: the settings of
// the user, which are global, and those of a project, which can only change
// the options of the editor. It reads, checks and merges them, and holds the
// profiles of the agents. Secrets are never part of it: a profile names the
// environment variable that holds its key.
package settings

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/aptecstudio/apcode/internal/i18n"
	"github.com/aptecstudio/apcode/internal/theme"
)

// The ways to indent with the tab key.
const (
	IndentAuto   = "auto" // As the file does, or else as its language does.
	IndentTabs   = "tabs"
	IndentSpaces = "spaces"
)

// What to do when a pull finds new commits on both sides.
const (
	PullAsk    = "ask"
	PullMerge  = "merge"
	PullRebase = "rebase"
)

// The kinds of backend of an agent.
const (
	BackendHTTP    = "http"    // A web service that answers with a stream.
	BackendProcess = "process" // A command line program.
)

// The protocols of the HTTP backend.
const (
	ProtocolAnthropic = "anthropic" // The Messages API of Anthropic.
	ProtocolOpenAI    = "openai"    // Chat Completions, as many services offer it.
)

// What an agent does when the service says that its usage limit is reached.
const (
	LimitStop = "stop" // It tells the user and stops.
	LimitWait = "wait" // It waits for the limit to reset, and goes on.
)

// What an agent may do, for each capability.
const (
	Deny  = "deny"  // The agent cannot do it.
	Ask   = "ask"   // The human approves each time.
	Allow = "allow" // The agent does it alone.
)

// Editor holds the options of the code editor.
type Editor struct {
	// AutoSave saves the modified files without being asked.
	AutoSave bool `json:"auto_save"`
	// SoftWrap breaks long lines on the screen.
	SoftWrap bool `json:"soft_wrap"`
	// Indent says what the tab key inserts: IndentAuto, IndentTabs or
	// IndentSpaces.
	Indent string `json:"indent"`
	// IndentWidth is the number of spaces of one level, when the editor
	// indents with spaces and the file does not say otherwise.
	IndentWidth int `json:"indent_width"`
	// TabWidth is the width of a tab character on the screen.
	TabWidth int `json:"tab_width"`
}

// Git holds the options of the git panel.
type Git struct {
	// RefreshSeconds is how often the repository is read again.
	RefreshSeconds int `json:"refresh_seconds"`
	// History is the number of commits listed.
	History int `json:"history"`
	// Diverged is what a pull does when both sides have new commits: PullAsk,
	// PullMerge or PullRebase.
	Diverged string `json:"diverged"`
}

// The folders where a terminal starts.
const (
	StartProject = "project"
	StartHome    = "home"
)

// Terminal holds the options of the integrated terminal.
type Terminal struct {
	// Shell is the program that a terminal runs. It is empty for the shell of
	// the user, or for the command interpreter of Windows.
	Shell string `json:"shell,omitempty"`
	// Scrollback is the number of lines kept after they scroll off.
	Scrollback int `json:"scrollback"`
	// StartIn is the folder where a terminal starts: StartProject or StartHome.
	StartIn string `json:"start_in"`
}

// Appearance holds the options of the look of the interface.
type Appearance struct {
	Theme string `json:"theme"`
	// ProjectBar shows the bar with the open projects.
	ProjectBar bool `json:"project_bar"`
}

// Permissions says what an agent may do: Deny, Ask or Allow, for each
// capability.
type Permissions struct {
	Read    string `json:"read"`    // Read files.
	Write   string `json:"write"`   // Write files.
	Run     string `json:"run"`     // Run commands.
	Network string `json:"network"` // Reach the network.
	Outside string `json:"outside"` // Reach files outside the project.
}

// Limits keeps an agent from running without end. A zero means no limit.
type Limits struct {
	MaxTokens      int `json:"max_tokens"`
	TimeoutSeconds int `json:"timeout_seconds"`
	MaxSteps       int `json:"max_steps"`
}

// Profile describes an agent.
type Profile struct {
	Name    string `json:"name"`
	Backend string `json:"backend"`
	Model   string `json:"model,omitempty"`
	// Protocol is the language of an HTTP backend: ProtocolAnthropic or
	// ProtocolOpenAI.
	Protocol string `json:"protocol,omitempty"`
	// Endpoint is the address of an HTTP backend. When it is empty, the official
	// address of the protocol is used.
	Endpoint string `json:"endpoint,omitempty"`
	// OnLimit is what the agent does when its usage limit is reached: LimitStop
	// or LimitWait.
	OnLimit string `json:"on_limit,omitempty"`
	// Command starts a process backend, with its arguments.
	Command string `json:"command,omitempty"`
	// CredentialsEnv is the name of the environment variable that holds the
	// key of the service. The key itself is never kept in the settings.
	CredentialsEnv string      `json:"credentials_env,omitempty"`
	SystemPrompt   string      `json:"system_prompt,omitempty"`
	Permissions    Permissions `json:"permissions"`
	Limits         Limits      `json:"limits"`
}

// UnmarshalJSON reads a profile. What the file leaves out is what a new profile
// has: the usual permissions, instead of empty ones.
func (p *Profile) UnmarshalJSON(data []byte) error {
	type plain Profile
	q := plain{Permissions: DefaultPermissions(), Protocol: ProtocolOpenAI, OnLimit: LimitStop}
	if err := json.Unmarshal(data, &q); err != nil {
		return err
	}
	*p = Profile(q)
	return nil
}

// Agents holds the profiles of the agents.
type Agents struct {
	// Default is the name of the profile that new panels start with.
	Default  string    `json:"default,omitempty"`
	Profiles []Profile `json:"profiles,omitempty"`
}

// Global is the configuration of the user, for every project.
type Global struct {
	// Language is the code of the language of the interface. It is empty to
	// follow the language of the system.
	Language   string     `json:"language,omitempty"`
	Appearance Appearance `json:"appearance"`
	Editor     Editor     `json:"editor"`
	Git        Git        `json:"git"`
	Terminal   Terminal   `json:"terminal"`
	// Keys replaces the keys of commands: the name of a command, and its keys.
	Keys   map[string][]string `json:"keys,omitempty"`
	Agents Agents              `json:"agents"`
}

// ProjectEditor holds the options of the editor that a project changes. An
// option that is not set is the one of the user.
type ProjectEditor struct {
	AutoSave    *bool   `json:"auto_save,omitempty"`
	SoftWrap    *bool   `json:"soft_wrap,omitempty"`
	Indent      *string `json:"indent,omitempty"`
	IndentWidth *int    `json:"indent_width,omitempty"`
	TabWidth    *int    `json:"tab_width,omitempty"`
}

// Project is the configuration of a project, kept inside it.
type Project struct {
	// SessionInProject stores the session in the project folder, instead of
	// the configuration folder of the user.
	SessionInProject bool          `json:"session_in_project"`
	Editor           ProjectEditor `json:"editor"`
}

// Defaults returns the configuration of a user who changed nothing.
func Defaults() Global {
	return Global{
		Appearance: Appearance{Theme: theme.Blue, ProjectBar: true},
		Editor:     Editor{Indent: IndentAuto, IndentWidth: 4, TabWidth: 4},
		Git:        Git{RefreshSeconds: 2, History: 50, Diverged: PullAsk},
		Terminal:   Terminal{Scrollback: 5000, StartIn: StartProject},
	}
}

// DefaultPermissions is what a new profile may do: read, and ask before
// anything else.
func DefaultPermissions() Permissions {
	return Permissions{Read: Allow, Write: Ask, Run: Ask, Network: Deny, Outside: Ask}
}

// Parse reads the configuration of the user. The settings that are not valid
// are replaced by the usual ones, and each one is reported, so that the
// program can start and say what was wrong. The old form of the file, with the
// options of the editor at the top, is still read.
func Parse(data []byte) (Global, []error) {
	g := Defaults()
	if len(strings.TrimSpace(string(data))) == 0 {
		return g, nil
	}
	var legacy struct {
		AutoSave *bool `json:"auto_save"`
		SoftWrap *bool `json:"soft_wrap"`
	}
	if err := json.Unmarshal(data, &g); err != nil {
		return Defaults(), []error{fmt.Errorf("%s: %w", i18n.T("settings.error.not_json"), err)}
	}
	// A file from before the sections: the old options are those of the editor.
	var present map[string]json.RawMessage
	_ = json.Unmarshal(data, &present)
	if _, hasEditor := present["editor"]; !hasEditor {
		_ = json.Unmarshal(data, &legacy)
		if legacy.AutoSave != nil {
			g.Editor.AutoSave = *legacy.AutoSave
		}
		if legacy.SoftWrap != nil {
			g.Editor.SoftWrap = *legacy.SoftWrap
		}
	}
	problems := secretProblems(present["agents"])
	return g, append(problems, g.Normalize()...)
}

// ParseProject reads the configuration of a project, and drops the options
// that are not valid.
func ParseProject(data []byte) (Project, []error) {
	var p Project
	if len(strings.TrimSpace(string(data))) == 0 {
		return p, nil
	}
	if err := json.Unmarshal(data, &p); err != nil {
		return Project{}, []error{fmt.Errorf("%s: %w", i18n.T("settings.error.not_json"), err)}
	}
	return p, p.Normalize()
}

// Effective returns the options of the editor for a project: those of the user,
// with the ones that the project sets.
func (g Global) Effective(p Project) Editor {
	e := g.Editor
	if p.Editor.AutoSave != nil {
		e.AutoSave = *p.Editor.AutoSave
	}
	if p.Editor.SoftWrap != nil {
		e.SoftWrap = *p.Editor.SoftWrap
	}
	if p.Editor.Indent != nil {
		e.Indent = *p.Editor.Indent
	}
	if p.Editor.IndentWidth != nil {
		e.IndentWidth = *p.Editor.IndentWidth
	}
	if p.Editor.TabWidth != nil {
		e.TabWidth = *p.Editor.TabWidth
	}
	return e
}

// Profile returns the profile with a name.
func (a Agents) Profile(name string) (Profile, bool) {
	for _, p := range a.Profiles {
		if p.Name == name {
			return p, true
		}
	}
	return Profile{}, false
}

// Secret returns the key of the service of a profile, read from the
// environment variable that the profile names. A profile that names none has
// no key, and that is not an error.
func Secret(p Profile) (string, error) {
	if p.CredentialsEnv == "" {
		return "", nil
	}
	value, ok := os.LookupEnv(p.CredentialsEnv)
	if !ok || value == "" {
		return "", fmt.Errorf("%s", i18n.T("settings.error.unset_env", p.CredentialsEnv))
	}
	return value, nil
}
