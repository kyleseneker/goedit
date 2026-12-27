package editor

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestSave(t *testing.T) {
	runFiles(t, []fileTest{
		{name: "write", keys: ":e a<Enter>x:w<Enter>", showing: "a", total: 1, message: `"a" saved, 1 line`, file: "a", want: "aa\n"},
		{name: "write a copy", keys: ":e a<Enter>x:w c<Enter>", showing: "a", total: 1, message: `"c" saved`, file: "c", want: "aa\n"},
		{name: "write at home", keys: ":e a<Enter>:w ~/c<Enter>", showing: "a", total: 1, message: `"home/c" saved`, file: "home/c", want: "aaa\n"},
		{name: "refuses to overwrite", keys: ":e a<Enter>:w b<Enter>", showing: "a", total: 1, message: "already exists (add ! to overwrite)", file: "b", want: "bbb\n"},
		{name: "overwrites when told", keys: ":e a<Enter>:w! b<Enter>", showing: "a", total: 1, file: "b", want: "aaa\n"},
		{name: "asks for a name", keys: "ihi<Esc>:w<Enter>c<Enter>", showing: "c", total: 1, file: "c", want: "hi\n"},
		{name: "asks, then quits", keys: "ihi<Esc>:wq<Enter>c<Enter>", showing: "c", total: 1, quit: true, file: "c", want: "hi\n"},
		{name: "unusual files stay as they are", keys: ":e crlf<Enter>:w<Enter>", showing: "crlf", total: 1, file: "crlf", want: "\ufeffx\r\ny"},
		{name: "write all", keys: ":e a<Enter>x:e b<Enter>x:wa<Enter>", showing: "b", total: 2, message: "2 files saved", file: "a", want: "aa\n"},

		{name: "update", keys: ":e a<Enter>x:up<Enter>", showing: "a", total: 1, message: `"a" saved`, file: "a", want: "aa\n"},
		{name: "update with nothing to save", keys: ":e a<Enter>:up<Enter>", showing: "a", total: 1},
		{name: "update a new file", keys: ":e c<Enter>:update<Enter>", showing: "c", total: 1, message: `"c" saved`, file: "c", want: ""},
		{name: "update a copy", keys: ":e a<Enter>:up c<Enter>", showing: "a", total: 1, message: `"c" saved`, file: "c", want: "aaa\n"},
		{name: "update nothing", keys: ":up<Enter>", total: 1},

		{name: "under another name", keys: ":e a<Enter>x:sav c<Enter>x:w<Enter>", showing: "c", total: 1, message: `"c" saved, 1 line`, file: "c", want: "a\n"},
		{name: "under another name, the old file", keys: ":e a<Enter>x:saveas c<Enter>", showing: "c", total: 1, file: "a", want: "aaa\n"},
		{name: "under the name of a file", keys: ":e a<Enter>:sav crlf<Enter>", showing: "a", total: 1, message: "already exists (add ! to overwrite)", file: "crlf", want: "\ufeffx\r\ny"},
		{name: "in place of a file", keys: ":e a<Enter>:sav! b<Enter>", showing: "b", total: 1, file: "b", want: "aaa\n"},
		{name: "under the name of an open file", keys: ":e b<Enter>:e a<Enter>:sav! b<Enter>", showing: "a", total: 2, message: "it's open already", file: "b", want: "bbb\n"},
		{name: "under its own name", keys: ":e a<Enter>x:sav a<Enter>", showing: "a", total: 1, file: "a", want: "aa\n"},
		{name: "under a first name", keys: "ihi<Esc>:sav c<Enter>", showing: "c", total: 1, file: "c", want: "hi\n"},
		{name: "under no name", keys: ":e a<Enter>:sav<Enter>", showing: "a", total: 1, message: "Usage: :sav name"},
		{name: "under another name, but only a part", keys: ":e a<Enter>:1sav c<Enter>", showing: "a", total: 1, message: "Usage: :sav name"},
	})
}

func TestSaveMessages(t *testing.T) {
	runMessages(t, "a a\na", []messageTest{
		{":1,2w<Enter>", "Say which other file these lines go in", true},
		{":w<Enter><Enter>", "Not saved", true},
		{":w<Enter><Esc>", "Not saved", true},
		{"x:wa<Enter>", "Can't save [No Name]: no file name", true},
		{":wa<Enter>", "0 files saved", false},
	})
}

func TestFileChangedByAnotherProgram(t *testing.T) {
	e := workspace(t)
	typeKeys(e, ":e a<Enter>x")
	later := time.Now().Add(time.Minute)
	if err := os.WriteFile("a", []byte("theirs\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes("a", later, later); err != nil {
		t.Fatal(err)
	}
	typeKeys(e, ":w<Enter>")
	if msg, isError := e.Message(); !isError || !strings.Contains(msg, "changed on disk") {
		t.Errorf("got message %q", msg)
	}
	if got := contents(t, "a"); got != "theirs\n" {
		t.Errorf("the other program's text was lost: %q", got)
	}
	typeKeys(e, ":w!<Enter>")
	if got := contents(t, "a"); got != "aa\n" {
		t.Errorf("a forced save left %q", got)
	}
}

func TestSavePart(t *testing.T) {
	tests := []struct {
		name, keys string
		want       string // what is in the file
		message    string
		quit       bool
	}{
		{"lines", ":2,3w new<Enter>", "two\r\nthree\r\n", `"new" saved, 2 lines`, false},
		{"a selection", "jV:w new<Enter>", "two\r\n", `"new" saved, 1 line`, false},
		{"up to the end, which has no line break", ":3,$w new<Enter>", "three\r\nfour", `"new" saved, 2 lines`, false},
		{"over another file", ":1w! old<Enter>", "one\r\n", `"old" saved, 1 line`, false},
		{"not over another file", ":1w old<Enter>", "old\n", "Can't save old: file already exists (add ! to overwrite)", false},
		{"not over itself", ":1w! a<Enter>", "", "Say which other file these lines go in, as in :2,5w name", false},
		{"and quit", ":1wq new<Enter>", "one\r\n", `"new" saved, 1 line`, true},
		{"not and quit", ":1wq old<Enter>", "old\n", "Can't save old: file already exists (add ! to overwrite)", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			const text = "one\r\ntwo\r\nthree\r\nfour"
			e := workspace(t)
			write(t, "a", text)
			write(t, "old", "old\n")
			if err := e.Open("a"); err != nil {
				t.Fatal(err)
			}
			typeKeys(e, tt.keys)
			if msg, _ := e.Message(); msg != tt.message {
				t.Errorf("got message %q, want %q", msg, tt.message)
			}
			name := "new"
			if strings.Contains(tt.keys, "old") {
				name = "old"
			}
			if tt.want != "" && contents(t, name) != tt.want {
				t.Errorf("%s holds %q, want %q", name, contents(t, name), tt.want)
			}
			if got := contents(t, "a"); got != text || e.View().Modified() {
				t.Errorf("the file itself holds %q", got)
			}
			if e.Quitting() != tt.quit {
				t.Errorf("quitting is %v", e.Quitting())
			}
		})
	}
}

func TestSaveToMissingDirectory(t *testing.T) {
	e := workspace(t)
	typeKeys(e, "ix<Esc>:w "+filepath.Join("no", "such")+"<Enter>")
	want := "no such file"
	if runtime.GOOS == "windows" {
		want = "cannot find the path"
	}
	if msg, isError := e.Message(); !isError || !strings.Contains(msg, want) {
		t.Errorf("got message %q", msg)
	}
	if !e.View().Modified() || e.View().Path != "" {
		t.Error("a failed save must leave the file unsaved and unnamed")
	}
}
