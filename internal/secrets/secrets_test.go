package secrets

import (
	"errors"
	"testing"
)

// memoryStore is a store of the tests.
type memoryStore struct {
	available bool
	keys      map[string]string
	failSet   bool
	deleted   []string
}

func (s *memoryStore) Available() bool { return s.available }
func (s *memoryStore) Get(a string) (string, error) {
	if v, ok := s.keys[a]; ok {
		return v, nil
	}
	return "", ErrNotFound
}
func (s *memoryStore) Set(a, v string) error {
	if s.failSet {
		return errors.New("locked")
	}
	s.keys[a] = v
	return nil
}
func (s *memoryStore) Delete(a string) error {
	s.deleted = append(s.deleted, a)
	delete(s.keys, a)
	return nil
}

func TestKeys(t *testing.T) {
	store := &memoryStore{available: true, keys: map[string]string{"old": "from-store"}}
	k := New(store)
	if v, ok := k.Lookup("old"); !ok || v != "from-store" {
		t.Errorf("store: %q %t", v, ok)
	}
	if _, ok := k.Lookup("none"); ok {
		t.Error("a missing key was found")
	}
	// A key to remember goes to the store, and is found there by another run.
	if stored, err := k.Save("new", "k1", true); !stored || err != nil {
		t.Fatalf("save: %t %v", stored, err)
	}
	if v, ok := New(store).Lookup("new"); !ok || v != "k1" {
		t.Errorf("other run: %q %t", v, ok)
	}
	// A key to forget stays in memory only.
	if stored, _ := k.Save("temp", "k2", false); stored || len(store.keys) != 2 {
		t.Errorf("stored %t, keys %v", stored, store.keys)
	}
	if v, ok := k.Lookup("temp"); !ok || v != "k2" {
		t.Errorf("memory: %q %t", v, ok)
	}
	if _, ok := New(store).Lookup("temp"); ok {
		t.Error("a key of the session reached another run")
	}
	// A store that fails still leaves the key for the session.
	store.failSet = true
	if stored, err := k.Save("locked", "k3", true); stored || err == nil {
		t.Errorf("save: %t %v", stored, err)
	}
	if v, ok := k.Lookup("locked"); !ok || v != "k3" {
		t.Errorf("after a failure: %q %t", v, ok)
	}
	// Forgetting removes it from both.
	if err := k.Forget("new"); err != nil {
		t.Fatal(err)
	}
	if _, ok := k.Lookup("new"); ok {
		t.Error("the key was not forgotten")
	}
}

func TestWithoutAStore(t *testing.T) {
	for _, k := range []*Keys{New(nil), New(&memoryStore{keys: map[string]string{"a": "x"}})} {
		if k.Persistent() {
			t.Error("persistent without a store")
		}
		if _, ok := k.Lookup("a"); ok {
			t.Error("an unavailable store was read")
		}
		if stored, err := k.Save("a", "k", true); stored || err != nil {
			t.Errorf("save: %t %v", stored, err)
		}
		if v, ok := k.Lookup("a"); !ok || v != "k" {
			t.Errorf("memory: %q %t", v, ok)
		}
		if err := k.Forget("a"); err != nil {
			t.Error(err)
		}
	}
}
