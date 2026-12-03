// Package agent is what the interface knows about an agent: the interface that
// every backend implements, the events that it sends, the conversation that it
// holds, and the registry of the backends. A backend that is not registered
// cannot be started.
package agent

import (
	"errors"
	"sync"

	"github.com/aptecstudio/apcode/internal/i18n"
	"github.com/aptecstudio/apcode/internal/settings"
	"github.com/aptecstudio/apcode/internal/tools"
)

// Kind says what an event is.
type Kind int

// The kinds of events.
const (
	// Text is a piece of the answer, to add to the end of the one being written.
	Text Kind = iota
	// Done tells that the answer is complete.
	Done
	// Error tells that the answer failed. Err and Text describe the failure.
	Error
	// Info is a note for the conversation that does not belong to an answer.
	Info
	// Activity shows what the agent does with a tool of its own: a block of the
	// conversation, which later events with the same Call update.
	Activity
)

// Event is what an agent tells the interface. The events of a turn carry its
// number, so that the late ones of a cancelled turn are left out.
type Event struct {
	Turn int
	Kind Kind
	Text string
	Err  error
	// The next fields are for Activity events: the number of the call, the title of
	// the block, and how it is going (ToolRunning, ToolDone or ToolFailed).
	Call  int
	Title string
	State int
}

// Agent is a running agent. The methods can be called from the goroutine of
// the interface, and must not block.
type Agent interface {
	// Send starts a turn with the message of the user. The events of the turn
	// carry its number. It fails if the agent is answering or has stopped.
	Send(turn int, text string) error
	// Cancel stops the turn in progress, if any.
	Cancel()
	// Stop ends the agent. Its events end, and the channel is closed.
	Stop()
	// Events is the channel of the events, from every turn.
	Events() <-chan Event
}

// Env is what the interface gives to a backend besides the profile.
type Env struct {
	// Tools are the tools that the agent may use, already tied to the
	// permissions of the profile and to the project.
	Tools *tools.Set
	// Root is the folder of the project.
	Root string
	// Key is the key of the service, from the environment, the key store or the
	// memory of the session. It is empty when the profile needs none.
	Key string
	// HideEnv lists the environment variables that a program started for the
	// agent must not get: the keys of the other profiles.
	HideEnv []string
	// History is the conversation so far, for an agent that starts again: the
	// messages of the user and the answers, without the tools.
	History []Message
}

// Factory starts an agent from a profile.
type Factory func(profile settings.Profile, env Env) (Agent, error)

var (
	mu        sync.Mutex
	factories = make(map[string]Factory)
)

// Register makes a backend available, and returns a function that puts back
// what was there before, for the tests.
func Register(backend string, f Factory) (restore func()) {
	mu.Lock()
	defer mu.Unlock()
	previous, had := factories[backend]
	factories[backend] = f
	return func() {
		mu.Lock()
		defer mu.Unlock()
		if had {
			factories[backend] = previous
		} else {
			delete(factories, backend)
		}
	}
}

// New starts an agent from a profile, with the backend that it names.
func New(profile settings.Profile, env Env) (Agent, error) {
	mu.Lock()
	f := factories[profile.Backend]
	mu.Unlock()
	if f == nil {
		return nil, errors.New(i18n.T("agent.backend_unavailable", profile.Backend))
	}
	return f(profile, env)
}
