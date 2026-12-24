package clipboard

import (
	"errors"
	"os"
	"runtime"
	"strings"
	"testing"
)

func TestCandidates(t *testing.T) {
	tests := []struct {
		name, goos string
		env        map[string]string
		want       string // the reading tools, in order of preference
	}{
		{"macOS", "darwin", nil, "pbpaste"},
		{"Windows", "windows", nil, "powershell.exe"},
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
	if runtime.GOOS == "windows" {
		t.Skip("needs a Unix shell")
	}
	path := t.TempDir() + "/clip"
	c := &Clipboard{tool{
		read:  []string{"cat", path},
		write: []string{"sh", "-c", `cat > "$0"`, path},
	}}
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
