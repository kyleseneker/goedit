package editor

import (
	"os"
	"strings"
	"testing"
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
	})
}

func TestCommandMessages(t *testing.T) {
	runMessages(t, "a a\na", []messageTest{
		{":zap<Enter>", "Unknown command: zap", true},
		{":&<Enter>", "Unknown command: &", true},
		{":'zd<Enter>", "Mark not set: z", true},
		{":1,'zd<Enter>", "Mark not set: z", true},
		{":r<Enter>", "Usage: :r name", true},
		{":r no/such<Enter>", "Can't read no/such: there's no such file", true},
		{":r .<Enter>", "Can't read .: . is a directory", true},
		{":e<Enter>", "No file name", true},
		{":b<Enter>", "No such file", true},
		{":b 9<Enter>", "No such file: 9", true},
		{":b zz<Enter>", "No such file: zz", true},
		{":ls<Enter>", "[1:[No Name]]", false},
		{"x:ls<Enter>", "[1:[No Name]+]", false},
		{":bn<Enter>", "[No Name]", false},
		{"x:q<Enter>", "Unsaved changes in [No Name]", true},
		{"x:bd<Enter>", "Unsaved changes", true},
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

// fileTest is some keys typed in a workspace, and what they do to its files.
type fileTest struct {
	name, keys string
	showing    string // path of the file on screen
	total      int
	message    string
	quit       bool
	file, want string // a file and what it should hold; optional
}

func runFiles(t *testing.T, tests []fileTest) {
	t.Helper()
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

func TestFiles(t *testing.T) {
	runFiles(t, []fileTest{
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
		{name: "wq! with another unsaved", keys: ":e a<Enter>x:e b<Enter>x:wq!<Enter>", showing: "a", total: 2, message: "Unsaved changes in a", file: "b", want: "bb\n"},
		{name: "wq!", keys: ":e a<Enter>x:wq!<Enter>", showing: "a", total: 1, quit: true, file: "a", want: "aa\n"},
		{name: "wqa", keys: ":e a<Enter>x:e b<Enter>x:wqa<Enter>", showing: "b", total: 2, quit: true, file: "a", want: "aa\n"},
		{name: "wqa that can't save", keys: "ix<Esc>:e a<Enter>:wqa<Enter>", total: 2, message: "no file name"},
		{name: "x saves", keys: ":e a<Enter>x:x<Enter>", showing: "a", total: 1, quit: true, file: "a", want: "aa\n"},
		{name: "x with nothing to save", keys: ":e new<Enter>:x<Enter>", showing: "new", total: 1, quit: true},
		{name: "x! with another unsaved", keys: ":e a<Enter>x:e b<Enter>x:x!<Enter>", showing: "a", total: 2, message: "Unsaved changes in a", file: "b", want: "bb\n"},
		{name: "x! with only another unsaved", keys: ":e a<Enter>x:e b<Enter>:x!<Enter>", showing: "a", total: 2, message: "Unsaved changes in a", file: "a", want: "aaa\n"},
		{name: "ZZ", keys: ":e a<Enter>xZZ", showing: "a", total: 1, quit: true, file: "a", want: "aa\n"},
		{name: "ZQ", keys: ":e a<Enter>xZQ", showing: "a", total: 1, quit: true, file: "a", want: "aaa\n"},
	})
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
