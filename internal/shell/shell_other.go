//go:build !unix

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
	cmd := exec.CommandContext(ctx, cmp.Or(os.Getenv("COMSPEC"), "cmd.exe"))
	// It doesn't take quotes the way that Go would write them.
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `cmd.exe /d /s /c "` + line + `"`}
	return cmd
}

// apart does nothing: only the command itself can be stopped here.
func apart(*exec.Cmd) {}

// native gives text the line breaks that commands expect here. Without them, some
// take a short text for UTF-16.
func native(text string) string { return strings.ReplaceAll(text, "\n", "\r\n") }

// fromKeys are the signals that keys send.
var fromKeys = []os.Signal{os.Interrupt}

// Where the terminal is, for reading and for writing.
var keyboard, screen = "CONIN$", "CONOUT$"

// Here comes before the name of a program that is in the current folder.
const Here = `.\`

var plain = regexp.MustCompile(`^[\w@+:./\\-]+$`)

// Quote returns a file's name in the form that the shell takes for just that. It
// can't have a quote in it here, but what comes before it in the line may have
// left one open. There is always a way to do that, so it never returns false.
func Quote(name, before string) (string, bool) {
	name = strings.ReplaceAll(name, "/", `\`) // or else some commands take it for options
	if strings.HasPrefix(name, "-") {
		name = `.\` + name
	}
	if plain.MatchString(name) || strings.Count(before, `"`)%2 == 1 {
		return name, true
	}
	return `"` + name + `"`, true
}

// OnlyFromPath has every program that goedit starts, and what those start, looked
// up in the PATH. Otherwise the shell here looks in the current folder first, and
// what is in there can be anyone's.
func OnlyFromPath() { _ = os.Setenv("NoDefaultCurrentDirectoryInExePath", "1") }
