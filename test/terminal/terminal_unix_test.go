//go:build darwin || linux

package terminal

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

type unixProcess struct {
	*os.File // our end of the terminal
	cmd      *exec.Cmd
}

// start runs a program in a new terminal.
func start(dir string, env []string, w, h int, program string, args ...string) (process, error) {
	ours, err := os.OpenFile("/dev/ptmx", os.O_RDWR|unix.O_NOCTTY, 0)
	for n := 0; err != nil && n < 20; n++ { // macOS refuses at times if several are asked for at once
		time.Sleep(50 * time.Millisecond)
		ours, err = os.OpenFile("/dev/ptmx", os.O_RDWR|unix.O_NOCTTY, 0)
	}
	if err != nil {
		return nil, err
	}
	p := &unixProcess{ours, exec.Command(program, args...)}
	if err := p.start(dir, env, w, h); err != nil {
		return nil, errors.Join(err, ours.Close())
	}
	return p, nil
}

func (p *unixProcess) start(dir string, env []string, w, h int) error {
	var name string
	if err := p.control(func(fd int) (err error) { name, err = unlock(fd); return err }); err != nil {
		return err
	}
	its, err := os.OpenFile(name, os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		return err
	}
	defer func() { _ = its.Close() }()
	if err := p.resize(w, h); err != nil { // which macOS only takes once both ends are open
		return err
	}
	p.cmd.Dir, p.cmd.Env = dir, env
	p.cmd.Stdin, p.cmd.Stdout, p.cmd.Stderr = its, its, its
	p.cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
	return p.cmd.Start()
}

func (p *unixProcess) control(f func(fd int) error) error {
	c, err := p.SyscallConn()
	if err != nil {
		return err
	}
	var failed error
	err = c.Control(func(fd uintptr) { failed = f(int(fd)) })
	if err != nil {
		return err
	}
	return failed
}

func (p *unixProcess) resize(w, h int) error {
	return p.control(func(fd int) error {
		return unix.IoctlSetWinsize(fd, unix.TIOCSWINSZ, &unix.Winsize{Row: uint16(h), Col: uint16(w)})
	})
}

func (p *unixProcess) kill() error { return p.cmd.Process.Kill() }

func (p *unixProcess) wait() int {
	_ = p.cmd.Wait() // the exit code says it all
	return p.cmd.ProcessState.ExitCode()
}
