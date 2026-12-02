package keymap

import (
	"errors"
	"testing"

	"github.com/aptecstudio/apcode/internal/input"
)

// key parses a key for a test.
func key(s string) input.Key {
	k, err := Parse(s)
	if err != nil {
		panic(err)
	}
	return k
}

func TestParse(t *testing.T) {
	for _, s := range []string{
		"a", "+", "ctrl+t", "ctrl++", "alt+right", "ctrl+pgdn", "f9", "f10",
		"shift+tab", "ctrl+space", "ctrl+alt+shift+up",
	} {
		k, err := Parse(s)
		if err != nil {
			t.Errorf("Parse(%q): %v", s, err)
		} else if got := k.String(); got != s {
			t.Errorf("Parse(%q).String() = %q", s, got)
		}
	}
	for _, s := range []string{"", "ctrl+", "meta+a", "f13", "ab"} {
		if _, err := Parse(s); err == nil {
			t.Errorf("Parse(%q) did not fail", s)
		}
	}
}

func TestMap(t *testing.T) {
	var m Map
	m.Add("next", "next tab", false, "alt+right", "ctrl+pgdn")

	k, _ := Parse("ctrl+pgdn")
	if b, ok := m.Lookup(k); !ok || b.Command != "next" {
		t.Errorf("Lookup = %v, %t", b, ok)
	}
	if got := m.Label("next"); got != "alt+right" {
		t.Errorf("Label = %q", got)
	}
	if m.Label("missing") != "" {
		t.Error("a missing command has no label")
	}
}

func TestMapDuplicates(t *testing.T) {
	for _, add := range []func(m *Map){
		func(m *Map) { m.Add("a", "", false) },
		func(m *Map) { m.Add("b", "", false, "f1") },
		func(m *Map) { m.Add("b", "", false, "nope") },
	} {
		var m Map
		m.Add("a", "", false, "f1")
		func() {
			defer func() {
				if recover() == nil {
					t.Error("Add did not panic")
				}
			}()
			add(&m)
		}()
	}
}

func TestRebind(t *testing.T) {
	var m Map
	m.Add("save", "save", false, "ctrl+s")
	m.Add("find", "find", false, "ctrl+f", "f3")
	m.Add("quit", "quit", true, "ctrl+q")

	if err := m.Rebind("save", "ctrl+w", "f2"); err != nil {
		t.Fatal(err)
	}
	if b, ok := m.Lookup(key("f2")); !ok || b.Command != "save" || m.Label("save") != "ctrl+w" {
		t.Errorf("binding = %+v, %v", b, ok)
	}
	if _, ok := m.Lookup(key("ctrl+s")); ok {
		t.Error("the old key still works")
	}
	// The key of another command is refused, and nothing changes.
	err := m.Rebind("save", "ctrl+q", "f4")
	var conflict *ConflictError
	if !errors.As(err, &conflict) || conflict.Command != "quit" {
		t.Fatalf("error = %v", err)
	}
	if m.Label("save") != "ctrl+w" {
		t.Errorf("label = %q", m.Label("save"))
	}
	// Its own keys are fine, a key cannot be repeated, and none is allowed.
	if err := m.Rebind("find", "f3", "ctrl+f"); err != nil || m.Label("find") != "f3" {
		t.Errorf("own keys: %v, %q", err, m.Label("find"))
	}
	if m.Rebind("find", "f9", "f9") == nil || m.Rebind("find", "ctrl+nope") == nil || m.Rebind("nothing", "f9") == nil {
		t.Error("a wrong rebinding was accepted")
	}
	if err := m.Rebind("find"); err != nil || m.Label("find") != "" {
		t.Errorf("no keys: %v, %q", err, m.Label("find"))
	}

	m.Reset("save")
	m.Reset("find")
	if m.Label("save") != "ctrl+s" || m.Label("find") != "ctrl+f" {
		t.Errorf("labels = %q, %q", m.Label("save"), m.Label("find"))
	}
	if b, _ := m.Binding("find"); len(b.Keys) != 2 || len(b.Default) != 2 {
		t.Errorf("find = %+v", b)
	}
}
