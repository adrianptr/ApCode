package state

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/aptecstudio/apcode/internal/settings"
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
	if err := s.SaveProjectConfig(root, settings.Project{SessionInProject: true}); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveSession(root, want); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(inProject); err != nil {
		t.Fatal(err)
	}

	if err := s.SaveProjectConfig(root, settings.Project{}); err != nil {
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
	if s.SaveProjectConfig(root, settings.Project{SessionInProject: true}) == nil {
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
	if c, problems, err := s.Config(); err != nil || len(problems) > 0 || !reflect.DeepEqual(c, settings.Defaults()) {
		t.Fatalf("empty config = %+v, %v, %v", c, problems, err)
	}
	want := settings.Defaults()
	want.Editor.AutoSave = true
	want.Language = "it"
	want.Keys = map[string][]string{"find": {"ctrl+f"}}
	if err := s.SaveConfig(want); err != nil {
		t.Fatal(err)
	}
	if c, problems, err := s.Config(); err != nil || len(problems) > 0 || !reflect.DeepEqual(c, want) {
		t.Errorf("config = %+v, %v, %v", c, problems, err)
	}

	// Settings that are not valid are not written.
	bad := want
	bad.Editor.TabWidth = 0
	if err := s.SaveConfig(bad); err == nil || !strings.Contains(err.Error(), "editor.tab_width") {
		t.Errorf("SaveConfig = %v", err)
	}
	if c, _, _ := s.Config(); c.Editor.TabWidth != 4 {
		t.Errorf("the file changed: %+v", c.Editor)
	}

	// A file that is not valid is read with the usual values and reported.
	if err := os.WriteFile(s.configPath(), []byte(`{"editor": {"tab_width": 99}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if c, problems, err := s.Config(); err != nil || len(problems) != 1 || c.Editor.TabWidth != 4 {
		t.Errorf("config = %+v, %v, %v", c, problems, err)
	}
	// An old file is read, and written in the new form.
	if err := os.WriteFile(s.configPath(), []byte(`{"auto_save": true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	c, _, _ := s.Config()
	if !c.Editor.AutoSave {
		t.Error("the old option was lost")
	}
	if err := s.SaveConfig(c); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(s.configPath()); !strings.Contains(string(data), `"editor"`) || strings.Contains(string(data), "\n  \"auto_save\"") {
		t.Errorf("file %s", data)
	}
}

func TestProjectConfig(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	root := t.TempDir()
	if c, problems, err := s.ProjectConfig(root); err != nil || len(problems) > 0 || !reflect.DeepEqual(c, settings.Project{}) {
		t.Fatalf("empty = %+v, %v, %v", c, problems, err)
	}
	on, width := true, 2
	want := settings.Project{Editor: settings.ProjectEditor{SoftWrap: &on, TabWidth: &width}}
	if err := s.SaveProjectConfig(root, want); err != nil {
		t.Fatal(err)
	}
	got, _, err := s.ProjectConfig(root)
	if err != nil || got.Editor.SoftWrap == nil || !*got.Editor.SoftWrap || *got.Editor.TabWidth != 2 || got.Editor.AutoSave != nil {
		t.Errorf("project = %+v, %v", got, err)
	}
	// Only what is set is written.
	data, _ := os.ReadFile(filepath.Join(root, ".apcode", "config.json"))
	if strings.Contains(string(data), "auto_save") || strings.Contains(string(data), "indent") {
		t.Errorf("file %s", data)
	}
	bad := 99
	if err := s.SaveProjectConfig(root, settings.Project{Editor: settings.ProjectEditor{TabWidth: &bad}}); err == nil {
		t.Error("a value that is not valid was written")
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
