package tools

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/aptecstudio/apcode/internal/pty"
	"github.com/aptecstudio/apcode/internal/settings"
	"github.com/aptecstudio/apcode/internal/textfile"
)

// ErrNotFound reports a file or a terminal that does not exist.
var ErrNotFound = errors.New("not found")

// This file has what a backend whose agent runs its own tools asks of the
// application: files in plain form, terminals, and a way to ask the user. They
// go through the same limits as the tools of the model.

// ReadText returns the text of a file, from a line (starting at 1) and with at
// most limit lines. Zero means the start and no limit.
func (s *Set) ReadText(ctx context.Context, path string, line, limit int) (string, error) {
	loc, err := s.resolve(ctx, path, false)
	if err != nil {
		return "", err
	}
	if err := s.readable(ctx, loc); err != nil {
		return "", err
	}
	text, _, stamp, err := textfile.Read(loc.abs)
	if errors.Is(err, fs.ErrNotExist) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	s.note(loc.abs, stamp)
	if line <= 1 && limit <= 0 {
		return text, nil
	}
	lines := strings.SplitAfter(text, "\n")
	first := min(max(line, 1)-1, len(lines))
	last := len(lines)
	if limit > 0 {
		last = min(first+limit, len(lines))
	}
	return strings.Join(lines[first:last], ""), nil
}

// WriteText replaces the text of a file, or creates it, after the permission of
// the profile and the review of the user.
func (s *Set) WriteText(ctx context.Context, path, content string) error {
	loc, err := s.resolve(ctx, path, true)
	if err != nil {
		return err
	}
	c := &call{s: s, ctx: ctx, title: "write " + loc.name()}
	var old string
	var format textfile.Format
	created := false
	switch text, f, stamp, err := textfile.Read(loc.abs); {
	case err == nil:
		if err := s.fresh(loc.abs, stamp, true); err != nil {
			return err
		}
		old, format = text, f
	case errors.Is(err, fs.ErrNotExist):
		created = true
		if s.cfg.Permissions.Write == settings.Deny {
			return ErrNotAllowed
		}
		if err := os.MkdirAll(filepath.Dir(loc.abs), 0o755); err != nil {
			return err
		}
	default:
		return err
	}
	content = normalize(content)
	if !created && old == content {
		return nil
	}
	return s.apply(c, loc, old, content, format, created, false)
}

// Permission asks the user to allow something that an agent wants to do with
// its own tools. An answer for the session holds for the same key.
func (s *Set) Permission(ctx context.Context, detail, key string) (Decision, error) {
	s.mu.Lock()
	ok := s.allowed[key]
	s.mu.Unlock()
	if ok {
		return Once, nil
	}
	if s.cfg.Host == nil {
		return Denied, nil
	}
	d, err := s.cfg.Host.Approve(ctx, Request{Kind: AgentPermission, Detail: detail, Key: key})
	if err != nil {
		return Denied, err
	}
	if d == Session {
		s.mu.Lock()
		s.allowed[key] = true
		s.mu.Unlock()
	}
	return d, nil
}

// Choose puts a question with options to the user, and returns the index of the
// option that was chosen. It reports false when the user skipped.
func (s *Set) Choose(ctx context.Context, question string, options []string) (int, bool, error) {
	if s.cfg.Host == nil {
		return 0, false, errors.New("there is no one to ask")
	}
	answer, err := s.cfg.Host.Ask(ctx, Poll{Question: question, Options: options})
	if err != nil || answer.Skipped || len(answer.Selected) == 0 {
		return 0, false, err
	}
	for i, o := range options {
		if o == answer.Selected[0] {
			return i, true, nil
		}
	}
	return 0, false, nil
}

// Terminal is a command that runs in a pseudo terminal, for an agent to start,
// read, wait for and end.
type Terminal struct {
	proc pty.Process
	out  *output
	cap  int

	done chan struct{}
	mu   sync.Mutex
	code int
	err  error
	once sync.Once
}

// StartTerminal runs a program with arguments, in a folder of the project, after
// the permission to run commands.
func (s *Set) StartTerminal(ctx context.Context, command string, args []string, dir string, limit int) (*Terminal, error) {
	line := strings.Join(append([]string{command}, args...), " ")
	if err := s.check(ctx, s.cfg.Permissions.Run, Request{Kind: RunCommand, Detail: line, Key: commandKey(line)}); err != nil {
		return nil, err
	}
	where := s.root
	if dir != "" {
		loc, err := s.resolve(ctx, dir, false)
		if err != nil {
			return nil, err
		}
		where = loc.abs
	}
	proc, err := pty.Start(pty.Options{
		Command: command, Args: args, Dir: where, Env: pty.Environment(s.environment()), Cols: 120, Rows: 40,
	})
	if err != nil {
		return nil, err
	}
	t := &Terminal{proc: proc, out: &output{}, cap: limit, done: make(chan struct{})}
	if t.cap <= 0 {
		t.cap = 4 * maxOutput
	}
	go func() {
		buf := make([]byte, 4096)
		for {
			n, err := proc.Read(buf)
			t.out.write(buf[:n])
			if err != nil {
				return
			}
		}
	}()
	go func() {
		code, err := proc.Wait()
		t.mu.Lock()
		t.code, t.err = code, err
		t.mu.Unlock()
		close(t.done)
	}()
	return t, nil
}

// Output returns the end of what the command wrote, whether the start was
// dropped, and whether the command has ended with what code.
func (t *Terminal) Output() (text string, truncated, exited bool, code int) {
	text, truncated = t.out.text(t.cap)
	select {
	case <-t.done:
		t.mu.Lock()
		defer t.mu.Unlock()
		return text, truncated, true, t.code
	default:
		return text, truncated, false, 0
	}
}

// Wait waits for the command to end, and returns its exit code.
func (t *Terminal) Wait(ctx context.Context) (int, error) {
	select {
	case <-t.done:
		// What the program wrote last may still be on its way.
		time.Sleep(20 * time.Millisecond)
		t.mu.Lock()
		defer t.mu.Unlock()
		return t.code, nil
	case <-ctx.Done():
		return 0, ctx.Err()
	}
}

// Kill ends the command, and keeps its output.
func (t *Terminal) Kill() {
	t.proc.Close()
}

// Release ends the command and frees what it holds.
func (t *Terminal) Release() {
	t.once.Do(func() { t.proc.Close() })
}
