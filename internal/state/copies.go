package state

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	forgotten = 90 * 24 * time.Hour // the age at which a copy nobody asked for goes
	leftover  = time.Hour           // the same for anything else that was left behind
	longName  = 100                 // in bytes, and systems allow 255 for all of it
)

// Copies of unsaved text are for when goedit is killed or the power goes, and
// there is no time to save anything.
//
// Every run of goedit has a number. It names the run's copies, and a file that
// the run keeps locked for as long as it lasts. The system lets go of the lock
// whatever becomes of goedit, so others can tell whose copies are left over.
var (
	copyName = regexp.MustCompile(`^([0-9a-f]{16})-([0-9]+)-[0-9]+-`)
	runName  = regexp.MustCompile(`^([0-9]+)\.(?:lock|tmp)$`)
)

func (s *Store) copies() string { return filepath.Join(s.dir, "recovery") }

// Write keeps a copy of what a file is to hold, in place of the last one with
// the same id. path is the file's full path, with symlinks followed.
//
// Files in temporary folders are left out, because that is where other programs
// put secrets to be edited.
func (s *Store) Write(id int, path string, data []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.off || s.over || s.temporary(path) {
		return nil
	}
	if s.lock == nil {
		if err := s.start(); err != nil {
			return err
		}
	}
	name := filepath.Join(s.copies(), fmt.Sprintf("%s-%s-%d-%s", key(path), s.run, id, short(filepath.Base(path))))
	tmp := filepath.Join(s.copies(), s.run+".tmp")
	if err := replace(name, tmp, data); err != nil {
		return err
	}
	if old := s.kept[id]; old != "" && old != name {
		_ = os.Remove(old)
	}
	s.kept[id] = name
	return nil
}

// replace writes a file by way of another, so that there is a complete one at
// any moment.
func replace(name, tmp string, data []byte) error {
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err = errors.Join(err, f.Sync(), f.Close()); err == nil {
		err = os.Rename(tmp, name)
	}
	if err != nil {
		_ = os.Remove(tmp)
	}
	return err
}

// Drop deletes the copy with an id, if there is one.
func (s *Store) Drop(id int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if name := s.kept[id]; name != "" {
		_ = os.Remove(name)
		delete(s.kept, id)
	}
}

// Find returns the paths of the copies of a file that were left behind by runs
// of goedit that are over.
func (s *Store) Find(path string) []string {
	entries, _ := os.ReadDir(s.copies()) // if this fails, there is nothing to offer
	var found []string
	for _, e := range entries {
		if m := copyName.FindStringSubmatch(e.Name()); m != nil && m[1] == key(path) && !s.running(m[2]) {
			found = append(found, filepath.Join(s.copies(), e.Name()))
		}
	}
	return found
}

// Close deletes this run's copies, for when all is saved or not wanted.
func (s *Store) Close() { s.end(true) }

// Leave ends this run and leaves its copies for others to find.
func (s *Store) Leave() { s.end(false) }

func (s *Store) end(clean bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if clean {
		for _, name := range s.kept {
			_ = os.Remove(name)
		}
	}
	if s.lock != nil {
		_ = s.lock.Close()
		_ = os.Remove(s.lock.Name())
	}
	s.lock, s.kept, s.over = nil, nil, true
}

// start gives this run its number, and tidies up after others.
func (s *Store) start() error {
	if err := os.MkdirAll(s.copies(), 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(s.copies(), "*.lock")
	if err != nil {
		return err
	}
	lock(f, true) // which nobody else has, as it is new
	s.lock, s.run = f, strings.TrimSuffix(filepath.Base(f.Name()), ".lock")
	s.sweep()
	return nil
}

// sweep deletes what runs that are over left behind long ago.
func (s *Store) sweep() {
	entries, _ := os.ReadDir(s.copies()) // there is always a next time
	for _, e := range entries {
		run, age := "", leftover
		if m := copyName.FindStringSubmatch(e.Name()); m != nil {
			run, age = m[2], forgotten
		} else if m := runName.FindStringSubmatch(e.Name()); m != nil {
			run = m[1]
		} else {
			continue // whatever it is, it isn't goedit's
		}
		if info, err := e.Info(); err == nil && time.Since(info.ModTime()) > age && !s.running(run) {
			_ = os.Remove(filepath.Join(s.copies(), e.Name()))
		}
	}
}

// running reports whether a run of goedit, which may be this one, isn't over.
func (s *Store) running(run string) bool {
	f, err := os.Open(filepath.Join(s.copies(), run+".lock"))
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	return !lock(f, false)
}

// key stands for a path in the name of its copies.
func key(path string) string { return fmt.Sprintf("%.8x", sha256.Sum256([]byte(path))) }

// short makes the name of a file fit into that of its copies, where it helps
// anyone who looks through them. The end says more than the start.
func short(name string) string {
	name = strings.ToValidUTF8(name, "_")
	for len(name) > longName {
		_, n := utf8.DecodeRuneInString(name)
		name = name[n:]
	}
	return name
}
