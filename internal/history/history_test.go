package history

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/aptecstudio/apcode/internal/agent"
)

func TestKeepAndResume(t *testing.T) {
	base := t.TempDir()
	folder := Open(base, "/some/project")
	log := folder.New("web")
	if log.Started() {
		t.Fatal("started before a message")
	}
	if entries, _ := folder.List(); len(entries) != 0 {
		t.Errorf("entries %v", entries)
	}
	if _, err := os.Stat(folder.dir); err == nil {
		t.Error("a folder was made for nothing")
	}

	big := strings.Repeat("0123456789", 800)
	for _, m := range []agent.Message{
		{Role: agent.User, Text: "what is\n  in   here?"},
		{Role: agent.Assistant, Text: "A lot.\nOf lines."},
		{Role: agent.Tool, Title: "read a.go", Text: "package secret", Call: 1, State: agent.ToolDone},
		{Role: agent.Tool, Title: "$ make", Text: big, Call: 2, State: agent.ToolDone},
		{Role: agent.Note, Text: "a note"},
	} {
		if err := log.Append(m); err != nil {
			t.Fatal(err)
		}
	}
	if !log.Started() {
		t.Error("not started")
	}
	// The files are private to the user.
	if info, err := os.Stat(log.folder.path(log.ID())); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("file %v %v", info, err)
	}
	if info, _ := os.Stat(folder.dir); info.Mode().Perm() != 0o700 {
		t.Errorf("folder %v", info.Mode())
	}

	again, msgs, err := folder.Resume(log.ID())
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) != 5 || msgs[0].Text != "what is\n  in   here?" || msgs[1].Text != "A lot.\nOf lines." {
		t.Fatalf("messages %+v", msgs)
	}
	// What a read looked at is not kept, and long output keeps its end.
	if msgs[2].Text != "" || msgs[2].Title != "read a.go" || msgs[2].State != agent.ToolDone {
		t.Errorf("read block %+v", msgs[2])
	}
	if len(msgs[3].Text) > maxToolText+3 || !strings.HasPrefix(msgs[3].Text, "...") || !strings.HasSuffix(msgs[3].Text, "789") {
		t.Errorf("long block of %d bytes", len(msgs[3].Text))
	}
	// A conversation that was resumed goes on in the same file.
	if err := again.Append(agent.Message{Role: agent.User, Text: "more"}); err != nil {
		t.Fatal(err)
	}
	if _, msgs, _ = folder.Resume(log.ID()); len(msgs) != 6 {
		t.Errorf("messages %d", len(msgs))
	}

	entries, err := folder.List()
	if err != nil || len(entries) != 1 || entries[0].Profile != "web" || entries[0].First != "what is in here?" {
		t.Errorf("entries %+v, %v", entries, err)
	}
	// Another project has its own folder.
	if other, _ := Open(base, "/other/project").List(); len(other) != 0 {
		t.Errorf("other %v", other)
	}
}

func TestDamagedAndHostileFiles(t *testing.T) {
	base := t.TempDir()
	folder := Open(base, "/p")
	log := folder.New("web")
	log.Append(agent.Message{Role: agent.User, Text: "hi"})
	path := log.folder.path(log.ID())
	// A line that was cut at the end, and a role that is not known, are left out.
	f, _ := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
	f.WriteString(`{"role":"system","text":"nope"}` + "\n" + `{"role":"assistant","te`)
	f.Close()
	if _, msgs, err := folder.Resume(log.ID()); err != nil || len(msgs) != 1 {
		t.Errorf("messages %v, %v", msgs, err)
	}
	// An identifier that leaves the folder is refused.
	for _, id := range []string{"../../etc/passwd", "", "a/b", strings.Repeat("a", 300)} {
		if _, _, err := folder.Resume(id); err == nil {
			t.Errorf("%q was resumed", id)
		}
		if err := folder.Delete(id); err == nil {
			t.Errorf("%q was deleted", id)
		}
	}
	// A file whose header names another identifier is not valid.
	other := newID(time.Now().Add(time.Hour))
	os.WriteFile(folder.path(other), []byte(`{"v":1,"id":"`+log.ID()+`","profile":"x"}`+"\n"), 0o600)
	if _, _, err := folder.Resume(other); err == nil {
		t.Error("a file with a wrong header was read")
	}
	if entries, _ := folder.List(); len(entries) != 1 {
		t.Errorf("entries %v", entries)
	}
	if !ValidID(log.ID()) {
		t.Errorf("own id %q is not valid", log.ID())
	}
}

func TestPrune(t *testing.T) {
	folder := Open(t.TempDir(), "/p")
	var ids []string
	for i := range 5 {
		l := folder.New("web")
		l.Append(agent.Message{Role: agent.User, Text: "m"})
		ids = append(ids, l.ID())
		when := time.Now().Add(time.Duration(i-10) * time.Hour)
		os.Chtimes(filepath.Join(folder.dir, l.ID()+".jsonl"), when, when)
	}
	// The oldest is in use, so it stays and does not count.
	if err := folder.Prune(2, map[string]bool{ids[0]: true}); err != nil {
		t.Fatal(err)
	}
	entries, _ := folder.List()
	var got []string
	for _, e := range entries {
		got = append(got, e.ID)
	}
	want := map[string]bool{ids[0]: true, ids[3]: true, ids[4]: true}
	if len(got) != 3 {
		t.Fatalf("kept %v", got)
	}
	for _, id := range got {
		if !want[id] {
			t.Errorf("kept %s", id)
		}
	}
}
