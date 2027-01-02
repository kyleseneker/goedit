package editor

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/kyleseneker/goedit/internal/buffer"
	"github.com/kyleseneker/goedit/internal/lsp"
)

// location returns a place as a server would give it.
func location(name string, line, from, to int) string {
	return fmt.Sprintf(`{"uri":"$DIR/%s","range":%s}`, name, between(line, from, line, to))
}

func between(line, from, toLine, to int) string {
	return fmt.Sprintf(`{"start":{"line":%d,"character":%d},"end":{"line":%d,"character":%d}}`, line, from, toLine, to)
}

// textEdit returns a change as a server would give it.
func textEdit(line, from, toLine, to int, text string) string {
	return fmt.Sprintf(`{"range":%s,"newText":%q}`, between(line, from, toLine, to), text)
}

func TestGoToCode(t *testing.T) {
	const text = "o|ne two\nthree\n"
	two := location("main.go", 1, 0, 5) + "," + location("sub/deep.txt", 1, 0, 6)
	tests := []struct {
		name, keys, method, answer string
		file, at                   string // where that leads
		message                    string
	}{
		{"definition", "gd", "definition", location("main.go", 1, 2, 5), "main.go", "one two\nth|ree", ""},
		{"definition, the other way", "<C-]>", "definition", location("main.go", 1, 2, 5), "main.go", "one two\nth|ree", ""},
		{"declaration", "gD", "declaration", location("main.go", 1, 2, 5), "main.go", "one two\nth|ree", ""},
		{"type", "gy", "typeDefinition", location("main.go", 1, 2, 5), "main.go", "one two\nth|ree", ""},
		{"implementation", "gI", "implementation", location("main.go", 1, 2, 5), "main.go", "one two\nth|ree", ""},
		{"only reference", "gr", "references", "[" + location("main.go", 1, 2, 5) + "]", "main.go", "one two\nth|ree", ""},
		{"in another file", "gd", "definition", location("sub/deep.txt", 1, 7, 9), "sub/deep.txt", "x\nneedle |one", `"sub/deep.txt" 2 lines`},
		{"and back", "gd<C-o>", "definition", location("sub/deep.txt", 1, 7, 9), "main.go", "o|ne two\nthree", ""},
		{"and back another way", "gdgg<C-t>", "definition", location("sub/deep.txt", 1, 7, 9), "main.go", "o|ne two\nthree", ""},
		{"in a new window", "<C-w>]<C-w>j", "definition", location("sub/deep.txt", 1, 7, 9), "main.go", "o|ne two\nthree", ""},
		{"past the end", "gd", "definition", location("main.go", 9, 9, 9), "main.go", "one two\nthre|e", ""},
		{"several", "gr<Down><Enter>", "references", "[" + two + "]", "sub/deep.txt", "x\n|needle one", `"sub/deep.txt" 2 lines`},
		{"the same one twice", "gd", "definition", "[" + location("sub/deep.txt", 1, 7, 9) + "," + location("sub//deep.txt", 1, 7, 9) + "]", "sub/deep.txt", "x\nneedle |one", `"sub/deep.txt" 2 lines`},
		{"only one to be read", "gd", "definition", "[" + location("sub", 0, 0, 0) + "," + location("main.go", 1, 2, 5) + "]", "main.go", "one two\nth|ree", ""},
		{"none to be read", "gd", "definition", "[" + location("sub", 0, 0, 0) + "," + location("sub", 1, 0, 0) + "]", "main.go", "o|ne two\nthree", "Can't open sub: "},
		{"none", "gd", "definition", "[]", "main.go", "o|ne two\nthree", "No definitions found"},
		{"nonsense", "gd", "definition", "3", "main.go", "o|ne two\nthree", "json: cannot unmarshal number"},
		{"not a file", "gd", "definition", `{"uri":"http://x/y"}`, "main.go", "o|ne two\nthree", "http://x/y isn't a file"},
		{"unreadable", "gd", "definition", location("sub", 0, 0, 0), "main.go", "o|ne two\nthree", "Can't open sub: "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, s := coding(t, text, answers{"textDocument/" + tt.method: tt.answer})
			typeSlowly(e, tt.keys)
			if got := e.View().Path; got != tt.file {
				t.Errorf("in %s, want %s", got, tt.file)
			}
			if got := marked(e); got != tt.at {
				t.Errorf("at %q, want %q", got, tt.at)
			}
			if msg, _ := e.Message(); !strings.HasPrefix(msg, tt.message) || tt.message == "" && msg != "" {
				t.Errorf("got message %q, want %q", msg, tt.message)
			}
			if got := s.last("textDocument/" + tt.method); !strings.Contains(got, `"position":{"line":0,"character":1}`) {
				t.Errorf("it was asked %s", got)
			}
		})
	}
}

func TestDefinitionInANewWindow(t *testing.T) {
	two := location("main.go", 1, 0, 5) + "," + location("sub/deep.txt", 1, 0, 6)
	tests := []struct {
		name, answer, keys, want string // the file in each window, with the focused one in brackets
		height                   int
	}{
		{"", location("sub/deep.txt", 1, 7, 9), "<C-w>]", "[sub/deep.txt] main.go", 20},
		{"with Ctrl", location("sub/deep.txt", 1, 7, 9), "<C-w><C-]>", "[sub/deep.txt] main.go", 20},
		{"in the same file", location("main.go", 1, 2, 5), "<C-w>]", "[main.go] main.go", 20},
		{"several", "[" + two + "]", "<C-w>]<Down><Enter>", "[sub/deep.txt] main.go", 20},
		{"none", "[]", "<C-w>]", "[main.go]", 20},
		{"no room", location("sub/deep.txt", 1, 7, 9), "<C-w>]", "[main.go]", 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, _ := coding(t, "o|ne two\nthree\n", answers{"textDocument/definition": tt.answer})
			e.Resize(40, tt.height)
			typeSlowly(e, tt.keys)
			if got := shown(e); got != tt.want {
				t.Errorf("showing %s, want %s", got, tt.want)
			}
		})
	}
}

func TestReferences(t *testing.T) {
	all := []string{
		location("main.go", 1, 0, 5), location("sub/deep.txt", 1, 0, 6), location("sub/deep.txt", 0, 0, 1),
		location("sub", 0, 0, 0), `{"uri":"http://x"}`,
	}
	e, s := coding(t, "one\n  three\n", answers{"textDocument/references": "[" + strings.Join(all, ",") + "]"})
	typeSlowly(e, "gr")
	const want = "> main.go:2: three\n  sub/deep.txt:2: needle one\n  sub/deep.txt:1: x"
	if p := e.Picker(); p == nil || p.Title != "References" || list(p) != want {
		t.Errorf("the list is %+v", p)
	}
	if got := s.last("textDocument/references"); !strings.Contains(got, `"includeDeclaration":true`) {
		t.Errorf("it was asked %s", got)
	}
}

func TestExplain(t *testing.T) {
	problems := diagnostic(1, 0, 0, 0, 3, "bad_name") + "," + diagnostic(2, 0, 4, 0, 5, "elsewhere")
	tests := []struct{ name, problems, answer, want, message string }{
		{"text", "", `{"contents":"hello"}`, "hello", ""},
		{"after what is wrong", problems, `{"contents":"hello"}`, "bad_name||hello", ""},
		{"only what is wrong", problems, `null`, "bad_name|", ""},
		{"nothing", "", `null`, "", "Nothing is known about this"},
		{"nonsense", "", `3`, "", "json: cannot unmarshal number"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, s := coding(t, "one two\n", answers{"textDocument/hover": tt.answer})
			if tt.problems != "" {
				publish(t, e, s, tt.problems)
			}
			typeSlowly(e, "K")
			var got []string
			for _, l := range e.Popup() {
				got = append(got, l.Text)
			}
			if strings.Join(got, "|") != tt.want {
				t.Errorf("it says %q, want %q", got, tt.want)
			}
			if msg, _ := e.Message(); !strings.HasPrefix(msg, tt.message) {
				t.Errorf("got message %q, want %q", msg, tt.message)
			}
			if typeKeys(e, "l"); e.Popup() != nil {
				t.Error("it is still there after another key")
			}
		})
	}
	e, _ := coding(t, "one two\n", answers{"textDocument/hover": `{"contents":"hello"}`})
	typeKeys(e, "Kl")
	if settle(e); e.Popup() != nil {
		t.Error("it came up after the cursor had moved on")
	}
}

func TestNote(t *testing.T) {
	tests := []struct {
		markdown, want string
		colored        string // the text of the first span
	}{
		{"", "", ""},
		{"a\n\n\n\nb\n", "a||b|", ""},
		{"\n\na", "a", ""},
		{"```go\nfunc f()\n```\n---\ntext", "func f()||text", "func"},
		{"```\nplain_text\\_\n```", `plain_text\_`, ""},
		{"see [Println](https://x.y/z) \\(or not\\)", "see Println (or not)", ""},
		{"# Title", "# Title", "# Title"},
	}
	for _, tt := range tests {
		var lines []string
		colored := ""
		for _, l := range note(tt.markdown) {
			lines = append(lines, l.Text)
			if len(l.Spans) > 0 && colored == "" {
				colored = l.Text[l.Spans[0].Start:l.Spans[0].End]
			}
		}
		if got := strings.Join(lines, "|"); got != tt.want || colored != tt.colored {
			t.Errorf("%q became %q with %q colored, want %q with %q", tt.markdown, got, colored, tt.want, tt.colored)
		}
	}
}

func TestSymbols(t *testing.T) {
	const nested = `[{"name":"Editor","kind":23,"selectionRange":{"start":{"line":1,"character":0},"end":{"line":1,"character":5}},
		"children":[{"name":"run","kind":6,"selectionRange":{"start":{"line":1,"character":2},"end":{"line":1,"character":3}}}]}]`
	tests := []struct{ name, answer, list, at, message string }{
		{"nested", nested, "> Editor  struct\n    run  method", "one\nth|ree", ""},
		{"none", "null", "", "|one\nthree", ""},
		{"nonsense", "3", "", "|one\nthree", "json: cannot unmarshal number"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, _ := coding(t, "one\nthree\n", answers{"textDocument/documentSymbol": tt.answer})
			typeSlowly(e, " s")
			if msg, _ := e.Message(); !strings.HasPrefix(msg, tt.message) {
				t.Errorf("got message %q, want %q", msg, tt.message)
			}
			if p := e.Picker(); p != nil {
				if got := list(p); got != tt.list {
					t.Errorf("the list shows\n%s\nwant\n%s", got, tt.list)
				}
				typeKeys(e, "<Down><Enter><Esc>")
			}
			if got := marked(e); got != tt.at {
				t.Errorf("went to %q, want %q", got, tt.at)
			}
		})
	}
	e, _ := coding(t, "one\nthree\n", answers{"textDocument/documentSymbol": nested})
	typeKeys(e, " sj")
	if settle(e); e.Picker() != nil {
		t.Error("the list came up after the user had moved on")
	}
}

func TestProjectSymbols(t *testing.T) {
	deep := `[{"name":"needle","kind":12,"location":` + location("sub/deep.txt", 1, 0, 6) + `},{"name":"x","kind":13,"location":{"uri":"http://x"}}]`
	tests := []struct{ name, answer, keys, list, at string }{
		{"found", "null||" + deep, " Sn", "> needle  function  sub/deep.txt", "x\n|needle one"},
		{"at once", deep, " S", "> needle  function  sub/deep.txt", "x\n|needle one"},
		{"nothing", "[]", " Sz", "", "|one"},
		{"refused", "!no", " Sz", "", "|one"},
		{"nonsense", "3", " Sz", "", "|one"},
		{"again", deep, " S<Esc> '", "> needle  function  sub/deep.txt", "x\n|needle one"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, _ := coding(t, "one\n", answers{"workspace/symbol": tt.answer})
			typeSlowly(e, tt.keys)
			if got := list(e.Picker()); got != tt.list {
				t.Errorf("the list shows\n%s\nwant\n%s", got, tt.list)
			}
			typeKeys(e, "<Enter><Esc>")
			if got := marked(e); got != tt.at {
				t.Errorf("went to %q, want %q", got, tt.at)
			}
		})
	}
	e, _ := coding(t, "one\n", answers{"workspace/symbol": deep})
	typeKeys(e, " Sne") // all three answers come after the last key
	settle(e)
	if got := list(e.Picker()); got != "> needle  function  sub/deep.txt" {
		t.Errorf("the list shows\n%s", got)
	}
	e, _ = coding(t, "one\n", answers{"workspace/symbol": deep})
	typeKeys(e, " S<Esc> '") // back before there was an answer
	settle(e)
	if got := list(e.Picker()); got != "> needle  function  sub/deep.txt" {
		t.Errorf("the list shows\n%s", got)
	}
	e, _ = coding(t, "one\n", answers{"initialize": `{"capabilities":{}}`})
	typeKeys(e, " S")
	if msg, _ := e.Message(); msg != "gopls doesn't offer that" || e.Picker() != nil {
		t.Errorf("got message %q", msg)
	}
}

func TestRename(t *testing.T) {
	both := `{"changes":{"$DIR/main.go":[` + textEdit(0, 0, 0, 3, "uno") + `,` + textEdit(1, 4, 1, 7, "uno") + `],` +
		`"$DIR/sub/deep.txt":[` + textEdit(1, 7, 1, 10, "uno") + `]}}`
	const text = "|one two\ntwo one\n"
	tests := []struct{ name, answer, keys, want, message string }{
		{"one file", `{"changes":{"$DIR/main.go":[` + textEdit(0, 0, 0, 3, "uno") + `]}}`, " r<C-u>uno<Enter>", "|uno two\ntwo one", "Changed 1 place"},
		{"two files", both, " r<C-u>uno<Enter><Enter>", "|uno two\ntwo uno", "Changed 3 places in 2 files (:wa saves, Space u takes it back)"},
		{"undone", both, " r<C-u>uno<Enter><Enter>u", "|one two\ntwo one", "Undone in this file only (Space u takes it back in 1 other)"},
		{"nothing to do", `null`, " r<C-u>uno<Enter>", "|one two\ntwo one", "Nothing to change"},
		{"same name", both, " r<Enter>", "|one two\ntwo one", ""},
		{"no name", both, " r<C-u><Enter>", "|one two\ntwo one", ""},
		{"cancelled", both, " rx<Esc>", "|one two\ntwo one", ""},
		{"nonsense", `3`, " rx<Enter>", "|one two\ntwo one", "json: cannot unmarshal number"},
		{"refused", `!it's taken`, " rx<Enter>", "|one two\ntwo one", "gopls: it's taken"},
		{"wants to move files", `{"documentChanges":[{"kind":"rename"}]}`, " rx<Enter>", "|one two\ntwo one", "this would rename files, which isn't supported"},
		{"a file that is gone", `{"changes":{"$DIR/gone":[]}}`, " rx<Enter>", "|one two\ntwo one", "gone doesn't exist"},
		{"a directory", `{"changes":{"$DIR/sub":[]}}`, " rx<Enter>", "|one two\ntwo one", "sub"},
		{"not a file", `{"changes":{"http://x":[]}}`, " rx<Enter>", "|one two\ntwo one", "http://x isn't a file"},
		{"no word there", both, ":%d<Enter> r", "|", noWord},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, _ := coding(t, text, answers{"textDocument/rename": tt.answer})
			typeSlowly(e, tt.keys)
			if got := marked(e); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
			if msg, _ := e.Message(); !strings.HasPrefix(msg, tt.message) || tt.message == "" && msg != "" {
				t.Errorf("got message %q, want %q", msg, tt.message)
			}
		})
	}

	e, s := coding(t, text, answers{"textDocument/rename": both})
	typeSlowly(e, " r<C-u>uno<Enter><Enter>")
	if got := s.last("textDocument/rename"); !strings.Contains(got, `"newName":"uno"`) {
		t.Errorf("it was asked %s", got)
	}
	if got := contents(t, "sub/deep.txt"); got != "x\nneedle one\n" {
		t.Errorf("the other file was already saved: %q", got)
	}
	typeKeys(e, ":wa<Enter>")
	if got := contents(t, "sub/deep.txt"); got != "x\nneedle uno\n" {
		t.Errorf("the other file was saved as %q", got)
	}

	e, _ = coding(t, text, answers{"initialize": `{"capabilities":{}}`})
	typeKeys(e, " r")
	if msg, _ := e.Message(); msg != "gopls doesn't offer that" || e.prompt != nil {
		t.Errorf("got message %q", msg)
	}
}

func TestFormat(t *testing.T) {
	better := "[" + textEdit(0, 0, 0, 1, "A") + "]"
	tests := []struct{ name, answer, keys, want, saved, message string }{
		{"asked", better, " =", "|Abc", "abc\n", ""},
		{"refused", "!syntax error", " =", "|abc", "abc\n", "gopls: syntax error"},
		{"nonsense", "3", " =", "|abc", "abc\n", "gopls: json: cannot unmarshal number"},
		{"not when saving", better, "x:w<Enter>", "|bc", "bc\n", `"main.go" saved, 1 line`},
		{"when saving", better, ":set fos<Enter>:w<Enter>", "|Abc", "Abc\n", `"main.go" saved, 1 line`},
		{"when saving under another name", better, ":set fos<Enter>:sav b.go<Enter>", "|Abc", "abc\n", `"b.go" saved, 1 line`},
		{"backwards", "[" + textEdit(0, 1, 0, 0, "A") + "]", " =", "|abc", "abc\n", "gopls: the changes to main.go make no sense, so none were made"},
		{"saved without nonsense", "[" + textEdit(0, 1, 0, 0, "A") + "]", ":set fos<Enter>x:w<Enter>", "|bc", "bc\n",
			`"main.go" saved, 1 line, not formatted: the changes to main.go make no sense`},
		{"saved regardless", "!syntax error", ":set fos<Enter>$x:w<Enter>", "a|b", "ab\n", `"main.go" saved, 1 line, not formatted: syntax error`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, _ := coding(t, "abc\n", answers{"textDocument/formatting": tt.answer})
			typeSlowly(e, tt.keys)
			if got := marked(e); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
			if got := contents(t, "main.go"); got != tt.saved {
				t.Errorf("the file holds %q, want %q", got, tt.saved)
			}
			if msg, _ := e.Message(); !strings.HasPrefix(msg, tt.message) {
				t.Errorf("got message %q, want %q", msg, tt.message)
			}
		})
	}
	runMessages(t, "one", []messageTest{{" =", noServer, true}})
}

// A server has to be told how a file is indented, or it changes that too.
func TestFormatIndent(t *testing.T) {
	tests := []struct{ name, text, keys, want string }{
		{"tabs", "a\n\tb\n", "", `"options":{"insertSpaces":false,"tabSize":4}`},
		{"wide tabs", "a\n\tb\n", ":set ts=8<Enter>", `"options":{"insertSpaces":false,"tabSize":8}`},
		{"two spaces", "a\n  b\n", "", `"options":{"insertSpaces":true,"tabSize":2}`},
		{"three spaces", "a\n   b\n", "", `"options":{"insertSpaces":true,"tabSize":3}`},
		{"as asked", "a\n  b\n", ":set sw=8<Enter>", `"options":{"insertSpaces":true,"tabSize":8}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, s := coding(t, tt.text, answers{"textDocument/formatting": "[]"})
			typeSlowly(e, tt.keys+" =")
			if got := s.last("textDocument/formatting"); !strings.Contains(got, tt.want) {
				t.Errorf("it was asked %s, want %s", got, tt.want)
			}
		})
	}
}

// Saving goes on by itself, so what comes after it must fit what the user has
// done in the meantime.
func TestSaveAndGo(t *testing.T) {
	better := "[" + textEdit(0, 0, 0, 1, "A") + "]"
	tests := []struct {
		name, keys string
		quit       bool
		saved      string
	}{
		{"quit", ":wq<Enter>", true, "Abc\n"},
		{"typing again", ":wq<Enter>ix", false, "abc\n"},
		{"in another window", ":wq<Enter><C-w>s<C-w>w", false, "Abc\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, _ := coding(t, "abc\n", answers{"textDocument/formatting": better})
			e.FormatOnSave = true
			typeKeys(e, tt.keys)
			settle(e)
			if e.Quitting() != tt.quit {
				t.Errorf("quitting is %v", e.Quitting())
			}
			if got := contents(t, "main.go"); got != tt.saved {
				t.Errorf("the file holds %q, want %q", got, tt.saved)
			}
		})
	}
}

// What is saved is the text as it was when that was asked for, whatever comes
// before the server has formatted it.
func TestSaveInterrupted(t *testing.T) {
	better := "[" + textEdit(0, 0, 0, 1, "A") + "]"
	const early = `"main.go" saved, 1 line, not formatted in time`
	tests := []struct {
		name, keys, later string // later is typed after the server has answered
		quit              bool
		want, saved       string
		modified          bool
		message           string
	}{
		{"by typing", "x:w<Enter>iZ", "", false, "Z|bc", "bc\n", true, early},
		{"by typing that is undone", "x:w<Enter>iZ", "<Esc>u:q<Enter>", true, "|bc", "bc\n", false, ""},
		{"by undo", "xx:w<Enter>u", "", false, "|bc", "c\n", true, early},
		{"by redo", "xu:w<Enter><C-r>", "", false, "|bc", "abc\n", true, early},
		{"by reading it again", "x:w<Enter>:e<Enter>", "", false, "|bc", "bc\n", false, `"main.go" 1 line`},
		{"by reading it again regardless", "x:w<Enter>:e!<Enter>", "", false, "|bc", "bc\n", false, `"main.go" 1 line`},
		{"by closing it", "x:w<Enter>:bd<Enter>", "", false, "|", "bc\n", false, early},
		{"by closing it regardless", "x:w<Enter>:bd!<Enter>", "", false, "|", "bc\n", false, early},
		{"by quitting", "x:w<Enter>:q<Enter>", "", true, "|bc", "bc\n", false, early},
		{"by quitting regardless", "x:w<Enter>:qa!<Enter>", "", true, "|bc", "bc\n", false, early},
		{"by saving everything", "x:w<Enter>:wa<Enter>", "", false, "|bc", "bc\n", false, "0 files saved"},
		{"by saving again", "x:w<Enter>:w<Enter>", "", false, "|Ac", "Ac\n", false, `"main.go" saved, 1 line`},
		{"by nothing that matters", "x:w<Enter>$yy", "", false, "A|c", "Ac\n", false, `"main.go" saved, 1 line`},
		{"when it was a copy", "x:w copy<Enter>iZ", "<Esc>:q<Enter>", false, "|Zbc", "abc\n", true, `"copy" saved, 1 line, not formatted in time`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, _ := coding(t, "abc\n", answers{"textDocument/formatting": better})
			e.FormatOnSave = true
			typeKeys(e, tt.keys)
			settle(e)
			msg, _ := e.Message()
			typeKeys(e, tt.later)
			if got := marked(e); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
			if e.Quitting() != tt.quit || e.View().Modified() != tt.modified {
				t.Errorf("quitting is %v, modified is %v", e.Quitting(), e.View().Modified())
			}
			if got := contents(t, "main.go"); got != tt.saved {
				t.Errorf("the file holds %q, want %q", got, tt.saved)
			}
			if msg != tt.message && tt.message != "" {
				t.Errorf("got message %q, want %q", msg, tt.message)
			}
		})
	}
}

// If the save that was waiting goes wrong, nothing that relies on it happens.
func TestSaveInterruptedAndFailed(t *testing.T) {
	for _, keys := range []string{":q!<Enter>", ":qa!<Enter>", ":e!<Enter>", ":bd!<Enter>", ":wa!<Enter>", ":wqa!<Enter>", ":w!<Enter>"} {
		e, _ := coding(t, "abc\n", answers{"textDocument/formatting": "[]"})
		e.FormatOnSave = true
		typeKeys(e, "x:w<Enter>")
		write(t, "main.go", "somebody else's\n")
		typeKeys(e, keys)
		if msg, bad := e.Message(); !bad || !strings.HasPrefix(msg, "Can't save main.go: it has changed on disk") {
			t.Errorf("%s: got message %q", keys, msg)
		}
		if settle(e); e.Quitting() || marked(e) != "|bc" || !e.View().Modified() {
			t.Errorf("%s: went ahead, leaving %q", keys, marked(e))
		}
		if got := contents(t, "main.go"); got != "somebody else's\n" {
			t.Errorf("%s: the file holds %q", keys, got)
		}
	}
}

// An answer is about the text that was asked about, even if what has replaced
// it is just as new.
func TestAnswerAfterReload(t *testing.T) {
	edit := textEdit(0, 0, 0, 1, "A")
	tests := []struct{ name, keys, message string }{
		{"format", " =", `"main.go" 1 line`},
		{"rename", " rx<Enter>", "The text changed before gopls answered"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, _ := coding(t, "abc\n", answers{
				"textDocument/formatting": "[" + edit + "]", "textDocument/rename": `{"changes":{"$DIR/main.go":[` + edit + `]}}`,
			})
			typeKeys(e, tt.keys)
			write(t, "main.go", "xyz\n")
			typeKeys(e, ":e!<Enter>")
			settle(e)
			if got := marked(e); got != "|xyz" {
				t.Errorf("got %q", got)
			}
			if msg, _ := e.Message(); msg != tt.message {
				t.Errorf("got message %q, want %q", msg, tt.message)
			}
		})
	}
}

func TestFix(t *testing.T) {
	edit := `{"changes":{"$DIR/main.go":[` + textEdit(0, 0, 0, 1, "A") + `]}}`
	tests := []struct {
		name          string
		a             answers
		list          string
		want, message string
	}{
		{"an edit", answers{"textDocument/codeAction": `[{"title":"Do it","edit":` + edit + `},{"title":"No","disabled":{"reason":"x"}}]`},
			"> Do it", "|Abc", "Changed 1 place"},
		{"a command", answers{"textDocument/codeAction": `[{"title":"Run","command":{"title":"t","command":"go","arguments":[1]}}]`},
			"> Run", "|abc", ""},
		{"a bare command", answers{"textDocument/codeAction": `[{"title":"Run","command":"go"}]`, "workspace/executeCommand": "!no way"},
			"> Run", "|abc", "gopls: no way"},
		{"the rest to be asked for", answers{"textDocument/codeAction": `[{"title":"Do it"}]`, "codeAction/resolve": `{"title":"Do it","edit":` + edit + `}`},
			"> Do it", "|Abc", "Changed 1 place"},
		{"no rest", answers{"textDocument/codeAction": `[{"title":"Do it"}]`, "codeAction/resolve": `{}`},
			"> Do it", "|abc", "gopls didn't say how"},
		{"refused later", answers{"textDocument/codeAction": `[{"title":"Do it"}]`, "codeAction/resolve": `!too late`},
			"> Do it", "|abc", "gopls: too late"},
		{"an edit that can't be made", answers{"textDocument/codeAction": `[{"title":"Do it","edit":{"documentChanges":[` + change("main.go", "7") + `]},"command":"go"}]`,
			"workspace/executeCommand": "!it went on regardless"}, "> Do it", "|abc", "main.go isn't as gopls last saw it"},
		{"an edit and a command", answers{"textDocument/codeAction": `[{"title":"Do it","edit":` + edit + `,"command":"go"}]`, "workspace/executeCommand": "!it was asked"},
			"> Do it", "|Abc", "gopls: it was asked"},
		{"none", answers{"textDocument/codeAction": `[]`}, "", "|abc", "Nothing to suggest here"},
		{"nonsense", answers{"textDocument/codeAction": `3`}, "", "|abc", "json: cannot unmarshal number"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, s := coding(t, "abc\n", tt.a)
			publish(t, e, s, diagnostic(1, 0, 0, 0, 1, "bad"))
			typeSlowly(e, " a")
			if got := s.last("textDocument/codeAction"); !strings.Contains(got, `"message":"bad"`) {
				t.Errorf("it was asked %s", got)
			}
			if p := e.Picker(); p != nil {
				if got := list(p); got != tt.list {
					t.Errorf("the list shows\n%s\nwant\n%s", got, tt.list)
				}
				typeSlowly(e, "<Enter>")
			}
			if got := marked(e); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
			if msg, _ := e.Message(); !strings.HasPrefix(msg, tt.message) || tt.message == "" && msg != "" {
				t.Errorf("got message %q, want %q", msg, tt.message)
			}
		})
	}
	e, _ := coding(t, "abc\n", answers{"textDocument/codeAction": `[{"title":"Do it","edit":` + edit + `}]`})
	typeSlowly(e, " a")
	e.Close()
	typeKeys(e, "<Enter>")
	if msg, _ := e.Message(); msg != "gopls is no longer running" || marked(e) != "|abc" {
		t.Errorf("got message %q and text %q", msg, marked(e))
	}
	e, _ = coding(t, "abc\n", answers{"textDocument/codeAction": `[{"title":"Do it"}]`})
	typeKeys(e, " al")
	if settle(e); e.Picker() != nil {
		t.Error("the list came up after the user had moved on")
	}
	runMessages(t, "one", []messageTest{{" a", noServer, true}, {" s", noServer, true}, {"gd", noServer, true}, {"K", noServer, true}})
}

// Servers may count characters in their own way.
func TestPositions(t *testing.T) {
	const line = "é世𝄞x"
	tests := []struct {
		encoding        lsp.Encoding
		offset, counted int
	}{
		{lsp.UTF8, 9, 9}, {lsp.UTF16, 9, 4}, {lsp.UTF16, 2, 1}, {lsp.UTF8, 0, 0},
	}
	f := open(t, "a\n"+line).View().File
	for _, tt := range tests {
		s := &server{Server: &lsp.Server{Encoding: tt.encoding}}
		if got := s.toServer(f, buffer.Pos{Line: 1, Col: tt.offset}); got != (lsp.Position{Line: 1, Character: tt.counted}) {
			t.Errorf("%s: %d became %+v", tt.encoding, tt.offset, got)
		}
		if got := s.fromServer(f, lsp.Position{Line: 1, Character: tt.counted}); got != (buffer.Pos{Line: 1, Col: tt.offset}) {
			t.Errorf("%s: %d came back as %+v", tt.encoding, tt.counted, got)
		}
	}
	s := &server{Server: &lsp.Server{Encoding: lsp.UTF8}}
	outside := []buffer.Pos{s.fromServer(f, lsp.Position{Line: -1}), s.fromServer(f, lsp.Position{Line: 7})}
	if !slices.Equal(outside, []buffer.Pos{{}, f.End()}) {
		t.Errorf("places outside the file became %v", outside)
	}
}
