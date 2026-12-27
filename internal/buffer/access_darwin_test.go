package buffer

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

// run runs a program that comes with macOS.
func run(t *testing.T, name string, args ...string) string {
	t.Helper()
	out, err := exec.Command(name, args...).CombinedOutput()
	if err != nil {
		t.Fatalf("%s %q: %v: %s", name, args, err, out)
	}
	return string(out)
}

// access returns a file's access list, as ls shows it.
func access(t *testing.T, path string) string {
	t.Helper()
	_, list, _ := strings.Cut(run(t, "/bin/ls", "-le", path), "\n")
	return list
}

func TestSaveKeepsAccess(t *testing.T) {
	tests := []struct {
		name    string
		rules   []string
		folder  string // a rule for what is made in there, once the file has been
		inPlace bool   // it can't be swapped
	}{
		{name: "no list"},
		{name: "a list", rules: []string{"group:staff allow read", "everyone deny execute"}},
		{name: "one that forbids deleting", rules: []string{"everyone deny delete"}, inPlace: true},
		{name: "new files can't be deleted either", rules: []string{"everyone deny delete"}, folder: "everyone deny delete,file_inherit,only_inherit", inPlace: true},
		{name: "only new files can't be deleted", folder: "everyone deny delete,file_inherit,only_inherit"},
		{name: "no list, but one for new files", folder: "everyone allow read,file_inherit"},
		{name: "another list than for new files", rules: []string{"group:staff allow read"}, folder: "everyone allow read,file_inherit"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "f")
			write(t, path, "a\n", 0o640)
			run(t, "/usr/bin/touch", "-t", "202001020304", path)
			for _, rule := range tt.rules {
				run(t, "/bin/chmod", "+a", rule, path)
			}
			t.Cleanup(func() { run(t, "/bin/chmod", "-N", path) }) // or it couldn't be deleted
			if tt.folder != "" {
				run(t, "/bin/chmod", "+a", tt.folder, dir)
			}
			before, was := access(t, path), stat(t, path)
			if n := strings.Count(before, "\n"); n != len(tt.rules) {
				t.Fatalf("the list has %d rules:\n%s", n, before)
			}
			b := load(t, path)
			b.Insert(Pos{}, "b")
			if err := b.Save(false); err != nil {
				t.Fatal(err)
			}
			if got := access(t, path); got != before {
				t.Errorf("the list is now\n%swant\n%s", got, before)
			}
			now := stat(t, path)
			if now.Btim != was.Btim || now.Mode != was.Mode {
				t.Errorf("it was created %v with mode %o, want %v and %o", now.Btim, now.Mode, was.Btim, was.Mode)
			}
			if same := now.Ino == was.Ino; same != tt.inPlace {
				t.Errorf("written in place: %v, want %v", same, tt.inPlace)
			}
			if got := contents(t, path); got != "ba\n" {
				t.Errorf("it holds %q", got)
			}
			onlyFiles(t, dir, 1)
		})
	}
}

func stat(t *testing.T, path string) unix.Stat_t {
	t.Helper()
	var st unix.Stat_t
	if err := unix.Stat(path, &st); err != nil {
		t.Fatal(err)
	}
	return st
}

// A file can turn out to be one that nothing can take the place of.
func TestReplaceRefused(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "f")
	write(t, path, "a\n", 0o600)
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	tmp, err := os.CreateTemp(dir, "tmp")
	if err != nil {
		t.Fatal(err)
	}
	run(t, "/bin/chmod", "+a", "everyone deny delete", path)
	t.Cleanup(func() { run(t, "/bin/chmod", "-N", path) })
	if err := (target{path, info, stampOf([]byte("a\n")), false}).replace(tmp, []byte("b\n")); err != nil || contents(t, path) != "b\n" {
		t.Errorf("got %v, and it holds %q", err, contents(t, path))
	}
	onlyFiles(t, dir, 1)
}

func TestKeepAccessOfClosedFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "f")
	write(t, path, "a", 0o600)
	run(t, "/bin/chmod", "+a", "everyone deny execute", path)
	file := func(name string, closed bool) *os.File {
		f, err := os.OpenFile(filepath.Join(dir, name), os.O_RDWR|os.O_CREATE, 0o600)
		if err != nil {
			t.Fatal(err)
		}
		if closed {
			_ = f.Close()
		}
		t.Cleanup(func() { _ = f.Close() })
		return f
	}
	if !keepAccess(file("f", true), file("to", false)) {
		t.Error("a file that has no list to give shouldn't stand in the way")
	}
	if keepAccess(file("f", false), file("to", true)) {
		t.Error("the list can't have been kept")
	}
}
