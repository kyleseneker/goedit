package editor

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestCommandsOnText(t *testing.T) {
	runKeys(t, []keyTest{
		{"", "|a\nb\nc", ":2<Enter>", "a\n|b\nc"},
		{"", "|a\nb\nc", ":$<Enter>", "a\nb\n|c"},
		{"", "a\n|b\nc", ":0<Enter>", "|a\nb\nc"},
		{"", "|a\nb\nc", ":99<Enter>", "a\nb\n|c"},
		{"", "|a\nb\nc", ":99999999999999999999<Enter>", "a\nb\n|c"},
		{"", "|a\nb\nc", ":+2<Enter>", "a\nb\n|c"},
		{"", "a\nb\n|c", ":.-<Enter>", "a\n|b\nc"},
		{"", "a\nb\n|c", ":$-1<Enter>", "a\n|b\nc"},
		{"nothing typed", "|a\nb", ":<Enter>", "|a\nb"},

		{"", "a\n|b\nc", ":d<Enter>", "a\n|c"},
		{"", "a\n|b\nc", ":%d<Enter>", "|"},
		{"", "|a\nb\nc", ":2,3d<Enter>", "|a"},
		{"", "|a\nb\nc", ":3,2 d<Enter>", "|a"},
		{"", "a\n|b\nc", ":1,d<Enter>", "|c"},
		{"", "a\n|b\nc", ":,3d<Enter>", "|a"},
		{"", "|a\nb\nc", "2:d<Enter>", "|c"},
		{"", "|a\nb\nc", "jmagg:'ad<Enter>", "a\n|c"},
		{"", "|a\nb", ":d x<Enter>\"xp", "b\n|a"},
		{"", "|a\nb", ":y<Enter>jp", "a\nb\n|a"},
		{"", "|a\nb", ":%><Enter>", "\t|a\n\tb"},
		{"", "\t|a", ":<<Enter>", "|a"},
		{"", "|abc", "xx:undo<Enter>", "|bc"},
		{"", "|abc", "xxuu:redo<Enter>", "|bc"},

		{"", "|a a\na a", ":s/a/b<Enter>", "|b a\na a"},
		{"", "|a a\na a", ":s/a/b/g<Enter>", "|b b\na a"},
		{"", "|a a\na a", ":%s/a/b/g<Enter>", "b b\n|b b"},
		{"", "|a A", ":s/A/b/gi<Enter>", "|b b"},
		{"spaces before the flags", "|a A", ":s/A/b/ g i<Enter>", "|b b"},
		{"unknown flag", "|a a", ":%s/a/b/gz<Enter>", "|a a"},
		{"separator that isn't escaped", "|/usr/bin", ":s/usr/a/b/<Enter>", "|/usr/bin"},
		{"other separators", "|a/b", ":s#a/b#c#<Enter>", "|c"},
		{"escaped separator", "|a/b", `:s/a\/b/c/<Enter>`, "|c"},
		{"groups", "|ab cd", `:s/(\w+) (\w+)/\2 \1/<Enter>`, "|cd ab"},
		{"whole match", "|ab", `:s/b/[&\0\&]/<Enter>`, "|a[bb&]"},
		{"missing group", "|ab", `:s/(x)?b/[\1\2]/<Enter>`, "|a[]"},
		{"tab", "|a b", `:s/ /\t/<Enter>`, "|a\tb"},
		{"trailing backslash", "|ab", `:s/b/\<Enter>`, `|a\`},
		{"line breaks", "|a,b\nc,d", `:%s/,/\n/<Enter>`, "a\nb\nc\n|d"},
		{"delete matches", "|abab", ":s/a//g<Enter>", "|bb"},
		{"last pattern", "|x a", "/a<Enter>:s//b/<Enter>", "|x b"},
		{"empty matches", "|ab", ":s/x*/-/g<Enter>", "|-a-b-"},
		{"no match", "|a", ":s/z/b/<Enter>", "|a"},

		{"again", "|a a\na a", ":s/a/b/g<Enter>j&", "b b\n|b a"},
		{"again, on several lines", "|a\na\na\na", ":s/a/b/<Enter>j2&", "b\nb\n|b\na"},
		{"again, past the end", "|a\na", ":s/a/b/<Enter>j9&", "b\n|b"},
		{"again, everywhere", "|a a\nc\na a", ":s/a/b/g<Enter>g&", "b b\nc\n|b b"},
		{"again, in a range", "|a\na\na", ":s/a/b/<Enter>:2,3s<Enter>", "b\nb\n|b"},
		{"again after another search", "|a c\na c", ":s/a/b/<Enter>/c<Enter>j0&", "b c\n|b c"},
		{"and once more", "|aaa", ":s/a/b/<Enter>&.", "|bbb"},
		{"again, asking", "|a\na\na", ":s/a/b/c<Enter>ng&yny", "b\na\n|b"},
	})
}

func TestCommandMessages(t *testing.T) {
	runMessages(t, "a a\na", []messageTest{
		{"&", "Nothing has been replaced with :s yet", true},
		{"g&", "Nothing has been replaced with :s yet", true},
		{":s/zz/b/<Enter>&", "Not found: zz", true},
		{":zap<Enter>", "Unknown command: zap", true},
		{":&<Enter>", "Unknown command: &", true},
		{":'zd<Enter>", "Mark not set: z", true},
		{":1,'zd<Enter>", "Mark not set: z", true},
		{":%s/a/b/g<Enter>", "3 replacements on 2 lines", false},
		{":s/a/b<Enter>", "1 replacement on 1 line", false},
		{":s/z/b<Enter>", "Not found: z", true},
		{":s/(/b<Enter>", "Invalid pattern: (", true},
		{":s//b<Enter>", "Nothing to search for yet", true},
		{":s<Enter>", "Usage: :s/old/new/g", true},
		{":%s/a/b/gz<Enter>", "Unknown flag: z (there are only c, g and i)", true},
		{":s/a/b/é<Enter>", "Unknown flag: é (there are only c, g and i)", true},
		{":s/a/b/x/g<Enter>", "Unknown flag: x (there are only c, g and i)", true},
		{":s/a/b/g/i<Enter>", "Unknown flag: / (there are only c, g and i)", true},
		{":1,2w<Enter>", "Say which other file these lines go in", true},
		{":r<Enter>", "Usage: :r name", true},
		{":r no/such<Enter>", "Can't read no/such: there's no such file", true},
		{":r .<Enter>", "Can't read .: . is a directory", true},
		{":e<Enter>", "No file name", true},
		{":b<Enter>", "No such file", true},
		{":b 9<Enter>", "No such file: 9", true},
		{":b zz<Enter>", "No such file: zz", true},
		{":w<Enter><Enter>", "Not saved", true},
		{":w<Enter><Esc>", "Not saved", true},
		{":ls<Enter>", "[1:[No Name]]", false},
		{"x:ls<Enter>", "[1:[No Name]+]", false},
		{":bn<Enter>", "[No Name]", false},
		{"x:q<Enter>", "Unsaved changes in [No Name]", true},
		{"x:bd<Enter>", "Unsaved changes", true},
		{"x:wa<Enter>", "Can't save [No Name]: no file name", true},
		{":wa<Enter>", "0 files saved", false},
	})
}

// workspace changes to a new directory holding files a, b and crlf.
func workspace(t *testing.T) *Editor {
	t.Helper()
	t.Chdir(t.TempDir())
	for name, s := range map[string]string{"a": "aaa\n", "b": "bbb\n", "crlf": "\ufeffx\r\ny"} {
		if err := os.WriteFile(name, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	e := New(DefaultSettings(), nil)
	e.Resize(40, 10)
	return e
}

func contents(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// What Vim takes for more than a name isn't one here either. Nothing may be saved
// under it, or it would seem that the file was.
func TestMisread(t *testing.T) {
	const bar, more = "| doesn't join commands here", "Can't add to the end of a file"
	tests := []struct{ keys, want string }{
		{":w|q", bar}, {":w |q", bar}, {":w!|q", bar}, {":w c|q", bar}, {":write c | q", bar}, {":1w c|q", bar},
		{":wq|", bar}, {":x|q", bar}, {":up|q", bar}, {":sav c|q", bar}, {":wa|q", bar}, {":noh|w", bar}, {":bd!|q", bar},
		{":w >>c", more}, {":w>>c", more}, {":1w >> c", more}, {":w >c", more}, {":up >>c", more}, {":sav >c", more},
		{":w !sort | uniq", ""}, {":w !cat >>c", ""}, {":!echo a | cat", ""}, {":!|", ""}, {":r !echo a | cat", ""},
		{":make | tee c", ""}, {":test | tee c", ""}, {":%s|a|b|", ""}, {":g|a|d", ""}, {":v|b|d", ""}, {":sort |a|", ""},
		{":norm |", ""}, {":nmap | x", ""}, {":h |", ""}, {":e c|d", ""},
	}
	for _, tt := range tests {
		t.Run(tt.keys, func(t *testing.T) {
			e := workspace(t)
			new(fakeShell).serve(e)
			if err := e.Open("a"); err != nil {
				t.Fatal(err)
			}
			typeKeys(e, "x"+tt.keys+"<Enter>")
			msg, bad := e.Message()
			if tt.want == "" {
				if strings.Contains(msg, bar) || strings.Contains(msg, more) {
					t.Errorf("it says %q", msg)
				}
				return
			}
			if !strings.Contains(msg, tt.want) || !bad {
				t.Errorf("it says %q (%v), want %q", msg, bad, tt.want)
			}
			if all, err := os.ReadDir("."); len(all) != 3 || err != nil || !e.View().Modified() || e.Quitting() || contents(t, "a") != "aaa\n" {
				t.Errorf("something was saved or closed: %v", all)
			}
		})
	}
}

func TestFiles(t *testing.T) {
	tests := []struct {
		name, keys string
		showing    string // path of the file on screen
		total      int
		message    string
		quit       bool
		file, want string // a file and what it should hold; optional
	}{
		{name: "open", keys: ":e a<Enter>", showing: "a", total: 1, message: `"a" 1 line`},
		{name: "open unusual", keys: ":e crlf<Enter>", showing: "crlf", total: 1, message: `"crlf" 2 lines [crlf bom noeol]`},
		{name: "open new", keys: ":e new<Enter>", showing: "new", total: 1, message: `"new" new file`},
		{name: "open two", keys: ":e a<Enter>:e b<Enter>", showing: "b", total: 2},
		{name: "open again", keys: ":e a<Enter>:e b<Enter>:e ./a<Enter>", showing: "a", total: 2},
		{name: "open at home", keys: ":e ~/old<Enter>", showing: "home/old", total: 1, message: `"home/old" 1 line`},
		{name: "open impossible name", keys: ":e a\x00<Enter>", total: 1, message: "Can't open a\x00: "},
		{name: "open directory", keys: ":e home<Enter>", total: 1},
		{name: "keeps an unnamed file with text", keys: "ix<Esc>:e a<Enter>", showing: "a", total: 2},
		{name: "enew", keys: ":e a<Enter>:enew<Enter>", total: 2},

		{name: "next", keys: ":e a<Enter>:e b<Enter>:bn<Enter>", showing: "a", total: 2, message: `"a"`},
		{name: "previous", keys: ":e a<Enter>:e b<Enter>:bp<Enter>:bp<Enter>", showing: "b", total: 2},
		{name: "by number", keys: ":e a<Enter>:e b<Enter>:b 1<Enter>", showing: "a", total: 2},
		{name: "by name", keys: ":e a<Enter>:e crlf<Enter>:b a<Enter>", showing: "a", total: 2},
		{name: "by ambiguous name", keys: ":e new1<Enter>:e new2<Enter>:b new<Enter>", showing: "new2", total: 2, message: "More than one"},
		{name: "by its whole path", keys: ":e a<Enter>:e sub/a<Enter>:e crlf<Enter>:b a<Enter>", showing: "a", total: 3},
		{name: "by its whole path, written another way", keys: ":e a<Enter>:e sub/a<Enter>:e crlf<Enter>:b ./a<Enter>", showing: "a", total: 3},
		{name: "by its name in a folder", keys: ":e sub/new<Enter>:e new.bak<Enter>:e a<Enter>:b new<Enter>", showing: "sub/new", total: 3},
		{name: "by a name in two folders", keys: ":e sub/new<Enter>:e other/new<Enter>:e a<Enter>:b new<Enter>", showing: "a", total: 3, message: "More than one"},
		{name: "list", keys: ":e a<Enter>:e b<Enter>:ls<Enter>", showing: "b", total: 2, message: "1:a  [2:b]"},
		{name: "close", keys: ":e a<Enter>:e b<Enter>:bd<Enter>", showing: "a", total: 1},
		{name: "close the only one", keys: ":e a<Enter>:bd<Enter>", total: 1},
		{name: "close discarding", keys: ":e a<Enter>x:bd!<Enter>", total: 1, file: "a", want: "aaa\n"},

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

		{name: "describe", keys: ":e a<Enter>:e b<Enter>:f<Enter>", showing: "b", total: 2, message: `"b" 1 line`},
		{name: "describe under another name", keys: ":e a<Enter>:f c<Enter>", showing: "a", total: 1, message: "Use :sav"},

		{name: "reload", keys: ":e a<Enter>x:e!<Enter>", showing: "a", total: 1, message: `"a" 1 line`},
		{name: "reload refused", keys: ":e a<Enter>x:e<Enter>", showing: "a", total: 1, message: ":e! discards"},

		{name: "quit", keys: ":q<Enter>", total: 1, quit: true},
		{name: "quit refused", keys: ":e a<Enter>x:e b<Enter>:q<Enter>", showing: "a", total: 2, message: "Unsaved changes in a"},
		{name: "quit discarding", keys: ":e a<Enter>x:q!<Enter>", showing: "a", total: 1, quit: true, file: "a", want: "aaa\n"},
		{name: "give up", keys: ":e a<Enter>x:cq<Enter>", showing: "a", total: 1, quit: true, file: "a", want: "aaa\n"},
		{name: "wq", keys: ":e a<Enter>x:wq<Enter>", showing: "a", total: 1, quit: true, file: "a", want: "aa\n"},
		{name: "wq with another unsaved", keys: ":e a<Enter>x:e b<Enter>x:wq<Enter>", showing: "a", total: 2, message: "Unsaved changes in a", file: "b", want: "bb\n"},
		{name: "wqa", keys: ":e a<Enter>x:e b<Enter>x:wqa<Enter>", showing: "b", total: 2, quit: true, file: "a", want: "aa\n"},
		{name: "wqa that can't save", keys: "ix<Esc>:e a<Enter>:wqa<Enter>", total: 2, message: "no file name"},
		{name: "x saves", keys: ":e a<Enter>x:x<Enter>", showing: "a", total: 1, quit: true, file: "a", want: "aa\n"},
		{name: "x with nothing to save", keys: ":e new<Enter>:x<Enter>", showing: "new", total: 1, quit: true},
		{name: "ZZ", keys: ":e a<Enter>xZZ", showing: "a", total: 1, quit: true, file: "a", want: "aa\n"},
		{name: "ZQ", keys: ":e a<Enter>xZQ", showing: "a", total: 1, quit: true, file: "a", want: "aaa\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := workspace(t)
			write(t, "home/old", "old\n")
			t.Setenv("HOME", "home")
			t.Setenv("USERPROFILE", "home")
			typeKeys(e, tt.keys)
			if got := e.View().Path; got != tt.showing {
				t.Errorf("showing %q, want %q", got, tt.showing)
			}
			if _, total := e.Files(); total != tt.total {
				t.Errorf("%d files open, want %d", total, tt.total)
			}
			if msg, _ := e.Message(); !strings.Contains(msg, tt.message) {
				t.Errorf("message %q, want %q", msg, tt.message)
			}
			if e.Quitting() != tt.quit {
				t.Errorf("Quitting() = %v", e.Quitting())
			}
			if gaveUp := strings.Contains(tt.keys, ":cq"); e.GaveUp() != gaveUp {
				t.Errorf("GaveUp() = %v", e.GaveUp())
			}
			if tt.file != "" {
				if got := contents(t, tt.file); got != tt.want {
					t.Errorf("%s holds %q, want %q", tt.file, got, tt.want)
				}
			}
		})
	}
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

func TestShowAndExecute(t *testing.T) {
	e := workspace(t)
	e.Execute("e a")
	e.Execute("e b")
	tests := []struct {
		show int
		want string
	}{{0, "a"}, {1, "b"}, {9, "b"}, {-1, "a"}}
	for _, tt := range tests {
		e.Show(tt.show)
		if got := e.View().Path; got != tt.want {
			t.Errorf("Show(%d) shows %q, want %q", tt.show, got, tt.want)
		}
	}
}

func TestReloadOfUnreadableFile(t *testing.T) {
	e := workspace(t)
	typeKeys(e, ":e a<Enter>")
	if err := os.Remove("a"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir("a", 0o755); err != nil {
		t.Fatal(err)
	}
	typeKeys(e, ":e<Enter>")
	if msg, isError := e.Message(); !isError || !strings.Contains(msg, "is a directory") {
		t.Errorf("got message %q", msg)
	}
	if got := e.View().Line(0); got != "aaa" {
		t.Errorf("the text was lost; have %q", got)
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

func TestReadIn(t *testing.T) {
	tests := []struct{ name, text, keys, want string }{
		{"below the cursor", "x\n|y\nz", ":r a<Enter>", "x\ny\n|1\n2\nz"},
		{"below a line", "x\ny\n|z", ":1r a<Enter>", "x\n|1\n2\ny\nz"},
		{"at the top", "x\n|y", ":0r a<Enter>", "|1\n2\nx\ny"},
		{"at the end", "|x\ny", ":$read a<Enter>", "x\ny\n|1\n2"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := open(t, tt.text)
			t.Chdir(t.TempDir())
			write(t, "a", "1\r\n2\r\n")
			typeKeys(e, tt.keys)
			if got := marked(e); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
			if msg, _ := e.Message(); msg != "2 lines read from a" {
				t.Errorf("got message %q", msg)
			}
			if typeKeys(e, "u"); marked(e) != tt.text {
				t.Errorf("undo gave %q", marked(e))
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
