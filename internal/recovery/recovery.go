// Package recovery keeps copies of unsaved text in a folder of goedit's own,
// for when it is killed or the power goes and there is no time to save anything.
package recovery

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	forgotten = 90 * 24 * time.Hour // the age at which a copy nobody asked for goes
	leftover  = time.Hour           // the same for anything else that was left behind
	longName  = 100                 // in bytes, and systems allow 255 for all of it
)

// Every run of goedit has a number. It names the run's copies, and a file that
// the run keeps locked for as long as it lasts. The system lets go of the lock
// whatever becomes of goedit, so others can tell whose copies are left over.
var (
	copyName = regexp.MustCompile(`^([0-9a-f]{16})-([0-9]+)-[0-9]+-`)
	runName  = regexp.MustCompile(`^([0-9]+)\.(?:lock|tmp)$`)
)

// Store is where one run of goedit keeps its copies and finds those of others.
type Store struct {
	dir   string
	temps []string // folders whose files aren't copied
	user  int

	mu   sync.Mutex
	run  string
	lock *os.File // nil until there is something to keep
	kept map[int]string
	over bool
}

// New returns a store that uses a folder, which it creates when it needs to.
func New(dir string) *Store {
	return &Store{dir: dir, temps: temps(), user: os.Geteuid(), kept: map[int]string{}}
}

// Write keeps a copy of what a file is to hold, in place of the last one with
// the same id. path is the file's full path, with symlinks followed.
//
// Files in temporary folders are left out, because that is where other programs
// put secrets to be edited. So is everything if goedit runs as root in someone
// else's home, where it would leave folders that they can't write to.
func (s *Store) Write(id int, path string, data []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.over || s.temporary(path) || s.user == 0 && ownerOf(s.dir) != 0 {
		return nil
	}
	if s.lock == nil {
		if err := s.start(); err != nil {
			return err
		}
	}
	name := filepath.Join(s.dir, fmt.Sprintf("%s-%s-%d-%s", key(path), s.run, id, short(filepath.Base(path))))
	tmp := filepath.Join(s.dir, s.run+".tmp")
	if err := replace(name, tmp, data); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if old := s.kept[id]; old != "" && old != name {
		_ = os.Remove(old)
	}
	s.kept[id] = name
	return nil
}

// replace writes a file so that there is a complete one at any moment.
func replace(name, tmp string, data []byte) error {
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err = errors.Join(err, f.Sync(), f.Close()); err == nil {
		err = os.Rename(tmp, name)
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
	entries, _ := os.ReadDir(s.dir) // if this fails, there is nothing to offer
	var found []string
	for _, e := range entries {
		if m := copyName.FindStringSubmatch(e.Name()); m != nil && m[1] == key(path) && !s.running(m[2]) {
			found = append(found, filepath.Join(s.dir, e.Name()))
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
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(s.dir, "*.lock")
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
	entries, _ := os.ReadDir(s.dir) // there is always a next time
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
			_ = os.Remove(filepath.Join(s.dir, e.Name()))
		}
	}
}

// running reports whether a run of goedit, which may be this one, isn't over.
func (s *Store) running(run string) bool {
	f, err := os.Open(filepath.Join(s.dir, run+".lock"))
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	return !lock(f, false)
}

func (s *Store) temporary(path string) bool {
	return slices.ContainsFunc(s.temps, func(dir string) bool {
		rel, err := filepath.Rel(dir, path)
		return err == nil && filepath.IsLocal(rel)
	})
}

// temps returns the folders for temporary files, some of which only exist in
// memory.
func temps() []string {
	var all []string
	for _, dir := range []string{os.TempDir(), "/tmp", "/var/tmp", "/dev/shm", os.Getenv("XDG_RUNTIME_DIR")} {
		if real, err := filepath.EvalSymlinks(dir); err == nil && dir != "" {
			all = append(all, real)
		}
	}
	return all
}

// ownerOf returns who owns a folder, or the closest one above it if it doesn't
// exist yet.
func ownerOf(dir string) int {
	info, err := os.Stat(dir)
	for err != nil && dir != filepath.Dir(dir) {
		dir = filepath.Dir(dir)
		info, err = os.Stat(dir)
	}
	return owner(info)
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
