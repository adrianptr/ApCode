package git

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
)

func TestParseStatus(t *testing.T) {
	h := "0000000000000000000000000000000000000000"
	out := "1 .M N... 100644 100644 100644 " + h + " " + h + " sub/a b.go\x00" +
		"1 A. N... 000000 100644 100644 " + h + " " + h + " sub/new\x00" +
		"2 R. N... 100644 100644 100644 " + h + " " + h + " R100 sub/to\x00sub/from\x00" +
		"u UU N... 100644 100644 100644 100644 " + h + " " + h + " " + h + " sub/c\x00" +
		"? sub/dir/\x00" +
		"? elsewhere\x00"

	want := map[string]byte{"a b.go": 'M', "new": 'A', "to": 'R', "c": 'U', "dir/": '?'}
	if got := parseStatus(out, "sub/"); !reflect.DeepEqual(got, want) {
		t.Errorf("parseStatus = %v, want %v", got, want)
	}
}

func TestStatus(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	dir := t.TempDir()
	if _, err := Status(context.Background(), dir); err == nil {
		t.Skip("the temporary directory is inside a repository")
	}

	if out, err := exec.Command("git", "init", "-q", dir).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}
	sub := filepath.Join(dir, "sub")
	if err := os.Mkdir(sub, 0o777); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, "è.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("git", "-C", dir, "add", ".").CombinedOutput(); err != nil {
		t.Fatalf("git add: %v: %s", err, out)
	}

	got, err := Status(context.Background(), sub)
	if err != nil {
		t.Fatal(err)
	}
	if want := (map[string]byte{"è.txt": 'A'}); !reflect.DeepEqual(got, want) {
		t.Errorf("Status = %v, want %v", got, want)
	}
}
