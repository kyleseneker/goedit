package buffer

import (
	"cmp"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/kyleseneker/goedit/internal/diff"
)

var (
	// ErrChanged means the file was modified by something else since it was
	// read, so saving would discard that change.
	ErrChanged = errors.New("it has changed on disk")
	// ErrExists means saving would overwrite a file that was never opened.
	ErrExists = errors.New("file already exists")
	// ErrNoName means the buffer has no file name to save to.
	ErrNoName = errors.New("no file name")
)

// stamp identifies what a file on disk held. The zero value means there was no
// file. It goes by contents, because a change needn't show in the size and time
// of a file, and a new time needn't mean a change.
type stamp struct {
	exists bool
	sum    [sha256.Size]byte
}

func stampOf(data []byte) stamp { return stamp{true, sha256.Sum256(data)} }

// check returns an error if a file isn't as it was. One that is gone is fine, as
// there is nothing left to lose.
func (s stamp) check(path string) error {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	if s.sum != [sha256.Size]byte(h.Sum(nil)) {
		return ErrChanged
	}
	return nil
}

// Load reads a file. A path that doesn't exist gives an empty buffer that will
// create it on saving. Any other problem is an error: handing back an empty
// buffer for a file that couldn't be read would invite overwriting it.
func Load(path string) (*Buffer, error) {
	data, disk, err := readFile(path)
	if err != nil {
		return nil, err
	}
	return loaded(path, data, disk), nil
}

func loaded(path string, data []byte, disk stamp) *Buffer {
	b := New(path)
	b.decode(data)
	b.disk = disk
	return b
}

// readFile returns what a file holds. One that doesn't exist holds nothing.
func readFile(path string) ([]byte, stamp, error) {
	// Check before opening, because opening a pipe can block forever.
	fi, err := os.Stat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, stamp{}, nil
	case err != nil:
		return nil, stamp{}, err
	case fi.IsDir():
		return nil, stamp{}, fmt.Errorf("%s is a directory", path)
	case !fi.Mode().IsRegular():
		return nil, stamp{}, fmt.Errorf("%s is not a regular file", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, stamp{}, err
	}
	return data, stampOf(data), nil
}

// Newer returns a function that reads the file again. It gives nil if the file
// still holds what it did when the buffer last read or wrote it. If the file is
// gone, it gives a buffer that is new. Reading can take a while, so the function
// may be called on another goroutine.
func (b *Buffer) Newer() func() (*Buffer, error) {
	path, seen := b.Path, b.disk
	return func() (*Buffer, error) {
		data, now, err := readFile(path)
		if err != nil || now == seen {
			return nil, err
		}
		return loaded(path, data, now), nil
	}
}

// SameAs reports whether two buffers were read from files that held the same.
func (b *Buffer) SameAs(other *Buffer) bool { return b.disk == other.disk }

// Reread takes on what was read from the buffer's file later on. That can be
// undone, which leaves the old text to be saved like any other change.
func (b *Buffer) Reread(now *Buffer, cursor Pos) []diff.Hunk {
	hunks := b.Become(now, cursor)
	b.disk = now.disk
	b.saved()
	return hunks
}

// IsNew reports whether the buffer has no file on disk yet.
func (b *Buffer) IsNew() bool { return !b.disk.exists }

// CheckDisk returns an error if the file is no longer as it was when it was last
// read or written.
func (b *Buffer) CheckDisk() error { return b.disk.check(b.Path) }

// Save writes the buffer to its own file. Unless force is set, it refuses to
// overwrite changes made by something else or a file marked read-only.
func (b *Buffer) Save(force bool) error {
	if b.Path == "" {
		return ErrNoName
	}
	data := b.Bytes()
	if err := writeFile(b.Path, data, b.disk, force); err != nil {
		return err
	}
	b.disk = stampOf(data)
	b.saved()
	return nil
}

// SaveAs writes the buffer to another path. A buffer without a name takes that
// path as its own; otherwise it writes a copy and stays with its own file.
func (b *Buffer) SaveAs(path string, force bool) error {
	if b.Path == "" || samePath(b.Path, path) {
		old := b.Path
		b.Path = path
		if err := b.Save(force); err != nil {
			b.Path = old
			return err
		}
		return nil
	}
	return writeFile(path, b.Bytes(), stamp{}, force)
}

const (
	recoverySuffix = ".goedit-save"
	untitled       = "untitled" // what a file without a name is rescued as
)

// Recovered returns the paths of what was rescued from earlier crashes while
// editing this file, the latest first.
func (b *Buffer) Recovered() []string {
	base := cmp.Or(b.Path, untitled) + recoverySuffix
	dir, name := filepath.Split(base)
	entries, _ := os.ReadDir(cmp.Or(dir, ".")) // if this fails, there is nothing to offer
	type rescued struct {
		path string
		time time.Time
	}
	var all []rescued
	for _, entry := range entries {
		rest, ok := strings.CutPrefix(entry.Name(), name)
		if !ok || rest != "" && (rest[0] != '.' || strings.Trim(rest[1:], "0123456789") != "") {
			continue
		}
		if info, err := entry.Info(); err == nil && info.Mode().IsRegular() {
			all = append(all, rescued{base + rest, info.ModTime()})
		}
	}
	slices.SortStableFunc(all, func(a, b rescued) int { return b.time.Compare(a.time) })
	var paths []string
	for _, r := range all {
		paths = append(paths, r.path)
	}
	return paths
}

// WriteRecovery saves the text beside its file after a crash, never replacing
// anything, and returns the path used.
func (b *Buffer) WriteRecovery() (string, error) {
	base := cmp.Or(b.Path, untitled)
	var err error
	for _, dir := range []string{filepath.Dir(base), os.TempDir()} {
		for i := range 100 {
			name := filepath.Join(dir, filepath.Base(base)+recoverySuffix)
			if i > 0 {
				name = fmt.Sprintf("%s.%d", name, i)
			}
			var f *os.File
			f, err = os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
			if errors.Is(err, fs.ErrExist) {
				continue
			}
			if err == nil {
				if err = writeAndClose(f, b.Bytes()); err == nil {
					return name, nil
				}
			}
			break // this directory is no good
		}
	}
	return "", err
}

func samePath(a, b string) bool {
	if filepath.Clean(a) == filepath.Clean(b) {
		return true
	}
	fa, errA := os.Stat(a)
	fb, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(fa, fb)
}

// writeFile replaces a file's contents. Where it can, it writes a new file and
// renames it into place, so that a crash or full disk leaves the original
// intact. Renaming would break hard links and change ownership, so those files
// are written in place instead.
//
// Unless force is set, the file has to be as it was last seen. That is checked
// at the last moment, which leaves other programs next to no time to get in
// between, though no system offers a way to rule it out.
func writeFile(path string, data []byte, seen stamp, force bool) error {
	path = follow(path)
	fi, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return create(path, data)
	}
	if err != nil {
		return err
	}
	if !seen.exists && !force {
		return ErrExists
	}
	if !fi.Mode().IsRegular() {
		return fmt.Errorf("%s is not a regular file", path)
	}
	// Renaming only needs permission on the directory, so it would happily
	// replace a read-only file. Ask for write access to the file itself first.
	probe, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil && !force {
		return err
	}
	if err == nil {
		_ = probe.Close()
	}
	check := func() error {
		err := seen.check(path)
		if errors.Is(err, ErrChanged) && stampOf(data).check(path) == nil {
			return nil // to what is being saved
		}
		return err
	}
	if force {
		check = func() error { return nil }
	}
	if tmp, err := os.CreateTemp(filepath.Dir(path), ".goedit-*"); err == nil {
		if canReplace(path, fi, tmp) {
			return replaceVia(tmp, path, data, fi.Mode().Perm(), check)
		}
		_ = tmp.Close()
		_ = os.Remove(tmp.Name())
	}
	if err := check(); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_TRUNC, 0)
	if err != nil {
		return err
	}
	return writeAndClose(f, data)
}

// follow returns what a path leads to by way of symlinks, so that they aren't
// themselves replaced. The file at the end needn't exist.
func follow(path string) string {
	for range 100 { // in case they go in a circle
		if real, err := filepath.EvalSymlinks(path); err == nil {
			return real
		}
		to, err := os.Readlink(path)
		if err != nil {
			break
		}
		if !filepath.IsAbs(to) {
			dir, _ := filepath.Split(path)
			to = dir + to // not joined, as ".." may come after another link
		}
		path = to
	}
	return path
}

// create writes a file that doesn't exist. If it turns out to after all, it is
// left alone.
func create(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o666)
	if errors.Is(err, fs.ErrExist) {
		return ErrExists
	}
	if err != nil {
		return err
	}
	return fill(f, data)
}

// fill writes a new file, or removes it again if that fails.
func fill(f *os.File, data []byte) error {
	err := writeAndClose(f, data)
	if err != nil {
		_ = os.Remove(f.Name())
	}
	return err
}

func replaceVia(tmp *os.File, path string, data []byte, perm fs.FileMode, check func() error) error {
	err := writeAndClose(tmp, data)
	if err == nil {
		err = os.Chmod(tmp.Name(), perm)
	}
	if err == nil {
		err = check()
	}
	if err == nil {
		err = os.Rename(tmp.Name(), path)
	}
	if err != nil {
		_ = os.Remove(tmp.Name())
	}
	return err
}

func writeAndClose(f *os.File, data []byte) error {
	_, err := f.Write(data)
	return errors.Join(err, f.Sync(), f.Close())
}
