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

func TestFilesEdges(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.txt")
	if err := CreateFile(path); err != nil {
		t.Fatal(err)
	}
	// An existing file is not replaced, and a missing one cannot be deleted.
	if err := CreateFile(path); err == nil {
		t.Error("a file was created over another")
	}
	if err := Delete(filepath.Join(dir, "missing")); err == nil {
		t.Error("a missing file was deleted")
	}
	// A folder with content, and a link that must not be followed.
	tree := filepath.Join(dir, "tree")
	os.MkdirAll(filepath.Join(tree, "sub"), 0o755)
	os.WriteFile(filepath.Join(tree, "sub", "f"), []byte("x"), 0o644)
	keep := filepath.Join(dir, "keep")
	os.Mkdir(keep, 0o755)
	os.WriteFile(filepath.Join(keep, "important"), []byte("x"), 0o644)
	if err := os.Symlink(keep, filepath.Join(tree, "link")); err != nil {
		t.Skip("no links here")
	}
	if err := Delete(tree); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(keep, "important")); err != nil {
		t.Error("the content of a link was deleted")
	}

	// Copying a tree keeps links, permissions and nested content, and is what
	// moving across file systems uses.
	src := filepath.Join(dir, "src")
	os.MkdirAll(filepath.Join(src, "d"), 0o755)
	os.WriteFile(filepath.Join(src, "d", "x.sh"), []byte("#!/bin/sh\n"), 0o755)
	os.WriteFile(filepath.Join(src, "r.txt"), []byte("ro"), 0o444)
	os.Symlink("r.txt", filepath.Join(src, "ln"))
	dst := filepath.Join(dir, "dst")
	if err := copyAndRemove(src, dst); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(src); err == nil {
		t.Error("the source is still there")
	}
	if info, err := os.Stat(filepath.Join(dst, "d", "x.sh")); err != nil || info.Mode().Perm() != 0o755 {
		t.Errorf("copied file: %v %v", info, err)
	}
	if target, err := os.Readlink(filepath.Join(dst, "ln")); err != nil || target != "r.txt" {
		t.Errorf("link: %q %v", target, err)
	}
	// A copy that fails leaves the source, and no half copy.
	src2 := filepath.Join(dir, "src2")
	os.MkdirAll(src2, 0o755)
	os.WriteFile(filepath.Join(src2, "f"), []byte("x"), 0o644)
	dst2 := filepath.Join(dir, "dst2")
	os.Mkdir(dst2, 0o755) // The target exists, so the copy cannot start.
	if err := copyAndRemove(src2, dst2); err == nil {
		t.Error("a copy over an existing folder worked")
	}
	if _, err := os.Stat(filepath.Join(src2, "f")); err != nil {
		t.Error("the source was lost")
	}
	if isCrossDevice(os.ErrNotExist) {
		t.Error("not a cross device error")
	}
}

func TestTrashAndRestoreEdges(t *testing.T) {
	dir := t.TempDir()
	trash := filepath.Join(dir, "trash")
	file := filepath.Join(dir, "deep", "f.txt")
	os.MkdirAll(filepath.Dir(file), 0o755)
	os.WriteFile(file, []byte("x"), 0o644)
	if _, err := Trash(filepath.Join(dir, "missing"), trash, time.Now()); err == nil {
		t.Error("a missing file was trashed")
	}
	if _, err := Trash(file, trash, time.Now()); err != nil {
		t.Fatal(err)
	}
	list, err := List(trash)
	if err != nil || len(list) != 1 {
		t.Fatalf("list %v, %v", list, err)
	}
	// The folder where it was is gone too: restoring makes it again.
	os.RemoveAll(filepath.Join(dir, "deep"))
	if err := Restore(list[0]); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(file); string(data) != "x" {
		t.Errorf("restored %q", data)
	}
	// Nothing is replaced: a second entry for the same place is refused.
	Trash(file, trash, time.Now().Add(time.Second))
	os.WriteFile(file, []byte("new"), 0o644)
	list, _ = List(trash)
	if err := Restore(list[0]); err == nil {
		t.Error("an existing file was replaced")
	}
	if err := Purge(list[0]); err != nil {
		t.Fatal(err)
	}
	if list, _ = List(trash); len(list) != 0 {
		t.Errorf("list after purge %v", list)
	}
	// A trash that does not exist is an empty one.
	if list, err := List(filepath.Join(dir, "none")); err != nil || len(list) != 0 {
		t.Errorf("no trash: %v %v", list, err)
	}
}

func TestMoveAndTrashErrors(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	os.Mkdir(a, 0o755)
	os.WriteFile(b, []byte("x"), 0o644)
	if err := Move(a, filepath.Join(a, "inner")); err == nil {
		t.Error("a folder was moved into itself")
	}
	if err := Move(a, b); err == nil {
		t.Error("a move replaced a file")
	}
	if err := Move(filepath.Join(dir, "missing"), filepath.Join(dir, "c")); err == nil {
		t.Error("a missing file was moved")
	}
	if err := Move(a, a); err == nil {
		t.Error("a folder was moved onto itself")
	}

	// The trash cannot be inside what is trashed, and a file may have the name
	// that the trash uses for the origin.
	if _, err := Trash(dir, filepath.Join(dir, "trash"), time.Now()); err == nil {
		t.Error("a folder was trashed into itself")
	}
	odd := filepath.Join(dir, "origin.txt")
	os.WriteFile(odd, []byte("mine"), 0o644)
	where, err := Trash(odd, filepath.Join(t.TempDir(), "trash"), time.Now())
	if err != nil || filepath.Base(where) != "origin.txt.deleted" {
		t.Fatalf("trashed to %q, %v", where, err)
	}
	if data, _ := os.ReadFile(where); string(data) != "mine" {
		t.Errorf("content %q", data)
	}
	// A trash that cannot be made.
	if _, err := Trash(b, filepath.Join(b, "trash"), time.Now()); err == nil {
		t.Error("a trash inside a file")
	}
	file := filepath.Join(dir, "plain")
	os.WriteFile(file, []byte("x"), 0o644)
	if _, err := Trash(a, filepath.Join(file, "trash"), time.Now()); err == nil {
		t.Error("a trash below a file")
	}

	// Restoring into a place that cannot be made.
	list, _ := List(filepath.Join(t.TempDir(), "none"))
	_ = list
	blocked := Trashed{Entry: t.TempDir(), Content: filepath.Join(t.TempDir(), "gone"), Origin: filepath.Join(file, "sub", "x")}
	if err := Restore(blocked); err == nil {
		t.Error("restored below a file")
	}
	// Copying something that is not there, and a folder that cannot be filled.
	if err := copyTree(filepath.Join(dir, "missing"), filepath.Join(dir, "x")); err == nil {
		t.Error("copied a missing tree")
	}
	if err := copyFile(filepath.Join(dir, "missing"), filepath.Join(dir, "y"), 0o644); err == nil {
		t.Error("copied a missing file")
	}
	if err := copyFile(b, filepath.Join(dir, "b"), 0o644); err == nil {
		t.Error("copied over an existing file")
	}
}
