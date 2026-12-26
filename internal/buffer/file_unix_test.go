//go:build unix

package buffer

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestCanReplace(t *testing.T) {
	dir := t.TempDir()
	plain, linked := filepath.Join(dir, "plain"), filepath.Join(dir, "linked")
	write(t, plain, "a", 0o644)
	write(t, linked, "a", 0o644)
	if err := os.Link(linked, filepath.Join(dir, "other")); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name, path string
		closed     bool // the temporary file can't be examined
		want       bool
	}{
		{"ordinary file", plain, false, true},
		{"hard link", linked, false, false},
		{"broken temporary file", plain, true, false},
		{"someone else's file", "/etc/passwd", false, os.Geteuid() == 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fi, err := os.Stat(tt.path)
			if err != nil {
				t.Skip(err)
			}
			tmp, err := os.CreateTemp(t.TempDir(), "tmp")
			if err != nil {
				t.Fatal(err)
			}
			if tt.closed {
				_ = tmp.Close()
			}
			defer func() { _ = tmp.Close() }()
			if got := canReplace(tt.path, fi, tmp); got != tt.want {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

// Writing to the file itself comes with the same care as replacing it.
func TestChangedHardLink(t *testing.T) {
	path := filepath.Join(t.TempDir(), "f")
	write(t, path, "a\n", 0o644)
	if err := os.Link(path, path+"2"); err != nil {
		t.Fatal(err)
	}
	b := load(t, path)
	b.Insert(Pos{}, "b")
	write(t, path, "c\n", 0o644)
	if err := b.Save(false); !errors.Is(err, ErrChanged) || contents(t, path) != "c\n" {
		t.Errorf("got %v, the file has %q", err, contents(t, path))
	}
	if err := b.Save(true); err != nil || contents(t, path+"2") != "ba\n" {
		t.Errorf("forced: got %v, the file has %q", err, contents(t, path+"2"))
	}
}

// Whoever may write to a folder can put a link in the place of a file at any
// moment. Nothing may happen to what it leads to.
func TestSwappedForLink(t *testing.T) {
	const text, private = "seen\n", "private\n"
	replace := func(tt target, tmp *os.File) error { return tt.replace(tmp, []byte("new\n")) }
	overwrite := func(tt target, _ *os.File) error { return tt.overwrite([]byte("new\n")) }
	attributes := func(tt target, tmp *os.File) error {
		if !canReplace(tt.path, tt.info, tmp) {
			t.Error("the temporary file isn't good enough")
		}
		return nil
	}
	tests := []struct {
		name  string
		tmp   bool // that is swapped, and not the file
		force bool
		save  func(target, *os.File) error
		want  error
	}{
		{"temporary file", true, false, replace, nil},
		{"file to replace", false, false, replace, ErrChanged},
		{"file to replace, forced", false, true, replace, nil},
		{"file to write to", false, false, overwrite, ErrChanged},
		{"file to write to, forced", false, true, overwrite, ErrChanged},
		{"file with attributes", false, false, attributes, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			path, victim := filepath.Join(dir, "f"), filepath.Join(t.TempDir(), "victim")
			write(t, path, text, 0o666)
			write(t, victim, private, 0o600)
			info, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			tmp, err := os.CreateTemp(dir, "tmp")
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tmp.Close() }()
			swapped := path
			if tt.tmp {
				swapped = tmp.Name()
			}
			if err := errors.Join(os.Remove(swapped), os.Symlink(victim, swapped)); err != nil {
				t.Fatal(err)
			}
			if err := tt.save(target{path, info, stampOf([]byte(text)), tt.force}, tmp); !errors.Is(err, tt.want) {
				t.Errorf("got %v, want %v", err, tt.want)
			}
			if got := contents(t, victim); got != private {
				t.Errorf("the other file now holds %q", got)
			}
			if fi, err := os.Stat(victim); err != nil || fi.Mode().Perm() != 0o600 {
				t.Errorf("the other file's mode is %v (%v)", fi.Mode(), err)
			}
		})
	}
}

// If the file can't be read any more, there is no telling whether it changed.
func TestSaveOverUnreadable(t *testing.T) {
	skipIfPermissionsIgnored(t)
	path := filepath.Join(t.TempDir(), "f")
	write(t, path, "a\n", 0o644)
	b := load(t, path)
	b.Insert(Pos{}, "b")
	if err := os.Chmod(path, 0o200); err != nil {
		t.Fatal(err)
	}
	if err := b.Save(false); !errors.Is(err, fs.ErrPermission) || !b.Modified() {
		t.Errorf("got %v, want a permission error", err)
	}
	if err := b.Save(true); err != nil || b.Modified() {
		t.Errorf("forced: got %v", err)
	}
}

// A read-only file with other hard links can't be replaced or written to.
func TestReadOnlyHardLink(t *testing.T) {
	skipIfPermissionsIgnored(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "f")
	write(t, path, "a\n", 0o444)
	if err := os.Link(path, filepath.Join(dir, "other")); err != nil {
		t.Fatal(err)
	}
	b := load(t, path)
	b.Insert(Pos{}, "b")
	if err := b.Save(true); !errors.Is(err, fs.ErrPermission) {
		t.Errorf("got %v, want a permission error", err)
	}
	if !b.Modified() {
		t.Error("a failed save must leave the buffer modified")
	}
	onlyFiles(t, dir, 2)
}
