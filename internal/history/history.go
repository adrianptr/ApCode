// Package history keeps the conversations of the agents in the folder of the
// user: one file of JSON Lines for each conversation, in a folder for each
// project. The folders and the files can only be read by the user, because the
// conversations may hold parts of the files of the project.
package history

import (
	"bufio"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/aptecstudio/apcode/internal/agent"
)

const (
	// version is the version of the format of the files.
	version = 1
	// maxToolText is how much of the text of a tool block is kept: the end.
	maxToolText = 4 << 10
	// maxLine is the longest line that is read.
	maxLine = 16 << 20
)

// idPattern is what an identifier looks like. A session file may come with a
// cloned project, so an identifier is never used as a path before it is checked.
var idPattern = regexp.MustCompile(`^[0-9a-z]{8}-[0-9]{6}-[0-9a-f]{8}$`)

// ValidID reports whether a text can be the identifier of a conversation.
func ValidID(id string) bool {
	return idPattern.MatchString(id)
}

// Header is the first line of a file.
type Header struct {
	Version int       `json:"v"`
	ID      string    `json:"id"`
	Profile string    `json:"profile"`
	Created time.Time `json:"created"`
}

// Entry describes a saved conversation, for a list.
type Entry struct {
	ID      string
	Profile string
	Created time.Time
	Updated time.Time
	First   string // The start of the first message of the user.
}

// Folder is the place where the conversations of one project are kept.
type Folder struct {
	dir string
}

// Open returns the folder of the conversations of a project. base is the
// configuration folder of ApCode for the user.
func Open(base, root string) Folder {
	sum := sha256.Sum256([]byte(root))
	return Folder{dir: filepath.Join(base, "conversations", fmt.Sprintf("%x", sum[:12]))}
}

func (f Folder) path(id string) string {
	return filepath.Join(f.dir, id+".jsonl")
}

// newID makes an identifier that sorts by time.
func newID(now time.Time) string {
	var b [4]byte
	rand.Read(b[:])
	return fmt.Sprintf("%08x-%s-%s", uint32(now.Unix()/86400), now.UTC().Format("150405"), hex.EncodeToString(b[:]))
}

// Log is the file of a conversation that is being written.
type Log struct {
	folder  Folder
	header  Header
	mu      sync.Mutex
	started bool // Whether the file exists.
}

// New starts a conversation of a profile. The file is made with the first
// message, so that a conversation with none leaves nothing.
func (f Folder) New(profile string) *Log {
	now := time.Now()
	return &Log{folder: f, header: Header{Version: version, ID: newID(now), Profile: profile, Created: now.UTC()}}
}

// ID returns the identifier of the conversation.
func (l *Log) ID() string { return l.header.ID }

// Started reports whether the conversation has a file, which it has once a
// message was kept.
func (l *Log) Started() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.started
}

// Append keeps a message at the end of the file.
func (l *Log) Append(m agent.Message) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	m = settle(m)
	data, err := json.Marshal(m)
	if err != nil {
		return err
	}
	if !l.started {
		if err := os.MkdirAll(l.folder.dir, 0o700); err != nil {
			return err
		}
	}
	flags := os.O_WRONLY | os.O_APPEND | os.O_CREATE
	f, err := os.OpenFile(l.folder.path(l.header.ID), flags, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	var out []byte
	if !l.started {
		head, _ := json.Marshal(l.header)
		out = append(out, head...)
		out = append(out, '\n')
	}
	out = append(out, data...)
	out = append(out, '\n')
	if _, err := f.Write(out); err != nil {
		return err
	}
	l.started = true
	return nil
}

// reads are the tools that only look: what they read is not kept.
var reads = []string{"read ", "list ", "search ", "open ", "git ", "fetch "}

// settle prepares a message to be kept: the blocks of the tools keep the end of
// their text, and the blocks that only read keep none.
func settle(m agent.Message) agent.Message {
	if m.Role != agent.Tool {
		return m
	}
	for _, prefix := range reads {
		if strings.HasPrefix(m.Title, prefix) {
			m.Text = ""
			return m
		}
	}
	if len(m.Text) > maxToolText {
		text := m.Text[len(m.Text)-maxToolText:]
		for len(text) > 0 && !utf8.RuneStart(text[0]) {
			text = text[1:]
		}
		m.Text = "..." + text
	}
	return m
}

// Resume opens a conversation that was saved, and returns it with its messages,
// ready to be written to again.
func (f Folder) Resume(id string) (*Log, []agent.Message, error) {
	if !ValidID(id) {
		return nil, nil, errors.New("the identifier of the conversation is not valid")
	}
	file, err := os.Open(f.path(id))
	if err != nil {
		return nil, nil, err
	}
	defer file.Close()
	sc := bufio.NewScanner(file)
	sc.Buffer(make([]byte, 64<<10), maxLine)
	var header Header
	var msgs []agent.Message
	for first := true; sc.Scan(); first = false {
		if first {
			if json.Unmarshal(sc.Bytes(), &header) != nil || header.Version != version || header.ID != id {
				return nil, nil, errors.New("the file of the conversation is not valid")
			}
			continue
		}
		var m agent.Message
		// A line that was cut by a program that ended is the last one.
		if json.Unmarshal(sc.Bytes(), &m) != nil {
			continue
		}
		switch m.Role {
		case agent.User, agent.Assistant, agent.Note, agent.Tool:
			msgs = append(msgs, m)
		}
	}
	if err := sc.Err(); err != nil {
		return nil, nil, err
	}
	return &Log{folder: f, header: header, started: true}, msgs, nil
}

// List describes the saved conversations, the most recent first.
func (f Folder) List() ([]Entry, error) {
	files, err := os.ReadDir(f.dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var entries []Entry
	for _, file := range files {
		id, ok := strings.CutSuffix(file.Name(), ".jsonl")
		if !ok || !ValidID(id) {
			continue
		}
		info, err := file.Info()
		if err != nil {
			continue
		}
		if e, ok := f.describe(id); ok {
			e.Updated = info.ModTime()
			entries = append(entries, e)
		}
	}
	slices.SortFunc(entries, func(a, b Entry) int { return b.Updated.Compare(a.Updated) })
	return entries, nil
}

// describe reads the header and the first message of the user.
func (f Folder) describe(id string) (Entry, bool) {
	file, err := os.Open(f.path(id))
	if err != nil {
		return Entry{}, false
	}
	defer file.Close()
	sc := bufio.NewScanner(file)
	sc.Buffer(make([]byte, 64<<10), maxLine)
	var e Entry
	for first := true; sc.Scan(); first = false {
		if first {
			var h Header
			if json.Unmarshal(sc.Bytes(), &h) != nil || h.Version != version || h.ID != id {
				return Entry{}, false
			}
			e = Entry{ID: id, Profile: h.Profile, Created: h.Created}
			continue
		}
		var m agent.Message
		if json.Unmarshal(sc.Bytes(), &m) == nil && m.Role == agent.User {
			e.First = strings.Join(strings.Fields(m.Text), " ")
			break
		}
	}
	return e, e.ID != ""
}

// Delete removes a conversation.
func (f Folder) Delete(id string) error {
	if !ValidID(id) {
		return errors.New("the identifier of the conversation is not valid")
	}
	err := os.Remove(f.path(id))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

// Prune deletes the oldest conversations, keeping the most recent ones. The
// conversations in use are never deleted, and do not count.
func (f Folder) Prune(keep int, inUse map[string]bool) error {
	entries, err := f.List()
	if err != nil {
		return err
	}
	var errs []error
	kept := 0
	for _, e := range entries {
		if inUse[e.ID] {
			continue
		}
		if kept++; kept > keep {
			errs = append(errs, f.Delete(e.ID))
		}
	}
	return errors.Join(errs...)
}
