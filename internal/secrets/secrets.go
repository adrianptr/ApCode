// Package secrets keeps the keys of the services that the agents use. A key is
// never written in a file of ApCode: it lives in the key store of the system,
// when there is one, and otherwise in the memory of the program.
package secrets

import (
	"context"
	"errors"
	"sync"
	"time"
)

// ErrNotFound reports that the store has no key under a name.
var ErrNotFound = errors.New("no key under this name")

// service is the name under which the keys are stored.
const service = "apcode"

// timeout is how long a command of the system may take, which includes the time
// to unlock the store.
const timeout = 30 * time.Second

// Store is the key store of the system.
type Store interface {
	// Available reports whether the store can be used on this machine.
	Available() bool
	// Get returns the key under a name, or ErrNotFound.
	Get(account string) (string, error)
	// Set stores a key under a name, replacing the one that was there.
	Set(account, value string) error
	// Delete removes the key under a name. A key that is not there is not an
	// error.
	Delete(account string) error
}

// Keys looks keys up, in the store of the system and in the memory of the
// session.
type Keys struct {
	store Store

	mu     sync.Mutex
	memory map[string]string
}

// New makes a set of keys that uses a store, which may be nil.
func New(store Store) *Keys {
	return &Keys{store: store, memory: make(map[string]string)}
}

// Default makes the keys of the program, with the store of the system.
func Default() *Keys {
	return New(System())
}

// Persistent reports whether a key can be kept after the program ends.
func (k *Keys) Persistent() bool {
	return k.store != nil && k.store.Available()
}

// Lookup returns the key under a name: the one of the session, or else the one
// of the store.
func (k *Keys) Lookup(account string) (string, bool) {
	k.mu.Lock()
	value, ok := k.memory[account]
	k.mu.Unlock()
	if ok {
		return value, true
	}
	if k.Persistent() {
		if value, err := k.store.Get(account); err == nil && value != "" {
			return value, true
		}
	}
	return "", false
}

// Save keeps a key for the session, and in the store when remember is true and
// there is one. It reports whether the key went to the store; an error means
// that the store failed, and the key is still kept for the session.
func (k *Keys) Save(account, value string, remember bool) (stored bool, err error) {
	k.mu.Lock()
	k.memory[account] = value
	k.mu.Unlock()
	if !remember || !k.Persistent() {
		return false, nil
	}
	if err := k.store.Set(account, value); err != nil {
		return false, err
	}
	return true, nil
}

// Forget removes the key under a name from the session and from the store.
func (k *Keys) Forget(account string) error {
	k.mu.Lock()
	delete(k.memory, account)
	k.mu.Unlock()
	if k.Persistent() {
		return k.store.Delete(account)
	}
	return nil
}

// commandContext gives the context for a command of the system.
func commandContext() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), timeout)
}
