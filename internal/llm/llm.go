// Package llm is the backend of the agents that talk to a web service with a
// stream of answers. It speaks two protocols, the Messages API of Anthropic and
// Chat Completions, which many services offer. It keeps the history of the
// conversation, runs the loop of the model and the tools, and deals with
// retries and with the usage limit of the service.
package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/aptecstudio/apcode/internal/agent"
	"github.com/aptecstudio/apcode/internal/i18n"
	"github.com/aptecstudio/apcode/internal/settings"
	"github.com/aptecstudio/apcode/internal/tools"
)

// Register makes the backend available to the program. It returns a function
// that puts back what was there before, for the tests.
func Register() (restore func()) {
	return agent.Register(settings.BackendHTTP, New)
}

const (
	roleUser      = "user"
	roleAssistant = "assistant"
	roleTool      = "tool"
)

// call is a use of a tool that the model asked for.
type call struct {
	id   string
	name string
	args json.RawMessage
}

// result is what a tool gave back.
type result struct {
	id      string
	text    string
	isError bool
}

// msg is a message of the history that is sent to the model.
type msg struct {
	role    string
	text    string
	calls   []call   // Of an assistant message.
	results []result // Of a tool message.
}

// request is what a provider sends for one step.
type request struct {
	system    string
	model     string
	maxTokens int
	msgs      []msg
	tools     []tools.Spec
}

// reply is what a provider got for one step.
type reply struct {
	text  string
	calls []call
	cut   bool // The answer stopped at the limit of tokens.
}

// provider talks to a service in one of the protocols.
type provider interface {
	stream(ctx context.Context, r request, onText func(string)) (reply, error)
}

const (
	// defaultMaxTokens is the limit of an answer when the profile sets none: the
	// Messages API needs one.
	defaultMaxTokens = 8192
	// maxRetries is how many times a request that failed for a reason that may
	// pass is sent again.
	maxRetries = 2
	// shortWait is the longest wait that a retry honors. A longer one is the
	// usage limit.
	shortWait = 30 * time.Second
	// unknownReset is how long to wait for a limit whose end is not known.
	unknownReset = 5 * time.Minute
	// maxHistory is the size of the history, in characters, above which the
	// oldest results of the tools are shortened.
	maxHistory = 400_000
	// keptResult is what is left of a result that was shortened.
	keptResult = 300
)

// sleep waits for a time, or for the context. The tests replace it.
var sleep = func(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// now gives the time. The tests replace it.
var now = time.Now

// backend is an agent of the http kind.
type backend struct {
	profile settings.Profile
	prov    provider
	set     *tools.Set
	root    string

	events chan agent.Event
	mu     sync.Mutex
	// history is what is sent to the model, from the start of the agent.
	history []msg
	busy    bool
	stopped bool
	cancel  context.CancelFunc
	ctx     context.Context // Ends when the agent stops.
	stop    context.CancelFunc
	wg      sync.WaitGroup
	closed  sync.Once
}

// New starts an agent for a profile of the http backend.
func New(p settings.Profile, env agent.Env) (agent.Agent, error) {
	key := env.Key
	if key == "" {
		var err error
		if key, err = settings.Secret(p); err != nil {
			return nil, err
		}
	}
	if strings.TrimSpace(p.Model) == "" {
		return nil, errors.New(i18n.T("llm.no_model"))
	}
	var prov provider
	client := newClient()
	switch p.Protocol {
	case settings.ProtocolAnthropic:
		prov = &anthropic{url: anthropicURL(p.Endpoint), key: key, client: client}
	case settings.ProtocolOpenAI, "":
		prov = &openai{url: openaiURL(p.Endpoint), key: key, client: client}
	default:
		return nil, errors.New(i18n.T("llm.bad_protocol", p.Protocol))
	}
	return newBackend(p, env, prov), nil
}

func newBackend(p settings.Profile, env agent.Env, prov provider) *backend {
	b := &backend{profile: p, prov: prov, set: env.Tools, root: env.Root, events: make(chan agent.Event, 256)}
	b.ctx, b.stop = context.WithCancel(context.Background())
	for _, m := range env.History {
		switch m.Role {
		case agent.User:
			b.history = append(b.history, msg{role: roleUser, text: m.Text})
		case agent.Assistant:
			b.history = append(b.history, msg{role: roleAssistant, text: m.Text})
		}
	}
	return b
}

// Events is the channel of the events.
func (b *backend) Events() <-chan agent.Event { return b.events }

// Send starts a turn.
func (b *backend) Send(turn int, text string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	switch {
	case b.stopped:
		return errors.New(i18n.T("llm.stopped"))
	case b.busy:
		return errors.New(i18n.T("llm.busy"))
	}
	ctx, cancel := context.WithCancel(b.ctx)
	if secs := b.profile.Limits.TimeoutSeconds; secs > 0 {
		var stop context.CancelFunc
		ctx, stop = context.WithTimeout(ctx, time.Duration(secs)*time.Second)
		inner := cancel
		cancel = func() { stop(); inner() }
	}
	b.repair()
	b.history = append(b.history, msg{role: roleUser, text: text})
	b.busy, b.cancel = true, cancel
	b.wg.Add(1)
	go func() {
		defer b.wg.Done()
		b.run(ctx, turn)
		cancel()
		b.mu.Lock()
		b.busy = false
		b.mu.Unlock()
	}()
	return nil
}

// repair closes a turn that was cut in the middle of the tools: the model must
// get a result for each call it made.
func (b *backend) repair() {
	if n := len(b.history); n > 0 && b.history[n-1].role == roleAssistant && len(b.history[n-1].calls) > 0 {
		var results []result
		for _, c := range b.history[n-1].calls {
			results = append(results, result{id: c.id, text: "the turn was cancelled before this ran", isError: true})
		}
		b.history = append(b.history, msg{role: roleTool, results: results})
	}
}

// Cancel stops the turn in progress.
func (b *backend) Cancel() {
	b.mu.Lock()
	cancel := b.cancel
	b.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// Stop ends the agent and closes its events.
func (b *backend) Stop() {
	b.mu.Lock()
	b.stopped = true
	b.mu.Unlock()
	b.stop()
	b.wg.Wait()
	b.closed.Do(func() { close(b.events) })
}

// emit sends an event, unless the agent was stopped.
func (b *backend) emit(ev agent.Event) {
	select {
	case b.events <- ev:
	case <-b.ctx.Done():
	}
}

func (b *backend) systemPrompt() string {
	var s strings.Builder
	s.WriteString("You are an agent working inside ApCode, an IDE with a text interface.")
	if b.root != "" {
		s.WriteString(" The project is in the folder " + b.root + ".")
	}
	s.WriteString(" Use the tools to read and search the files, to change them and to run commands. " +
		"Paths are relative to the project folder. The user can refuse a change or a command: " +
		"when that happens, do not insist, and ask what to do. Answer in the language of the user.")
	if p := strings.TrimSpace(b.profile.SystemPrompt); p != "" {
		s.WriteString("\n\n" + p)
	}
	// The notes of the project are read again at every step, because the user and
	// the other agents change them.
	if b.set != nil {
		if notes := b.set.Notes(); notes != "" {
			s.WriteString("\n\nNotes of the project, shared by the user and the agents (the file " + tools.NotesPath + "):\n\n" + notes)
		}
	}
	return s.String()
}

// run is a turn: the model answers, asks for tools, gets their results, and
// goes on until it has nothing more to ask.
func (b *backend) run(ctx context.Context, turn int) {
	limits := b.profile.Limits
	for step := 0; ; step++ {
		if limits.MaxSteps > 0 && step >= limits.MaxSteps {
			b.fail(turn, errors.New(i18n.T("llm.step_limit", limits.MaxSteps)))
			return
		}
		r, err := b.step(ctx, turn)
		if err != nil {
			b.end(ctx, turn, err)
			return
		}
		if r.cut {
			b.emit(agent.Event{Turn: turn, Kind: agent.Info, Text: i18n.T("llm.cut")})
		}
		for i := range r.calls {
			if r.calls[i].id == "" {
				r.calls[i].id = fmt.Sprintf("call_%d_%d", turn, i)
			}
			if !json.Valid(r.calls[i].args) {
				r.calls[i].args = json.RawMessage("{}")
			}
		}
		b.mu.Lock()
		b.history = append(b.history, msg{role: roleAssistant, text: r.text, calls: r.calls})
		b.mu.Unlock()
		if len(r.calls) == 0 {
			b.emit(agent.Event{Turn: turn, Kind: agent.Done})
			return
		}

		var results []result
		for _, c := range r.calls {
			text, err := b.runTool(ctx, c)
			if ctx.Err() != nil {
				// What was not run is closed by repair, at the next turn.
				b.mu.Lock()
				b.history = append(b.history, msg{role: roleTool, results: append(results, cancelledResults(r.calls[len(results):])...)})
				b.mu.Unlock()
				b.end(ctx, turn, ctx.Err())
				return
			}
			res := result{id: c.id, text: text}
			if err != nil {
				res.text, res.isError = err.Error(), true
			}
			results = append(results, res)
		}
		b.mu.Lock()
		b.history = append(b.history, msg{role: roleTool, results: results})
		b.mu.Unlock()
	}
}

func cancelledResults(calls []call) []result {
	var out []result
	for _, c := range calls {
		out = append(out, result{id: c.id, text: "the turn was cancelled before this ran", isError: true})
	}
	return out
}

// runTool runs a tool of the model.
func (b *backend) runTool(ctx context.Context, c call) (string, error) {
	if b.set == nil {
		return "", errors.New("there are no tools")
	}
	return b.set.Call(ctx, c.name, c.args)
}

// fail ends a turn with an error.
func (b *backend) fail(turn int, err error) {
	b.emit(agent.Event{Turn: turn, Kind: agent.Error, Err: err})
}

// end ends a turn that stopped for a reason: a cancelled turn says nothing,
// and the others tell the user.
func (b *backend) end(ctx context.Context, turn int, err error) {
	switch {
	case errors.Is(err, context.Canceled):
		// The user asked for it, or the agent stops.
	case errors.Is(err, context.DeadlineExceeded):
		b.fail(turn, errors.New(i18n.T("llm.timeout", b.profile.Limits.TimeoutSeconds)))
	default:
		b.fail(turn, err)
	}
}

// step asks the model once, sending the history, and gives its reply. It tries
// again after a failure that may pass, and waits for the usage limit to reset
// when the profile says so.
func (b *backend) step(ctx context.Context, turn int) (reply, error) {
	maxTokens := b.profile.Limits.MaxTokens
	if maxTokens <= 0 {
		maxTokens = defaultMaxTokens
	}
	var specs []tools.Spec
	if b.set != nil {
		specs = b.set.Definitions()
	}
	for attempt := 0; ; {
		b.mu.Lock()
		shorten(b.history)
		req := request{
			system: b.systemPrompt(), model: b.profile.Model, maxTokens: maxTokens,
			msgs: append([]msg(nil), b.history...), tools: specs,
		}
		b.mu.Unlock()

		emitted := false
		r, err := b.prov.stream(ctx, req, func(text string) {
			emitted = true
			b.emit(agent.Event{Turn: turn, Kind: agent.Text, Text: text})
		})
		if err == nil {
			return r, nil
		}
		if ctx.Err() != nil {
			return r, ctx.Err()
		}
		var ae *apiError
		if !errors.As(err, &ae) {
			return r, err
		}
		// What the user already read cannot be taken back.
		if emitted {
			return r, apiMessage(ae)
		}
		switch {
		case ae.status == 429 && ae.wait > shortWait:
			at := now().Add(ae.wait)
			if b.profile.OnLimit != settings.LimitWait {
				return r, errors.New(i18n.T("llm.limit_reached", at.Format("15:04")))
			}
			b.emit(agent.Event{Turn: turn, Kind: agent.Info, Text: i18n.T("llm.limit_waiting", at.Format("15:04"))})
			if err := sleep(ctx, ae.wait+2*time.Second); err != nil {
				return r, err
			}
			attempt = 0
		case ae.status == 429 && ae.wait == 0 && b.profile.OnLimit == settings.LimitWait && attempt >= maxRetries:
			// The service gave no time: wait a while, as the profile asks.
			at := now().Add(unknownReset)
			b.emit(agent.Event{Turn: turn, Kind: agent.Info, Text: i18n.T("llm.limit_waiting", at.Format("15:04"))})
			if err := sleep(ctx, unknownReset); err != nil {
				return r, err
			}
			attempt = 0
		case retriable(ae) && attempt < maxRetries:
			wait := time.Second << attempt
			if ae.wait > 0 && ae.wait <= shortWait {
				wait = ae.wait
			}
			if err := sleep(ctx, wait); err != nil {
				return r, err
			}
			attempt++
		default:
			return r, apiMessage(ae)
		}
	}
}

// retriable reports whether a failure may pass by itself.
func retriable(e *apiError) bool {
	switch e.status {
	case 0, 408, 425, 429, 500, 502, 503, 504, 529:
		return true
	}
	return false
}

// apiMessage tells a failure to the user.
func apiMessage(e *apiError) error {
	if e.status == 0 {
		return errors.New(i18n.T("llm.network", e.message))
	}
	if e.status == 429 {
		return errors.New(i18n.T("llm.limit_unknown", e.message))
	}
	return errors.New(i18n.T("llm.http_error", e.status, e.message))
}

// shorten keeps the history under a size, by cutting the oldest results of the
// tools. The messages of the conversation stay.
func shorten(history []msg) {
	size := 0
	for _, m := range history {
		size += len(m.text)
		for _, c := range m.calls {
			size += len(c.args)
		}
		for _, r := range m.results {
			size += len(r.text)
		}
	}
	for i := 0; i < len(history) && size > maxHistory; i++ {
		for j, r := range history[i].results {
			if len(r.text) <= keptResult {
				continue
			}
			cut := r.text[:keptResult] + "\n[the rest of this result was dropped to make room]"
			size -= len(r.text) - len(cut)
			history[i].results[j].text = cut
		}
	}
}
