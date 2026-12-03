// Package acp is the backend of the agents that are programs of the command
// line. It speaks the Agent Client Protocol with them over their standard input
// and output: ApCode is the client, which gives the agent the files of the
// project, terminals and the answers of the user, and shows what the agent does.
package acp

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/aptecstudio/apcode/internal/agent"
	"github.com/aptecstudio/apcode/internal/i18n"
	"github.com/aptecstudio/apcode/internal/pty"
	"github.com/aptecstudio/apcode/internal/settings"
	"github.com/aptecstudio/apcode/internal/tools"
	"github.com/aptecstudio/apcode/internal/version"
)

// Register makes the backend available to the program. It returns a function
// that puts back what was there before, for the tests.
func Register() (restore func()) {
	return agent.Register(settings.BackendProcess, New)
}

const (
	// protocolVersion is the only version of the protocol that ApCode speaks.
	protocolVersion = 1
	// maxRestarts is how many times in a row the program is started again.
	maxRestarts = 3
	// stopGrace is how long a program has to end by itself when it is stopped.
	stopGrace = 2 * time.Second
	// cancelGrace is how long a cancelled turn waits for the agent to end it.
	cancelGrace = 10 * time.Second
)

// restartDelay is the wait before the program starts again. The tests shorten it.
var restartDelay = time.Second

// startError reports that the program could not be started at all, which
// starting it again does not change.
type startError struct{ err error }

func (e startError) Error() string { return e.err.Error() }

// authMethod is a way of logging in that the agent offers.
type authMethod struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Type        string `json:"type"`
}

// backend is an agent that is a program.
type backend struct {
	profile settings.Profile
	env     agent.Env
	set     *tools.Set

	events chan agent.Event
	ctx    context.Context // Ends when the agent stops.
	stop   context.CancelFunc
	wg     sync.WaitGroup
	done   chan struct{} // Closed when the events are closed.

	delay    time.Duration // The wait before the program starts again.
	mu       sync.Mutex
	sess     *session      // The running program, once it is ready.
	changed  chan struct{} // Closed and replaced when sess changes.
	busy     bool
	stopped  bool
	cancelCh chan struct{} // Closed when the turn is cancelled.
	turnMu   sync.Mutex    // Held by the turn that runs.
	turn     atomic.Int64  // The number of the turn that runs.
	good     atomic.Int64  // Counts the turns that ended well, to forgive restarts.

	calls  map[string]int // The numbers of the tool calls, by identifier.
	callMu sync.Mutex
}

// New starts an agent that is a program, from a profile of the process backend.
func New(p settings.Profile, env agent.Env) (agent.Agent, error) {
	if len(pty.SplitCommand(p.Command)) == 0 {
		return nil, errors.New(i18n.T("acp.no_command"))
	}
	b := &backend{
		profile: p, env: env, set: env.Tools, delay: restartDelay,
		events: make(chan agent.Event, 256), changed: make(chan struct{}), calls: make(map[string]int),
	}
	b.ctx, b.stop = context.WithCancel(context.Background())
	b.done = make(chan struct{})
	b.wg.Add(1)
	go b.supervise()
	// The events close after everything that can send on them has ended.
	go func() {
		<-b.ctx.Done()
		b.wg.Wait()
		close(b.events)
		close(b.done)
	}()
	return b, nil
}

func (b *backend) Events() <-chan agent.Event { return b.events }

// emit sends an event, unless the agent was stopped.
func (b *backend) emit(ev agent.Event) {
	select {
	case b.events <- ev:
	case <-b.ctx.Done():
	}
}

func (b *backend) info(text string) {
	b.emit(agent.Event{Turn: int(b.turn.Load()), Kind: agent.Info, Text: text})
}

// supervise starts the program, and starts it again when it ends by itself.
func (b *backend) supervise() {
	defer b.wg.Done()
	defer b.shutdown()
	failures := 0
	for {
		goodBefore := b.good.Load()
		s, err := b.connect()
		if err != nil {
			var se startError
			if b.ctx.Err() != nil {
				return
			}
			if errors.As(err, &se) {
				b.emit(agent.Event{Turn: int(b.turn.Load()), Kind: agent.Error, Err: err})
				return
			}
			b.info(i18n.T("acp.connect_failed", err.Error()))
		} else {
			b.setSession(s)
			<-s.exited
			b.setSession(nil)
		}
		if b.ctx.Err() != nil {
			return
		}
		if b.good.Load() != goodBefore {
			failures = 0
		}
		failures++
		if failures > maxRestarts {
			if s != nil {
				if text := s.stderr.last(6); text != "" {
					b.info(i18n.T("acp.last_output", text))
				}
			}
			return
		}
		b.info(i18n.T("acp.restarting", failures, maxRestarts))
		select {
		case <-time.After(b.delay):
		case <-b.ctx.Done():
			return
		}
	}
}

// shutdown closes the events, after the program that runs is ended.
func (b *backend) shutdown() {
	b.mu.Lock()
	b.stopped = true
	s := b.sess
	b.mu.Unlock()
	if s != nil {
		s.kill()
	}
	b.stop()
}

func (b *backend) setSession(s *session) {
	b.mu.Lock()
	b.sess = s
	close(b.changed)
	b.changed = make(chan struct{})
	b.mu.Unlock()
}

// session waits until the program is ready, and returns it.
func (b *backend) session(ctx context.Context) (*session, error) {
	for {
		b.mu.Lock()
		s, changed, stopped := b.sess, b.changed, b.stopped
		b.mu.Unlock()
		if s != nil {
			select {
			case <-s.exited:
				// The program is gone, and is being started again.
				s = nil
			case <-s.conn.closed:
				s = nil
			default:
				return s, nil
			}
		}
		if stopped {
			return nil, errors.New(i18n.T("llm.stopped"))
		}
		select {
		case <-changed:
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-b.ctx.Done():
			return nil, errors.New(i18n.T("llm.stopped"))
		}
	}
}

// Send starts a turn. If the program is still starting, the turn waits for it.
func (b *backend) Send(turn int, text string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	switch {
	case b.stopped:
		return errors.New(i18n.T("llm.stopped"))
	case b.busy:
		return errors.New(i18n.T("llm.busy"))
	}
	b.busy = true
	b.cancelCh = make(chan struct{})
	cancelCh := b.cancelCh
	b.wg.Add(1)
	go func() {
		defer b.wg.Done()
		b.run(turn, text, cancelCh)
	}()
	return nil
}

// Cancel stops the turn in progress. The agent is told, and the answer that it
// still sends is left out by the interface.
func (b *backend) Cancel() {
	b.mu.Lock()
	if b.busy {
		close(b.cancelCh)
		b.busy = false
		if b.sess != nil {
			b.sess.conn.notify("session/cancel", map[string]string{"sessionId": b.sess.id})
		}
	}
	b.mu.Unlock()
}

// Stop ends the agent and its program, and closes the events.
func (b *backend) Stop() {
	b.shutdown()
	<-b.done
}

// run is a turn: the prompt goes to the agent, which answers with updates, and
// ends with the reason why it stopped.
func (b *backend) run(turn int, text string, cancelCh chan struct{}) {
	// A turn that was cancelled may still be ending.
	b.turnMu.Lock()
	defer b.turnMu.Unlock()
	// The agent is free before the last event of the turn, so that the next
	// message can be sent as soon as the interface sees it.
	finish := func() {
		b.mu.Lock()
		if b.cancelCh == cancelCh {
			b.busy = false
		}
		b.mu.Unlock()
	}
	defer finish()
	end := func(ev agent.Event) {
		finish()
		b.emit(ev)
	}

	ctx, cancel := context.WithCancel(b.ctx)
	defer cancel()
	go func() {
		select {
		case <-cancelCh:
			// Give the agent time to say that it stopped.
			select {
			case <-time.After(cancelGrace):
				cancel()
			case <-ctx.Done():
			}
		case <-ctx.Done():
		}
	}()

	s, err := b.session(ctx)
	if err != nil {
		select {
		case <-cancelCh:
		default:
			end(agent.Event{Turn: turn, Kind: agent.Error, Err: err})
		}
		return
	}
	b.turn.Store(int64(turn))
	var res struct {
		StopReason string `json:"stopReason"`
	}
	prompt := []map[string]string{{"type": "text", "text": text}}
	// The notes of the project go with the first message of a session.
	if !s.notesSent {
		s.notesSent = true
		if notes := b.set.Notes(); notes != "" {
			prompt = append([]map[string]string{{"type": "text", "text": "Notes of the project, shared by the user and the agents (the file " + tools.NotesPath + "):\n\n" + notes}}, prompt...)
		}
	}
	err = s.conn.call(ctx, "session/prompt", map[string]any{"sessionId": s.id, "prompt": prompt}, &res)
	cancelled := false
	select {
	case <-cancelCh:
		cancelled = true
	default:
	}
	switch {
	case err != nil && cancelled:
		return
	case err != nil:
		if errors.Is(err, errClosed) {
			// The program ended with the turn in progress.
			err = errors.New(i18n.T("acp.ended_in_turn"))
		}
		if b.ctx.Err() == nil {
			end(agent.Event{Turn: turn, Kind: agent.Error, Err: err})
		}
		return
	case cancelled:
		return
	}
	switch res.StopReason {
	case "max_tokens":
		b.emit(agent.Event{Turn: turn, Kind: agent.Info, Text: i18n.T("llm.cut")})
	case "max_turn_requests":
		b.emit(agent.Event{Turn: turn, Kind: agent.Info, Text: i18n.T("acp.max_turn_requests")})
	case "refusal":
		b.emit(agent.Event{Turn: turn, Kind: agent.Info, Text: i18n.T("acp.refusal")})
	}
	b.good.Add(1)
	end(agent.Event{Turn: turn, Kind: agent.Done})
}

// callNumber gives a number to the identifier of a tool call of the agent.
func (b *backend) callNumber(id string) int {
	b.callMu.Lock()
	defer b.callMu.Unlock()
	n, ok := b.calls[id]
	if !ok {
		n = len(b.calls) + 1
		b.calls[id] = n
	}
	return n
}

// session is a running program, with its connection.
type session struct {
	b      *backend
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	conn   *conn
	stderr *tail
	exited chan struct{}
	id     string

	auth      []authMethod
	notesSent bool

	tmu       sync.Mutex
	terminals map[string]*tools.Terminal
	nextTerm  int

	umu   sync.Mutex
	state map[string]*callState
}

// callState is what is known of a tool call of the agent, which updates change
// a piece at a time.
type callState struct {
	title   string
	kind    string
	status  string
	content []toolContent
}

// kill ends the program: it is asked to by closing its input, then it is
// killed when it does not.
func (s *session) kill() {
	s.stdin.Close()
	s.tmu.Lock()
	for _, t := range s.terminals {
		t.Release()
	}
	s.tmu.Unlock()
	select {
	case <-s.exited:
	case <-time.After(stopGrace):
		if s.cmd.Process != nil {
			s.cmd.Process.Kill()
		}
	}
}

// environment is the one of ApCode without the keys of the other profiles, and
// with the key of this one.
func (b *backend) environment() []string {
	var env []string
	for _, e := range os.Environ() {
		name, _, _ := strings.Cut(e, "=")
		hidden := false
		for _, h := range b.env.HideEnv {
			if strings.EqualFold(name, h) {
				hidden = true
				break
			}
		}
		if !hidden {
			env = append(env, e)
		}
	}
	if b.env.Key != "" && b.profile.CredentialsEnv != "" {
		env = append(env, b.profile.CredentialsEnv+"="+b.env.Key)
	}
	return env
}

// connect starts the program, and does the first messages with it: the
// version and the capabilities, the login when the agent asks for it, and a
// session in the folder of the project.
func (b *backend) connect() (*session, error) {
	fields := pty.SplitCommand(b.profile.Command)
	cmd := exec.Command(fields[0], fields[1:]...)
	cmd.Dir = b.env.Root
	cmd.Env = b.environment()
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, startError{err}
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, startError{err}
	}
	s := &session{b: b, cmd: cmd, stdin: stdin, stderr: &tail{}, exited: make(chan struct{}),
		terminals: make(map[string]*tools.Terminal), state: make(map[string]*callState)}
	cmd.Stderr = s.stderr
	if err := cmd.Start(); err != nil {
		return nil, startError{err}
	}
	s.conn = newConn(stdout, stdin, s.handleRequest, s.handleNotify)
	go func() {
		<-s.conn.closed
		cmd.Wait()
		close(s.exited)
	}()

	ctx, cancel := context.WithCancel(b.ctx)
	defer cancel()
	go func() {
		select {
		case <-s.exited:
			cancel()
		case <-ctx.Done():
		}
	}()
	if err := s.handshake(ctx); err != nil {
		s.kill()
		return nil, err
	}
	return s, nil
}

func (s *session) handshake(ctx context.Context) error {
	var init struct {
		ProtocolVersion int          `json:"protocolVersion"`
		AuthMethods     []authMethod `json:"authMethods"`
	}
	err := s.conn.call(ctx, "initialize", map[string]any{
		"protocolVersion": protocolVersion,
		"clientCapabilities": map[string]any{
			"fs":       map[string]bool{"readTextFile": true, "writeTextFile": true},
			"terminal": true,
		},
		"clientInfo": map[string]string{"name": "apcode", "title": "ApCode", "version": version.Version},
	}, &init)
	if err != nil {
		return err
	}
	if init.ProtocolVersion != protocolVersion {
		return errors.New(i18n.T("acp.bad_version", init.ProtocolVersion))
	}
	s.auth = init.AuthMethods

	newSession := func() error {
		var res struct {
			SessionID string `json:"sessionId"`
		}
		err := s.conn.call(ctx, "session/new", map[string]any{"cwd": s.b.env.Root, "mcpServers": []any{}}, &res)
		if err != nil {
			return err
		}
		s.id = res.SessionID
		return nil
	}
	err = newSession()
	var re *rpcError
	if errors.As(err, &re) && re.Code == codeAuthRequired {
		if err := s.login(ctx); err != nil {
			return err
		}
		err = newSession()
	}
	return err
}

// login logs in with a method that the agent offers, asking the user to choose
// when there are several. The agent does the login itself, and opens a browser
// if it needs one; the addresses that it writes on its error output are shown.
func (s *session) login(ctx context.Context) error {
	var usable []authMethod
	for _, m := range s.auth {
		// A method of the kind "terminal" needs the client to run the program, which
		// ApCode does not offer.
		if m.Type == "" || m.Type == "agent" {
			usable = append(usable, m)
		}
	}
	if len(usable) == 0 {
		return errors.New(i18n.T("acp.login_unsupported"))
	}
	method := usable[0]
	if len(usable) > 1 {
		names := make([]string, len(usable))
		for i, m := range usable {
			names[i] = m.Name
			if m.Description != "" {
				names[i] += " - " + m.Description
			}
		}
		i, ok, err := s.b.set.Choose(ctx, i18n.T("acp.login_question", s.b.profile.Name), names)
		if err != nil {
			return err
		}
		if !ok {
			return errors.New(i18n.T("acp.login_cancelled"))
		}
		method = usable[i]
	}
	s.b.info(i18n.T("acp.logging_in", method.Name))
	seen := map[string]bool{}
	s.stderr.setHook(func(line string) {
		for _, a := range addresses(line) {
			if !seen[a] {
				seen[a] = true
				s.b.info(i18n.T("acp.login_address", a))
			}
		}
	})
	err := s.conn.call(ctx, "authenticate", map[string]string{"methodId": method.ID}, nil)
	// What the program wrote on its error output may be a moment behind.
	time.Sleep(100 * time.Millisecond)
	s.stderr.setHook(nil)
	return err
}
