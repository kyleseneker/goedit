package editor

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeCopies keeps copies in memory, and finds the ones it was told to.
type fakeCopies struct {
	sync.Mutex
	kept    map[int]string // each as "path: text"
	writes  int
	err     error
	found   []string
	started chan bool // if set, writing says so here
	finish  chan bool // and then waits for this
}

func (c *fakeCopies) Write(id int, path string, data []byte) error {
	if c.started != nil {
		c.started <- true
		<-c.finish
	}
	c.Lock()
	defer c.Unlock()
	c.writes++
	if c.err != nil {
		return c.err
	}
	if c.kept == nil {
		c.kept = map[int]string{}
	}
	c.kept[id] = fmt.Sprintf("%s: %s", path, data)
	return nil
}

func (c *fakeCopies) Drop(id int) {
	c.Lock()
	defer c.Unlock()
	delete(c.kept, id)
}

func (c *fakeCopies) Find(string) []string { return c.found }

// all returns the copies there are, with paths as they are in this folder.
func (c *fakeCopies) all() string {
	c.Lock()
	defer c.Unlock()
	return strings.ReplaceAll(strings.Join(slices.Sorted(maps.Values(c.kept)), "|"), realPath("x")[:len(realPath("x"))-1], "")
}

// copying returns an editor that copies unsaved text right away.
func copying(t *testing.T) (*Editor, *fakeCopies) {
	t.Helper()
	e, c := workspace(t), &fakeCopies{}
	e.Copies, e.copyDelay = c, 0
	return e, c
}

func TestSyncCopy(t *testing.T) {
	tests := []struct {
		name, keys string // after opening a, which holds "aaa"
		want       string
	}{
		{"nothing to save", "l", ""},
		{"changed", "x", "a: aa\n"},
		{"while typing", "ihi", "a: hiaaa\n"},
		{"changed again", "xx", "a: a\n"},
		{"saved", "x:w<Enter>", ""},
		{"changed after that", "x:w<Enter>x", "a: a\n"},
		{"saved as another", "x:w c<Enter>", "a: aa\n"},
		{"undone", "xu", ""},
		{"undone and redone", "xu<C-r>", "a: aa\n"},
		{"read again", "x:e!<Enter>", ""},
		{"closed", "x:bd!<Enter>", ""},
		{"out of sight", "x:w<Enter>x:e! b<Enter>", "a: a\n"},
		{"two files", "x:e! b<Enter>x", "a: aa\n|b: bb\n"},
		{"with its own line breaks", ":e crlf<Enter>x", "crlf: \ufeff\r\ny"},
		{"new", ":e c<Enter>ihi", "c: hi\n"},
		{"without a name", ":bd<Enter>ihi", "untitled: hi\n"},
		{"without a name, then saved", ":bd<Enter>ihi<Esc>:w c<Enter>", ""},
		{"not wanted", ":set norecovery<Enter>x", ""},
		{"not wanted any more", "x:set norecovery<Enter>", ""},
		{"wanted again", "x:set norecovery<Enter>:set recovery<Enter>", "a: aa\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, c := copying(t)
			typeSlowly(e, ":e a<Enter>"+tt.keys)
			if got := c.all(); got != tt.want {
				t.Errorf("got copies %q, want %q", got, tt.want)
			}
		})
	}
}

func TestSyncCopyWithoutAny(t *testing.T) {
	e := workspace(t)
	e.copyDelay = 0
	if typeSlowly(e, ":e a<Enter>x"); marked(e) != "|aa" {
		t.Errorf("got %q", marked(e))
	}
}

// What happens before a copy is due, or while it is being made.
func TestSyncCopyInTheMeantime(t *testing.T) {
	tests := []struct {
		name, before, during string
		want                 string
		writes               int
	}{
		{"nothing", "x", "", "a: aa\n", 1},
		{"several changes", "xix", "", "a: xaa\n", 1},
		{"saved before", "x:w<Enter>", "", "", 0},
		{"undone before", "xu", "", "", 0},
		{"closed before", "x:bd!<Enter>", "", "", 0},
		{"not wanted before", "x:set norecovery<Enter>", "", "", 0},
		{"changed", "x", "x", "a: a\n", 2},
		{"saved", "x", ":w<Enter>", "", 1},
		{"closed", "x", ":bd!<Enter>", "", 1},
		{"not wanted", "x", ":set norecovery<Enter>", "", 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, c := copying(t)
			typeSlowly(e, ":e a<Enter>")
			typeKeys(e, tt.before)
			if tt.during != "" {
				c.started, c.finish = make(chan bool), make(chan bool)
				for waiting := true; waiting; {
					select {
					case task := <-e.Tasks():
						e.Do(task)
					case <-c.started:
						waiting = false
					}
				}
				typeKeys(e, tt.during)
				c.started = nil // which nothing reads until this copy is done
				close(c.finish)
			}
			settle(e)
			if got := c.all(); got != tt.want || c.writes != tt.writes {
				t.Errorf("got copies %q after %d writes, want %q after %d", got, c.writes, tt.want, tt.writes)
			}
		})
	}
}

func TestSyncCopyFails(t *testing.T) {
	e, c := copying(t)
	typeSlowly(e, ":e a<Enter>x")
	c.err = fmt.Errorf("oh no: %w", &fs.PathError{Op: "open", Path: "/a/long/way", Err: errors.New("no room")})
	typeSlowly(e, "x")
	if msg, isError := e.Message(); msg != "Can't keep a copy of what isn't saved: no room" || !isError {
		t.Errorf("got message %q", msg)
	}
	typeSlowly(e, "ihi")
	if msg, _ := e.Message(); msg != "" {
		t.Errorf("got message %q again", msg)
	}
	if got := c.all(); got != "a: aa\n" || c.writes != 4 {
		t.Errorf("got copies %q after %d writes", got, c.writes)
	}
	c.err = nil
	if typeSlowly(e, "!"); c.all() != "a: hi!a\n" {
		t.Errorf("got copies %q once there is room", c.all())
	}
}

// Copying mustn't take up much of the time for a file that is slow to copy.
func TestSyncCopySlowly(t *testing.T) {
	e, c := copying(t)
	typeSlowly(e, ":e a<Enter>")
	e.View().kept.took = 2 * time.Millisecond
	start := time.Now()
	typeSlowly(e, "x")
	if took := time.Since(start); took < 40*time.Millisecond || c.writes != 1 {
		t.Errorf("made %d copies within %v", c.writes, took)
	}
}

// The copies that goedit made on its own work like the ones from a crash, but
// go by another name.
func TestRescues(t *testing.T) {
	const back = " (]c shows what it changes, :w saves it, u takes it back)"
	tests := []struct {
		name    string
		own     []string // its copies, the oldest first
		beside  bool     // whether there is a later one from a crash
		keys    string   // after opening a
		want    string
		message string
		left    string // the copies that are still there
	}{
		{"none", nil, false, "", "|aaa", `"a" 1 line`, ""},
		{"one", []string{"own"}, false, "", "|aaa", "There are unsaved changes from a crash (:recover brings them back)", "own"},
		{"several", []string{"own"}, true, "", "|aaa", "There are unsaved changes from 2 crashes (:recover lists them)", "own a.goedit-save"},
		{"brought back", []string{"own"}, false, ":recover<Enter>", "|own", "Brought back goedit's copy" + back, "own"},
		{"saved", []string{"own"}, false, ":recover<Enter>:w<Enter>y", "|own", "Deleted goedit's copy", ""},
		{"kept", []string{"own"}, false, ":recover<Enter>:w<Enter>n", "|own", "Kept goedit's copy", "own"},
		{"the latest", []string{"own"}, true, ":recover<Enter><Enter>", "|a.goedit-save", "Brought back a.goedit-save" + back, "own a.goedit-save"},
		{"the one before", []string{"older", "own"}, true, ":recover<Enter><Down><Enter>", "|own", "Brought back goedit's copy" + back, "older own a.goedit-save"},
		{"gone again", []string{"nowhere/own"}, false, "", "|aaa", `"a" 1 line`, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := workspace(t)
			c := &fakeCopies{found: tt.own}
			e.Copies = c
			all := tt.own
			if tt.beside {
				all = append(slices.Clone(all), "a.goedit-save")
			}
			for i, name := range all {
				if strings.Contains(name, "/") {
					continue
				}
				write(t, name, name+"\n")
				at := time.Now().Add(time.Duration(i-len(all)) * time.Minute)
				if err := os.Chtimes(name, at, at); err != nil {
					t.Fatal(err)
				}
			}
			typeKeys(e, ":e a<Enter>"+tt.keys)
			if got := marked(e); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
			if msg, _ := e.Message(); msg != tt.message {
				t.Errorf("got message %q, want %q", msg, tt.message)
			}
			var left []string
			for _, name := range all {
				if _, err := os.Stat(name); err == nil {
					left = append(left, name)
				}
			}
			if got := strings.Join(left, " "); got != tt.left {
				t.Errorf("%q are left, want %q", got, tt.left)
			}
		})
	}
}
