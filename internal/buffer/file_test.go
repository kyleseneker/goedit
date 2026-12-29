package buffer

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func write(t *testing.T, path, s string, perm fs.FileMode) {
	t.Helper()
	if err := os.WriteFile(path, []byte(s), perm); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, perm); err != nil {
		t.Fatal(err)
	}
}

func contents(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func load(t *testing.T, path string) *Buffer {
	t.Helper()
	b, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func onlyFiles(t *testing.T, dir string, want int) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != want {
		t.Errorf("found %d files in the directory, want %d: %v", len(entries), want, entries)
	}
}

func skipIfPermissionsIgnored(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("file permissions aren't enforced here")
	}
}

func TestSaveKeepsPermissions(t *testing.T) {
	skipIfPermissionsIgnored(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "run.sh")
	write(t, path, "a\n", 0o755)
	b := load(t, path)
	b.Insert(Pos{}, "b")
	if err := b.Save(false); err != nil {
		t.Fatal(err)
	}
	if got := contents(t, path); got != "ba\n" {
		t.Errorf("got %q", got)
	}
	if fi, _ := os.Stat(path); fi.Mode().Perm() != 0o755 {
		t.Errorf("permissions became %v", fi.Mode())
	}
	if b.Modified() {
		t.Error("still marked modified")
	}
	onlyFiles(t, dir, 1)
}

func TestNewFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "new.txt")
	b := load(t, path)
	if !b.IsNew() {
		t.Error("should be new")
	}
	b.Insert(Pos{}, "hi")
	if err := b.Save(false); err != nil {
		t.Fatal(err)
	}
	if got := contents(t, path); got != "hi\n" || b.IsNew() {
		t.Errorf("got %q, IsNew %v", got, b.IsNew())
	}
}

func TestLoadRefusesWhatItCannotRead(t *testing.T) {
	dir := t.TempDir()
	if _, err := Load(dir); err == nil {
		t.Error("loading a directory should fail")
	}
	skipIfPermissionsIgnored(t)
	path := filepath.Join(dir, "secret")
	write(t, path, "precious\n", 0o200)
	if _, err := Load(path); !errors.Is(err, fs.ErrPermission) {
		t.Errorf("got %v, want a permission error", err)
	}
}

func TestFileErrors(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "file")
	write(t, file, "a\n", 0o644)
	missing := filepath.Join(dir, "missing", "x")
	edited := func(path string) *Buffer {
		b := New(path)
		b.Insert(Pos{}, "x")
		return b
	}
	tests := []struct {
		name string
		do   func() error
	}{
		{"load a device", func() error { _, err := Load(os.DevNull); return err }},
		{"look at a device again", func() error { _, err := New(os.DevNull).Newer()(); return err }},
		{"save into a missing directory", func() error { return edited(missing).Save(false) }},
		{"save under a missing name", func() error { return edited("").SaveAs(missing, false) }},
		{"save over a device", func() error { return edited(file).SaveAs(os.DevNull, true) }},
	}
	if runtime.GOOS != "windows" { // which reports these as missing files
		inFile := filepath.Join(file, "x")
		tests = append(tests, []struct {
			name string
			do   func() error
		}{
			{"load from inside a file", func() error { _, err := Load(inFile); return err }},
			{"save inside a file", func() error { return edited(inFile).Save(false) }},
			{"force save inside a file", func() error { return edited(inFile).Save(true) }},
		}...)
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.do(); err == nil {
				t.Error("should have failed")
			}
		})
	}
	if got := contents(t, file); got != "a\n" {
		t.Errorf("the bystander file now has %q", got)
	}
	onlyFiles(t, dir, 1)
}

func TestFailedWriteCleansUp(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "f")
	write(t, path, "a\n", 0o644)
	tmp, err := os.CreateTemp(dir, "tmp")
	if err != nil {
		t.Fatal(err)
	}
	_ = tmp.Close() // so that writing fails
	if err := fill(tmp, []byte("new")); err == nil {
		t.Error("should have failed")
	}
	if got := contents(t, path); got != "a\n" {
		t.Errorf("the original now has %q", got)
	}
	onlyFiles(t, dir, 1)
}

func TestSaveRefusesToLoseOtherChanges(t *testing.T) {
	// Neither the size nor the time says that anything happened.
	inPlace := func(t *testing.T, path, s string) {
		fi, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		write(t, path, s, 0o644)
		if err := os.Chtimes(path, fi.ModTime(), fi.ModTime()); err != nil {
			t.Fatal(err)
		}
	}
	plainly := func(t *testing.T, path, s string) { write(t, path, s, 0o644) }
	tests := []struct {
		name, was string // "" if there was no file
		saved     bool   // it has been saved once before
		change    func(t *testing.T, path, s string)
		to        string
		want      error
	}{
		{"longer", "mine\n", false, plainly, "somebody else's\n", ErrChanged},
		{"same size and time", "mine\n", false, inPlace, "hers\n", ErrChanged},
		{"same size and time since saving", "mine\n", true, inPlace, "xhers\n", ErrChanged},
		{"emptied", "mine\n", false, plainly, "", ErrChanged},
		{"rewritten the same", "mine\n", false, func(t *testing.T, path, s string) {
			write(t, path, s, 0o644)
			later := time.Now().Add(time.Hour)
			if err := os.Chtimes(path, later, later); err != nil {
				t.Fatal(err)
			}
		}, "mine\n", nil},
		{"changed to the same as here", "mine\n", false, plainly, "xmine\n", nil},
		{"created", "", false, plainly, "theirs\n", ErrExists},
		{"created empty", "", false, plainly, "", ErrExists},
		{"deleted", "mine\n", false, func(t *testing.T, path, _ string) {
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
		}, "", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "f")
			if tt.was != "" {
				write(t, path, tt.was, 0o644)
			}
			b := load(t, path)
			b.Insert(Pos{}, "x")
			if tt.saved {
				if err := b.Save(false); err != nil {
					t.Fatal(err)
				}
				b.Insert(Pos{}, "x")
			}
			ours := string(b.Bytes())
			tt.change(t, path, tt.to)
			want := ours
			if tt.want != nil {
				want = tt.to
			}
			if err := b.Save(false); !errors.Is(err, tt.want) || contents(t, path) != want || b.Modified() != (tt.want != nil) {
				t.Errorf("got %v, the file has %q, modified %v", err, contents(t, path), b.Modified())
			}
			onlyFiles(t, dir, 1)
			if err := b.Save(true); err != nil || contents(t, path) != ours || b.Modified() {
				t.Errorf("forced: got %v, the file has %q, modified %v", err, contents(t, path), b.Modified())
			}
			onlyFiles(t, dir, 1)
		})
	}
}

func TestCheckDisk(t *testing.T) {
	path := filepath.Join(t.TempDir(), "f")
	b := load(t, path)
	step := func(when string, want bool) {
		t.Helper()
		if err := b.CheckDisk(); (err == nil) != want {
			t.Errorf("%s: got %v", when, err)
		}
	}
	step("before there is a file", true)
	write(t, path, "", 0o644)
	step("after something created it", false)
	if err := b.Save(true); err != nil {
		t.Fatal(err)
	}
	b.Insert(Pos{}, "a")
	step("saved, with changes since", true)
	write(t, path, "b", 0o644)
	step("after something changed it", false)
}

func TestCheck(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "f")
	write(t, path, "a\n", 0o644)
	var other *fs.PathError
	tests := []struct {
		name, path, seen string
		ok               func(error) bool
	}{
		{"the same", path, "a\n", func(err error) bool { return err == nil }},
		{"changed", path, "b\n", func(err error) bool { return errors.Is(err, ErrChanged) }},
		{"gone", path + "2", "a\n", func(err error) bool { return err == nil }},
		{"impossible to read", dir, "a\n", func(err error) bool { return errors.As(err, &other) }},
		{"impossible to open", "a\x00", "a\n", func(err error) bool { return errors.As(err, &other) }},
	}
	for _, tt := range tests {
		if err := stampOf([]byte(tt.seen)).check(tt.path); !tt.ok(err) {
			t.Errorf("%s: got %v", tt.name, err)
		}
	}
}

// A path that the system can't make anything of is an error, however it is used.
func TestImpossiblePath(t *testing.T) {
	const path = "a\x00"
	b := New("f")
	tests := []struct {
		name string
		do   func() error
	}{
		{"load", func() error { _, err := Load(path); return err }},
		{"save", func() error { return New(path).Save(true) }},
		{"save as", func() error { return b.SaveAs(path, true) }},
		{"move to", func() error { return b.MoveTo(path, true) }},
		{"write", func() error { return writeFile(path, nil, stamp{}, true) }},
	}
	for _, tt := range tests {
		var want *fs.PathError
		if err := tt.do(); !errors.As(err, &want) || errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s: got %v", tt.name, err)
		}
	}
	if b.Path != "f" {
		t.Errorf("the buffer moved to %q", b.Path)
	}
}

// Another program can get in between looking at a file and writing it, so there
// is one more look just before.
func TestLateChange(t *testing.T) {
	data := []byte("mine\n")
	tests := []struct {
		name  string
		write func(tmp *os.File, path string) error
		want  error
		left  string
	}{
		{"changed, to be replaced", func(tmp *os.File, path string) error {
			info, _ := os.Stat(path)
			return target{path, info, stampOf([]byte("before\n")), false}.replace(tmp, data)
		}, ErrChanged, "theirs\n"},
		{"changed, to be written to", func(tmp *os.File, path string) error {
			info, _ := os.Stat(path)
			err := target{path, info, stampOf([]byte("before\n")), false}.overwrite(data)
			return errors.Join(err, tmp.Close(), os.Remove(tmp.Name()))
		}, ErrChanged, "theirs\n"},
		{"created", func(tmp *os.File, path string) error {
			return errors.Join(create(path, data), tmp.Close(), os.Remove(tmp.Name()))
		}, ErrExists, "theirs\n"},
		{"gone", func(tmp *os.File, path string) error {
			info, _ := os.Stat(path)
			return errors.Join(os.Remove(path), target{path, info, stampOf([]byte("theirs\n")), false}.replace(tmp, data))
		}, nil, "mine\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "f")
			write(t, path, "theirs\n", 0o644)
			tmp, err := os.CreateTemp(dir, "tmp")
			if err != nil {
				t.Fatal(err)
			}
			if err := tt.write(tmp, path); !errors.Is(err, tt.want) {
				t.Errorf("got %v, want %v", err, tt.want)
			}
			if got := contents(t, path); got != tt.left {
				t.Errorf("the file has %q, want %q", got, tt.left)
			}
			onlyFiles(t, dir, 1)
		})
	}
}

func TestReadOnlyFileNeedsForce(t *testing.T) {
	skipIfPermissionsIgnored(t)
	path := filepath.Join(t.TempDir(), "f")
	write(t, path, "a\n", 0o444)
	b := load(t, path)
	b.Insert(Pos{}, "b")
	if err := b.Save(false); !errors.Is(err, fs.ErrPermission) {
		t.Errorf("got %v, want a permission error", err)
	}
	if err := b.Save(true); err != nil || contents(t, path) != "ba\n" {
		t.Errorf("forced save: %v, file has %q", err, contents(t, path))
	}
}

func TestSaveThroughLinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("links need extra privileges on Windows")
	}
	dir := t.TempDir()
	real, sym, hard := filepath.Join(dir, "real"), filepath.Join(dir, "sym"), filepath.Join(dir, "hard")
	write(t, real, "a\n", 0o644)
	if err := errors.Join(os.Symlink(real, sym), os.Link(real, hard)); err != nil {
		t.Fatal(err)
	}
	b := load(t, sym)
	b.Insert(Pos{}, "b")
	if err := b.Save(false); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Lstat(sym); fi.Mode()&fs.ModeSymlink == 0 {
		t.Error("the symlink was replaced by a file")
	}
	if got := contents(t, hard); got != "ba\n" {
		t.Errorf("the hard link was broken; it has %q", got)
	}
	onlyFiles(t, dir, 3)
}

// A link may lead to a file that isn't there yet, by way of another.
func TestSaveThroughDanglingLinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("links need extra privileges on Windows")
	}
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	real, first, second := filepath.Join(dir, "real"), filepath.Join(dir, "first"), filepath.Join(dir, "sub", "second")
	if err := errors.Join(os.Symlink(second, first), os.Symlink(filepath.Join("..", "real"), second)); err != nil {
		t.Fatal(err)
	}
	b := load(t, first)
	b.Insert(Pos{}, "b")
	if err := b.Save(false); err != nil {
		t.Fatal(err)
	}
	if got := contents(t, real); got != "b\n" {
		t.Errorf("got %q", got)
	}
	onlyFiles(t, dir, 3)

	round := filepath.Join(dir, "round")
	if err := os.Symlink(round, round); err != nil {
		t.Fatal(err)
	}
	if err := New(round).Save(true); err == nil {
		t.Error("saved to a link that goes in a circle")
	}
}

// links makes symlinks, each given as where it is and where it leads. On Windows
// that takes extra privileges.
func links(t *testing.T, pairs ...string) {
	t.Helper()
	for i := 0; i < len(pairs); i += 2 {
		if err := os.Symlink(pairs[i+1], pairs[i]); err != nil {
			if runtime.GOOS == "windows" {
				t.Skip(err)
			}
			t.Fatal(err)
		}
	}
}

// Whoever may write to a folder can put a link in there, and have a file made or
// changed that only the user may write to.
func TestPathLeadsElsewhere(t *testing.T) {
	const text = "a\n"
	remove := func(t *testing.T, path string) {
		t.Helper()
		if err := os.RemoveAll(path); err != nil {
			t.Fatal(err)
		}
	}
	mkdir := func(t *testing.T, path string) {
		t.Helper()
		if err := os.Mkdir(path, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	nothing := func(*testing.T) {}
	var otherLetters error // whether capitals matter is up to the disk
	probe := filepath.Join(t.TempDir(), "f")
	write(t, probe, "", 0o644)
	if _, err := os.Stat(filepath.Join(filepath.Dir(probe), "F")); err != nil {
		otherLetters = ErrElsewhere
	}
	tests := []struct {
		name, path     string
		before, change func(t *testing.T)
		want           error
		to             string // what is written to in the end
	}{
		{"link to no file", "f", func(t *testing.T) { write(t, "f", text, 0o644) }, func(t *testing.T) {
			remove(t, "f")
			links(t, "f", "other")
		}, ErrElsewhere, "other"},
		{"link to a file", "f", func(t *testing.T) { write(t, "f", text, 0o644) }, func(t *testing.T) {
			write(t, "other", "b\n", 0o644)
			remove(t, "f")
			links(t, "f", "other")
		}, ErrElsewhere, "other"},
		{"link to a file that holds the same", "f", func(t *testing.T) { write(t, "f", text, 0o644) }, func(t *testing.T) {
			write(t, "other", text, 0o644)
			remove(t, "f")
			links(t, "f", "other")
		}, ErrElsewhere, "other"},
		{"link for a folder", "sub/f", func(t *testing.T) {
			mkdir(t, "sub")
			write(t, "sub/f", text, 0o644)
		}, func(t *testing.T) {
			mkdir(t, "other")
			remove(t, "sub")
			links(t, "sub", "other")
		}, ErrElsewhere, "other/f"},
		{"another link", "f", func(t *testing.T) {
			write(t, "one", text, 0o644)
			links(t, "f", "one")
		}, func(t *testing.T) {
			remove(t, "f")
			links(t, "f", "two")
		}, ErrElsewhere, "two"},
		{"another link, in other letters", "f", func(t *testing.T) {
			write(t, "One", text, 0o644)
			links(t, "f", "One")
		}, func(t *testing.T) {
			write(t, "one", text, 0o644)
			remove(t, "f")
			links(t, "f", "one")
		}, otherLetters, "one"},
		{"file for a link", "f", func(t *testing.T) {
			write(t, "one", text, 0o644)
			links(t, "f", "one")
		}, func(t *testing.T) {
			remove(t, "f")
			write(t, "f", text, 0o644)
		}, ErrElsewhere, "f"},
		{"link for a new file", "f", nothing, func(t *testing.T) { links(t, "f", "other") }, ErrElsewhere, "other"},
		{"link for a new folder", "sub/f", nothing, func(t *testing.T) {
			mkdir(t, "other")
			links(t, "sub", "other")
		}, ErrElsewhere, "other/f"},

		{"the same link again", "f", func(t *testing.T) {
			write(t, "one", text, 0o644)
			links(t, "f", "one")
		}, func(t *testing.T) {
			remove(t, "f")
			links(t, "f", "one")
		}, nil, "one"},
		{"the same place by way of another link", "f", func(t *testing.T) {
			write(t, "one", text, 0o644)
			links(t, "f", "one")
		}, func(t *testing.T) {
			remove(t, "f")
			links(t, "f", "two", "two", "one")
		}, nil, "one"},
		{"link to a file that is gone", "f", func(t *testing.T) {
			write(t, "one", text, 0o644)
			links(t, "f", "one")
		}, func(t *testing.T) { remove(t, "one") }, nil, "one"},
		{"file that is gone", "f", func(t *testing.T) { write(t, "f", text, 0o644) }, func(t *testing.T) { remove(t, "f") }, nil, "f"},
		{"new file", "f", nothing, nothing, nil, "f"},
		{"new folder", "sub/deep/f", nothing, func(t *testing.T) {
			mkdir(t, "sub")
			mkdir(t, "sub/deep")
		}, nil, "sub/deep/f"},
	}
	for _, tt := range tests {
		for _, full := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, full path %v", tt.name, full), func(t *testing.T) {
				t.Chdir(t.TempDir())
				path := filepath.FromSlash(tt.path)
				if full {
					dir, err := os.Getwd()
					if err != nil {
						t.Fatal(err)
					}
					path = filepath.Join(dir, path)
				}
				tt.before(t)
				b := load(t, path)
				b.Insert(Pos{}, "x")
				ours := string(b.Bytes())
				tt.change(t)
				was, _ := os.ReadFile(tt.to)
				if err := b.Save(false); !errors.Is(err, tt.want) || b.Modified() != (tt.want != nil) {
					t.Errorf("got %v, want %v, modified %v", err, tt.want, b.Modified())
				}
				if now, _ := os.ReadFile(tt.to); tt.want != nil && string(now) != string(was) {
					t.Errorf("%s held %q, and now %q", tt.to, was, now)
				}
				if err := b.Save(true); err != nil || b.Modified() {
					t.Errorf("forced: got %v, modified %v", err, b.Modified())
				}
				b.Insert(Pos{}, "y")
				if err := b.Save(false); err != nil || contents(t, tt.to) != "y"+ours {
					t.Errorf("once more: got %v, the file has %q", err, contents(t, tt.to))
				}
			})
		}
	}
}

// It is the same place whether there is anything at the end or not.
func TestFollow(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.Mkdir("dir", 0o755); err != nil {
		t.Fatal(err)
	}
	links(t, "way", "dir", "file", "way/f", "dir/up", "../new", "missing", "nowhere/f", "folder", "nowhere/",
		"round", "round", "there", "back", "back", "there", "within", "within/within")
	tests := []struct{ path, want string }{
		{"f", "f"},
		{"dir/f", "dir/f"},
		{"way/f", "dir/f"},
		{"file", "dir/f"},
		{"way/up", "new"},
		{"missing", "nowhere/f"},
		{"way/no/such/f", "dir/no/such/f"},
		{"no/such/f", "no/such/f"},
	}
	for _, exists := range []bool{false, true} {
		for _, tt := range tests {
			if got := follow(filepath.FromSlash(tt.path)); got != filepath.FromSlash(tt.want) {
				t.Errorf("%s, exists %v: got %s, want %s", tt.path, exists, got, tt.want)
			}
		}
		for _, tt := range tests {
			if err := os.MkdirAll(filepath.Dir(tt.want), 0o755); err != nil {
				t.Fatal(err)
			}
			write(t, tt.want, "", 0o644)
		}
	}
	// What these give doesn't matter, as there is no file to be had.
	for _, path := range []string{"round", "round/f", "there", "within", "within/f", "folder", "no/", "/", "."} {
		follow(path)
		if err := New(path).Save(true); err == nil {
			t.Errorf("saved to %s", path)
		}
	}
}

// Taking on what is there now doesn't mean that the user agrees to the place.
func TestRereadElsewhere(t *testing.T) {
	t.Chdir(t.TempDir())
	write(t, "f", "a\n", 0o644)
	write(t, "other", "b\n", 0o644)
	b := load(t, "f")
	if err := os.Remove("f"); err != nil {
		t.Fatal(err)
	}
	links(t, "f", "other")
	now, err := b.Newer()()
	if err != nil {
		t.Fatal(err)
	}
	b.Reread(now, Pos{})
	b.Insert(Pos{}, "x")
	if err := b.Save(false); !errors.Is(err, ErrElsewhere) || contents(t, "other") != "b\n" {
		t.Errorf("read again: got %v, the file has %q", err, contents(t, "other"))
	}
	if err := b.SaveAs("./f", false); !errors.Is(err, ErrElsewhere) || contents(t, "other") != "b\n" {
		t.Errorf("under its own name: got %v, the file has %q", err, contents(t, "other"))
	}
	b.Follow(now)
	if err := b.Save(false); err != nil || contents(t, "other") != "xb\n" {
		t.Errorf("agreed: got %v, the file has %q", err, contents(t, "other"))
	}
}

func TestSaveAs(t *testing.T) {
	dir := t.TempDir()
	a, c := filepath.Join(dir, "a"), filepath.Join(dir, "c")
	b := New("")
	b.Insert(Pos{}, "x")
	if err := b.Save(false); !errors.Is(err, ErrNoName) {
		t.Errorf("got %v, want ErrNoName", err)
	}
	if err := b.SaveAs(a, false); err != nil || b.Path != a || b.Modified() {
		t.Errorf("an unnamed buffer should adopt the name: %v, path %q", err, b.Path)
	}
	b.Insert(Pos{}, "y")
	if err := b.SaveAs(c, false); err != nil || b.Path != a || !b.Modified() {
		t.Errorf("a named buffer should only write a copy: %v, path %q", err, b.Path)
	}
	if err := b.SaveAs(filepath.Join(dir, ".", "a"), false); err != nil || b.Modified() {
		t.Errorf("its own path is an ordinary save: %v", err)
	}
	if err := b.SaveAs(c, false); !errors.Is(err, ErrExists) {
		t.Errorf("got %v, want ErrExists", err)
	}
	if contents(t, a) != "yx\n" || contents(t, c) != "yx\n" {
		t.Errorf("a has %q, c has %q", contents(t, a), contents(t, c))
	}
}

func TestMoveTo(t *testing.T) {
	dir := t.TempDir()
	a, c, taken := filepath.Join(dir, "a"), filepath.Join(dir, "c"), filepath.Join(dir, "taken")
	write := func(path, s string) {
		if err := os.WriteFile(path, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(a, "a\n")
	write(taken, "taken\n")
	b, err := Load(a)
	if err != nil {
		t.Fatal(err)
	}
	b.Insert(Pos{}, "x")
	steps := []struct {
		name, path string
		force      bool
		want       error
		is         string // its path then
	}{
		{"to one that is there", taken, false, ErrExists, a},
		{"to a new one", c, false, nil, c},
		{"to where it is", c, false, nil, c},
		{"back to the old one", a, false, ErrExists, c},
		{"back, and never mind", a, true, nil, a},
	}
	for _, s := range steps {
		if err := b.MoveTo(s.path, s.force); !errors.Is(err, s.want) || b.Path != s.is || b.Modified() != (s.path == taken) {
			t.Errorf("%s: %v, path %q, modified %v", s.name, err, b.Path, b.Modified())
		}
		if err := b.CheckDisk(); err != nil {
			t.Errorf("%s: %v", s.name, err)
		}
	}
	if contents(t, a) != "xa\n" || contents(t, c) != "xa\n" || contents(t, taken) != "taken\n" {
		t.Errorf("a has %q, c has %q, and the other %q", contents(t, a), contents(t, c), contents(t, taken))
	}
}

func TestNewer(t *testing.T) {
	const gone = "nothing"
	tests := []struct{ name, was, is, want string }{
		{"the same", "a\n", "a\n", ""},
		{"changed", "a\n", "b\n", "b\n"},
		{"other line breaks", "a\n", "a\r\n", "a\r\n"},
		{"emptied", "a\n", "", "empty"},
		{"deleted", "a\n", gone, gone},
		{"created", gone, "a\n", "a\n"},
		{"created empty", gone, "", "empty"},
		{"still not there", gone, gone, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "f")
			put := func(s string) {
				if s != gone {
					write(t, path, s, 0o644)
				} else if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
					t.Fatal(err)
				}
			}
			put(tt.was)
			b := load(t, path)
			look := b.Newer()
			put(tt.is)
			now, err := look()
			got := ""
			switch {
			case now == nil:
			case now.IsNew():
				got = gone
			case len(now.Bytes()) == 0:
				got = "empty"
			default:
				got = string(now.Bytes())
			}
			if err != nil || got != tt.want {
				t.Fatalf("got %q (%v), want %q", got, err, tt.want)
			}
			if now == nil {
				return
			}
			if again := load(t, path); now.SameAs(b) || !now.SameAs(again) {
				t.Error("it isn't the same as what is there, or still the same as before")
			}

			// Taking it on leaves nothing to save, until that is undone.
			b.Insert(Pos{}, "mine")
			b.Reread(now, Pos{})
			if string(b.Bytes()) != string(now.Bytes()) || b.Modified() || b.CheckDisk() != nil {
				t.Errorf("became %q, modified %v", b.Bytes(), b.Modified())
			}
			b.Undo()
			if err := b.Save(false); err != nil || !strings.HasPrefix(contents(t, path), "mine") {
				t.Errorf("saving the old text again: %v", err)
			}
		})
	}
}

func TestIsTemp(t *testing.T) {
	tests := []struct {
		name, file string
		want       bool
	}{
		{"one digit", ".goedit-7", true},
		{"as many as there can be", ".goedit-4294967295", true},
		{"no digits", ".goedit-", false},
		{"something after the digits", ".goedit-12.bak", false},
		{"something before the digits", ".goedit-x12", false},
		{"a sign", ".goedit--12", false},
		{"a file of the user's", ".goedit-notes", false},
		{"not at the start", "a.goedit-12", false},
		{"without the dot", "goedit-12", false},
		{"a rescue copy", "a.go.goedit-save", false},
		{"a later rescue copy", "a.go.goedit-save.1", false},
		{"the rescue copy of a file without a name", Untitled + recoverySuffix, false},
		{"nothing", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsTemp(tt.file); got != tt.want {
				t.Errorf("IsTemp(%q) = %v, want %v", tt.file, got, tt.want)
			}
		})
	}
	// Go chooses the rest of the name, which is what saving leaves to it.
	dir := t.TempDir()
	for range 20 {
		tmp, err := os.CreateTemp(dir, tempPrefix+"*")
		if err != nil {
			t.Fatal(err)
		}
		_ = tmp.Close()
		if name := filepath.Base(tmp.Name()); !IsTemp(name) {
			t.Errorf("IsTemp(%q) = false for a file made as saving makes it", name)
		}
	}
}

func TestRecovered(t *testing.T) {
	tests := []struct {
		name, path string
		files      []string
		want       string
	}{
		{"none", "f", []string{"f", "g.goedit-save", "f.goedit"}, "[]"},
		{"one", "f", []string{"f.goedit-save"}, "[f.goedit-save]"},
		{"only a later one is left", "f", []string{"f.goedit-save.3"}, "[f.goedit-save.3]"},
		{"several", "f", []string{"f.goedit-save", "f.goedit-save.1", "f.goedit-save.2"}, "[f.goedit-save f.goedit-save.1 f.goedit-save.2]"},
		{"names that only look like it", "f", []string{"f.goedit-save.old", "f.goedit-save1", "af.goedit-save", "f.goedit-save.1~"}, "[]"},
		{"a directory", "f", []string{"f.goedit-save/x"}, "[]"},
		{"in another directory", "sub/f", []string{"f.goedit-save", "sub/f.goedit-save.12"}, "[sub/f.goedit-save.12]"},
		{"no such directory", "nowhere/f", nil, "[]"},
		{"without a name", "", []string{"untitled.goedit-save"}, "[untitled.goedit-save]"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			for _, name := range tt.files {
				if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
					t.Fatal(err)
				}
				write(t, name, "x\n", 0o600)
			}
			if got := fmt.Sprint(New(tt.path).Recovered()); got != tt.want {
				t.Errorf("got %s, want %s", got, tt.want)
			}
		})
	}
}

func TestRecoveryNeverOverwrites(t *testing.T) {
	path := filepath.Join(t.TempDir(), "f")
	b := New(path)
	b.Insert(Pos{}, "1")
	first, err1 := b.WriteRecovery()
	if got := b.Recovered(); len(got) != 1 || got[0] != first {
		t.Errorf("Recovered() = %q, want %q", got, first)
	}
	b.Insert(Pos{}, "2")
	second, err2 := b.WriteRecovery()
	if err1 != nil || err2 != nil || first == second {
		t.Fatalf("got %q (%v) and %q (%v)", first, err1, second, err2)
	}
	t.Chdir(t.TempDir())
	b.Path = ""
	if p, err := b.WriteRecovery(); err != nil || p != "untitled.goedit-save" {
		t.Errorf("an unnamed buffer went to %q (%v)", p, err)
	}
	if contents(t, first) != "1\n" || contents(t, second) != "21\n" {
		t.Errorf("got %q and %q", contents(t, first), contents(t, second))
	}
}

func TestRecoveryWithNowhereToWrite(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")
	for _, v := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(v, missing)
	}
	b := New(filepath.Join(missing, "f"))
	if p, err := b.WriteRecovery(); err == nil {
		t.Errorf("claims to have written %q", p)
	}
}
