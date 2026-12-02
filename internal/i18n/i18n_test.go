package i18n

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// useTexts gives English the given texts for a test, and puts back the real
// ones after it.
func useTexts(t *testing.T, texts map[string]string) {
	t.Helper()
	saved := english.Texts
	english.Texts = texts
	t.Cleanup(func() {
		english.Texts = saved
		Set(nil)
	})
}

func TestTranslate(t *testing.T) {
	useTexts(t, map[string]string{"a.one": "One", "a.count": "%d files in %s", "a.only": "Only English"})
	if got := T("a.one"); got != "One" {
		t.Errorf("English = %q", got)
	}
	Set(&Pack{Code: "it", Name: "Italiano", Texts: map[string]string{
		"a.one": "Uno", "a.count": "%[2]s ha %[1]d file",
	}})
	if got := T("a.one"); got != "Uno" {
		t.Errorf("Italian = %q", got)
	}
	if got := T("a.count", 3, "src"); got != "src ha 3 file" {
		t.Errorf("values = %q", got)
	}
	// What a pack lacks is English, and an unknown key is itself.
	if got := T("a.only"); got != "Only English" {
		t.Errorf("fallback = %q", got)
	}
	if got := T("no.such.key"); got != "no.such.key" {
		t.Errorf("unknown = %q", got)
	}
	if Code() != "it" {
		t.Errorf("Code = %q", Code())
	}
	Set(nil)
	if Code() != "en" || T("a.one") != "One" {
		t.Error("English was not restored")
	}
}

func TestParse(t *testing.T) {
	useTexts(t, map[string]string{"a.one": "One", "a.count": "%d files in %s", "a.percent": "100%% sure"})
	pack, err := Parse([]byte(`{"language": "it", "name": "Italiano", "texts": {
		"a.one": "Uno",
		"a.count": "%[2]s ha %[1]d file",
		"a.percent": "sicuro al 100%%",
		"a.bad": "Non esiste",
		"a.wrong": "x"
	}}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(pack.Texts) != 3 || len(pack.Skipped) != 2 || pack.Skipped[0] != "a.bad" {
		t.Errorf("texts %v, skipped %v", pack.Texts, pack.Skipped)
	}

	// A text that takes other values than the English one is left out.
	pack, err = Parse([]byte(`{"language": "it", "name": "Italiano", "texts": {
		"a.one": "Uno", "a.count": "%d file", "a.percent": "%s"}}`))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(pack.Skipped, []string{"a.count", "a.percent"}) {
		t.Errorf("skipped %v", pack.Skipped)
	}

	for name, data := range map[string]string{
		"not json":  `{`,
		"no code":   `{"name": "x", "texts": {"a.one": "x"}}`,
		"bad code":  `{"language": "Italian!", "name": "x", "texts": {"a.one": "x"}}`,
		"english":   `{"language": "en", "name": "English", "texts": {"a.one": "x"}}`,
		"no name":   `{"language": "it", "texts": {"a.one": "x"}}`,
		"no texts":  `{"language": "it", "name": "x", "texts": {}}`,
		"traversal": `{"language": "../x", "name": "x", "texts": {"a.one": "x"}}`,
	} {
		if _, err := Parse([]byte(data)); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestInstallAndChoose(t *testing.T) {
	useTexts(t, map[string]string{"a.one": "One"})
	source := filepath.Join(t.TempDir(), "any-name.json")
	data := `{"language": "it", "name": "Italiano", "texts": {"a.one": "Uno", "a.bad": "x"}}`
	if err := os.WriteFile(source, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "locales")

	if got := Installed(dir); len(got) != 0 {
		t.Errorf("installed before %v", got)
	}
	pack, err := Install(dir, source)
	if err != nil || pack.Code != "it" || len(pack.Skipped) != 1 {
		t.Fatalf("Install = %+v, %v", pack, err)
	}
	// The file is named after the language, and holds only what is valid.
	if got := Installed(dir); len(got) != 1 || got[0].Texts["a.one"] != "Uno" || len(got[0].Texts) != 1 {
		t.Errorf("installed %+v", got)
	}
	if _, err := Install(dir, filepath.Join(dir, "missing.json")); err == nil {
		t.Error("a missing file was installed")
	}

	// A pack is found by code. English and no code are the built-in texts.
	if p, err := Find(dir, "it"); err != nil || p == nil || p.Name != "Italiano" {
		t.Errorf("Find = %+v, %v", p, err)
	}
	for _, code := range []string{"", "en"} {
		if p, err := Find(dir, code); p != nil || err != nil {
			t.Errorf("Find(%q) = %+v, %v", code, p, err)
		}
	}
	for _, code := range []string{"fr", "../it", "IT"} {
		if _, err := Find(dir, code); err == nil {
			t.Errorf("Find(%q) did not fail", code)
		}
	}

	// The option wins over the setting, and the setting over the system.
	t.Setenv("LANG", "fr_FR.UTF-8")
	t.Setenv("LC_ALL", "")
	t.Setenv("LC_MESSAGES", "")
	t.Setenv("LANGUAGE", "")
	if p, err := Choose(dir, "it", "en"); err != nil || p == nil {
		t.Errorf("option: %+v, %v", p, err)
	}
	if p, err := Choose(dir, "", "it"); err != nil || p == nil {
		t.Errorf("setting: %+v, %v", p, err)
	}
	if p, err := Choose(dir, "", "en"); err != nil || p != nil {
		t.Errorf("english: %+v, %v", p, err)
	}
	// A language of the system that is not installed is English, but one asked
	// for is an error.
	if p, err := Choose(dir, "", ""); err != nil || p != nil {
		t.Errorf("system without pack: %+v, %v", p, err)
	}
	if _, err := Choose(dir, "fr", ""); err == nil {
		t.Error("an option for a missing pack was accepted")
	}
	if _, err := Choose(dir, "", "fr"); err == nil {
		t.Error("a setting for a missing pack was accepted")
	}
	t.Setenv("LANG", "it_IT.UTF-8")
	if p, err := Choose(dir, "", ""); err != nil || p == nil || p.Code != "it" {
		t.Errorf("system: %+v, %v", p, err)
	}
}

func TestDetect(t *testing.T) {
	clear := func() {
		for _, name := range []string{"LC_ALL", "LC_MESSAGES", "LANGUAGE", "LANG"} {
			t.Setenv(name, "")
		}
	}
	for _, tt := range []struct {
		env  map[string]string
		want string
	}{
		{map[string]string{"LANG": "it_IT.UTF-8"}, "it"},
		{map[string]string{"LANG": "pt_BR"}, "pt"},
		{map[string]string{"LANG": "de_DE@euro"}, "de"},
		{map[string]string{"LANG": "en-US"}, "en"},
		{map[string]string{"LC_ALL": "es_ES.UTF-8", "LANG": "it_IT.UTF-8"}, "es"},
		// C and POSIX mean no language, and LC_ALL decides before LANG.
		{map[string]string{"LC_ALL": "C", "LANG": "it_IT.UTF-8"}, ""},
		{map[string]string{"LANG": "POSIX"}, ""},
		{map[string]string{"LANGUAGE": "fr:it", "LANG": "en_US"}, "fr"},
		{map[string]string{"LANGUAGE": "C:it"}, "it"},
		{map[string]string{"LANG": "../../x"}, ""},
	} {
		clear()
		for name, value := range tt.env {
			t.Setenv(name, value)
		}
		if got := Detect(); got != tt.want {
			t.Errorf("%v: Detect = %q, want %q", tt.env, got, tt.want)
		}
	}
}
