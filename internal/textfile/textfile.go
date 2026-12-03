// Package textfile reads and writes text files, keeping their encoding and
// line endings.
package textfile

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/aptecstudio/apcode/internal/i18n"
)

// MaxSize is the largest file that can be edited.
const MaxSize = 64 << 20

// Encoding is the character encoding of a file.
type Encoding int

// The encodings. Latin1 is used for files that are not valid UTF-8.
const (
	UTF8 Encoding = iota
	UTF8BOM
	UTF16LE
	UTF16BE
	Latin1
)

var encodingNames = [...]string{"utf-8", "utf-8 bom", "utf-16le", "utf-16be", "latin-1"}

// String returns the name of the encoding.
func (e Encoding) String() string {
	return encodingNames[e]
}

// Format is how a text is stored in a file.
type Format struct {
	Encoding Encoding
	CRLF     bool // Whether every line ends with "\r\n".
}

// EOL returns the name of the line ending.
func (f Format) EOL() string {
	if f.CRLF {
		return "crlf"
	}
	return "lf"
}

// Stamp identifies a content of a file on the disk. It is made of two checksums
// that processors compute very fast, and the length: it tells whether a file
// changed, which is what it is for, and a large file is not slowed down by it.
type Stamp struct {
	Sum [stampSize]byte
}

const stampSize = 32

var castagnoli = crc32.MakeTable(crc32.Castagnoli)

// stampOf makes the stamp of a content.
func stampOf(data []byte) Stamp {
	var s Stamp
	binary.BigEndian.PutUint32(s.Sum[0:], crc32.Checksum(data, castagnoli))
	binary.BigEndian.PutUint32(s.Sum[4:], crc32.ChecksumIEEE(data))
	binary.BigEndian.PutUint64(s.Sum[8:], uint64(len(data)))
	return s
}

// The reasons why a file cannot be edited.
var (
	ErrNotRegular = i18n.Err("textfile.not_regular")
	ErrTooLarge   = i18n.Err("textfile.too_large")
	ErrBinary     = i18n.Err("textfile.binary")
)

var (
	bomUTF8    = []byte{0xEF, 0xBB, 0xBF}
	bomUTF16LE = []byte{0xFF, 0xFE}
	bomUTF16BE = []byte{0xFE, 0xFF}
)

// readRaw returns the bytes of a regular file. Other kinds of file are not
// opened, because opening a pipe or a device could block the program.
func readRaw(path string) ([]byte, error) {
	info, err := os.Stat(path)
	switch {
	case err != nil:
		return nil, err
	case !info.Mode().IsRegular():
		return nil, ErrNotRegular
	case info.Size() > MaxSize:
		return nil, ErrTooLarge
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, MaxSize+1))
	if err == nil && len(data) > MaxSize {
		err = ErrTooLarge
	}
	return data, err
}

// Read loads a file. The text returned is UTF-8 with lines ending in "\n".
func Read(path string) (string, Format, Stamp, error) {
	data, err := readRaw(path)
	if err != nil {
		return "", Format{}, Stamp{}, err
	}
	text, format, err := Decode(data)
	return text, format, stampOf(data), err
}

// Current returns the stamp of the file as it is now.
func Current(path string) (Stamp, error) {
	data, err := readRaw(path)
	if err != nil {
		return Stamp{}, err
	}
	return stampOf(data), nil
}

// Decode recognizes the encoding and the line endings of data.
func Decode(data []byte) (string, Format, error) {
	var f Format
	var text string

	switch {
	case bytes.HasPrefix(data, bomUTF16LE), bytes.HasPrefix(data, bomUTF16BE):
		f.Encoding = UTF16LE
		var order binary.ByteOrder = binary.LittleEndian
		if data[0] == 0xFE {
			f.Encoding, order = UTF16BE, binary.BigEndian
		}
		data = data[2:]
		if len(data)%2 != 0 {
			return "", f, ErrBinary
		}
		units := make([]uint16, len(data)/2)
		for i := range units {
			units[i] = order.Uint16(data[2*i:])
		}
		text = string(utf16.Decode(units))
		// An unpaired surrogate would be lost when saving.
		if !equalUnits(utf16.Encode([]rune(text)), units) {
			return "", f, ErrBinary
		}
	case bytes.IndexByte(data, 0) >= 0:
		return "", f, ErrBinary
	case bytes.HasPrefix(data, bomUTF8) && utf8.Valid(data[3:]):
		f.Encoding, text = UTF8BOM, string(data[3:])
	case utf8.Valid(data):
		text = string(data)
	default:
		f.Encoding = Latin1
		runes := make([]rune, len(data))
		for i, c := range data {
			runes[i] = rune(c)
		}
		text = string(runes)
	}

	// The endings are converted only when all of them are the same, so that a
	// file with mixed endings is saved as it was.
	if n := strings.Count(text, "\n"); n > 0 && strings.Count(text, "\r\n") == n {
		f.CRLF = true
		text = strings.ReplaceAll(text, "\r\n", "\n")
	}
	return text, f, nil
}

func equalUnits(a, b []uint16) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// Encode returns the bytes that store text in the given format.
func Encode(text string, f Format) ([]byte, error) {
	if f.CRLF {
		text = strings.ReplaceAll(text, "\n", "\r\n")
	}
	switch f.Encoding {
	case UTF8BOM:
		return append(bytes.Clone(bomUTF8), text...), nil
	case UTF16LE, UTF16BE:
		var order binary.AppendByteOrder = binary.LittleEndian
		out := bytes.Clone(bomUTF16LE)
		if f.Encoding == UTF16BE {
			order, out = binary.BigEndian, bytes.Clone(bomUTF16BE)
		}
		for _, u := range utf16.Encode([]rune(text)) {
			out = order.AppendUint16(out, u)
		}
		return out, nil
	case Latin1:
		out := make([]byte, 0, len(text))
		for _, r := range text {
			if r > 0xFF {
				return nil, errors.New(i18n.T("textfile.latin1", r))
			}
			out = append(out, byte(r))
		}
		return out, nil
	}
	return []byte(text), nil
}

// Write saves text in a file, replacing it in one step. A link is followed,
// and the permissions of an existing file are kept.
func Write(path, text string, f Format) (stamp Stamp, err error) {
	data, err := Encode(text, f)
	if err != nil {
		return stamp, err
	}

	perm := fs.FileMode(0o644)
	switch resolved, err := filepath.EvalSymlinks(path); {
	case err == nil:
		path = resolved
		info, err := os.Stat(path)
		if err != nil {
			return stamp, err
		}
		if !info.Mode().IsRegular() {
			return stamp, ErrNotRegular
		}
		perm = info.Mode().Perm()
		// Replacing a file would get around a missing write permission.
		if perm&0o200 == 0 {
			return stamp, &fs.PathError{Op: "write", Path: path, Err: fs.ErrPermission}
		}
	case !errors.Is(err, fs.ErrNotExist):
		return stamp, err
	}

	tmp, err := os.CreateTemp(filepath.Dir(path), ".apcode-save-*")
	if err != nil {
		return stamp, err
	}
	defer func() {
		if err != nil {
			tmp.Close()
			os.Remove(tmp.Name())
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		return stamp, err
	}
	// Some file systems do not support permissions: that is not an error.
	tmp.Chmod(perm)
	if err := tmp.Sync(); err != nil {
		return stamp, err
	}
	if err := tmp.Close(); err != nil {
		return stamp, err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return stamp, err
	}
	return stampOf(data), nil
}
