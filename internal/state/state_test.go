package state

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestSessionLocation(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	root := t.TempDir()
	want := Session{Expanded: []string{"cmd"}, Open: []string{"a.go"}, HideGit: true}

	if got, err := s.Session(root); err != nil || !reflect.DeepEqual(got, Session{}) {
		t.Fatalf("empty session = %+v, %v", got, err)
	}
	if err := s.SaveSession(root, want); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, projectDir)); err == nil {
		t.Fatal("the default must not write inside the project")
	}
	if got, err := s.Session(root); err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("session = %+v, %v", got, err)
	}

	inProject := filepath.Join(root, projectDir, "session.json")
	if err := s.SaveProjectConfig(root, ProjectConfig{SessionInProject: true}); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveSession(root, want); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(inProject); err != nil {
		t.Fatal(err)
	}

	if err := s.SaveProjectConfig(root, ProjectConfig{}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(inProject); !os.IsNotExist(err) {
		t.Error("the session file stayed in the project")
	}
}

func TestLinkedProjectFolder(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	root := t.TempDir()
	if err := os.Symlink(t.TempDir(), filepath.Join(root, projectDir)); err != nil {
		t.Skip("symbolic links are not available:", err)
	}
	if s.SaveProjectConfig(root, ProjectConfig{SessionInProject: true}) == nil {
		t.Error("a linked project folder was accepted")
	}
}

func TestBrokenFile(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	root := t.TempDir()
	if err := s.SaveSession(root, Session{}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.userSession(root), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Session(root); err == nil {
		t.Error("a broken session must report an error")
	}
}

func TestConfig(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	if c, err := s.Config(); err != nil || c != (Config{}) {
		t.Fatalf("empty config = %+v, %v", c, err)
	}
	want := Config{AutoSave: true}
	if err := s.SaveConfig(want); err != nil {
		t.Fatal(err)
	}
	if c, err := s.Config(); err != nil || c != want {
		t.Errorf("config = %+v, %v", c, err)
	}
}

func TestDrafts(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	root := t.TempDir()
	if list, err := s.Drafts(root); err != nil || len(list) != 0 {
		t.Fatalf("drafts = %v, %v", list, err)
	}

	inside := Draft{Path: filepath.Join(root, "a"), Text: "a\r\n", Base: []byte{1, 2}}
	for _, d := range []Draft{inside, {Path: filepath.Join(t.TempDir(), "b")}} {
		if err := s.SaveDraft(d); err != nil {
			t.Fatal(err)
		}
	}
	list, err := s.Drafts(root)
	if err != nil || len(list) != 1 || !reflect.DeepEqual(list[0], inside) {
		t.Fatalf("drafts = %+v, %v", list, err)
	}

	if err := s.RemoveDraft(inside.Path); err != nil {
		t.Fatal(err)
	}
	if err := s.RemoveDraft(inside.Path); err != nil {
		t.Error("removing a missing draft must not fail:", err)
	}
	if list, _ := s.Drafts(root); len(list) != 0 {
		t.Errorf("drafts = %v", list)
	}
}
