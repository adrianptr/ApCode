//go:build darwin

package pty

import (
	"os"
	"unsafe"

	"golang.org/x/sys/unix"
)

// prepareMaster grants and unlocks the master side, and returns the name of
// the slave.
func prepareMaster(master *os.File) (string, error) {
	conn, err := master.SyscallConn()
	if err != nil {
		return "", err
	}
	var name [128]byte
	var result error
	if err := conn.Control(func(fd uintptr) {
		for _, req := range []uintptr{unix.TIOCPTYGRANT, unix.TIOCPTYUNLK} {
			if _, _, errno := unix.Syscall(unix.SYS_IOCTL, fd, req, 0); errno != 0 {
				result = errno
				return
			}
		}
		if _, _, errno := unix.Syscall(unix.SYS_IOCTL, fd, unix.TIOCPTYGNAME, uintptr(unsafe.Pointer(&name[0]))); errno != 0 {
			result = errno
		}
	}); err != nil {
		return "", err
	}
	if result != nil {
		return "", result
	}
	n := 0
	for n < len(name) && name[n] != 0 {
		n++
	}
	return string(name[:n]), nil
}
