package buffer

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

var (
	// ErrChanged means the file was modified by something else since it was
	// read, so saving would discard that change.
	ErrChanged = errors.New("file has changed on disk since it was opened")
	// ErrExists means saving would overwrite a file that was never opened.
	ErrExists = errors.New("file already exists")
	// ErrNoName means the buffer has no file name to save to.
	ErrNoName = errors.New("no file name")
)

// stamp identifies the version of a file on disk. The zero value means there
// was no file.
type stamp struct {
	exists  bool
	size    int64
	modTime int64
}

func stampOf(fi fs.FileInfo) stamp { return stamp{true, fi.Size(), fi.ModTime().UnixNano()} }

// Load reads a file. A path that doesn't exist gives an empty buffer that will
// create it on saving. Any other problem is an error: handing back an empty
// buffer for a file that couldn't be read would invite overwriting it.
func Load(path string) (*Buffer, error) {
	b := New(path)
	// Check before opening, because opening a pipe can block forever.
	fi, err := os.Stat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return b, nil
	case err != nil:
		return nil, err
	case fi.IsDir():
		return nil, fmt.Errorf("%s is a directory", path)
	case !fi.Mode().IsRegular():
		return nil, fmt.Errorf("%s is not a regular file", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	b.decode(data)
	// The stamp is from before the read, so a change made in between is noticed
	// when saving rather than overwritten.
	b.disk = stampOf(fi)
	return b, nil
}

// IsNew reports whether the buffer has no file on disk yet.
func (b *Buffer) IsNew() bool { return !b.disk.exists }

// Save writes the buffer to its own file. Unless force is set, it refuses to
// overwrite changes made by something else or a file marked read-only.
func (b *Buffer) Save(force bool) error {
	if b.Path == "" {
		return ErrNoName
	}
	if !force {
		fi, err := os.Stat(b.Path)
		switch {
		case err == nil && !b.disk.exists:
			return ErrExists
		case err == nil && stampOf(fi) != b.disk:
			return ErrChanged
		case err != nil && !errors.Is(err, fs.ErrNotExist):
			return err
		}
	}
	if err := writeFile(b.Path, b.Bytes(), force); err != nil {
		return err
	}
	if fi, err := os.Stat(b.Path); err == nil {
		b.disk = stampOf(fi)
	}
	b.savedAt = len(b.undo)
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
	if _, err := os.Stat(path); err == nil && !force {
		return ErrExists
	}
	return writeFile(path, b.Bytes(), force)
}

const recoverySuffix = ".goedit-save"

// Recovered returns the path of text rescued from an earlier crash while
// editing this file, or "" if there is none.
func (b *Buffer) Recovered() string {
	if name := b.Path + recoverySuffix; b.Path != "" {
		if _, err := os.Stat(name); err == nil {
			return name
		}
	}
	return ""
}

// WriteRecovery saves the text beside its file after a crash, never replacing
// anything, and returns the path used.
func (b *Buffer) WriteRecovery() (string, error) {
	base := b.Path
	if base == "" {
		base = "untitled"
	}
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
func writeFile(path string, data []byte, force bool) error {
	// Write through a symlink rather than replacing it.
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	fi, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o666)
		if err != nil {
			return err
		}
		return writeAndClose(f, data)
	}
	if err != nil {
		return err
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
	if tmp, err := os.CreateTemp(filepath.Dir(path), ".goedit-*"); err == nil {
		if canReplace(path, fi, tmp) {
			return replaceVia(tmp, path, data, fi.Mode().Perm())
		}
		_ = tmp.Close()
		_ = os.Remove(tmp.Name())
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_TRUNC, 0)
	if err != nil {
		return err
	}
	return writeAndClose(f, data)
}

func replaceVia(tmp *os.File, path string, data []byte, perm fs.FileMode) error {
	err := writeAndClose(tmp, data)
	if err == nil {
		err = os.Chmod(tmp.Name(), perm)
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
