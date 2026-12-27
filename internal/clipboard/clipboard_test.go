//go:build !windows

package clipboard

import (
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

func TestCandidates(t *testing.T) {
	tests := []struct {
		name, goos string
		env        map[string]string
		want       string // the reading tools, in order of preference
	}{
		{"macOS", "darwin", nil, "pbpaste"},
		{"Wayland", "linux", map[string]string{"WAYLAND_DISPLAY": "wayland-0"}, "wl-paste"},
		{"X11", "linux", map[string]string{"DISPLAY": ":0"}, "xclip xsel"},
		{"both", "linux", map[string]string{"DISPLAY": ":0", "WAYLAND_DISPLAY": "wayland-0"}, "wl-paste xclip xsel"},
		{"no display", "linux", nil, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []string
			for _, c := range candidates(tt.goos, func(k string) string { return tt.env[k] }) {
				got = append(got, c.read[0])
			}
			if s := strings.Join(got, " "); s != tt.want {
				t.Errorf("got %q, want %q", s, tt.want)
			}
		})
	}
}

func TestFind(t *testing.T) {
	tools := []tool{
		{[]string{"r1"}, []string{"w1"}},
		{[]string{"r2"}, []string{"w2"}},
	}
	tests := []struct{ name, installed, want string }{
		{"first choice", "r1 w1 r2 w2", "r1"},
		{"half installed", "r1 r2 w2", "r2"},
		{"none", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := find(tools, func(name string) (string, error) {
				if strings.Contains(tt.installed, name) {
					return name, nil
				}
				return "", errors.New("not found")
			})
			got := ""
			if c != nil {
				got = c.tool.read[0]
			}
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
	// Whatever this machine has, asking must be safe.
	New()
}

// Stand-ins are used here so that the tests leave the real clipboard alone.
func TestReadAndWrite(t *testing.T) {
	path := t.TempDir() + "/clip"
	c := &Clipboard{tool{
		read:  []string{"cat", path},
		write: []string{"sh", "-c", `cat > "$0"`, path},
	}, patience}
	if err := c.Write("héllo\n"); err != nil {
		t.Fatal(err)
	}
	if got, err := c.Read(); got != "héllo\n" || err != nil {
		t.Errorf("got %q, %v", got, err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Read(); err == nil || !strings.Contains(err.Error(), "cat failed") {
		t.Errorf("got error %v", err)
	}
	c.tool.write = []string{"false"}
	if err := c.Write("x"); err == nil {
		t.Error("a failing tool should be reported")
	}
}

// A tool may wait for a program that hangs, and the editor waits for the tool.
func TestTooLong(t *testing.T) {
	const limit = 500 * time.Millisecond
	tests := []struct {
		name, script string
		read, write  string // the errors
	}{
		{"it hangs", "exec sleep 20", "sh took too long", "sh took too long"},
		{"what it started hangs", "sleep 20; true", "sh took too long", "sh took too long"},
		{"what it started has the output", "sleep 20 & exit 0", "sh took too long", ""},
		{"it stays around to hand out the text", "cat >/dev/null; sleep 20 </dev/null & exit 0", "sh took too long", ""},
		{"it is slow", "sleep 0.1; echo x", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			command := []string{"sh", "-c", tt.script}
			c := &Clipboard{tool{command, command}, limit}
			said := func(err error) string {
				if err == nil {
					return ""
				}
				return err.Error()
			}
			start := time.Now()
			_, err := c.Read()
			if got := said(err); got != tt.read {
				t.Errorf("reading said %q, want %q", got, tt.read)
			}
			if got := said(c.Write("text")); got != tt.write {
				t.Errorf("writing said %q, want %q", got, tt.write)
			}
			if took := time.Since(start); took > 10*time.Second {
				t.Errorf("it took %v", took)
			}
		})
	}
}
