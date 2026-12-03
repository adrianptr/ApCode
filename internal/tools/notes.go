package tools

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/aptecstudio/apcode/internal/textfile"
)

// NotesPath is the file of the notes of the project, shared by the agents, in
// the folder of ApCode of the project.
const NotesPath = ".apcode/context.md"

// maxNotes is the largest text of notes.
const maxNotes = 20 << 10

// Notes returns the notes of the project, which go to every agent. It is empty
// when there are none, or when the folder of ApCode is a link: a cloned
// repository could point it somewhere else.
func (s *Set) Notes() string {
	dir := filepath.Join(s.root, ".apcode")
	if info, err := os.Lstat(dir); err != nil || !info.IsDir() {
		return ""
	}
	text, _, _, err := textfile.Read(filepath.Join(dir, "context.md"))
	if err != nil {
		return ""
	}
	if len(text) > maxNotes {
		text = text[:maxNotes]
		for len(text) > 0 && !utf8.ValidString(text[len(text)-1:]) {
			text = text[:len(text)-1]
		}
	}
	return strings.TrimSpace(text)
}

var readNotesTool = tool{
	spec: Spec{
		Name:        "read_notes",
		Description: "Read the notes of the project, which the user and the agents keep to share what matters: decisions, conventions, what is being done by whom.",
		Schema:      schema(`{}`),
	},
	run: func(s *Set, c *call) (string, error) {
		c.title = "read notes"
		text := s.Notes()
		if text == "" {
			return "there are no notes yet", nil
		}
		return text, nil
	},
}

var writeNotesTool = tool{
	spec: Spec{
		Name:        "write_notes",
		Description: "Replace the notes of the project, which every agent reads, with a new text. Read them first and keep what others wrote. The user may review the change.",
		Schema:      schema(`{"content": {"type": "string"}}`, "content"),
	},
	run: func(s *Set, c *call) (string, error) {
		var a struct{ Content string }
		if err := c.decode(&a); err != nil {
			return "", err
		}
		c.title = "write notes"
		if len(a.Content) > maxNotes {
			return "", errors.New("the notes are too long: at most 20 KiB")
		}
		dir := filepath.Join(s.root, ".apcode")
		switch info, err := os.Lstat(dir); {
		case errors.Is(err, fs.ErrNotExist):
			if err := os.Mkdir(dir, 0o755); err != nil {
				return "", err
			}
		case err != nil:
			return "", err
		case !info.IsDir():
			return "", errors.New("the folder .apcode is not a folder")
		}
		loc := location{abs: filepath.Join(dir, "context.md"), rel: NotesPath}
		var old string
		var format textfile.Format
		created := false
		switch text, f, stamp, err := textfile.Read(loc.abs); {
		case err == nil:
			if err := s.fresh(loc.abs, stamp, true); err != nil {
				return "", err
			}
			old, format = text, f
		case errors.Is(err, fs.ErrNotExist):
			created = true
		default:
			return "", err
		}
		if err := s.apply(c, loc, old, normalize(a.Content), format, created, false); err != nil {
			return "", err
		}
		return "notes saved", nil
	},
}

var handoffTool = tool{
	spec: Spec{
		Name:        "handoff",
		Description: "Give a task to another agent that works in this project, such as one that is better suited or that works in parallel. The user must allow it. The other agent answers in its own panel, not to you: say in the task what you need done, and put the context in the notes of the project.",
		Schema: schema(`{
			"agent": {"type": "string", "description": "The name of the other agent."},
			"task": {"type": "string", "description": "What it should do, with the context it needs."}
		}`, "agent", "task"),
	},
	run: func(s *Set, c *call) (string, error) {
		var a struct{ Agent, Task string }
		if err := c.decode(&a); err != nil {
			return "", err
		}
		if strings.TrimSpace(a.Agent) == "" || strings.TrimSpace(a.Task) == "" {
			return "", errors.New("the agent and the task are needed")
		}
		if s.cfg.Host == nil {
			return "", errors.New("there is no one to hand over to")
		}
		c.title = "handoff to " + a.Agent
		c.text = a.Task
		return s.cfg.Host.Handoff(c.ctx, a.Agent, a.Task)
	},
}
