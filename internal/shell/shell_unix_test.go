//go:build unix

package shell

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Whatever a file is called, the shell gets just that.
func TestQuote(t *testing.T) {
	tests := []struct{ name, want string }{ // csh needs more
		{"a.txt", "a.txt"},
		{"/tmp/a-b_c/d+e,f@g=h.go", "/tmp/a-b_c/d+e,f@g=h.go"},
		{"a b", "'a b'"},
		{"it's", `'it'\''s'`},
		{"$HOME", "'$HOME'"},
		{"a;rm -rf b", "'a;rm -rf b'"},
		{"`x`", "'`x`'"},
		{"*", "'*'"},
		{"~x", "'~x'"},
		{"-n", "./-n"},
		{"- n", "'./- n'"},
		{"é\n", "'é\n'"},
		{"a\ntouch b\n", "'a\ntouch b\n'"},
		{`x\'; touch a; #'`, `'x'\\''\''; touch a; #'\'''`},
		{`\`, `''\\''`},
		{"a!b!!", "'a!b!!'"},
	}
	for _, name := range []string{"sh", "bash", "zsh", "dash", "ksh", "tcsh", "csh", "fish"} {
		path, err := exec.LookPath(name)
		if err != nil {
			continue
		}
		t.Run(name, func(t *testing.T) {
			t.Setenv("SHELL", path)
			for _, tt := range tests {
				got := Quote(tt.name, "x ")
				if got != tt.want && !strings.HasSuffix(name, "csh") {
					t.Errorf("%q became %s, want %s", tt.name, got, tt.want)
				}
				for _, around := range []string{"", "'", `"`} {
					line := "printf %s " + around
					line += Quote(tt.name, line) + around
					out, err := Filter(t.Context(), line, "")
					if err != nil || strings.TrimPrefix(out, "./") != tt.name {
						t.Errorf("it takes %s for %q (%v), want %q", line, out, err, tt.name)
					}
				}
			}
		})
	}
}

func TestLeft(t *testing.T) {
	tests := []struct{ line, want string }{
		{"", ""},
		{"a b", ""},
		{"a 'b", "'"},
		{`a "b`, `"`},
		{`'a' "b"`, ""},
		{`'a"b'`, ""},
		{`"it's`, `"`},
		{`it\'s`, ""},
		{`"a\"`, `"`},
		{`'a\'`, ""},
		{`a\`, ""},
	}
	for _, tt := range tests {
		if got := left(tt.line); got != tt.want {
			t.Errorf("%s leaves %q open, want %q", tt.line, got, tt.want)
		}
	}
}

// Stopping a command stops what it has started as well.
func TestStopAll(t *testing.T) {
	alive := filepath.Join(t.TempDir(), "alive")
	ctx, stop := context.WithCancel(t.Context())
	time.AfterFunc(200*time.Millisecond, stop)
	if _, err := Filter(ctx, "(sleep 1; touch "+Quote(alive, "")+") & wait", ""); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	time.Sleep(1200 * time.Millisecond)
	if _, err := os.Stat(alive); err == nil {
		t.Error("what it had started went on")
	}
}

// Ctrl-C is for the command that has the terminal, and goedit carries on.
func TestCtrlC(t *testing.T) {
	shown := at(t, "\n")
	if err := Visit("kill -INT $PPID; kill -QUIT $PPID; echo hi", nil, ""); err != nil {
		t.Error(err)
	}
	if !strings.Contains(shown(), "\nhi\n") {
		t.Errorf("it showed %q", shown())
	}
}
