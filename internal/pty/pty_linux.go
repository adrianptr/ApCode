//go:build linux

package pty

import (
	"os"
	"strconv"

	"golang.org/x/sys/unix"
)

// prepareMaster unlocks the master side, and returns the name of the slave.
func prepareMaster(master *os.File) (string, error) {
	conn, err := master.SyscallConn()
	if err != nil {
		return "", err
	}
	var number int
	var result error
	if err := conn.Control(func(fd uintptr) {
		if result = unix.IoctlSetPointerInt(int(fd), unix.TIOCSPTLCK, 0); result != nil {
			return
		}
		number, result = unix.IoctlGetInt(int(fd), unix.TIOCGPTN)
	}); err != nil {
		return "", err
	}
	if result != nil {
		return "", result
	}
	return "/dev/pts/" + strconv.Itoa(number), nil
}
