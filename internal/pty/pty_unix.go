//go:build linux || darwin

package pty

import (
	"errors"
	"os"
	"os/exec"
	"sync"
	"syscall"

	"golang.org/x/sys/unix"
)

// DefaultShell returns the shell of the user, or /bin/sh.
func DefaultShell() string {
	if shell := os.Getenv("SHELL"); shell != "" {
		return shell
	}
	return "/bin/sh"
}

// unixProcess is a program on the slave side of a pseudo terminal.
type unixProcess struct {
	master *os.File
	cmd    *exec.Cmd

	once sync.Once
}

// Start runs a program in a new pseudo terminal.
func Start(o Options) (Process, error) {
	master, err := os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		return nil, err
	}
	name, err := prepareMaster(master)
	if err != nil {
		master.Close()
		return nil, err
	}
	p := &unixProcess{master: master}
	if err := p.Resize(o.Cols, o.Rows); err != nil {
		master.Close()
		return nil, err
	}
	slave, err := os.OpenFile(name, os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		master.Close()
		return nil, err
	}
	defer slave.Close()

	cmd := exec.Command(o.Command, o.Args...)
	cmd.Dir, cmd.Env = o.Dir, Environment(o.Env)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = slave, slave, slave
	// The program has its own session, with the terminal as its own.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
	if err := cmd.Start(); err != nil {
		master.Close()
		return nil, err
	}
	p.cmd = cmd
	return p, nil
}

// Read returns what the program wrote. Linux reports the end of the program
// with an error, which is turned into the end of the file.
func (p *unixProcess) Read(b []byte) (int, error) {
	n, err := p.master.Read(b)
	if errors.Is(err, syscall.EIO) {
		err = errEOF
	}
	return n, err
}

func (p *unixProcess) Write(b []byte) (int, error) {
	return p.master.Write(b)
}

// Resize sets the size of the terminal, and the program is told with a signal.
func (p *unixProcess) Resize(cols, rows int) error {
	conn, err := p.master.SyscallConn()
	if err != nil {
		return err
	}
	var result error
	err = conn.Control(func(fd uintptr) {
		result = unix.IoctlSetWinsize(int(fd), unix.TIOCSWINSZ, &unix.Winsize{
			Row: uint16(max(rows, 1)), Col: uint16(max(cols, 1)),
		})
	})
	return errors.Join(err, result)
}

func (p *unixProcess) Wait() (int, error) {
	err := p.cmd.Wait()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode(), nil
	}
	return p.cmd.ProcessState.ExitCode(), err
}

// Close hangs up on the program and its group, and frees the terminal.
func (p *unixProcess) Close() error {
	var err error
	p.once.Do(func() {
		if p.cmd != nil && p.cmd.Process != nil {
			// The program leads its own group, which has what it started.
			_ = syscall.Kill(-p.cmd.Process.Pid, syscall.SIGHUP)
			_ = syscall.Kill(-p.cmd.Process.Pid, syscall.SIGCONT)
		}
		err = p.master.Close()
	})
	return err
}
