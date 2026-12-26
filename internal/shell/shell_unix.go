//go:build unix

package shell

import (
	"cmp"
	"context"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"syscall"
)

func command(ctx context.Context, line string) *exec.Cmd {
	return exec.CommandContext(ctx, cmp.Or(os.Getenv("SHELL"), "/bin/sh"), "-c", line)
}

// apart keeps a command and what it starts together, so that all of it can be
// stopped.
func apart(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
}

// native gives text the line breaks that commands expect here.
func native(text string) string { return text }

// fromKeys are the signals that keys send.
var fromKeys = []os.Signal{syscall.SIGINT, syscall.SIGQUIT}

// Where the terminal is, for reading and for writing.
var keyboard, screen = "/dev/tty", "/dev/tty"

var plain = regexp.MustCompile(`^[\w@+=:,./-]+$`)

// Quote returns a file's name in the form that the shell takes for just that,
// whatever is in it.
func Quote(name string) string {
	if strings.HasPrefix(name, "-") {
		name = "./" + name // or else it would be an option
	}
	if plain.MatchString(name) {
		return name
	}
	return "'" + strings.ReplaceAll(name, "'", `'\''`) + "'"
}
