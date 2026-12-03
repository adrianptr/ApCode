package tools

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/aptecstudio/apcode/internal/pty"
)

const (
	// maxOutput is what a command returns to the model: the end of its output.
	maxOutput = 24 << 10
	// maxTimeout is the longest time that a call can ask for.
	maxTimeout = 10 * time.Minute
	// refresh is how often the interface hears about the output.
	refresh = 150 * time.Millisecond
	// shownOutput is the part of the output kept in the activity.
	shownOutput = 4 << 10
)

var runCommandTool = tool{
	spec: Spec{
		Name:        "run_command",
		Description: "Run a shell command in the project folder, and return its output and exit code. The user may have to allow it. A command that waits for input is stopped when its time ends.",
		Schema: schema(`{
			"command": {"type": "string", "description": "The command line, for the shell of the system."},
			"dir": {"type": "string", "description": "The folder to run in, relative to the project. The default is the project."},
			"timeout_seconds": {"type": "integer", "description": "The time to wait, at most 600. The default is 120."}
		}`, "command"),
	},
	run: func(s *Set, c *call) (string, error) {
		var a struct {
			Command        string `json:"command"`
			Dir            string `json:"dir"`
			TimeoutSeconds int    `json:"timeout_seconds"`
		}
		if err := c.decode(&a); err != nil {
			return "", err
		}
		command := strings.TrimSpace(a.Command)
		if command == "" {
			return "", errors.New("the command is empty")
		}
		if a.Dir == "" {
			a.Dir = "."
		}
		loc, err := s.resolve(c.ctx, a.Dir, false)
		if err != nil {
			return "", err
		}
		c.title = "$ " + command
		if err := s.check(c.ctx, s.cfg.Permissions.Run, Request{Kind: RunCommand, Detail: command, Key: commandKey(command)}); err != nil {
			return "", err
		}
		timeout := s.cfg.Timeout
		if a.TimeoutSeconds > 0 {
			timeout = min(time.Duration(a.TimeoutSeconds)*time.Second, maxTimeout)
		}
		return s.execute(c, command, loc.abs, timeout)
	},
}

// commandKey identifies a command for an answer that holds for the session: the
// program of a simple command, or else the whole line, so that allowing "go"
// does not allow "go test; rm -rf ~".
func commandKey(command string) string {
	if strings.ContainsAny(command, ";&|<>$`\n()\\\"'*?{}~") {
		return "run:" + command
	}
	fields := strings.Fields(command)
	return "run:" + fields[0]
}

// shell returns the program that runs a command line.
func shell(command string) (string, []string) {
	if runtime.GOOS == "windows" {
		return "cmd.exe", []string{"/C", command}
	}
	return "/bin/sh", []string{"-c", command}
}

// environment is the one of ApCode without the variables that must not reach a
// command.
func (s *Set) environment() []string {
	var env []string
	for _, e := range os.Environ() {
		name, _, _ := strings.Cut(e, "=")
		hidden := false
		for _, h := range s.cfg.HideEnv {
			if strings.EqualFold(name, h) {
				hidden = true
				break
			}
		}
		if !hidden {
			env = append(env, e)
		}
	}
	return append(env, "NO_COLOR=1", "PAGER=cat", "GIT_PAGER=cat")
}

// output keeps the end of what a command wrote, and tells the interface about
// it from time to time.
type output struct {
	mu    sync.Mutex
	data  []byte
	cut   bool // Whether the start was dropped.
	total int
}

func (o *output) write(p []byte) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.total += len(p)
	o.data = append(o.data, p...)
	if len(o.data) > 4*maxOutput {
		o.data = append([]byte(nil), o.data[len(o.data)-2*maxOutput:]...)
		o.cut = true
	}
}

// text returns the clean end of the output, at most n bytes of it.
func (o *output) text(n int) (string, bool) {
	o.mu.Lock()
	text := cleanOutput(o.data)
	cut := o.cut
	o.mu.Unlock()
	if len(text) > n {
		text, cut = text[len(text)-n:], true
		// Do not start in the middle of a character.
		for len(text) > 0 && text[0]&0xC0 == 0x80 {
			text = text[1:]
		}
	}
	return text, cut
}

// execute runs a command in a pseudo terminal, so that it behaves as in a
// terminal, until it ends, the time is over or the call is cancelled.
func (s *Set) execute(c *call, command, dir string, timeout time.Duration) (string, error) {
	program, args := shell(command)
	proc, err := pty.Start(pty.Options{
		Command: program, Args: args, Dir: dir, Env: pty.Environment(s.environment()), Cols: 120, Rows: 40,
	})
	if err != nil {
		return "", err
	}
	defer proc.Close()

	out := &output{}
	readDone := make(chan struct{})
	go func() {
		defer close(readDone)
		buf := make([]byte, 4096)
		for {
			n, err := proc.Read(buf)
			out.write(buf[:n])
			if err != nil {
				return
			}
		}
	}()
	type result struct {
		code int
		err  error
	}
	waited := make(chan result, 1)
	go func() {
		code, err := proc.Wait()
		waited <- result{code, err}
	}()

	timer := time.NewTimer(timeout)
	defer timer.Stop()
	tick := time.NewTicker(refresh)
	defer tick.Stop()

	var res result
	reason := ""
loop:
	for {
		select {
		case res = <-waited:
			break loop
		case <-tick.C:
			c.text, _ = out.text(shownOutput)
			c.show(Running)
		case <-timer.C:
			reason = fmt.Sprintf("the command was stopped after %s", timeout.Round(time.Second))
			proc.Close()
			res = <-waited
			break loop
		case <-c.ctx.Done():
			proc.Close()
			<-waited
			<-readDone
			return "", c.ctx.Err()
		}
	}
	// What the program wrote last may still be on its way.
	select {
	case <-readDone:
	case <-time.After(time.Second):
		proc.Close()
		<-readDone
	}

	text, cut := out.text(maxOutput)
	c.text, _ = out.text(shownOutput)
	var b strings.Builder
	if cut {
		b.WriteString("[the start of the output was dropped]\n")
	}
	b.WriteString(text)
	if text != "" && !strings.HasSuffix(text, "\n") {
		b.WriteByte('\n')
	}
	switch {
	case reason != "":
		b.WriteString("[" + reason + "]\n")
	case res.err != nil && !isExit(res.err):
		return "", res.err
	}
	fmt.Fprintf(&b, "exit code: %d", res.code)
	c.text += fmt.Sprintf("\nexit code: %d", res.code)
	// A command that fails is a result, not a failure of the tool, so that the
	// model sees the output.
	return b.String(), nil
}

// isExit reports whether an error only says that the program ended with a code.
func isExit(err error) bool {
	var exit *exec.ExitError
	return errors.As(err, &exit)
}
