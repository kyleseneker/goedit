package state

import (
	"crypto/rand"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"time"
)

// Memory is what goedit remembers from one time to the next.
//
// Older and newer versions share the file that it is in, so what a field means
// can't change. Anything new gets a field of its own, which older ones keep.
type Memory struct {
	Files   []Place             `json:"files"`   // the one used last is at the end
	History map[string][]string `json:"history"` // by what it was typed after, the latest at the end
	Marks   map[string]Place    `json:"marks"`   // by name; one without a path is there no longer
	Allowed map[string]bool     `json:"allowed"` // the projects that language servers may run code from
}

// Place is where the cursor was in a file, counting lines from 0 and bytes
// within the line.
type Place struct {
	Path string `json:"path"` // in full, with symlinks followed
	Line int    `json:"line"`
	Col  int    `json:"col"`
}

// There is a limit to how far back anyone wants to go.
const (
	maxFiles   = 500
	maxHistory = 200
)

// patience is how long to wait while nobody gets a turn to write.
const patience = 2 * time.Second

// Older versions all used the name without anything in the middle.
var memoryTemp = regexp.MustCompile(`^memory\.json\.(?:[0-9A-Z]+\.)?tmp$`)

// Place returns where the cursor was in a file.
func (m *Memory) Place(path string) (Place, bool) {
	i := slices.IndexFunc(m.Files, func(p Place) bool { return p.Path == path })
	if i < 0 {
		return Place{}, false
	}
	return m.Files[i], true
}

// Visit makes a place the latest one, instead of any other in the same file.
func (m *Memory) Visit(p Place) {
	m.Files = latest(m.Files, p, maxFiles, func(q Place) bool { return q.Path == p.Path })
}

// Type adds a line to a history, or moves it to the end if it is in there.
func (m *Memory) Type(after, line string) {
	if m.History == nil {
		m.History = map[string][]string{}
	}
	m.History[after] = latest(m.History[after], line, maxHistory, func(s string) bool { return s == line })
}

// Mark gives a mark a place, or takes it away if that has no path.
func (m *Memory) Mark(name string, p Place) {
	if m.Marks == nil {
		m.Marks = map[string]Place{}
	}
	m.Marks[name] = p
}

// Allow has language servers run code from a project, or no longer.
func (m *Memory) Allow(root string, ok bool) {
	if m.Allowed == nil {
		m.Allowed = map[string]bool{}
	}
	m.Allowed[root] = ok
}

func latest[T any](all []T, one T, most int, same func(T) bool) []T {
	all = append(slices.DeleteFunc(slices.Clone(all), same), one)
	return all[max(0, len(all)-most):]
}

// Add puts what happened later on top.
func (m *Memory) Add(later Memory) {
	for _, p := range later.Files {
		m.Visit(p)
	}
	for after, lines := range later.History {
		for _, line := range lines {
			m.Type(after, line)
		}
	}
	for name, p := range later.Marks {
		if m.Mark(name, p); p.Path == "" {
			delete(m.Marks, name)
		}
	}
	for root, ok := range later.Allowed {
		if m.Allow(root, ok); !ok {
			delete(m.Allowed, root)
		}
	}
}

func (s *Store) memory() string { return filepath.Join(s.dir, "memory.json") }

// Recall returns what is remembered, which is nothing if it can't be read.
func (s *Store) Recall() Memory {
	var m Memory
	if data, err := os.ReadFile(s.memory()); err != nil || json.Unmarshal(data, &m) != nil {
		return Memory{}
	}
	return m
}

// Remember adds to what is remembered, except for temporary files.
func (s *Store) Remember(m Memory) error {
	m.Files = slices.DeleteFunc(slices.Clone(m.Files), func(p Place) bool { return s.temporary(p.Path) })
	m.Marks = maps.Clone(m.Marks)
	maps.DeleteFunc(m.Marks, func(_ string, p Place) bool { return p.Path != "" && s.temporary(p.Path) })
	// Anyone could make the same folder again, and put something else in it.
	m.Allowed = maps.Clone(m.Allowed)
	maps.DeleteFunc(m.Allowed, func(root string, _ bool) bool { return s.temporary(root) })
	if s.off || len(m.Files) == 0 && len(m.History) == 0 && len(m.Marks) == 0 && len(m.Allowed) == 0 {
		return nil
	}
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return err
	}
	// Several may be at it when their terminal closes, so they take turns.
	turn, err := os.OpenFile(s.memory()+".lock", os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return err
	}
	defer func() { _ = turn.Close() }()
	await(turn)
	s.tidy()
	all := s.Recall()
	all.Add(m)
	// These can't fail for what is in there. The fields that this version
	// doesn't know are the ones that stay as they are.
	fields := map[string]json.RawMessage{}
	if data, err := os.ReadFile(s.memory()); err == nil {
		_ = json.Unmarshal(data, &fields)
	}
	known, _ := json.Marshal(all)
	_ = json.Unmarshal(known, &fields)
	data, _ := json.MarshalIndent(fields, "", "\t")
	// Someone who didn't get a turn may be writing as well.
	return replace(s.memory(), s.memory()+"."+rand.Text()+".tmp", append(data, '\n'))
}

// await waits for a turn, however many others come first. Each of them leaves
// the time in the file, so if that stays the same, one is stuck. That shouldn't
// keep the rest from ending, so they go on without a turn.
func await(turn *os.File) {
	var last time.Time
	for since := time.Now(); time.Since(since) < patience; time.Sleep(10 * time.Millisecond) {
		if lock(turn, true) {
			now := time.Now()
			_ = os.Chtimes(turn.Name(), now, now) // without it, the others wait less
			return
		}
		if info, err := turn.Stat(); err == nil && !info.ModTime().Equal(last) {
			last, since = info.ModTime(), time.Now()
		}
	}
}

// tidy deletes what was left behind by those who were killed while writing.
func (s *Store) tidy() {
	entries, _ := os.ReadDir(s.dir) // there is always a next time
	for _, e := range entries {
		if info, err := e.Info(); err == nil && memoryTemp.MatchString(e.Name()) && time.Since(info.ModTime()) > leftover {
			_ = os.Remove(filepath.Join(s.dir, e.Name()))
		}
	}
}
