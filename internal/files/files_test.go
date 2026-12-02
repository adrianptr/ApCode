package files

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o777); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestCreateNeverReplaces(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a")
	write(t, path, "keep")

	if CreateFile(path) == nil || CreateDir(path) == nil {
		t.Fatal("an existing file was replaced")
	}
	if read(t, path) != "keep" {
		t.Error("the content changed")
	}
}

func TestMove(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	write(t, a, "a")
	write(t, b, "b")

	if Move(a, b) == nil || read(t, b) != "b" {
		t.Fatal("Move replaced a file")
	}
	if err := Move(a, filepath.Join(dir, "c")); err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(dir, "sub")
	if err := CreateDir(sub); err != nil {
		t.Fatal(err)
	}
	if Move(sub, filepath.Join(sub, "inner")) == nil {
		t.Error("a folder was moved into itself")
	}
}

func TestTrash(t *testing.T) {
	dir, trash := t.TempDir(), t.TempDir()
	folder := filepath.Join(dir, "folder")
	write(t, filepath.Join(folder, "x", "file"), "content")

	got, err := Trash(folder, trash, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(folder); !os.IsNotExist(err) {
		t.Error("the folder is still there")
	}
	if read(t, filepath.Join(got, "x", "file")) != "content" {
		t.Error("the content is not in the trash")
	}
	origin := read(t, filepath.Join(filepath.Dir(got), originFile))
	if strings.TrimSpace(origin) != folder {
		t.Errorf("origin = %q", origin)
	}

	// A second deletion of the same name does not replace the first.
	write(t, folder, "other")
	again, err := Trash(folder, trash, time.Now())
	if err != nil || again == got {
		t.Errorf("second entry %q, %v", again, err)
	}
}

func TestTrashInsideTarget(t *testing.T) {
	dir := t.TempDir()
	if _, err := Trash(dir, filepath.Join(dir, "trash"), time.Now()); err == nil {
		t.Error("Trash accepted a trash inside the target")
	}
}

// TestCopyAndRemove covers the move between two file systems.
func TestCopyAndRemove(t *testing.T) {
	dir := t.TempDir()
	from, to := filepath.Join(dir, "from"), filepath.Join(dir, "to")
	outside := filepath.Join(dir, "outside")
	write(t, outside, "stays")
	write(t, filepath.Join(from, "a", "b"), "data")
	linked := os.Symlink(outside, filepath.Join(from, "link")) == nil

	if err := copyAndRemove(from, to); err != nil {
		t.Fatal(err)
	}
	if read(t, filepath.Join(to, "a", "b")) != "data" || read(t, outside) != "stays" {
		t.Error("wrong content after the move")
	}
	if _, err := os.Lstat(from); !os.IsNotExist(err) {
		t.Error("the original is still there")
	}
	if linked {
		if got, err := os.Readlink(filepath.Join(to, "link")); err != nil || got != outside {
			t.Errorf("link = %q, %v", got, err)
		}
	}
}

func TestDeleteLink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target", "file")
	write(t, target, "stays")
	link := filepath.Join(dir, "link")
	if err := os.Symlink(filepath.Dir(target), link); err != nil {
		t.Skip("symbolic links are not available:", err)
	}

	if err := Delete(link); err != nil {
		t.Fatal(err)
	}
	if read(t, target) != "stays" {
		t.Error("Delete followed the link")
	}
}

func TestTrashListAndRestore(t *testing.T) {
	dir, trash := t.TempDir(), filepath.Join(t.TempDir(), "trash")
	if list, err := List(trash); err != nil || len(list) != 0 {
		t.Fatalf("a missing trash = %v, %v", list, err)
	}

	old := filepath.Join(dir, "sub", "old")
	write(t, old, "old")
	named := filepath.Join(dir, originFile)
	write(t, named, "tricky name")
	day := time.Date(2026, 1, 2, 3, 4, 5, 0, time.Local)
	for i, path := range []string{old, named} {
		if _, err := Trash(path, trash, day.Add(time.Duration(i)*time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	write(t, filepath.Join(trash, "unrelated", "file"), "")

	list, err := List(trash)
	if err != nil || len(list) != 2 || list[0].Origin != named || !list[1].Time.Equal(day) {
		t.Fatalf("list = %+v, %v", list, err)
	}

	write(t, named, "new one")
	if Restore(list[0]) == nil || read(t, named) != "new one" {
		t.Fatal("Restore replaced a file")
	}
	// The missing folder is created again.
	if err := os.RemoveAll(filepath.Join(dir, "sub")); err != nil {
		t.Fatal(err)
	}
	if err := Restore(list[1]); err != nil || read(t, old) != "old" {
		t.Fatal("not restored:", err)
	}
	if err := Purge(list[0]); err != nil {
		t.Fatal(err)
	}
	if list, _ := List(trash); len(list) != 0 {
		t.Errorf("left %v", list)
	}
}
