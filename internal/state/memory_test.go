package state

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestVisit(t *testing.T) {
	a, b, moved := Place{"/a", 1, 2}, Place{"/b", 3, 4}, Place{"/a", 5, 6}
	tests := []struct {
		name  string
		visit []Place
		want  []Place
	}{
		{"none", nil, nil},
		{"two", []Place{a, b}, []Place{a, b}},
		{"back in the first", []Place{a, b, moved}, []Place{b, moved}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var m Memory
			for _, p := range tt.visit {
				m.Visit(p)
			}
			if fmt.Sprint(m.Files) != fmt.Sprint(tt.want) {
				t.Errorf("got %v, want %v", m.Files, tt.want)
			}
			for _, p := range tt.want {
				if got, ok := m.Place(p.Path); got != p || !ok {
					t.Errorf("Place(%q) = %v, %v", p.Path, got, ok)
				}
			}
			if got, ok := m.Place("/c"); ok {
				t.Errorf("knows %v, where nobody was", got)
			}
		})
	}
}

func TestType(t *testing.T) {
	tests := []struct{ lines, want string }{
		{"a", "a"},
		{"a b", "a b"},
		{"a b a", "b a"},
		{"a a", "a"},
	}
	for _, tt := range tests {
		var m Memory
		m.Type("/", "other")
		for _, line := range strings.Fields(tt.lines) {
			m.Type(":", line)
		}
		if got := strings.Join(m.History[":"], " "); got != tt.want {
			t.Errorf("after %q there is %q, want %q", tt.lines, got, tt.want)
		}
	}
}

func TestLimits(t *testing.T) {
	var m Memory
	for i := range 600 {
		m.Visit(Place{Path: fmt.Sprint(i)})
		m.Type(":", fmt.Sprint(i))
	}
	if n := len(m.Files); n != maxFiles || m.Files[n-1].Path != "599" {
		t.Errorf("kept %d files, up to %q", n, m.Files[n-1].Path)
	}
	if h := m.History[":"]; len(h) != maxHistory || h[len(h)-1] != "599" {
		t.Errorf("kept %d lines, up to %q", len(h), h[len(h)-1])
	}
}

func TestRemember(t *testing.T) {
	a := Memory{Files: []Place{{"/a", 1, 2}, {"/b", 3, 4}}, History: map[string][]string{":": {"w", "q"}, "/": {"é<&>"}}}
	tests := []struct {
		name string
		then []Memory
		want string
	}{
		{"nothing", nil, "{[] map[] map[] map[]}"},
		{"nothing new", []Memory{{}}, "{[] map[] map[] map[]}"},
		{"once", []Memory{a}, "{[{/a 1 2} {/b 3 4}] map[/:[é<&>] ::[w q]] map[] map[]}"},
		{"and nothing new", []Memory{a, {}}, "{[{/a 1 2} {/b 3 4}] map[/:[é<&>] ::[w q]] map[] map[]}"},
		{"and more", []Memory{a, {Files: []Place{{"/a", 5, 6}}, History: map[string][]string{":": {"w", "x"}}}}, "{[{/b 3 4} {/a 5 6}] map[/:[é<&>] ::[q w x]] map[] map[]}"},
		{"only history", []Memory{{History: map[string][]string{":": {"w"}}}}, "{[] map[::[w]] map[] map[]}"},
		{"marks", []Memory{marks("A /a B /b"), marks("B /c C /d")}, "{[] map[] map[A:{/a 0 0} B:{/c 0 0} C:{/d 0 0}] map[]}"},
		{"projects", []Memory{allowed("/a", true), allowed("/b", true)}, "{[] map[] map[] map[/a:true /b:true]}"},
		{"a project taken away", []Memory{allowed("/a", true), allowed("/b", true), allowed("/a", false)}, "{[] map[] map[] map[/b:true]}"},
		{"a mark taken away", []Memory{marks("A /a B /b"), marks("B ")}, "{[] map[] map[A:{/a 0 0}] map[]}"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "state", "goedit")
			for _, m := range tt.then {
				if err := store(t, dir).Remember(m); err != nil {
					t.Fatal(err)
				}
			}
			if got := fmt.Sprint(store(t, dir).Recall()); got != tt.want {
				t.Errorf("got %s, want %s", got, tt.want)
			}
		})
	}
}

// Anyone can make a folder where the temporary ones are, once it is gone.
func TestRememberNoTemporaryProject(t *testing.T) {
	s := store(t, t.TempDir())
	s.temps = []string{filepath.FromSlash("/tmp")}
	for _, root := range []string{"/tmp/a", "/home/a"} {
		if err := s.Remember(allowed(filepath.FromSlash(root), true)); err != nil {
			t.Fatal(err)
		}
	}
	if got := s.Recall().Allowed; len(got) != 1 || !got[filepath.FromSlash("/home/a")] {
		t.Errorf("remembers %v", got)
	}
}

func allowed(root string, ok bool) Memory {
	var m Memory
	m.Allow(root, ok)
	return m
}

// marks makes a memory out of names and paths.
func marks(s string) Memory {
	var m Memory
	for all := strings.Split(s, " "); len(all) > 1; all = all[2:] {
		m.Mark(all[0], Place{Path: all[1]})
	}
	return m
}

// When a terminal closes, all that was in it ends at once.
func TestRememberTogether(t *testing.T) {
	dir := t.TempDir()
	var all sync.WaitGroup
	for i := range 20 {
		s := store(t, dir)
		all.Go(func() {
			if err := s.Remember(Memory{Files: []Place{{Path: fmt.Sprint("/", i)}}}); err != nil {
				t.Error(err)
			}
		})
	}
	all.Wait()
	if got := store(t, dir).Recall(); len(got.Files) != 20 {
		t.Errorf("only %d are remembered", len(got.Files))
	}
	if got := names(t, dir); got != "json lock" {
		t.Errorf("the folder has %q", got)
	}
}

// On a slow disk, it takes a while until all the others had their turn.
func TestRememberInTurn(t *testing.T) {
	s := store(t, t.TempDir())
	others := taken(t, s)
	done := make(chan error, 1)
	go func() { done <- s.Remember(Memory{Files: []Place{{Path: "/a"}}}) }()
	for range 6 { // which is longer than anyone waits for a single one
		time.Sleep(patience / 4)
		now := time.Now()
		if err := os.Chtimes(others.Name(), now, now); err != nil {
			t.Fatal(err)
		}
	}
	if got := s.Recall(); got.Files != nil {
		t.Errorf("remembers %v before its turn", got)
	}
	_ = others.Close()
	if err := <-done; err != nil || len(s.Recall().Files) != 1 {
		t.Errorf("got %v (%v)", s.Recall(), err)
	}
}

// One that is stuck doesn't keep the others from ending. They may lose what
// others remember then, but don't get in each other's way.
func TestRememberOutOfTurn(t *testing.T) {
	dir := t.TempDir()
	taken(t, store(t, dir))
	most := 20
	if os.PathSeparator != '/' {
		most = 1 // Windows can't replace a file that someone is reading
	}
	start := time.Now()
	var all sync.WaitGroup
	for i := range most {
		s := store(t, dir)
		all.Go(func() {
			if err := s.Remember(Memory{Files: []Place{{Path: fmt.Sprint("/", i)}}}); err != nil {
				t.Error(err)
			}
		})
	}
	all.Wait()
	if took := time.Since(start); took < patience/2 || took > 10*patience {
		t.Errorf("waited %v", took)
	}
	if got := store(t, dir).Recall(); got.Files == nil {
		t.Error("nothing is remembered")
	}
	if got := names(t, dir); got != "json lock" {
		t.Errorf("the folder has %q", got)
	}
}

// taken has someone else take a turn, until the file is closed.
func taken(t *testing.T, s *Store) *os.File {
	t.Helper()
	f, err := os.Create(s.memory() + ".lock")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	if !lock(f, true) {
		t.Fatal("can't lock a file that nobody uses")
	}
	return f
}

func TestRememberTidies(t *testing.T) {
	const day = 24 * time.Hour
	tests := []struct {
		name string
		age  time.Duration
		left bool
	}{
		{"memory.json.ABC234.tmp", time.Minute, true}, // someone may be writing it
		{"memory.json.DEF567.tmp", day, false},
		{"memory.json.tmp", day, false},
		{"memory.json.lock", day, true},
		{"memory.json.mine.tmp", day, true}, // not from here
		{"my-memory.json.tmp", day, true},
	}
	s := store(t, t.TempDir())
	for _, tt := range tests {
		name := filepath.Join(s.dir, tt.name)
		at := time.Now().Add(-tt.age)
		if err := os.WriteFile(name, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(name, at, at); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Remember(Memory{Files: []Place{{Path: "/a"}}}); err != nil {
		t.Fatal(err)
	}
	for _, tt := range tests {
		if _, err := os.Stat(filepath.Join(s.dir, tt.name)); (err == nil) != tt.left {
			t.Errorf("%s from %v ago: %v", tt.name, tt.age, err)
		}
	}
}

func TestRememberFails(t *testing.T) {
	tests := []struct{ name, dir, inTheWay string }{ // both under a temporary folder
		{"no folder", "f/goedit", "f"},
		{"no lock", "", "memory.json.lock/x"},
		{"no file", "", "memory.json/x"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			top := t.TempDir()
			path := filepath.Join(top, tt.inTheWay)
			mkdir(t, filepath.Dir(path))
			if err := os.WriteFile(path, nil, 0o600); err != nil {
				t.Fatal(err)
			}
			s := store(t, filepath.Join(top, tt.dir))
			if err := s.Remember(Memory{Files: []Place{{Path: "/a"}}}); err == nil {
				t.Error("no error")
			}
			if got := s.Recall(); got.Files != nil {
				t.Errorf("remembers %v", got)
			}
		})
	}
}

// Someone may go back to an older version for a while. It keeps what a newer one
// remembers, and the newer one can read what the older one leaves.
func TestRememberForOthers(t *testing.T) {
	tests := []struct {
		name, was string
		want      string // without any spaces
	}{
		{"something newer", `{"files": [], "history": {":": ["w"]}, "folds": {"/a": [1, 12345678901234567890]}, "yes": true}`,
			`{"allowed":null,"files":[{"path":"/a","line":0,"col":0}],"folds":{"/a":[1,12345678901234567890]},"history":{":":["w"]},"marks":null,"yes":true}`},
		{"v0.6.1", `{"files": [{"path": "/b", "line": 1, "col": 2}], "history": null, "marks": {"A": {"path": "/b", "line": 3, "col": 0}}}`,
			`{"allowed":null,"files":[{"path":"/b","line":1,"col":2},{"path":"/a","line":0,"col":0}],"history":null,"marks":{"A":{"path":"/b","line":3,"col":0}}}`},
		{"nothing", `null`, `{"allowed":null,"files":[{"path":"/a","line":0,"col":0}],"history":null,"marks":null}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := store(t, t.TempDir())
			if err := os.WriteFile(s.memory(), []byte(tt.was), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := s.Remember(Memory{Files: []Place{{Path: "/a"}}}); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(s.memory())
			if got := strings.Join(strings.Fields(string(data)), ""); err != nil || got != tt.want {
				t.Errorf("got %s, want %s (%v)", got, tt.want, err)
			}
		})
	}
}

// What can't be read is as good as nothing, and is replaced the next time.
func TestRecallGarbage(t *testing.T) {
	for _, garbage := range []string{"", "x", `{"files": 3}`, `{"files": [{"path": "/b"}], "history`} {
		s := store(t, t.TempDir())
		if err := os.WriteFile(s.memory(), []byte(garbage), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := s.Recall(); got.Files != nil || got.History != nil {
			t.Errorf("%q gives %v", garbage, got)
		}
		if err := s.Remember(Memory{Files: []Place{{Path: "/a"}}}); err != nil || len(s.Recall().Files) != 1 {
			t.Errorf("after %q: %v (%v)", garbage, s.Recall(), err)
		}
	}
}
