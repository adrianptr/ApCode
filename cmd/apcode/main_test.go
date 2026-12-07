package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunVersion(t *testing.T) {
	var stdout, stderr bytes.Buffer

	if code := run([]string{"--version"}, &stdout, &stderr); code != 0 {
		t.Fatalf("run returned %d, want 0", code)
	}
	if !strings.HasPrefix(stdout.String(), "ApCode ") {
		t.Errorf("unexpected output %q", stdout.String())
	}
}

func TestRunHelp(t *testing.T) {
	var stdout, stderr bytes.Buffer

	if code := run([]string{"--help"}, &stdout, &stderr); code != 0 {
		t.Fatalf("run returned %d, want 0", code)
	}
	if !strings.Contains(stderr.String(), "usage: apcode") {
		t.Errorf("help text missing, got %q", stderr.String())
	}
}

func TestRunLanguageNotInstalled(t *testing.T) {
	// The settings of the user are read from a folder of the test.
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	t.Setenv("AppData", t.TempDir())
	var stdout, stderr bytes.Buffer

	if code := run([]string{"--lang", "xx"}, &stdout, &stderr); code != 1 {
		t.Fatalf("run returned %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), `The language "xx" is not installed.`) {
		t.Errorf("unexpected error %q", stderr.String())
	}
}

func TestRunHelpHasLanguage(t *testing.T) {
	var stdout, stderr bytes.Buffer

	run([]string{"--help"}, &stdout, &stderr)
	if !strings.Contains(stderr.String(), "-lang") {
		t.Errorf("the option is not in the help: %q", stderr.String())
	}
}

func TestHookSaysNothing(t *testing.T) {
	var out, errs strings.Builder
	// With no ApCode listening, a hook still succeeds.
	code := run([]string{"hook", "--socket", filepath.Join(t.TempDir(), "none"), "--agent", "a", "--event", "done", "{}"}, &out, &errs)
	if code != 0 || out.String() != "{}\n" || errs.Len() != 0 {
		t.Errorf("code %d, out %q, errors %q", code, out.String(), errs.String())
	}
}
