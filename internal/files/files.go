// Package files changes the files of a project: create, rename, move and
// delete. No operation ever replaces an existing file.
package files

import (
	"cmp"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/aptecstudio/apcode/internal/i18n"
)

// timeLayout starts the name of every entry of the trash.
const timeLayout = "20060102-150405"

// originFile records, inside a trash entry, where the content came from.
const originFile = "origin.txt"

// CreateFile makes an empty file.
func CreateFile(path string) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o666)
	if err != nil {
		return err
	}
	return f.Close()
}

// CreateDir makes a directory.
func CreateDir(path string) error {
	return os.Mkdir(path, 0o777)
}

// Move renames a file or a directory.
func Move(from, to string) error {
	if inside(from, to) {
		return errors.New(i18n.T("files.move_into_itself"))
	}
	source, err := os.Lstat(from)
	if err != nil {
		return err
	}
	// The same file is accepted, for a change of case on file systems that
	// ignore it.
	if target, err := os.Lstat(to); err == nil && !os.SameFile(source, target) {
		return errors.New(i18n.T("files.exists", filepath.Base(to)))
	}
	return os.Rename(from, to)
}

// Delete removes a file or a directory with its content, for ever. Symbolic
// links are removed, never followed.
func Delete(path string) error {
	if _, err := os.Lstat(path); err != nil {
		return err
	}
	return os.RemoveAll(path)
}

// Trash moves a file or a directory into a new entry of the trash directory,
// and returns where it went. The trash may be on another file system.
func Trash(path, trash string, now time.Time) (string, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	if _, err := os.Lstat(path); err != nil {
		return "", err
	}
	if inside(path, trash) {
		return "", errors.New(i18n.T("files.trash_inside"))
	}
	if err := os.MkdirAll(trash, 0o700); err != nil {
		return "", err
	}
	entry, err := os.MkdirTemp(trash, now.Format(timeLayout)+"-")
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(entry, originFile), []byte(path+"\n"), 0o600); err != nil {
		return "", errors.Join(err, os.RemoveAll(entry))
	}

	name := filepath.Base(path)
	if name == originFile {
		name += ".deleted"
	}
	target := filepath.Join(entry, name)
	if err = relocate(path, target); err != nil {
		// The entry is kept when it may hold the only copy of something.
		if _, statErr := os.Lstat(path); statErr == nil {
			err = errors.Join(err, os.RemoveAll(entry))
		}
		return "", err
	}
	return target, nil
}

// relocate moves a tree, also to another file system.
func relocate(from, to string) error {
	err := os.Rename(from, to)
	var link *os.LinkError
	if errors.As(err, &link) && isCrossDevice(link.Err) {
		return copyAndRemove(from, to)
	}
	return err
}

// Trashed is an entry of the trash.
type Trashed struct {
	Entry   string // The folder of the entry in the trash.
	Content string // What was deleted, inside the entry.
	Origin  string // The path that it had.
	Time    time.Time
}

// List returns the entries of the trash, the latest first. Folders that are
// not entries are ignored.
func List(trash string) ([]Trashed, error) {
	folders, err := os.ReadDir(trash)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	var list []Trashed
	for _, folder := range folders {
		entry := filepath.Join(trash, folder.Name())
		origin, err := os.ReadFile(filepath.Join(entry, originFile))
		if err != nil {
			continue
		}
		content, err := os.ReadDir(entry)
		if err != nil {
			continue
		}
		t := Trashed{Entry: entry, Origin: strings.TrimSuffix(string(origin), "\n")}
		for _, e := range content {
			if e.Name() != originFile {
				t.Content = filepath.Join(entry, e.Name())
			}
		}
		if t.Content == "" || !filepath.IsAbs(t.Origin) {
			continue
		}
		// The name of the folder starts with the time of the deletion.
		if name := folder.Name(); len(name) > len(timeLayout) {
			t.Time, _ = time.ParseInLocation(timeLayout, name[:len(timeLayout)], time.Local)
		}
		list = append(list, t)
	}
	slices.SortFunc(list, func(a, b Trashed) int {
		return cmp.Or(b.Time.Compare(a.Time), cmp.Compare(a.Origin, b.Origin))
	})
	return list, nil
}

// Restore puts an entry back where it was, creating the folders that are
// missing. Nothing is replaced.
func Restore(t Trashed) error {
	if _, err := os.Lstat(t.Origin); err == nil {
		return errors.New(i18n.T("files.exists", t.Origin))
	}
	if err := os.MkdirAll(filepath.Dir(t.Origin), 0o777); err != nil {
		return err
	}
	if err := relocate(t.Content, t.Origin); err != nil {
		return err
	}
	return os.RemoveAll(t.Entry)
}

// Purge removes an entry of the trash, for ever.
func Purge(t Trashed) error {
	return os.RemoveAll(t.Entry)
}

// inside reports whether path is dir or is contained in it.
func inside(dir, path string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && (rel == "." || filepath.IsLocal(rel))
}

func isCrossDevice(err error) bool {
	// Windows reports ERROR_NOT_SAME_DEVICE, number 17.
	var errno syscall.Errno
	return errors.Is(err, syscall.EXDEV) ||
		errors.As(err, &errno) && errno == 17 && filepath.Separator == '\\'
}

// copyAndRemove copies a tree and removes the original only when every part
// was copied.
func copyAndRemove(from, to string) error {
	if err := copyTree(from, to); err != nil {
		return errors.Join(err, os.RemoveAll(to))
	}
	return os.RemoveAll(from)
}

func copyTree(from, to string) error {
	return filepath.WalkDir(from, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		target := to + strings.TrimPrefix(path, from)
		info, err := d.Info()
		if err != nil {
			return err
		}
		switch mode := info.Mode(); {
		case mode.IsDir():
			// Write access is kept, to be able to fill the directory.
			return os.Mkdir(target, mode.Perm()|0o700)
		case mode&fs.ModeSymlink != 0:
			link, err := os.Readlink(path)
			if err != nil {
				return err
			}
			return os.Symlink(link, target)
		case mode.IsRegular():
			return copyFile(path, target, mode.Perm())
		}
		return errors.New(i18n.T("files.special", path))
	})
}

func copyFile(from, to string, perm fs.FileMode) (err error) {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm|0o200)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, out.Close()) }()
	_, err = io.Copy(out, in)
	return err
}
