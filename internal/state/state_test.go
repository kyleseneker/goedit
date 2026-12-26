package state

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// store returns a store that copies files from anywhere, as the ones in tests
// are in a temporary folder.
func store(t *testing.T, dir string) *Store {
	t.Helper()
	s := New(dir)
	s.temps = nil
	t.Cleanup(s.Leave) // Windows won't delete a file that is open
	return s
}

func keep(t *testing.T, s *Store, id int, path, text string) {
	t.Helper()
	if err := s.Write(id, path, []byte(text)); err != nil {
		t.Fatal(err)
	}
}

func mkdir(t *testing.T, path ...string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(path...), 0o700); err != nil {
		t.Fatal(err)
	}
}

// names returns the ends of the names in a folder, after the last "-" or ".".
func names(t *testing.T, dir string) string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	var all []string
	for _, e := range entries {
		all = append(all, e.Name()[strings.LastIndexAny(e.Name(), "-.")+1:])
	}
	slices.Sort(all)
	return strings.Join(all, " ")
}

func TestPrivate(t *testing.T) {
	if os.PathSeparator != '/' {
		t.Skip("Windows has other ways")
	}
	dir := filepath.Join(t.TempDir(), "goedit")
	s := store(t, dir)
	keep(t, s, 1, "/f", "a")
	if err := s.Remember(Memory{Files: []Place{{Path: "/f"}}}); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]os.FileMode{dir: 0o700, s.copies(): 0o700, s.kept[1]: 0o600, s.lock.Name(): 0o600, s.memory(): 0o600} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if got := info.Mode().Perm(); got != want {
			t.Errorf("%s has mode %o, want %o", path, got, want)
		}
	}
}

// Marks in temporary files are forgotten, but not that one was taken away.
func TestTemporaryMarks(t *testing.T) {
	s := store(t, t.TempDir())
	s.temps = []string{filepath.FromSlash("/tmp")}
	before := Memory{Marks: map[string]Place{"A": {Path: "/a"}, "B": {Path: "/b"}}}
	now := Memory{Marks: map[string]Place{"A": {Path: filepath.FromSlash("/tmp/a")}, "B": {}}}
	for _, m := range []Memory{before, now} {
		if err := s.Remember(m); err != nil {
			t.Fatal(err)
		}
	}
	if got := s.Recall().Marks; len(got) != 1 || got["A"].Path != "/a" || len(now.Marks) != 2 {
		t.Errorf("got %v", got)
	}
}

func TestTemporary(t *testing.T) {
	s := &Store{temps: []string{filepath.FromSlash("/tmp"), filepath.FromSlash("/run/me")}}
	tests := []struct {
		path string
		want bool
	}{
		{"/tmp/f", true},
		{"/tmp/sub/f", true},
		{"/tmp", true},
		{"/tmp2/f", false},
		{"/run/me/f", true},
		{"/run/f", false},
		{"/home/tmp/f", false},
	}
	for _, tt := range tests {
		if got := s.temporary(filepath.FromSlash(tt.path)); got != tt.want {
			t.Errorf("temporary(%q) = %v, want %v", tt.path, got, tt.want)
		}
	}
}

func TestTemps(t *testing.T) {
	shared, own := t.TempDir(), t.TempDir()
	for _, v := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(v, shared)
	}
	t.Setenv("XDG_RUNTIME_DIR", own)
	dir := filepath.Join(t.TempDir(), "goedit")
	s := New(dir)
	for _, temp := range []string{shared, own} {
		real, err := filepath.EvalSymlinks(temp)
		if err != nil {
			t.Fatal(err)
		}
		keep(t, s, 1, filepath.Join(real, "f"), "secret")
		if err := s.Remember(Memory{Files: []Place{{Path: filepath.Join(real, "f")}}}); err != nil || names(t, dir) != "" {
			t.Errorf("a file in %s left %q (%v)", temp, names(t, dir), err)
		}
	}
	t.Setenv("XDG_RUNTIME_DIR", "")
	if got := temps(); slices.Contains(got, "") || slices.Contains(got, ".") {
		t.Errorf("got %q", got)
	}
}

func TestOwnerOf(t *testing.T) {
	dir := t.TempDir()
	mine := ownerOf(dir)
	for _, sub := range []string{"new", "new/newer"} {
		if got := ownerOf(filepath.Join(dir, sub)); got != mine {
			t.Errorf("%s would belong to %d, want %d", sub, got, mine)
		}
	}
}

func TestNew(t *testing.T) {
	dir := t.TempDir()
	tests := []struct {
		dir string
		off bool
	}{
		{"", true},
		{dir, false},
		{filepath.Join(dir, "new"), false},
		{"/", runtime.GOOS != "windows" && os.Geteuid() != 0}, // someone else's
	}
	for _, tt := range tests {
		s := New(tt.dir)
		if s.temps = nil; s.off != tt.off {
			t.Errorf("New(%q) is off: %v, want %v", tt.dir, s.off, tt.off)
		}
	}
}

func TestOff(t *testing.T) {
	dir := t.TempDir()
	s := store(t, dir)
	s.off = true
	keep(t, s, 1, "/f", "a")
	if err := s.Remember(Memory{Files: []Place{{Path: "/f"}}}); err != nil || names(t, dir) != "" {
		t.Errorf("left %q (%v)", names(t, dir), err)
	}
}
