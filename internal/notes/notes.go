// Package notes reads and writes the notes of a project, which the user and the
// agents share. A cloned repository could make the folder or the file a link to
// somewhere else, so links are refused.
package notes

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/adrianptr/apcode/internal/textfile"
)

// Max is the largest text of notes, in bytes.
const Max = 20 << 10

var errNotPlain = errors.New("the notes are not a plain file inside the folder .apcode")

// path returns the file of the notes of a project, after checking that neither
// it nor its folder is a link. With create, the folder is made when missing.
func path(root string, create bool) (string, error) {
	dir := filepath.Join(root, ".apcode")
	info, err := os.Lstat(dir)
	if errors.Is(err, fs.ErrNotExist) && create {
		if err := os.Mkdir(dir, 0o755); err != nil {
			return "", err
		}
		info, err = os.Lstat(dir)
	}
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", errNotPlain
	}
	file := filepath.Join(dir, "context.md")
	switch info, err := os.Lstat(file); {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return "", err
	case !info.Mode().IsRegular():
		return "", errNotPlain
	}
	return file, nil
}

// Read returns the notes of a project, cut at Max. It is empty when there are
// none.
func Read(root string) (string, error) {
	file, err := path(root, false)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	text, _, _, err := textfile.Read(file)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if len(text) > Max {
		n := Max
		for n > 0 && !utf8.RuneStart(text[n]) {
			n--
		}
		text = text[:n]
	}
	return strings.TrimSpace(text), nil
}

// Write replaces the notes of a project.
func Write(root, text string) error {
	if len(text) > Max {
		return errors.New("the notes are too long: at most 20 KiB")
	}
	file, err := path(root, true)
	if err != nil {
		return err
	}
	var format textfile.Format
	switch _, f, _, err := textfile.Read(file); {
	case err == nil:
		format = f
	case !errors.Is(err, fs.ErrNotExist):
		return err
	}
	if text != "" && !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	_, err = textfile.Write(file, text, format)
	return err
}
