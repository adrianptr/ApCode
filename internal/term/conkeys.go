package term

import (
	"unicode/utf16"
	"unicode/utf8"
)

// This file converts the key records of the Windows console. It has no build
// constraint, so that it is tested on every system.

const (
	vkMenu  = 0x12 // The alt key.
	vkSpace = 0x20

	ctrlPressed = 0x0004 | 0x0008 // Right or left control.

	// maxRepeat limits how many times a held key is repeated in one record.
	maxRepeat = 64
)

// keyRecord mirrors the KEY_EVENT_RECORD structure of the Windows console.
type keyRecord struct {
	keyDown         int32
	repeatCount     uint16
	virtualKeyCode  uint16
	virtualScanCode uint16
	char            uint16
	controlKeyState uint32
}

// appendKey appends to dst the UTF-8 bytes produced by a key record. With
// virtual terminal input, special keys arrive as the characters of their
// escape sequences. The high argument holds the first half of a surrogate pair
// between two records.
func appendKey(dst []byte, k keyRecord, high *uint16) []byte {
	r := rune(k.char)
	switch {
	case k.keyDown == 0:
		// A character typed as a numeric code arrives when alt is released.
		if k.virtualKeyCode != vkMenu || r == 0 {
			return dst
		}
	case r == 0:
		if k.virtualKeyCode != vkSpace || k.controlKeyState&ctrlPressed == 0 {
			return dst // A modifier or another key with no character.
		}
	}

	if utf16.IsSurrogate(r) {
		if r < 0xDC00 {
			*high = k.char
			return dst
		}
		r = utf16.DecodeRune(rune(*high), r)
	}
	*high = 0

	for range min(max(int(k.repeatCount), 1), maxRepeat) {
		dst = utf8.AppendRune(dst, r)
	}
	return dst
}
