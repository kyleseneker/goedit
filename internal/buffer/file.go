package buffer

import (
	"cmp"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/kyleseneker/goedit/internal/diff"
)

var (
	// ErrChanged means the file was modified by something else since it was
	// read, so saving would discard that change.
	ErrChanged = errors.New("it has changed on disk")
	// ErrElsewhere means the path leads to another place than when the file was
	// read, because something put a symlink there or changed one.
	ErrElsewhere = errors.New("it leads somewhere else now")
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
	return s.checkFile(f)
}

// checkFile does so for a file that is open, from its start and without moving on in it.
func (s stamp) checkFile(f *os.File) error {
	h := sha256.New()
	if _, err := io.Copy(h, io.NewSectionReader(f, 0, math.MaxInt64)); err != nil {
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
	data, disk, real, err := readFile(path)
	if err != nil {
		return nil, err
	}
	return loaded(path, data, disk, real), nil
}

func loaded(path string, data []byte, disk stamp, real string) *Buffer {
	b := New(path)
	b.decode(data)
	b.disk, b.real = disk, real
	return b
}

// readFile returns what a file holds, and where the path leads. A file that
// doesn't exist holds nothing.
func readFile(path string) (data []byte, disk stamp, real string, err error) {
	// Check before opening, because opening a pipe can block forever.
	fi, err := os.Stat(path)
	real = follow(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, stamp{}, real, nil
	case err != nil:
		return nil, stamp{}, "", err
	case fi.IsDir():
		return nil, stamp{}, "", fmt.Errorf("%s is a directory", path)
	case !fi.Mode().IsRegular():
		return nil, stamp{}, "", fmt.Errorf("%s is not a regular file", path)
	}
	// Read what it was found to lead to, or else that needn't be where the
	// contents are from.
	if data, err = os.ReadFile(real); err != nil {
		return nil, stamp{}, "", err
	}
	return data, stampOf(data), real, nil
}

// Newer returns a function that reads the file again. It gives nil if the file
// still holds what it did when the buffer last read or wrote it. If the file is
// gone, it gives a buffer that is new. Reading can take a while, so the function
// may be called on another goroutine.
func (b *Buffer) Newer() func() (*Buffer, error) {
	path, seen := b.Path, b.disk
	return func() (*Buffer, error) {
		data, now, real, err := readFile(path)
		if err != nil || now == seen {
			return nil, err
		}
		return loaded(path, data, now, real), nil
	}
}

// SameAs reports whether two buffers were read from files that held the same.
func (b *Buffer) SameAs(other *Buffer) bool { return b.disk == other.disk }

// Reread takes on what was read from the buffer's file later on. That can be
// undone, which leaves the old text to be saved like any other change. If the
// path leads somewhere else by now, saving there still takes the user to agree.
func (b *Buffer) Reread(now *Buffer, cursor Pos) []diff.Hunk {
	hunks := b.Become(now, cursor)
	b.disk = now.disk
	b.saved()
	return hunks
}

// Follow agrees to where the path led when another buffer was read from it.
func (b *Buffer) Follow(now *Buffer) { b.real = now.real }

// IsNew reports whether the buffer has no file on disk yet.
func (b *Buffer) IsNew() bool { return !b.disk.exists }

// CheckDisk returns an error if the file is no longer as it was when it was last
// read or written.
func (b *Buffer) CheckDisk() error { return b.disk.check(b.Path) }

// Save writes the buffer to its own file. Unless force is set, it refuses to
// overwrite changes made by something else or a file marked read-only, and to
// write anywhere but where the path led when the file was read.
func (b *Buffer) Save(force bool) error {
	if b.Path == "" {
		return ErrNoName
	}
	real, err := resolve(b.Path)
	if err != nil {
		return err
	}
	if b.real != "" && !samePlace(b.real, real) && !force {
		// Whoever put a link there may want a file to be written in the user's
		// name, in a place where they can't.
		return fmt.Errorf("%w, to %s", ErrElsewhere, real)
	}
	data := b.Bytes()
	if err := writeFile(real, data, b.disk, force); err != nil {
		return err
	}
	b.disk, b.real = stampOf(data), real
	b.saved()
	return nil
}

// SaveAs writes the buffer to another path. A buffer without a name takes that
// path as its own; otherwise it writes a copy and stays with its own file.
func (b *Buffer) SaveAs(path string, force bool) error {
	if b.Path == "" || samePath(b.Path, path) {
		return b.MoveTo(path, force)
	}
	real, err := resolve(path)
	if err != nil {
		return err
	}
	return writeFile(real, b.Bytes(), stamp{}, force)
}

// MoveTo writes the buffer to a path that is its own from then on. The file it
// had before stays as it is.
func (b *Buffer) MoveTo(path string, force bool) error {
	old, disk, real := b.Path, b.disk, b.real
	if !samePath(old, path) {
		b.disk = stamp{}
	}
	if filepath.Clean(old) != filepath.Clean(path) {
		b.real = ""
	}
	b.Path = path
	err := b.Save(force)
	if err != nil {
		b.Path, b.disk, b.real = old, disk, real
	}
	return err
}

const recoverySuffix = ".goedit-save"

// Untitled is what a file without a name is rescued as.
const Untitled = "untitled"

// Recovered returns the paths of what was rescued from earlier crashes while
// editing this file.
func (b *Buffer) Recovered() []string {
	base := cmp.Or(b.Path, Untitled) + recoverySuffix
	dir, name := filepath.Split(base)
	entries, _ := os.ReadDir(cmp.Or(dir, ".")) // if this fails, there is nothing to offer
	var paths []string
	for _, entry := range entries {
		rest, ok := strings.CutPrefix(entry.Name(), name)
		if ok && entry.Type().IsRegular() && (rest == "" || rest[0] == '.' && strings.Trim(rest[1:], "0123456789") == "") {
			paths = append(paths, base+rest)
		}
	}
	return paths
}

// WriteRecovery saves the text beside its file after a crash, never replacing
// anything, and returns the path used.
func (b *Buffer) WriteRecovery() (string, error) {
	base := cmp.Or(b.Path, Untitled)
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

// samePlace compares two paths that have no symlinks in them. They may differ in
// capitals where those don't matter. Windows gives the name of a file that exists
// with the ones that it has, and not as it was typed. Elsewhere, only the disk
// knows whether they matter.
func samePlace(a, b string) bool {
	return a == b || strings.EqualFold(a, b) && (runtime.GOOS == "windows" || samePath(a, b))
}

func samePath(a, b string) bool {
	if filepath.Clean(a) == filepath.Clean(b) {
		return true
	}
	fa, errA := os.Stat(a)
	fb, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(fa, fb)
}

// resolve returns what a path leads to by way of symlinks, so that they aren't
// themselves replaced. The file at the end needn't exist. It is an error if the
// system doesn't let the user follow them, as may be so for someone else's.
func resolve(path string) (string, error) {
	if _, err := os.Stat(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	return follow(path), nil
}

// writeFile replaces the contents of a file, given by a path without symlinks.
// Where it can, it writes a new file and renames it into place, so that a crash
// or full disk leaves the original intact. Renaming would break hard links and
// change ownership, so those files are written in place instead.
//
// Unless force is set, the file has to be as it was last seen. That is checked
// at the last moment, which leaves other programs next to no time to get in
// between, though no system offers a way to rule it out.
//
// If others may write to the folder, they can put another file in the place of
// any in there, or a link to one that is none of their business. So what happens
// to a file happens to one that is open, and not to whatever has its name.
func writeFile(path string, data []byte, seen stamp, force bool) error {
	fi, err := os.Lstat(path)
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
	t := target{path, fi, seen, force}
	if tmp, err := os.CreateTemp(filepath.Dir(path), tempPrefix+"*"); err == nil {
		if canReplace(path, fi, tmp) {
			return t.replace(tmp, data)
		}
		_ = tmp.Close()
		_ = os.Remove(tmp.Name())
	}
	return t.overwrite(data)
}

// tempPrefix starts the name of the file that a save writes next to the real
// one, to put in its place. Digits follow it, and nothing else.
const tempPrefix = ".goedit-"

// IsTemp reports whether a file name, without its folder, is that of such a
// file. It is gone a moment later, so nothing that lists files should show it.
func IsTemp(name string) bool {
	digits, ok := strings.CutPrefix(name, tempPrefix)
	return ok && digits != "" && strings.Trim(digits, "0123456789") == ""
}

// target is a file to save to, as it was when that began.
type target struct {
	path  string
	info  fs.FileInfo
	seen  stamp
	force bool
}

// check returns an error if a file that was opened at the path isn't the target,
// or if saving data to it would lose something.
func (t target) check(f *os.File, data []byte) error {
	if now, err := f.Stat(); err != nil || !os.SameFile(t.info, now) {
		return cmp.Or(err, ErrChanged)
	}
	if t.force {
		return nil
	}
	err := t.seen.checkFile(f)
	if errors.Is(err, ErrChanged) && stampOf(data).checkFile(f) == nil {
		return nil // it holds that already
	}
	return err
}

// replace puts another file with the data in the target's place. If the system
// won't have that, it writes the data to the target itself. macOS can forbid
// deleting a file, for one, and in a container a file can be a mount of its own.
func (t target) replace(tmp *os.File, data []byte) error {
	err := errors.Join(tmp.Chmod(t.info.Mode().Perm()), writeAndClose(tmp, data))
	if err == nil && !t.force {
		var f *os.File
		if f, err = os.Open(t.path); err == nil {
			err = t.check(f, data)
			_ = f.Close()
		} else if errors.Is(err, fs.ErrNotExist) {
			err = nil // it is gone, so there is nothing to lose
		}
	}
	if err == nil && swap(tmp.Name(), t.path) == nil {
		return nil
	}
	_ = os.Remove(tmp.Name())
	if err == nil {
		err = t.overwrite(data)
	}
	return err
}

// overwrite writes the data to the target itself.
func (t target) overwrite(data []byte) error {
	flag := os.O_RDWR
	if t.force {
		flag = os.O_WRONLY // it needn't be possible to read it
	}
	f, err := os.OpenFile(t.path, flag, 0)
	if err != nil {
		return err
	}
	if err = t.check(f, data); err == nil {
		err = f.Truncate(0)
	}
	if err != nil {
		_ = f.Close()
		return err
	}
	return writeAndClose(f, data)
}

// follow does so even if the system wouldn't. The result is the same whether the
// file at the end exists or not, and its folders too.
func follow(path string) string { return followTo(path, 255) }

// followTo gives up after a number of steps, as links can go in a circle, or
// into themselves for ever.
func followTo(path string, steps int) string {
	real, err := filepath.EvalSymlinks(path)
	dir, name := filepath.Split(path)
	if err == nil || name == "" || steps == 0 {
		return cmp.Or(real, path)
	}
	if to, err := os.Readlink(path); err == nil {
		if !filepath.IsAbs(to) {
			to = dir + to // not joined, as ".." may come after another link
		}
		return followTo(to, steps-1)
	}
	return filepath.Join(followTo(filepath.Dir(path), steps-1), name)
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

func writeAndClose(f *os.File, data []byte) error {
	_, err := f.Write(data)
	return errors.Join(err, f.Sync(), f.Close())
}
