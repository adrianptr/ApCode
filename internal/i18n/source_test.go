package i18n

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"
)

// source reads the texts that the program asks for: the keys given to T and
// Err, and the words that are translated as hints. It needs the whole
// repository, so it reads the Go files from the root of the module.
func source(t *testing.T) (keys, hints map[string][]string) {
	t.Helper()
	keys, hints = make(map[string][]string), make(map[string][]string)
	fset := token.NewFileSet()
	str := func(e ast.Expr) (string, bool) {
		lit, ok := e.(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			return "", false
		}
		s, err := strconv.Unquote(lit.Value)
		return s, err == nil
	}
	// isHint reports whether a composite literal is of the type Hint.
	isHint := func(typ ast.Expr) bool {
		switch typ := typ.(type) {
		case *ast.Ident:
			return typ.Name == "Hint"
		case *ast.SelectorExpr:
			return typ.Sel.Name == "Hint"
		}
		return false
	}
	addHint := func(pos token.Pos, e ast.Expr) {
		if text, ok := str(e); ok {
			hints[text] = append(hints[text], fset.Position(pos).String())
		}
	}
	hintLiteral := func(lit *ast.CompositeLit) {
		for i, el := range lit.Elts {
			switch el := el.(type) {
			case *ast.KeyValueExpr:
				if name, ok := el.Key.(*ast.Ident); ok && name.Name == "Text" {
					addHint(el.Pos(), el.Value)
				}
			default:
				if i == 1 {
					addHint(el.Pos(), el)
				}
			}
		}
	}

	root := filepath.Join("..", "..")
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		// This package defines the functions. The tools and the demonstration
		// programs are not part of the interface.
		slash := filepath.ToSlash(path)
		for _, skip := range []string{"/i18n/", "/cmd/devtool/", "/cmd/uidemo/", "/cmd/termdemo/"} {
			if strings.Contains(slash, skip) {
				return nil
			}
		}
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		ast.Inspect(file, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.CallExpr:
				sel, ok := n.Fun.(*ast.SelectorExpr)
				if !ok || len(n.Args) == 0 {
					break
				}
				if pkg, ok := sel.X.(*ast.Ident); ok && pkg.Name == "i18n" && (sel.Sel.Name == "T" || sel.Sel.Name == "Err") {
					if key, ok := str(n.Args[0]); ok {
						keys[key] = append(keys[key], fset.Position(n.Pos()).String())
					} else {
						t.Errorf("%s: the key is not a literal", fset.Position(n.Pos()))
					}
				}
				// The titles of the commands are shown as hints.
				if (sel.Sel.Name == "Bind" || sel.Sel.Name == "Add") && len(n.Args) >= 2 {
					if _, isKeys := sel.X.(*ast.SelectorExpr); isKeys || sel.Sel.Name == "Bind" {
						addHint(n.Pos(), n.Args[1])
					}
				}
			case *ast.CompositeLit:
				if isHint(n.Type) {
					hintLiteral(n)
				}
				if arr, ok := n.Type.(*ast.ArrayType); ok && isHint(arr.Elt) {
					for _, el := range n.Elts {
						if lit, ok := el.(*ast.CompositeLit); ok && lit.Type == nil {
							hintLiteral(lit)
						}
					}
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return keys, hints
}

// TestEnglishTexts checks that the English texts and the code agree: every key
// that the code uses exists, and every text is used.
func TestEnglishTexts(t *testing.T) {
	keys, hints := source(t)
	var problems []string
	for key, where := range keys {
		if _, ok := english.Texts[key]; !ok {
			problems = append(problems, "missing text for "+key+" at "+where[0])
		}
	}
	for word, where := range hints {
		if _, ok := english.Texts["hint."+word]; !ok {
			problems = append(problems, "missing hint text for "+word+" at "+where[0])
		}
	}
	for key := range english.Texts {
		if word, isHint := strings.CutPrefix(key, "hint."); isHint {
			if _, used := hints[word]; !used {
				problems = append(problems, "unused hint text "+key)
			}
		} else if _, used := keys[key]; !used {
			problems = append(problems, "unused text "+key)
		}
	}
	sort.Strings(problems)
	for _, p := range problems {
		t.Error(p)
	}
}

func TestKeyNames(t *testing.T) {
	for key, text := range english.Texts {
		// The text of a hint is its key, as the English word is written.
		name := strings.TrimPrefix(key, "hint.")
		if key != strings.ToLower(key) || strings.ContainsAny(name, "- ") && name == key {
			t.Errorf("%q: keys are in lower case, with dots and underscores", key)
		}
		if strings.TrimSpace(text) == "" {
			t.Errorf("%q has no text", key)
		}
	}
	if len(english.Texts) == 0 {
		t.Error("no texts")
	}
}

// TestItalianPack checks that the pack in the repository has every text of the
// program, and takes the same values as the English ones.
func TestItalianPack(t *testing.T) {
	pack, err := Load(filepath.Join("..", "..", "locales", "it.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(pack.Skipped) > 0 {
		t.Errorf("texts that do not fit the program: %v", pack.Skipped)
	}
	for key := range english.Texts {
		if _, ok := pack.Texts[key]; !ok {
			t.Errorf("missing text for %s", key)
		}
	}
	for key, text := range pack.Texts {
		// Sentence case: a text never starts in lower case, except a hint and
		// the status of the bar, which are lower case in every language.
		first, _ := utf8.DecodeRuneInString(text)
		lowerOK := strings.HasPrefix(key, "hint.") || strings.HasPrefix(key, "status.") ||
			strings.HasPrefix(key, "operation.") || strings.HasPrefix(key, "agents.status.") || strings.HasPrefix(key, "terminal.status.") || strings.HasPrefix(key, "term.") ||
			strings.HasPrefix(key, "files.") || key == "tab.deleted" || key == "tree.unreadable" ||
			key == "git.too_large" || key == "git.detached" || key == "commit.template" ||
			strings.HasPrefix(text, "%") || strings.HasPrefix(text, "\n") || strings.HasPrefix(text, "(")
		if unicode.IsLower(first) && !lowerOK {
			t.Errorf("%s starts in lower case: %q", key, text)
		}
		if strings.ToUpper(text) == text && strings.ContainsFunc(text, unicode.IsLetter) && len(text) > 5 {
			t.Errorf("%s is all in capitals: %q", key, text)
		}
	}
	if pack.Code != "it" || pack.Name != "Italiano" {
		t.Errorf("pack %q %q", pack.Code, pack.Name)
	}
}
