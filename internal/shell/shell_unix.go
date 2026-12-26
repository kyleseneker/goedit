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
// stopped, and away from the terminal. If it wants to ask for a password there, it
// fails instead of waiting forever.
func apart(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
}

// native gives text the line breaks that commands expect here.
func native(text string) string { return text }

// fromKeys are the signals that keys send.
var fromKeys = []os.Signal{syscall.SIGINT, syscall.SIGQUIT}

// Where the terminal is, for reading and for writing.
var keyboard, screen = "/dev/tty", "/dev/tty"

// Here comes before the name of a program that is in the current folder.
const Here = "./"

var plain = regexp.MustCompile(`^[\w@+=:,./-]+$`)

// Quote returns a file's name in the form that the shell takes for just that,
// whatever is in it. That depends on what comes before it in the line, which may
// have left a quote open.
func Quote(name, before string) string {
	if strings.HasPrefix(name, "-") {
		name = "./" + name // or else it would be an option
	}
	if plain.MatchString(name) {
		return name
	}
	special := []string{"'", `'\''`, `\`, `'\\'`} // in fish, a backslash counts between quotes too
	if strings.HasSuffix(os.Getenv("SHELL"), "csh") {
		special = append(special, "!", `'\!'`, "\n", "\\\n")
	}
	q := left(before)
	return q + "'" + strings.NewReplacer(special...).Replace(name) + "'" + q
}

// left returns the quote that a line leaves open, or "".
func left(line string) string {
	q := ""
	for i := 0; i < len(line); i++ {
		switch c := line[i : i+1]; {
		case c == `\` && q != "'":
			i++
		case c == q:
			q = ""
		case q == "" && (c == "'" || c == `"`):
			q = c
		}
	}
	return q
}

// OnlyFromPath is for Windows, where a program could be in the current folder.
func OnlyFromPath() {}
