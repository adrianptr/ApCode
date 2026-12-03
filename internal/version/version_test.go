package version

import (
	"os"
	"testing"
	"time"
)

func TestString(t *testing.T) {
	old := Version
	defer func() { Version = old }()

	Version = "1.2.3"
	if got, want := String(), "ApCode 1.2.3"; got != want {
		t.Errorf("String() = %q, want %q", got, want)
	}
}

func TestChangelog(t *testing.T) {
	if len(Changelog) == 0 {
		t.Fatal("the changelog is empty")
	}
	if got, want := Changelog[0].Version, File(); got != want {
		t.Errorf("latest changelog version = %q, want %q from the file VERSION", got, want)
	}
	seen := map[string]bool{}
	for i, r := range Changelog {
		if seen[r.Version] {
			t.Errorf("version %q is listed twice", r.Version)
		}
		seen[r.Version] = true
		date, err := time.Parse(time.DateOnly, r.Date)
		if err != nil {
			t.Errorf("version %q: %v", r.Version, err)
		}
		if i > 0 && date.After(must(time.Parse(time.DateOnly, Changelog[i-1].Date))) {
			t.Errorf("version %q is newer than the one above it", r.Version)
		}
		if len(r.Changes) == 0 {
			t.Errorf("version %q has no changes", r.Version)
		}
	}
}

func TestChangelogIsUpToDate(t *testing.T) {
	have, err := os.ReadFile("../../CHANGELOG.md")
	if err != nil {
		t.Fatal(err)
	}
	if string(have) != ChangelogMarkdown() {
		t.Error("CHANGELOG.md is not up to date: run go run ./cmd/devtool changelog")
	}
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}
