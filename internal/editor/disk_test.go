package editor

import (
	"fmt"
	"math/rand/v2"
	"os"
	"strings"
	"testing"
)

const gone = "gone" // instead of what a file holds, says that there is none

// meddle changes a file the way another program would.
func meddle(t *testing.T, name, s string) {
	t.Helper()
	if s != gone {
		write(t, name, s)
	} else if err := os.Remove(name); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
}

const (
	again     = "f changed on disk and was read again (u takes that back)"
	clash     = "f changed on disk (:diff compares, :e! takes that, :w! keeps yours)"
	vanished  = "f isn't on disk any more (:w puts it back)"
	cantSave  = "Can't save f: it has changed on disk (:diff compares, :w! overwrites)"
	changed   = "changed on disk"
	notOnDisk = "not on disk"
)

func TestRefresh(t *testing.T) {
	const text = "one\ntwo\nthree\nfour\n"
	tests := []struct {
		name    string
		was     string // what the file holds at first
		keys    string // typed before it changes
		is      string // what it holds then
		then    string // typed after coming back
		want    string
		message string
		note    string
		saved   string // what the file holds in the end
	}{
		{"nothing happened", text, "j", text, "", "one\n|two\nthree\nfour", "", "", text},
		{"nothing happened to a changed file", text, "x", text, "", "|ne\ntwo\nthree\nfour", "", "", text},

		{"read again", text, "jl", "zero\n" + text, "", "zero\none\nt|wo\nthree\nfour", again, "", "zero\n" + text},
		{"the line of the cursor", text, "jll", "one\nTWO\nthree\nfour\n", "", "one\nTW|O\nthree\nfour", again, "", "one\nTWO\nthree\nfour\n"},
		{"the line of the cursor is gone", text, "G", "one\n", "", "|one", again, "", "one\n"},
		{"emptied", text, "jl", "", "", "|", again, "", ""},
		{"taken back", text, "jl", "zero\n" + text, "u", "one\nt|wo\nthree\nfour", "", "", "zero\n" + text},
		{"taken back and saved", text, "jl", "zero\n" + text, "u:w<Enter>", "one\nt|wo\nthree\nfour", `"f" saved, 4 lines`, "", text},
		{"taken back and done again", text, "", "zero\n" + text, "u<C-r>:q<Enter>", "|zero\none\ntwo\nthree\nfour", "", "", "zero\n" + text},
		{"other line breaks", "a\nb\n", "", "a\r\nb\r\n", "x:w<Enter>", "|\nb", `"f" saved, 2 lines`, "", "\r\nb\r\n"},
		{"only other line breaks", "a\nb\n", "", "a\r\nb\r\n", "", "|a\nb", again, "", "a\r\nb\r\n"},
		{"only other line breaks, taken back and saved", "a\nb\n", "", "a\r\nb\r\n", "u:w<Enter>", "|a\nb", `"f" saved, 2 lines`, "", "a\nb\n"},
		{"after saving", text, "x:w<Enter>", text, "", "|one\ntwo\nthree\nfour", again, "", text},
		{"created", gone, "", text, "", "|one\ntwo\nthree\nfour", again, "", text},
		{"marks and jumps", text, "jjmaG", "zero\n" + text, "'a", "zero\none\ntwo\n|three\nfour", "", "", "zero\n" + text},

		{"with changes to save", text, "x", "1\n", "", "|ne\ntwo\nthree\nfour", clash, changed, "1\n"},
		{"while typing", text, "ix", "1\n", "y<Esc>", "x|yone\ntwo\nthree\nfour", "", changed, "1\n"},
		{"not saved over", text, "x", "1\n", ":w<Enter>", "|ne\ntwo\nthree\nfour", cantSave, changed, "1\n"},
		{"theirs", text, "x", "1\n", ":e!<Enter>", "|1", `"f" 1 line`, "", "1\n"},
		{"theirs, and then ours after all", text, "x", "1\n", ":e!<Enter>u", "|ne\ntwo\nthree\nfour", "", "", "1\n"},
		{"ours", text, "x", "1\n", ":w!<Enter>", "|ne\ntwo\nthree\nfour", `"f" saved, 4 lines`, "", "ne\ntwo\nthree\nfour\n"},
		{"a copy of ours", text, "x", "1\n", ":w g<Enter>", "|ne\ntwo\nthree\nfour", `"g" saved, 4 lines`, changed, "1\n"},
		{"under its own name", text, "x", "1\n", ":w! ./f<Enter>", "|ne\ntwo\nthree\nfour", `"./f" saved, 4 lines`, "", "ne\ntwo\nthree\nfour\n"},
		{"the same as ours", text, "x", "ne\ntwo\nthree\nfour\n", "", "|ne\ntwo\nthree\nfour", "", "", "ne\ntwo\nthree\nfour\n"},
		{"the same as ours before long", text, "x", "e\ntwo\nthree\nfour\n", "x", "|e\ntwo\nthree\nfour", "", "", "e\ntwo\nthree\nfour\n"},
		{"created while writing it", gone, "ia<Esc>", text, "", "|a", clash, changed, text},
		{"undone, with something to redo", text, "xu", "1\n", "", "|one\ntwo\nthree\nfour", clash, changed, "1\n"},
		{"undone, and redone in spite of that", text, "xu", "1\n", "<C-r>", "|ne\ntwo\nthree\nfour", "", changed, "1\n"},
		{"shown", text, "x", "1\n", "<C-g>", "|ne\ntwo\nthree\nfour", `"f" 4 lines [changed on disk]`, changed, "1\n"},

		{"in the middle of a command", text, "d", "1\n", "", "|one\ntwo\nthree\nfour", "", changed, "1\n"},
		{"after a command", text, "d", "1\n", "<Esc>", "|1", again, "", "1\n"},
		{"starting to type", text, "i", "1\n", "x", "x|one\ntwo\nthree\nfour", clash, changed, "1\n"},
		{"selecting", text, "v", "1\n", "<Esc>", "|1", again, "", "1\n"},

		{"deleted", text, "", gone, "", "|one\ntwo\nthree\nfour", vanished, notOnDisk, gone},
		{"deleted with changes to save", text, "x", gone, "", "|ne\ntwo\nthree\nfour", vanished, notOnDisk, gone},
		{"put back", text, "", gone, ":w<Enter>", "|one\ntwo\nthree\nfour", `"f" saved, 4 lines`, "", text},
		{"never there", gone, "ia<Esc>", gone, "", "|a", "", "", gone},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := workspace(t)
			meddle(t, "f", tt.was)
			e.Execute("e f")
			typeSlowly(e, tt.keys)
			e.message = ""
			meddle(t, "f", tt.is)
			e.Refresh()
			settle(e)
			typeSlowly(e, tt.then)
			if got := marked(e); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
			if msg, _ := e.Message(); msg != tt.message {
				t.Errorf("got message %q, want %q", msg, tt.message)
			}
			if got := e.View().Note(); got != tt.note {
				t.Errorf("noted %q, want %q", got, tt.note)
			}
			got := gone
			if _, err := os.Stat("f"); err == nil {
				got = contents(t, "f")
			}
			if got != tt.saved {
				t.Errorf("the file holds %q, want %q", got, tt.saved)
			}
		})
	}
}

// A link in the place of a file may have been put there by someone who wants the
// user to write to where it leads.
func TestLinkInPlaceOfFile(t *testing.T) {
	const (
		text   = "one\n"
		refuse = "Can't save f: it leads somewhere else now, to other (:w! saves there)"
	)
	tests := []struct {
		name, keys string
		other      string // what the link leads to
		then       string
		want       string
		message    string
		saved      string // what that holds in the end
	}{
		{"no file", "x", gone, ":w<Enter>", "|ne", refuse, gone},
		{"no file, agreed", "x", gone, ":w!<Enter>", "|ne", `"f" saved, 1 line`, "ne\n"},
		{"no file, saving all", "x", gone, ":wa<Enter>", "|ne", refuse, gone},
		{"no file, saving to leave", "x", gone, ":x<Enter>", "|ne", refuse, gone},
		{"the same", "x", text, ":w<Enter>", "|ne", refuse, text},
		{"the same as ours", "x", "ne\n", "x:w<Enter>", "|e", refuse, "ne\n"},
		{"another text", "x", "two\n", ":w<Enter>", "|ne", refuse, "two\n"},
		{"another text, read again", "", "two\n", "", "|two", again, "two\n"},
		{"another text, read again and changed", "", "two\n", "x:w<Enter>", "|wo", refuse, "two\n"},
		{"another text, asked for", "x", "two\n", ":e!<Enter>", "|two", `"f" 1 line`, "two\n"},
		{"another text, asked for and changed", "x", "two\n", ":e!<Enter>x:w<Enter>", "|wo", `"f" saved, 1 line`, "wo\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := workspace(t)
			meddle(t, "f", text)
			meddle(t, "other", tt.other)
			e.Execute("e f")
			typeSlowly(e, tt.keys)
			meddle(t, "f", gone)
			if err := os.Symlink("other", "f"); err != nil {
				t.Skip(err) // on Windows that takes extra privileges
			}
			e.Refresh()
			settle(e)
			typeSlowly(e, tt.then)
			if got := marked(e); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
			if msg, _ := e.Message(); msg != tt.message {
				t.Errorf("got message %q, want %q", msg, tt.message)
			}
			got := gone
			if _, err := os.Stat("other"); err == nil {
				got = contents(t, "other")
			}
			if got != tt.saved {
				t.Errorf("the other file holds %q, want %q", got, tt.saved)
			}
		})
	}
}

// Not every terminal says when the user comes back to it.
func TestNoticedOnTheFirstChange(t *testing.T) {
	tests := []struct{ name, keys, want, message string }{
		{"looking around", "l<Esc>", "a|aa", ""},
		{"the first change", "x", "|aa", "a changed on disk (:diff compares, :e! takes that, :w! keeps yours)"},
		{"only the first", "xx", "|a", ""},
		{"saving without a change", ":w<Enter>", "|their|s", "a changed on disk and was read again (u takes that back)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := workspace(t)
			e.Execute("e a")
			write(t, "a", "their|s\n")
			typeSlowly(e, tt.keys)
			msg, _ := e.Message()
			if got := marked(e); got != tt.want || msg != tt.message {
				t.Errorf("got %q and message %q, want %q and %q", got, msg, tt.want, tt.message)
			}
			if got := contents(t, "a"); got != "their|s\n" {
				t.Errorf("the file holds %q", got)
			}
		})
	}
}

func TestRefreshSeveral(t *testing.T) {
	tests := []struct {
		name, keys string // with a, b and crlf open, and crlf in front
		disk       map[string]string
		message    string
		notes      string // of each file
	}{
		{"none", "", nil, "", ",,"},
		{"one that isn't showing", "", map[string]string{"a": "x\n"}, "a changed on disk and was read again (u takes that back)", ",,"},
		{"all", "", map[string]string{"a": "x\n", "b": "x\n", "crlf": "x\n"}, "3 files changed on disk and were read again", ",,"},
		{"one with changes", ":b1<Enter>x:b2<Enter>", map[string]string{"a": "x\n", "b": "x\n"},
			"a changed on disk (:diff compares, :e! takes that, :w! keeps yours)", "changed on disk,,"},
		{"the one in front comes first", ":b1<Enter>x:b2<Enter>x", map[string]string{"a": "x\n", "b": "x\n"},
			"b changed on disk (:diff compares, :e! takes that, :w! keeps yours)", "changed on disk,changed on disk,"},
		{"one gone", "", map[string]string{"a": gone, "b": "x\n"}, "a isn't on disk any more (:w puts it back)", "not on disk,,"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := workspace(t)
			e.Execute("e a")
			e.Execute("e b")
			e.Execute("e crlf")
			typeSlowly(e, tt.keys)
			e.message = ""
			for name, s := range tt.disk {
				meddle(t, name, s)
			}
			for i := range 2 {
				e.Refresh()
				settle(e)
				var notes []string
				for _, f := range e.files {
					notes = append(notes, f.Note())
				}
				if got := strings.Join(notes, ","); got != tt.notes {
					t.Errorf("noted %q, want %q", got, tt.notes)
				}
				if msg, _ := e.Message(); i == 0 && msg != tt.message || i == 1 && msg != "" {
					t.Errorf("round %d: got message %q, want %q once", i, msg, tt.message)
				}
				e.message = ""
			}
		})
	}
}

// What was found on disk may no longer be true once the answer comes.
func TestRefreshLate(t *testing.T) {
	tests := []struct {
		name string
		do   func(t *testing.T, e *Editor) // before the answer
		want string
		note string
	}{
		{"nothing", func(*testing.T, *Editor) {}, "|theirs", ""},
		{"saved over", func(_ *testing.T, e *Editor) { typeKeys(e, ":w!<Enter>") }, "|aaa", ""},
		{"read again", func(t *testing.T, e *Editor) { write(t, "a", "newer\n"); typeKeys(e, ":e<Enter>") }, "|newer", ""},
		{"looked at again", func(t *testing.T, e *Editor) { write(t, "a", "newer\n"); e.Refresh() }, "|newer", ""},
		{"changed", func(_ *testing.T, e *Editor) { typeKeys(e, "x") }, "|aa", changed},
		{"closed", func(_ *testing.T, e *Editor) { typeKeys(e, ":bd<Enter>") }, "|", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := workspace(t)
			e.Execute("e a")
			write(t, "a", "theirs\n")
			e.Refresh()
			done := <-e.Tasks() // which has read it by now
			tt.do(t, e)
			e.Do(done)
			settle(e)
			if got := marked(e); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
			if got := e.View().Note(); got != tt.note {
				t.Errorf("noted %q, want %q", got, tt.note)
			}
		})
	}
}

// A file that can't be read right now is no reason to do anything.
func TestRefreshUnreadable(t *testing.T) {
	e := workspace(t)
	e.Execute("e a")
	if err := os.Remove("a"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir("a", 0o755); err != nil {
		t.Fatal(err)
	}
	e.Refresh()
	settle(e)
	if msg, bad := e.Message(); marked(e) != "|aaa" || e.View().Note() != "" || bad {
		t.Errorf("got %q, note %q, message %q", marked(e), e.View().Note(), msg)
	}
}

// Every window on a file stays where it was in the text, and so does the place
// that a hidden file is come back to.
func TestRereadKeepsPlaces(t *testing.T) {
	long := strings.Repeat("x\n", 50)
	tests := []struct{ name, keys, then string }{
		{"the current window", "", ""},
		{"another window", ":sp<Enter>gg", "<C-w>w"},
		{"a hidden file", ":e b<Enter>", ":b1<Enter>"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := workspace(t)
			write(t, "a", long+"here\n"+long)
			e.Execute("e a")
			typeSlowly(e, "/here<Enter>")
			row := e.View().Cursor.Line - e.View().Top
			typeSlowly(e, tt.keys)
			write(t, "a", "new\nnew\n"+long+"here\n"+long)
			e.Refresh()
			settle(e)
			typeSlowly(e, tt.then)
			v := e.View()
			if v.line() != "here" || len(e.windows()) == 1 && v.Cursor.Line-v.Top != row {
				t.Errorf("at line %d, %q, with %d at the top", v.Cursor.Line, v.line(), v.Top)
			}
		})
	}
}

// The first line can give away the language, and it may be new.
func TestRereadFindsLanguage(t *testing.T) {
	e := workspace(t)
	e.Execute("e a")
	write(t, "a", "#!/bin/sh\n")
	e.Refresh()
	settle(e)
	if l := e.View().language; l == nil || l.Name != "shell" {
		t.Errorf("got %v", l)
	}
}

// Whatever the user does while other programs write to the same files, only a
// command with "!" may replace what they wrote.
func TestNeverOverwritten(t *testing.T) {
	did := []string{
		"x", "u", "<C-r>", "dd", "p", "ofunc() {<Enter>}<Esc>", "G", "gg", ".", "i", "<Esc>", "v", "<C-w>s", "]c", " z", "y", "n", "/a<Enter>",
		":w<Enter>", ":wa<Enter>", ":x<Enter>", ":e<Enter>", ":e!<Enter>", ":e a<Enter>", ":e b<Enter>", ":bn<Enter>", ":bd<Enter>",
		":diff<Enter>", ":diff b<Enter>", ":diffoff<Enter>", ":recover<Enter>", ":%s/a/b/gc<Enter>", ":w new<Enter>",
	}
	texts := []string{"", "a\n", "b\n", "a\r\nb\r\n", "a\nb", "\ufeffa\nb\n", "one\na\nthree\n"}
	names := []string{"a", "b", "new", "a.goedit-save"}
	refused := 0
	for seed := range uint64(40) {
		r := rand.New(rand.NewPCG(seed, 1))
		e, log := workspace(t), []string{}
		e.Execute("e a")
		for range 100 {
			switch name := names[r.IntN(len(names))]; r.IntN(5) {
			case 0:
				s := texts[r.IntN(len(texts))]
				write(t, name, s)
				log = append(log, fmt.Sprintf("[%s is %q]", name, s))
				continue
			case 1:
				e.Refresh()
			case 2:
				settle(e)
			}
			theirs := map[string]string{}
			for _, f := range e.files {
				if f.Path != "" && f.CheckDisk() != nil {
					theirs[f.Path] = contents(t, f.Path)
				}
			}
			keys := did[r.IntN(len(did))]
			if keys[0] == ':' {
				keys = "<Esc><Esc>" + keys
			}
			log = append(log, keys)
			typeKeys(e, keys)
			for name, s := range theirs {
				if got := contents(t, name); got != s {
					t.Fatalf("seed %d: %s held %q, and now %q, after %s", seed, name, s, got, strings.Join(log, " "))
				}
				refused++
			}
		}
		settle(e)
	}
	if refused < 100 {
		t.Errorf("there were only %d chances for it to go wrong", refused)
	}
}
