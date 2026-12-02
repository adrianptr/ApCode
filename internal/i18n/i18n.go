// Package i18n translates the texts of the interface. English is built into
// the program, and every other language is a pack: a JSON file that gives the
// text of each key. A text that a pack does not have is shown in English.
package i18n

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync/atomic"
)

//go:embed en.json
var englishData []byte

// Pack is a language: the texts of the interface, by key.
type Pack struct {
	// Code is the language code, such as "it" or "pt-BR".
	Code string `json:"language"`
	// Name is the name of the language, written in that language.
	Name  string            `json:"name"`
	Texts map[string]string `json:"texts"`

	// Skipped lists the keys that were left out of a loaded pack, because the
	// program has no such text or the text takes other values.
	Skipped []string `json:"-"`
}

var (
	english = mustLoad(englishData)
	current atomic.Pointer[Pack]
)

func mustLoad(data []byte) *Pack {
	var p Pack
	if err := json.Unmarshal(data, &p); err != nil {
		panic("i18n: the English texts are not valid: " + err.Error())
	}
	return &p
}

// English returns the texts that are built into the program.
func English() *Pack {
	return english
}

// T returns the text of a key in the current language, with the values put in
// its places. A text that the language does not have is the English one, and a
// key that does not exist is returned as it is.
func T(key string, values ...any) string {
	text, ok := "", false
	if p := current.Load(); p != nil {
		text, ok = p.Texts[key]
	}
	if !ok {
		if text, ok = english.Texts[key]; !ok {
			text = key
		}
	}
	if len(values) == 0 {
		return text
	}
	return fmt.Sprintf(text, values...)
}

// Word returns the translation of a short word or phrase that the program
// writes in English, such as the text of a key hint, looked up under the given
// group: Word("hint", "close") is the text of the key "hint.close". Without
// such a text, the word itself is returned.
func Word(group, word string) string {
	key := group + "." + word
	if p := current.Load(); p != nil {
		if text, ok := p.Texts[key]; ok {
			return text
		}
	}
	if text, ok := english.Texts[key]; ok {
		return text
	}
	return word
}

// textError is an error whose message is the text of a key, translated when
// the message is asked for. It is comparable, so it can be a sentinel that is
// found with errors.Is.
type textError string

func (e textError) Error() string {
	return T(string(e))
}

// Err returns an error whose message is the text of a key, in the language that
// is current when the message is read.
func Err(key string) error {
	return textError(key)
}

// Set makes a pack the current language. Nil is English.
func Set(p *Pack) {
	if p != nil && p.Code == english.Code {
		p = nil
	}
	current.Store(p)
}

// Code returns the code of the current language.
func Code() string {
	if p := current.Load(); p != nil {
		return p.Code
	}
	return english.Code
}

var codePattern = regexp.MustCompile(`^[a-z]{2,3}(-[A-Za-z0-9]{2,8})*$`)

// verbs lists the values that a text takes, in a form that does not depend on
// their order: "%[2]s %[1]d" and "%d %s" take the same.
func verbs(text string) string {
	var found []string
	for _, m := range verbPattern.FindAllString(text, -1) {
		if m != "%%" {
			found = append(found, m[len(m)-1:])
		}
	}
	sort.Strings(found)
	return strings.Join(found, "")
}

var verbPattern = regexp.MustCompile(`%(?:\[\d+\])?[-+# 0]*\d*(?:\.\d+)?[a-zA-Z%]`)

// Parse reads a pack, and leaves out the texts that would be wrong: those of
// keys that the program does not have, and those that take other values than
// the English text.
func Parse(data []byte) (*Pack, error) {
	var p Pack
	if err := json.Unmarshal(data, &p); err != nil {
		return nil, fmt.Errorf("The language file is not valid: %w", err)
	}
	switch {
	case !codePattern.MatchString(p.Code):
		return nil, errors.New("The language file has no valid language code.")
	case p.Code == english.Code:
		return nil, errors.New("English is built into the program.")
	case strings.TrimSpace(p.Name) == "":
		return nil, errors.New("The language file has no name.")
	case len(p.Texts) == 0:
		return nil, errors.New("The language file has no texts.")
	}
	for key, text := range p.Texts {
		base, known := english.Texts[key]
		if !known || verbs(base) != verbs(text) {
			delete(p.Texts, key)
			p.Skipped = append(p.Skipped, key)
		}
	}
	slices.Sort(p.Skipped)
	return &p, nil
}

// Load reads a pack from a file.
func Load(path string) (*Pack, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return Parse(data)
}

// Dir returns the folder of the installed packs, inside a settings folder.
func Dir(settings string) string {
	return filepath.Join(settings, "locales")
}

// Installed returns the valid packs of a folder, ordered by code.
func Installed(dir string) []*Pack {
	files, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	var packs []*Pack
	for _, f := range files {
		if p, err := Load(f); err == nil && filepath.Base(f) == p.Code+".json" {
			packs = append(packs, p)
		}
	}
	slices.SortFunc(packs, func(a, b *Pack) int { return strings.Compare(a.Code, b.Code) })
	return packs
}

// Find returns the installed pack of a language code, or nil for English.
func Find(dir, code string) (*Pack, error) {
	if code == "" || code == english.Code {
		return nil, nil
	}
	if !codePattern.MatchString(code) {
		return nil, fmt.Errorf("%q is not a language code.", code)
	}
	p, err := Load(filepath.Join(dir, code+".json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("The language %q is not installed.", code)
	}
	return p, err
}

// Install copies a pack file into the folder of the installed packs, after
// checking it, and returns the pack. An older pack of the same language is
// replaced.
func Install(dir, path string) (*Pack, error) {
	p, err := Load(path)
	if err != nil {
		return nil, err
	}
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	target := filepath.Join(dir, p.Code+".json")
	if err := os.WriteFile(target, append(data, '\n'), 0o644); err != nil {
		return nil, err
	}
	return p, nil
}

// Choose finds the language to use. A code asked for with an option wins over
// the one in the settings, and that one over the language of the system. An
// empty code follows the system. A language that is not installed is an error
// only when it was asked for with an option.
func Choose(dir, option, setting string) (*Pack, error) {
	if option != "" {
		return Find(dir, option)
	}
	code := setting
	if code == "" {
		code = Detect()
	}
	p, err := Find(dir, code)
	if err != nil && setting == "" {
		// The system language has no pack: English is used.
		return nil, nil
	}
	return p, err
}

// Detect returns the language of the system as a code, such as "it", or an
// empty string when it is not known. The variables of the environment are read
// in the order of the system: the first one that is set decides, so that
// LC_ALL=C means no language even if LANG is set.
func Detect() string {
	for _, name := range []string{"LC_ALL", "LC_MESSAGES", "LANGUAGE", "LANG"} {
		value := os.Getenv(name)
		if value == "" {
			continue
		}
		for _, one := range strings.Split(value, ":") {
			if code := normalize(one); code != "" {
				return code
			}
		}
		return ""
	}
	return normalize(systemLanguage())
}

// normalize turns a locale such as "it_IT.UTF-8" into a language code such as
// "it". The region is dropped, because packs are kept by language.
func normalize(locale string) string {
	locale, _, _ = strings.Cut(locale, ".")
	locale, _, _ = strings.Cut(locale, "@")
	locale = strings.ReplaceAll(locale, "_", "-")
	language, _, _ := strings.Cut(locale, "-")
	language = strings.ToLower(language)
	if language == "c" || language == "posix" || !codePattern.MatchString(language) {
		return ""
	}
	return language
}
