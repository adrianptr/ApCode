package keymap

import "testing"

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
