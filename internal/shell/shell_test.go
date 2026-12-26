package shell

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// These commands do the same in every shell, or there is one for each.

func waiting() string {
	if runtime.GOOS == "windows" {
		return "ping -n 30 127.0.0.1 >nul"
	}
	return "sleep 30"
}

func TestFilter(t *testing.T) {
	tests := []struct{ name, line, input, want, err string }{
		{"some text", "sort", "b\na\n", "a\nb\n", ""},
		{"no text", "echo hi", "", "hi\n", ""},
		{"one that reads nothing", "echo hi", strings.Repeat("a lot\n", 100_000), "hi\n", ""},
		{"nothing comes out", "exit 0", "a\n", "", ""},
		{"finding nothing is no failure", "exit 1", "a\n", "", ""},
		{"a failure that says why", "echo it broke>&2 && exit 3", "a\n", "", "it broke"},
		{"only a warning", "echo careful>&2 && echo hi", "", "hi\n", ""},
		{"no such command", "no-such-command-anywhere", "", "", "no-such-command-anywhere"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Filter(t.Context(), tt.line, tt.input)
			if got = strings.ReplaceAll(got, "\r\n", "\n"); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
			if (err != nil) != (tt.err != "") || err != nil && !strings.Contains(err.Error(), tt.err) {
				t.Errorf("got the error %v, want %q", err, tt.err)
			}
		})
	}
}

func TestStopFilter(t *testing.T) {
	ctx, stop := context.WithCancel(t.Context())
	time.AfterFunc(100*time.Millisecond, stop)
	start := time.Now()
	if out, err := Filter(ctx, waiting(), "a\n"); out != "" || !errors.Is(err, context.Canceled) {
		t.Errorf("got %q and %v", out, err)
	}
	if took := time.Since(start); took > 10*time.Second {
		t.Errorf("it took %v to stop", took)
	}
}

func TestRun(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "inside"), 0o755); err != nil {
		t.Fatal(err)
	}
	tests := []struct{ name, line, want, err string }{
		{"prints", "echo hi", "hi\n", ""},
		{"prints both ways, and fails", "echo one&& echo two>&2&& exit 3", "one\ntwo\n", "exit status 3"},
		{"in the folder", "cd inside&& echo there", "there\n", ""},
		{"nothing to read", "sort", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Run(t.Context(), dir, tt.line)
			if got = strings.ReplaceAll(got, "\r\n", "\n"); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
			if (err != nil) != (tt.err != "") || err != nil && err.Error() != tt.err {
				t.Errorf("got the error %v, want %q", err, tt.err)
			}
		})
	}
}

func TestStopRun(t *testing.T) {
	ctx, stop := context.WithCancel(t.Context())
	time.AfterFunc(100*time.Millisecond, stop)
	start := time.Now()
	if _, err := Run(ctx, ".", waiting()); err == nil {
		t.Error("it wasn't stopped")
	}
	if took := time.Since(start); took > 10*time.Second {
		t.Errorf("it took %v to stop", took)
	}
}

// A command that never stops printing doesn't take all the memory there is.
func TestEnd(t *testing.T) {
	line := strings.Repeat("x", 99)
	var e end
	for i := range 3 * maxOutput / 100 {
		if n, err := fmt.Fprintf(&e, "%s%d\n", line, i%10); n != 101 || err != nil {
			t.Fatal(n, err)
		}
	}
	s := e.String()
	if len(s) > 2*maxOutput || len(s) < maxOutput {
		t.Errorf("%d bytes are left", len(s))
	}
	for l := range strings.Lines(s) {
		if len(l) != 101 {
			t.Fatalf("a line is cut to %q", l)
		}
	}
}

func TestNoShell(t *testing.T) {
	for _, name := range []string{"SHELL", "COMSPEC"} {
		t.Setenv(name, filepath.Join(t.TempDir(), "nothing"))
	}
	if _, err := Filter(t.Context(), "echo hi", ""); err == nil {
		t.Error("it ran without a shell")
	}
}

// at makes files stand in for the terminal: one with what is typed, and one for
// what is shown.
func at(t *testing.T, typed string) (shown func() string) {
	t.Helper()
	wasKeyboard, wasScreen := keyboard, screen
	t.Cleanup(func() { keyboard, screen = wasKeyboard, wasScreen })
	dir := t.TempDir()
	keyboard, screen = filepath.Join(dir, "in"), filepath.Join(dir, "out")
	for path, s := range map[string]string{keyboard: typed, screen: ""} {
		if err := os.WriteFile(path, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return func() string {
		data, err := os.ReadFile(screen)
		if err != nil {
			t.Fatal(err)
		}
		return strings.ReplaceAll(string(data), "\r\n", "\n")
	}
}

func TestVisit(t *testing.T) {
	const back = "\nPress Enter to go back to goedit "
	input := "b\na\n"
	tests := []struct {
		name, line  string
		input       *string
		note, typed string
		want, err   string
	}{
		{"prints", "echo hi", nil, "", "\n", ":!echo hi\nhi\n" + back, ""},
		{"fails", "exit 3", nil, "", "\n", ":!exit 3\n\n(exit status 3)" + back, "exit status 3"},
		{"with a note", "echo hi", nil, "f isn't saved", "x\n", ":!echo hi\n(f isn't saved)\nhi\n" + back, ""},
		{"reads what it is given", "sort", &input, "", "\n", ":!sort\na\nb\n" + back, ""},
		{"nobody is there", "echo hi", nil, "", "", ":!echo hi\nhi\n" + back, ""},
		{"a name that would do something to the terminal", "echo \x1b", nil, "\x1b[2J", "\n", ":!echo ?\n(?[2J)\n\x1b\n" + back, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			shown := at(t, tt.typed)
			err := Visit(tt.line, tt.input, tt.note)
			if got := shown(); got != tt.want {
				t.Errorf("it showed\n%q\nwant\n%q", got, tt.want)
			}
			if (err != nil) != (tt.err != "") || err != nil && err.Error() != tt.err {
				t.Errorf("got the error %v, want %q", err, tt.err)
			}
		})
	}
}

func TestNoTerminal(t *testing.T) {
	for _, gone := range []*string{&keyboard, &screen} {
		at(t, "\n")
		*gone = filepath.Join(t.TempDir(), "nothing")
		if err := Visit("echo hi", nil, ""); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("got %v", err)
		}
	}
}

// A program in the current folder only runs for those who ask for that one, as
// what is in there can be anyone's.
func TestOnlyFromPath(t *testing.T) {
	t.Setenv("NoDefaultCurrentDirectoryInExePath", "") // which puts it back afterwards
	t.Chdir(t.TempDir())
	name, program := "sort", "#!/bin/sh\necho not the real one\n"
	if runtime.GOOS == "windows" {
		name, program = "sort.bat", "@echo not the real one\r\n"
	}
	if err := os.WriteFile(name, []byte(program), 0o755); err != nil {
		t.Fatal(err)
	}
	OnlyFromPath()
	tests := []struct{ line, want string }{
		{"sort", "a\nb\n"},
		{Here + "sort", "not the real one\n"},
	}
	for _, tt := range tests {
		got, err := Filter(t.Context(), tt.line, "b\na\n")
		if got = strings.ReplaceAll(got, "\r\n", "\n"); err != nil || got != tt.want {
			t.Errorf("%s gave %q (%v), want %q", tt.line, got, err, tt.want)
		}
	}
}
