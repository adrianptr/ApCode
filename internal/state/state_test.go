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

func TestStateEdges(t *testing.T) {
	store := Store{Dir: t.TempDir()}
	if store.Trash() != filepath.Join(store.Dir, "trash") {
		t.Errorf("trash %q", store.Trash())
	}
	if d, err := Default(); err != nil || filepath.Base(d.Dir) != "apcode" {
		t.Errorf("Default: %v %v", d, err)
	}

	// Drafts: saved, listed under a root, removed; a bad file is reported and kept.
	root := filepath.Join(t.TempDir(), "project")
	inside := Draft{Path: filepath.Join(root, "a.go"), Text: "draft"}
	outside := Draft{Path: filepath.Join(t.TempDir(), "b.go"), Text: "other"}
	for _, d := range []Draft{inside, outside} {
		if err := store.SaveDraft(d); err != nil {
			t.Fatal(err)
		}
	}
	list, err := store.Drafts(root)
	if err != nil || len(list) != 1 || list[0].Text != "draft" {
		t.Fatalf("drafts %v, %v", list, err)
	}
	if err := os.WriteFile(filepath.Join(store.Dir, "drafts", "broken.json"), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if list, err = store.Drafts(root); err == nil || len(list) != 1 {
		t.Errorf("a broken draft: %v, %v", list, err)
	}
	if err := store.RemoveDraft(inside.Path); err != nil {
		t.Fatal(err)
	}
	if err := store.RemoveDraft(inside.Path); err != nil {
		t.Errorf("removing twice: %v", err)
	}
	if list, _ := (Store{Dir: t.TempDir()}).Drafts(root); len(list) != 0 {
		t.Error("drafts from nowhere")
	}

	// Project settings and the session that follows them.
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveProjectConfig(root, settings.Project{SessionInProject: true}); err != nil {
		t.Fatal(err)
	}
	session := Session{Open: []string{"a.go"}, Agents: []AgentRef{{Profile: "web", Conversation: "c1"}}}
	if err := store.SaveSession(root, session); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, ".apcode", "session.json")); err != nil {
		t.Errorf("the session is not in the project: %v", err)
	}
	if got, err := store.Session(root); err != nil || len(got.Agents) != 1 || got.Agents[0].Profile != "web" {
		t.Errorf("session %+v, %v", got, err)
	}
	// Back to the folder of the user: the file of the project goes away.
	if err := store.SaveProjectConfig(root, settings.Project{}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, ".apcode", "session.json")); err == nil {
		t.Error("the session file of the project stayed")
	}
	// Settings that are not valid are not saved.
	bad := settings.Project{}
	bad.Editor.TabWidth = new(int)
	if err := store.SaveProjectConfig(root, bad); err == nil {
		t.Error("invalid settings were saved")
	}
	// A project folder that is a link is refused.
	linked := filepath.Join(t.TempDir(), "linked")
	os.Mkdir(linked, 0o755)
	os.Symlink(t.TempDir(), filepath.Join(linked, ".apcode"))
	if err := store.SaveProjectConfig(linked, settings.Project{}); err == nil {
		t.Error("a link was used as the folder of the project")
	}
	if _, _, err := store.ProjectConfig(linked); err == nil {
		t.Error("a link was read as the folder of the project")
	}
	// A session file that is not valid is an error, not a lost session.
	os.MkdirAll(filepath.Join(store.Dir, "sessions"), 0o755)
	os.WriteFile(store.userSession(root), []byte("{"), 0o600)
	if _, err := store.Session(root); err == nil {
		t.Error("a broken session was accepted")
	}
}

func TestStateFailures(t *testing.T) {
	// A folder of the store that is a file makes every write fail, and says so.
	blocker := filepath.Join(t.TempDir(), "blocker")
	os.WriteFile(blocker, []byte("x"), 0o644)
	store := Store{Dir: blocker}
	if err := store.SaveDraft(Draft{Path: "/a"}); err == nil {
		t.Error("SaveDraft")
	}
	if err := store.SaveConfig(settings.Defaults()); err == nil {
		t.Error("SaveConfig")
	}
	root := t.TempDir()
	if err := store.SaveSession(root, Session{}); err == nil {
		t.Error("SaveSession")
	}
	if _, _, err := store.Config(); err == nil {
		t.Log("Config with a store that is a file:", err)
	}
	if _, err := store.Drafts(root); err == nil {
		t.Error("Drafts")
	}
	// A configuration that is not JSON is reported, not replaced.
	good := Store{Dir: t.TempDir()}
	os.WriteFile(filepath.Join(good.Dir, "config.json"), []byte("{"), 0o600)
	if _, soft, err := good.Config(); err == nil && len(soft) == 0 {
		t.Error("a broken config was accepted")
	}
	os.MkdirAll(filepath.Join(root, ".apcode"), 0o755)
	os.WriteFile(filepath.Join(root, ".apcode", "config.json"), []byte("["), 0o600)
	if _, soft, err := good.ProjectConfig(root); err == nil && len(soft) == 0 {
		t.Error("a broken project config was accepted")
	}
	// The project folder of ApCode that is not a folder.
	other := t.TempDir()
	os.WriteFile(filepath.Join(other, ".apcode"), []byte("x"), 0o644)
	if _, _, err := good.ProjectConfig(other); err == nil {
		t.Error("a file was used as a project folder")
	}
	if _, err := good.Session(other); err == nil {
		t.Error("a session under a file")
	}
}
