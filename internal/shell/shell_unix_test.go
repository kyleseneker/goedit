//go:build unix

package shell

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Whatever a file is called, the shell gets just that.
func TestQuote(t *testing.T) {
	tests := []struct{ name, want string }{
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
	}
	for _, tt := range tests {
		got := Quote(tt.name)
		if got != tt.want {
			t.Errorf("%q became %s, want %s", tt.name, got, tt.want)
		}
		out, err := Filter(t.Context(), "printf %s "+got, "")
		if err != nil || strings.TrimPrefix(out, "./") != tt.name {
			t.Errorf("the shell takes %s for %q (%v)", got, out, err)
		}
	}
}

// Stopping a command stops what it has started as well.
func TestStopAll(t *testing.T) {
	alive := filepath.Join(t.TempDir(), "alive")
	ctx, stop := context.WithCancel(t.Context())
	time.AfterFunc(200*time.Millisecond, stop)
	if _, err := Filter(ctx, "(sleep 1; touch "+Quote(alive)+") & wait", ""); !errors.Is(err, context.Canceled) {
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
