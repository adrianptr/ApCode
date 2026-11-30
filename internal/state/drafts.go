package state

import (
	"cmp"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/aptecstudio/apcode/internal/textfile"
)

// Draft is a copy of unsaved changes, kept to survive a sudden end of the
// program.
type Draft struct {
	Path   string          `json:"path"` // The absolute path of the file.
	Text   string          `json:"text"`
	Format textfile.Format `json:"format"`
	// Base is the sum of the content of the file that was being changed.
	Base []byte    `json:"base"`
	Time time.Time `json:"time"`
}

func (s Store) draftDir() string {
	return filepath.Join(s.Dir, "drafts")
}

func (s Store) draftPath(file string) string {
	sum := sha256.Sum256([]byte(file))
	return filepath.Join(s.draftDir(), fmt.Sprintf("%x.json", sum[:12]))
}

// SaveDraft stores a draft, replacing the one of the same file. Drafts can
// only be read by the user, because they hold the content of files.
func (s Store) SaveDraft(d Draft) error {
	if err := os.MkdirAll(s.draftDir(), 0o700); err != nil {
		return err
	}
	// The temporary file used by save is private, and so is the result.
	return save(s.draftPath(d.Path), d)
}

// RemoveDraft deletes the draft of a file, if there is one.
func (s Store) RemoveDraft(file string) error {
	err := os.Remove(s.draftPath(file))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

// Drafts returns the drafts of the files under root, sorted by path. Drafts
// that cannot be read are reported and left on the disk.
func (s Store) Drafts(root string) ([]Draft, error) {
	entries, err := os.ReadDir(s.draftDir())
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	var list []Draft
	var problems []error
	for _, e := range entries {
		if filepath.Ext(e.Name()) != ".json" {
			continue
		}
		var d Draft
		if err := load(filepath.Join(s.draftDir(), e.Name()), &d); err != nil {
			problems = append(problems, err)
			continue
		}
		if rel, err := filepath.Rel(root, d.Path); err == nil && filepath.IsLocal(rel) {
			list = append(list, d)
		}
	}
	slices.SortFunc(list, func(a, b Draft) int { return cmp.Compare(a.Path, b.Path) })
	return list, errors.Join(problems...)
}
