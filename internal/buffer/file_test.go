package buffer

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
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

func read(t *testing.T, path string) string {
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
	if got := read(t, path); got != "ba\n" {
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
	if got := read(t, path); got != "hi\n" || b.IsNew() {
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
	if got := read(t, file); got != "a\n" {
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
	if got := read(t, path); got != "a\n" {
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
			if err := b.Save(false); !errors.Is(err, tt.want) || read(t, path) != want || b.Modified() != (tt.want != nil) {
				t.Errorf("got %v, the file has %q, modified %v", err, read(t, path), b.Modified())
			}
			onlyFiles(t, dir, 1)
			if err := b.Save(true); err != nil || read(t, path) != ours || b.Modified() {
				t.Errorf("forced: got %v, the file has %q, modified %v", err, read(t, path), b.Modified())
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
	}
	for _, tt := range tests {
		if err := stampOf([]byte(tt.seen)).check(tt.path); !tt.ok(err) {
			t.Errorf("%s: got %v", tt.name, err)
		}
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
	}{
		{"changed", func(tmp *os.File, path string) error {
			return replaceVia(tmp, path, data, 0o644, func() error { return stampOf(data).check(path) })
		}, ErrChanged},
		{"created", func(tmp *os.File, path string) error {
			return errors.Join(create(path, data), tmp.Close(), os.Remove(tmp.Name()))
		}, ErrExists},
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
			if got := read(t, path); got != "theirs\n" {
				t.Errorf("the file was overwritten with %q", got)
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
	if err := b.Save(true); err != nil || read(t, path) != "ba\n" {
		t.Errorf("forced save: %v, file has %q", err, read(t, path))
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
	if got := read(t, hard); got != "ba\n" {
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
	if got := read(t, real); got != "b\n" {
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
	if read(t, a) != "yx\n" || read(t, c) != "yx\n" {
		t.Errorf("a has %q, c has %q", read(t, a), read(t, c))
	}
}

func TestRecoveryNeverOverwrites(t *testing.T) {
	path := filepath.Join(t.TempDir(), "f")
	b := New(path)
	b.Insert(Pos{}, "1")
	if got := b.Recovered(); got != "" {
		t.Errorf("nothing has been recovered yet, but got %q", got)
	}
	first, err1 := b.WriteRecovery()
	if got := b.Recovered(); got != first {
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
	if read(t, first) != "1\n" || read(t, second) != "21\n" {
		t.Errorf("got %q and %q", read(t, first), read(t, second))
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
