package editor

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kyleseneker/goedit/internal/buffer"
)

// The tests type keys and compare the text and cursor that result. In the
// text, "|" marks the cursor.

type fakeClipboard struct {
	text string
	err  error
}

func (c *fakeClipboard) Read() (string, error) { return c.text, c.err }

func (c *fakeClipboard) Write(s string) error {
	if c.err == nil {
		c.text = s
	}
	return c.err
}

// open returns an editor showing the given text, 10 lines of 40 columns.
func open(t *testing.T, marked string) *Editor {
	t.Helper()
	before, after, ok := strings.Cut(marked, "|")
	if !ok {
		before, after = "", marked
	}
	s := DefaultSettings()
	s.Number = false // so that the whole width shows text
	e := New(s, &fakeClipboard{})
	e.reset(buffer.FromString(before + after))
	v := e.View()
	line := strings.Count(before, "\n")
	v.moveTo(buffer.Pos{Line: line, Col: len(before) - strings.LastIndexByte(before, '\n') - 1})
	e.Resize(40, 11) // one row is the status bar
	return e
}

func typeKeys(e *Editor, keys string) {
	for _, k := range ParseKeys(keys) {
		e.HandleKey(k)
	}
}

// settle waits for everything going on in the background.
func settle(e *Editor) {
	for e.jobs > 0 {
		e.Do(<-e.Tasks())
	}
}

// typeSlowly lets the background finish after every key.
func typeSlowly(e *Editor, keys string) {
	for _, k := range ParseKeys(keys) {
		e.HandleKey(k)
		settle(e)
	}
}

// marked returns the text with "|" at the cursor.
func marked(e *Editor) string {
	v := e.View()
	return v.Slice(buffer.Pos{}, v.Cursor) + "|" + v.Slice(v.Cursor, v.End())
}

type keyTest struct {
	name, text, keys, want string
}

// runKeys checks each test's result, and that undo then restores the text.
func runKeys(t *testing.T, tests []keyTest) {
	t.Helper()
	for _, tt := range tests {
		name := tt.name
		if name == "" {
			name = tt.keys
		}
		t.Run(name, func(t *testing.T) {
			e := open(t, tt.text)
			typeKeys(e, tt.keys)
			if got := marked(e); got != tt.want {
				t.Errorf("%q on %q\n got %q\nwant %q", tt.keys, tt.text, got, tt.want)
			}
			typeKeys(e, "<Esc><Esc>999u")
			if got, orig := string(e.View().Bytes()), strings.Replace(tt.text, "|", "", 1); got != orig {
				t.Errorf("undoing %q gave %q, want %q", tt.keys, got, orig)
			}
		})
	}
}

// messageTest expects a command to say something.
type messageTest struct {
	keys, want string
	isError    bool
}

func runMessages(t *testing.T, text string, tests []messageTest) {
	t.Helper()
	for _, tt := range tests {
		t.Run(tt.keys, func(t *testing.T) {
			e := open(t, text)
			typeKeys(e, tt.keys)
			msg, isError := e.Message()
			if !strings.Contains(msg, tt.want) || isError != tt.isError {
				t.Errorf("got message %q (error %v), want %q (error %v)", msg, isError, tt.want, tt.isError)
			}
		})
	}
}

func TestModes(t *testing.T) {
	tests := []struct {
		keys, mode string
		selected   string // of the line "one two"
	}{
		{"", "NORMAL", ""},
		{"i", "INSERT", ""},
		{"i<Esc>", "NORMAL", ""},
		{"i<C-c>", "NORMAL", ""},
		{"v", "VISUAL", "o"},
		{"vl", "VISUAL", "on"},
		{"v$", "VISUAL", "one two\n"},
		{"wvh", "VISUAL", " t"},
		{"V", "V-LINE", "one two\n"},
		{"vV", "V-LINE", "one two\n"},
		{"vv", "NORMAL", ""},
		{"v<Esc>", "NORMAL", ""},
		{"Vj", "V-LINE", "one two\n"},
		{"jv", "VISUAL", ""},
		{"vjj", "VISUAL", "one two\n"},
	}
	for _, tt := range tests {
		t.Run(tt.keys, func(t *testing.T) {
			e := open(t, "|one two\nsecond\nthird")
			typeKeys(e, tt.keys)
			if got := e.Mode().String(); got != tt.mode {
				t.Errorf("mode is %s, want %s", got, tt.mode)
			}
			got := ""
			if from, to, ok := e.SelectedIn(e.View(), 0); ok {
				got = "one two\n"[from:to]
			}
			if got != tt.selected {
				t.Errorf("selected %q, want %q", got, tt.selected)
			}
		})
	}
}

func TestStateForDisplay(t *testing.T) {
	e := open(t, "\t|one")
	if got := e.View().CursorColumn(); got != 4 {
		t.Errorf("CursorColumn() = %d, want 4", got)
	}
	typeKeys(e, `"a2d`)
	if got := e.Pending(); got != `"a2d` {
		t.Errorf("Pending() = %q", got)
	}
	typeKeys(e, "<Esc>qa")
	if e.Pending() != "" || e.Recording() != "a" {
		t.Errorf("Pending() = %q, Recording() = %q", e.Pending(), e.Recording())
	}
	if cur, total := e.Files(); cur != 1 || total != 1 {
		t.Errorf("Files() = %d, %d", cur, total)
	}
	if e.Quitting() {
		t.Error("should not be quitting")
	}
}

func TestInterruptHint(t *testing.T) {
	runMessages(t, "a", []messageTest{
		{"<C-c>", ":q", false},
		{"d<C-c>", "", false},
	})
}

func TestResizeKeepsCursorVisible(t *testing.T) {
	e := open(t, strings.Repeat("x\n", 50)+"|end")
	for _, size := range [][2]int{{40, 4}, {1, 1}, {0, 0}, {80, 30}} {
		e.Resize(size[0], size[1])
		v := e.View()
		if v.Cursor.Line < v.Top || v.Cursor.Line >= v.Top+max(1, size[1]-1) {
			t.Errorf("at %v the window starts at %d but the cursor is on %d", size, v.Top, v.Cursor.Line)
		}
	}
}

func TestRecover(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a")
	e := New(DefaultSettings(), nil)
	if err := e.Open(path); err != nil {
		t.Fatal(err)
	}
	if paths, err := e.Recover(); len(paths) != 0 || err != nil {
		t.Errorf("nothing was modified, but got %v, %v", paths, err)
	}
	typeKeys(e, "iunsaved<Esc>")
	paths, err := e.Recover()
	if err != nil || len(paths) != 1 {
		t.Fatalf("got %v, %v", paths, err)
	}
	if data, _ := os.ReadFile(paths[0]); string(data) != "unsaved\n" {
		t.Errorf("recovered %q", data)
	}

	// With nowhere to write, the error comes back.
	e.View().Path = filepath.Join(dir, "missing", "a")
	t.Setenv("TMPDIR", filepath.Join(dir, "missing"))
	t.Setenv("TMP", filepath.Join(dir, "missing"))
	if _, err := e.Recover(); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("got %v, want a not-exist error", err)
	}
}

func TestWelcomeAndWarn(t *testing.T) {
	t.Chdir(t.TempDir())
	e := open(t, "")
	tests := []struct {
		say     func(string)
		isError bool
	}{{e.Welcome, false}, {e.Warn, true}}
	for _, tt := range tests {
		tt.say("hi")
		if msg, isError := e.Message(); msg != "hi" || isError != tt.isError {
			t.Errorf("got message %q (error %v)", msg, isError)
		}
	}

	write(t, "untitled.goedit-save", "from a crash\n")
	e.Welcome("hi")
	if msg, _ := e.Message(); msg != "Unsaved changes from a crash are in untitled.goedit-save (:recover brings them back)" {
		t.Errorf("got message %q", msg)
	}
}
