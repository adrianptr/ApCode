// Package tools is the set of tools that ApCode gives to the agents: reading
// and searching files, changing them, running commands, reading git, opening
// a file in the editor and asking the user. It does not know the backends: a
// backend lists the tools with Definitions and runs the calls of the model with
// Call. Every tool is checked against the permissions of the profile, and what
// needs the user goes through a Host.
package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/aptecstudio/apcode/internal/settings"
	"github.com/aptecstudio/apcode/internal/textfile"
)

// The reasons why a call fails. They are written for the model, and are
// returned to it as the result of the call.
var (
	// ErrDenied reports that the user said no.
	ErrDenied = errors.New("the user denied this request")
	// ErrNotAllowed reports that the permissions of the profile forbid a tool.
	ErrNotAllowed = errors.New("the permissions of this agent do not allow this")
)

// Decision is the answer of the user to a request.
type Decision int

// The decisions.
const (
	Denied  Decision = iota
	Once             // Allowed this time.
	Session          // Allowed for what is left of the session.
)

// RequestKind says what a request asks for.
type RequestKind int

// The kinds of requests.
const (
	// ReadFiles asks to read files, when the permission is Ask.
	ReadFiles RequestKind = iota
	// OutsideProject asks to reach a path outside the project.
	OutsideProject
	// RunCommand asks to run a command.
	RunCommand
	// AgentPermission asks to allow what an agent wants to do with its own
	// tools. Detail says what.
	AgentPermission
)

// Request asks the user to allow something.
type Request struct {
	Kind RequestKind
	// Detail is the path or the command.
	Detail string
	// Key identifies what an answer for the session allows.
	Key string
}

// Change is a modification of a file that the user can review.
type Change struct {
	Path    string // Relative to the project, or absolute outside of it.
	Created bool
	Deleted bool
	Lines   []Line // The difference.
}

// State says how a call is going.
type State int

// The states of a call.
const (
	Running State = iota
	Done
	Failed
)

// Activity is what the interface shows about a call: a title and a text that
// grow while the call runs. The updates of a call carry the same ID.
type Activity struct {
	ID    int
	Title string
	Text  string
	State State
}

// Poll is a question for the user.
type Poll struct {
	Question string
	Options  []string
	Multiple bool
}

// Answer is the reply of the user to a poll.
type Answer struct {
	Selected []string
	Other    string
	Skipped  bool
}

// Host is the interface behind the tools. Its methods can be called from any
// goroutine, and those that ask the user wait for the answer, or for the
// context to end.
type Host interface {
	// Approve asks the user to allow a request.
	Approve(ctx context.Context, r Request) (Decision, error)
	// Review shows a change, and reports whether the user accepts it.
	Review(ctx context.Context, c Change) (bool, error)
	// Show tells about the progress of a call.
	Show(a Activity)
	// Changed tells that a file was written or deleted.
	Changed(path string)
	// Open shows a file of the project in the editor.
	Open(rel string) error
	// Ask puts a poll to the user.
	Ask(ctx context.Context, p Poll) (Answer, error)
	// Handoff gives a task to another agent, after the user allows it, and tells
	// what happened.
	Handoff(ctx context.Context, to, task string) (string, error)
}

// Config says how a set of tools works.
type Config struct {
	// Root is the folder of the project.
	Root        string
	Permissions settings.Permissions
	Host        Host
	// HideEnv lists the environment variables that the commands do not get,
	// such as the keys of the agents.
	HideEnv []string
	// Timeout is the time that a command may run, when it does not say. It is
	// two minutes when zero.
	Timeout time.Duration
}

// Spec describes a tool to the model.
type Spec struct {
	Name        string
	Description string
	// Schema is the JSON schema of the arguments.
	Schema json.RawMessage
}

type tool struct {
	spec Spec
	run  func(s *Set, c *call) (string, error)
}

// Set is the tools of one agent.
type Set struct {
	cfg  Config
	root string // The folder of the project, with links resolved.

	mu      sync.Mutex
	next    int
	allowed map[string]bool // What the user allowed for the session.
	// seen holds the content of each file as the agent last saw it: read, or
	// written by it.
	seen map[string]textfile.Stamp
}

// New makes the tools of an agent.
func New(cfg Config) (*Set, error) {
	root, err := resolveRoot(cfg.Root)
	if err != nil {
		return nil, err
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = 2 * time.Minute
	}
	return &Set{cfg: cfg, root: root, allowed: make(map[string]bool), seen: make(map[string]textfile.Stamp)}, nil
}

// all lists the tools, in the order that the model sees them.
var all = []tool{
	readFileTool, listDirTool, searchTool, editFileTool, writeFileTool, deleteFileTool,
	runCommandTool, gitStatusTool, gitDiffTool, gitLogTool, openFileTool, askUserTool,
	readNotesTool, writeNotesTool, handoffTool,
}

// Definitions lists the tools that the agent may use. A tool that the
// permissions forbid is left out, so that the model does not try it.
func (s *Set) Definitions() []Spec {
	var specs []Spec
	for _, t := range all {
		if s.available(t.spec.Name) {
			specs = append(specs, t.spec)
		}
	}
	return specs
}

// available reports whether the permissions leave a tool usable.
func (s *Set) available(name string) bool {
	p := s.cfg.Permissions
	switch name {
	case "write_file", "edit_file", "delete_file", "write_notes":
		return p.Write != settings.Deny
	case "run_command":
		return p.Run != settings.Deny
	case "read_file", "list_dir", "search", "git_status", "git_diff", "git_log", "open_file":
		return p.Read != settings.Deny
	}
	return true
}

// ErrChanged reports a file that changed after the agent saw it.
var ErrChanged = errors.New("the file changed after you last read it: read it again before changing it")

// note keeps the content of a file as the agent saw it.
func (s *Set) note(abs string, stamp textfile.Stamp) {
	s.mu.Lock()
	s.seen[abs] = stamp
	s.mu.Unlock()
}

// fresh keeps the content of a file that was just read to be changed. With
// strict, it fails when the agent saw another content before: the change would
// be made from a view of the file that is out of date.
func (s *Set) fresh(abs string, stamp textfile.Stamp, strict bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if prev, ok := s.seen[abs]; strict && ok && prev != stamp {
		return ErrChanged
	}
	s.seen[abs] = stamp
	return nil
}

// stillFresh checks, just before writing, that the file is as the agent saw it.
// The user may have taken a while to review the change.
func (s *Set) stillFresh(abs string) error {
	s.mu.Lock()
	want, ok := s.seen[abs]
	s.mu.Unlock()
	if !ok {
		return nil
	}
	if cur, err := textfile.Current(abs); err == nil && cur != want {
		return ErrChanged
	}
	return nil
}

// call is one use of a tool.
type call struct {
	s     *Set
	ctx   context.Context
	id    int
	title string
	text  string
	args  json.RawMessage
}

// show tells the interface how the call is going.
func (c *call) show(state State) {
	if c.s.cfg.Host != nil {
		c.s.cfg.Host.Show(Activity{ID: c.id, Title: c.title, Text: c.text, State: state})
	}
}

// Call runs a tool with the arguments that the model gave. The error is for the
// model, as the result of the call.
func (s *Set) Call(ctx context.Context, name string, args json.RawMessage) (string, error) {
	i := slices.IndexFunc(all, func(t tool) bool { return t.spec.Name == name })
	if i < 0 {
		return "", fmt.Errorf("unknown tool %q", name)
	}
	if !s.available(name) {
		return "", ErrNotAllowed
	}
	s.mu.Lock()
	s.next++
	c := &call{s: s, ctx: ctx, id: s.next, title: name}
	s.mu.Unlock()
	if len(args) == 0 {
		args = json.RawMessage("{}")
	}
	c.show(Running)
	result, err := all[i].run(s, withArgs(c, args))
	if err != nil {
		if c.text == "" {
			c.text = err.Error()
		}
		c.show(Failed)
		return "", err
	}
	c.show(Done)
	return result, nil
}

func withArgs(c *call, raw json.RawMessage) *call {
	c.args = raw
	return c
}

// decode reads the arguments into a structure.
func (c *call) decode(v any) error {
	if err := json.Unmarshal(c.args, v); err != nil {
		return fmt.Errorf("the arguments are not valid: %v", err)
	}
	return nil
}

// approve asks the user to allow a request, unless an answer for the session
// already did.
func (s *Set) approve(ctx context.Context, r Request) error {
	s.mu.Lock()
	ok := s.allowed[r.Key]
	s.mu.Unlock()
	if ok {
		return nil
	}
	if s.cfg.Host == nil {
		return ErrDenied
	}
	d, err := s.cfg.Host.Approve(ctx, r)
	switch {
	case err != nil:
		return err
	case d == Session:
		s.mu.Lock()
		s.allowed[r.Key] = true
		s.mu.Unlock()
	case d != Once:
		return ErrDenied
	}
	return nil
}

// check applies a permission: it forbids, allows, or asks.
func (s *Set) check(ctx context.Context, level string, r Request) error {
	switch level {
	case settings.Allow:
		return nil
	case settings.Ask:
		return s.approve(ctx, r)
	}
	return ErrNotAllowed
}
