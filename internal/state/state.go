// Package state is what goedit keeps on disk for itself, in a folder that only
// the user can read: copies of unsaved text, and what to remember until the
// next time.
package state

import (
	"os"
	"path/filepath"
	"slices"
	"sync"
)

// Store is that folder, as one run of goedit uses it.
type Store struct {
	dir   string
	off   bool     // it isn't to be used
	temps []string // folders with files that are left out

	mu   sync.Mutex
	run  string
	lock *os.File // nil until there is a copy to keep
	kept map[int]string
	over bool
}

// New returns a store that uses a folder, which it creates when it needs to. If
// dir is "", it keeps nothing.
//
// Nor does it if goedit runs as root in someone else's home, as sudo may have
// it, where it would leave files that they can't write to.
func New(dir string) *Store {
	off := dir == "" || os.Geteuid() == 0 && ownerOf(dir) != 0
	return &Store{dir: dir, off: off, temps: temps(), kept: map[int]string{}}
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
