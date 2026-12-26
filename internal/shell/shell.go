// Package shell runs the commands that a user types.
package shell

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"time"
	"unicode"
)

// patience is how long a command that was told to stop may take over it.
const patience = 500 * time.Millisecond

// Filter gives a command some text and returns what it makes of it. If it fails
// and says why, that is the error. Ending ctx stops it, along with anything it
// has started.
func Filter(ctx context.Context, line, input string) (string, error) {
	cmd := command(ctx, line)
	apart(cmd)
	cmd.WaitDelay = patience
	var out, why bytes.Buffer
	cmd.Stdin, cmd.Stdout, cmd.Stderr = strings.NewReader(native(input)), &out, &why
	err := cmd.Run()
	var status *exec.ExitError
	switch {
	case ctx.Err() != nil:
		return "", ctx.Err()
	case errors.As(err, &status) && strings.TrimSpace(why.String()) == "":
		// Such as grep, for which finding nothing is a failure.
		return out.String(), nil
	case errors.As(err, &status):
		return "", errors.New(strings.TrimSpace(why.String()))
	case err != nil:
		return "", err
	}
	return out.String(), nil
}

// maxOutput is how much of what a command prints is kept.
const maxOutput = 4 << 20

// Run runs a command in a folder and returns what it printed, or the end of that
// if it is a lot. The error says how it failed, if it did. Ending ctx stops it,
// along with anything it has started.
func Run(ctx context.Context, dir, line string) (string, error) {
	cmd := command(ctx, line)
	apart(cmd)
	cmd.Dir, cmd.WaitDelay = dir, patience
	var out end
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	return out.String(), err
}

// end keeps the last lines of what is written to it.
type end struct{ bytes.Buffer }

func (e *end) Write(p []byte) (int, error) {
	n, err := e.Buffer.Write(p)
	if e.Len() > 2*maxOutput {
		e.Next(e.Len() - maxOutput)
		_, _ = e.ReadBytes('\n') // the rest of a line is of no use
	}
	return n, err
}

// Visit gives a command the terminal, and waits for the user to have seen what it
// did. If there is an input, the command reads that instead of what is typed.
func Visit(line string, input *string, note string) error {
	// It isn't always what goedit itself reads and writes.
	in, err := os.OpenFile(keyboard, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	out, err := os.OpenFile(screen, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	defer func() { _ = out.Close() }()

	// Keys such as Ctrl-C reach everything in the terminal. They are for the
	// command, and not for goedit.
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, fromKeys...)
	defer signal.Stop(signals)

	if note != "" {
		note = "(" + printable(note) + ")\n"
	}
	_, _ = fmt.Fprintf(out, ":!%s\n%s", printable(line), note)
	cmd := command(context.Background(), line)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = in, out, out
	if input != nil {
		cmd.Stdin = strings.NewReader(native(*input))
	}
	if err = cmd.Run(); err != nil {
		_, _ = fmt.Fprintf(out, "\n(%v)", err)
	}
	_, _ = fmt.Fprint(out, "\nPress Enter to go back to goedit ")
	for b := make([]byte, 1); b[0] != '\n' && b[0] != '\r'; {
		if n, readErr := in.Read(b); n == 0 || readErr != nil {
			break
		}
	}
	return err
}

// printable leaves out what would have an effect on the terminal, as the name
// of a file can hold anything.
func printable(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return '?'
	}, s)
}
