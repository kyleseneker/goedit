package recovery

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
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

func TestStore(t *testing.T) {
	tests := []struct {
		name  string
		do    func(t *testing.T, s *Store)
		files string // in the folder while this run lasts
		left  string // in what the next run finds for "/f" if this one is killed
	}{
		{"nothing", func(*testing.T, *Store) {}, "", ""},
		{"one", func(t *testing.T, s *Store) { keep(t, s, 1, "/f", "a") }, "f lock", "a"},
		{"written again", func(t *testing.T, s *Store) {
			keep(t, s, 1, "/f", "long")
			keep(t, s, 1, "/f", "b")
		}, "f lock", "b"},
		{"two files", func(t *testing.T, s *Store) {
			keep(t, s, 1, "/f", "a")
			keep(t, s, 2, "/g", "b")
		}, "f g lock", "a"},
		{"one file twice", func(t *testing.T, s *Store) {
			keep(t, s, 1, "/f", "a")
			keep(t, s, 2, "/f", "b")
		}, "f f lock", "a b"},
		{"the same name elsewhere", func(t *testing.T, s *Store) { keep(t, s, 1, "/sub/f", "a") }, "f lock", ""},
		{"renamed", func(t *testing.T, s *Store) {
			keep(t, s, 1, "/g", "a")
			keep(t, s, 1, "/f", "b")
		}, "f lock", "b"},
		{"dropped", func(t *testing.T, s *Store) {
			keep(t, s, 1, "/f", "a")
			keep(t, s, 2, "/f", "b")
			s.Drop(1)
		}, "f lock", "b"},
		{"dropped twice", func(t *testing.T, s *Store) {
			keep(t, s, 1, "/f", "a")
			s.Drop(1)
			s.Drop(1)
		}, "lock", ""},
		{"kept again", func(t *testing.T, s *Store) {
			keep(t, s, 1, "/f", "a")
			s.Drop(1)
			keep(t, s, 1, "/f", "b")
		}, "f lock", "b"},
		{"closed", func(t *testing.T, s *Store) {
			keep(t, s, 1, "/f", "a")
			s.Close()
			s.Close()
			keep(t, s, 1, "/f", "b") // which came too late
		}, "", ""},
		{"left", func(t *testing.T, s *Store) {
			keep(t, s, 1, "/f", "a")
			s.Leave()
			s.Close()
			keep(t, s, 1, "/f", "b")
			s.Drop(1)
		}, "f", "a"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "state", "recovery")
			s, next := store(t, dir), store(t, dir)
			tt.do(t, s)
			if got := names(t, dir); got != tt.files {
				t.Errorf("the folder has %q, want %q", got, tt.files)
			}
			if !s.over {
				if mine, others := s.Find("/f"), next.Find("/f"); mine != nil || others != nil {
					t.Errorf("found %q and %q while this one is running", mine, others)
				}
			}
			s.Leave() // the system does as much for one that is killed
			var left []string
			for _, name := range next.Find("/f") {
				data, err := os.ReadFile(name)
				if err != nil {
					t.Fatal(err)
				}
				left = append(left, string(data))
			}
			slices.Sort(left)
			if got := strings.Join(left, " "); got != tt.left {
				t.Errorf("the next one finds %q, want %q", got, tt.left)
			}
		})
	}
}

// The system has to let go of what a run has locked when it is killed. This
// starts another process to do that to, which runs this same test.
func TestKilled(t *testing.T) {
	const variable = "GOEDIT_TEST_RECOVERY"
	if dir := os.Getenv(variable); dir != "" {
		keep(t, store(t, dir), 1, "/f", "a")
		fmt.Println("ready")
		time.Sleep(time.Minute) // far longer than it has
		return
	}
	dir := t.TempDir()
	other := exec.Command(os.Args[0], "-test.run=^TestKilled$")
	other.Env = append(os.Environ(), variable+"="+dir)
	out, err := other.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := other.Start(); err != nil {
		t.Fatal(err)
	}
	line, err := bufio.NewReader(out).ReadString('\n')
	s := store(t, dir)
	running := s.Find("/f")
	if err := other.Process.Kill(); err != nil {
		t.Error(err)
	}
	_ = other.Wait() // which says that it was killed
	if strings.TrimSpace(line) != "ready" || err != nil || names(t, dir) != "f lock" {
		t.Fatalf("the other process says %q (%v) and leaves %q", line, err, names(t, dir))
	}
	if running != nil {
		t.Errorf("found %q while the other process was running", running)
	}
	if got := s.Find("/f"); len(got) != 1 {
		t.Errorf("found %q once it was killed", got)
	}
}

func TestPrivate(t *testing.T) {
	if os.PathSeparator != '/' {
		t.Skip("Windows has other ways")
	}
	dir := filepath.Join(t.TempDir(), "recovery")
	s := store(t, dir)
	keep(t, s, 1, "/f", "a")
	for path, want := range map[string]os.FileMode{dir: 0o700, s.kept[1]: 0o600, s.lock.Name(): 0o600} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if got := info.Mode().Perm(); got != want {
			t.Errorf("%s has mode %o, want %o", path, got, want)
		}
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
	dir := filepath.Join(t.TempDir(), "recovery")
	s := New(dir)
	for _, temp := range []string{shared, own} {
		real, err := filepath.EvalSymlinks(temp)
		if err != nil {
			t.Fatal(err)
		}
		if keep(t, s, 1, filepath.Join(real, "f"), "secret"); names(t, dir) != "" {
			t.Errorf("a file in %s was copied", temp)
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
	if mine == 0 {
		t.Skip("everything here belongs to root")
	}
	s := store(t, dir)
	s.user = 0
	if keep(t, s, 1, "/f", "a"); names(t, dir) != "" {
		t.Errorf("root wrote %q in someone else's folder", names(t, dir))
	}
}

func TestWriteFails(t *testing.T) {
	tests := []struct {
		name string
		do   func(t *testing.T, dir string, s *Store) // before the last attempt
		want string                                   // in the folder afterwards
	}{
		{"not a folder", func(t *testing.T, dir string, _ *Store) {
			if err := os.WriteFile(dir, nil, 0o600); err != nil {
				t.Fatal(err)
			}
		}, ""},
		{"read-only", func(t *testing.T, dir string, _ *Store) {
			if os.PathSeparator != '/' || os.Geteuid() == 0 {
				t.Skip("nothing is read-only here")
			}
			if err := os.Mkdir(dir, 0o500); err != nil {
				t.Fatal(err)
			}
		}, ""},
		{"something else is in the way", func(t *testing.T, dir string, s *Store) {
			keep(t, s, 1, "/f", "a")
			mkdir(t, dir, s.run+".tmp", "x")
		}, "f lock tmp"},
		{"something else has its name", func(t *testing.T, dir string, s *Store) {
			keep(t, s, 1, "/f", "a")
			name := filepath.Base(s.kept[1])
			s.Drop(1)
			mkdir(t, dir, name, "x")
		}, "f lock"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "recovery")
			s := store(t, dir)
			tt.do(t, dir, s)
			if err := s.Write(1, "/f", []byte("b")); err == nil {
				t.Error("no error")
			}
			if info, err := os.Stat(dir); err == nil && info.IsDir() && names(t, dir) != tt.want {
				t.Errorf("the folder has %q, want %q", names(t, dir), tt.want)
			}
		})
	}
}

func TestSweep(t *testing.T) {
	const (
		day  = 24 * time.Hour
		hash = "0123456789abcdef-"
	)
	tests := []struct {
		name string
		age  time.Duration
		left bool
	}{
		{hash + "1-1-f", 80 * day, true},
		{hash + "1-2-f", 100 * day, false},
		{hash + "1-3-yarn.lock", 80 * day, true},
		{"1.lock", time.Minute, true},
		{"2.lock", day, false},
		{"1.tmp", time.Minute, true},
		{"2.tmp", day, false},
		{hash + "7-1-f", 100 * day, true}, // 7 is still running
		{"7.lock", 100 * day, true},
		{"7.tmp", 100 * day, true},
		{"notes.lock", 100 * day, true}, // not from here
		{"my-own-1-notes", 100 * day, true},
	}
	dir := t.TempDir()
	for _, tt := range tests {
		name := filepath.Join(dir, tt.name)
		at := time.Now().Add(-tt.age)
		if err := os.WriteFile(name, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(name, at, at); err != nil {
			t.Fatal(err)
		}
	}
	other, err := os.Open(filepath.Join(dir, "7.lock"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = other.Close() }()
	if !lock(other, true) {
		t.Fatal("can't lock a file that nobody uses")
	}
	keep(t, store(t, dir), 1, "/f", "a")
	for _, tt := range tests {
		if _, err := os.Stat(filepath.Join(dir, tt.name)); (err == nil) != tt.left {
			t.Errorf("%s from %v ago: %v", tt.name, tt.age, err)
		}
	}
}

func TestShort(t *testing.T) {
	long := strings.Repeat("é", 60)
	tests := []struct{ name, want string }{
		{"f.txt", "f.txt"},
		{"caf\xe9.txt", "caf_.txt"},
		{long + ".go", long[:96] + ".go"}, // not half a letter
		{"x" + long[:98] + "yz", long[:98] + "yz"},
	}
	for _, tt := range tests {
		if got := short(tt.name); got != tt.want {
			t.Errorf("short(%q) = %q, want %q", tt.name, got, tt.want)
		}
	}
}
