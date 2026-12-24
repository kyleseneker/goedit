package editor

import (
	"fmt"
	"os"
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
		{"declaration", "gD", "declaration", location("main.go", 1, 2, 5), "main.go", "one two\nth|ree", ""},
		{"type", "gy", "typeDefinition", location("main.go", 1, 2, 5), "main.go", "one two\nth|ree", ""},
		{"implementation", "gI", "implementation", location("main.go", 1, 2, 5), "main.go", "one two\nth|ree", ""},
		{"only reference", "gr", "references", "[" + location("main.go", 1, 2, 5) + "]", "main.go", "one two\nth|ree", ""},
		{"in another file", "gd", "definition", location("sub/deep.txt", 1, 7, 9), "sub/deep.txt", "x\nneedle |one", `"sub/deep.txt" 2 lines`},
		{"and back", "gd<C-o>", "definition", location("sub/deep.txt", 1, 7, 9), "main.go", "o|ne two\nthree", ""},
		{"past the end", "gd", "definition", location("main.go", 9, 9, 9), "main.go", "one two\nthre|e", ""},
		{"several", "gr<Down><Enter>", "references", "[" + two + "]", "sub/deep.txt", "x\n|needle one", `"sub/deep.txt" 2 lines`},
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
		{"two files", both, " r<C-u>uno<Enter>", "|uno two\ntwo uno", "Changed 3 places in 2 files (:wa saves them)"},
		{"undone", both, " r<C-u>uno<Enter>u", "|one two\ntwo one", ""},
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
	typeSlowly(e, " r<C-u>uno<Enter>")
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

// change is a server's change to one file.
func change(name, version string, edits ...string) string {
	return `{"textDocument":{"uri":"$DIR/` + name + `","version":` + version + `},"edits":[` + strings.Join(edits, ",") + `]}`
}

// Either everything that a server wants to change is changed, or nothing is.
func TestApplyEverywhere(t *testing.T) {
	const main = "one two\ntwo one\n"
	first, inDeep := textEdit(0, 0, 0, 3, "uno"), textEdit(1, 7, 1, 10, "uno")
	const outdated, nonsense = " isn't as gopls last saw it, so nothing was changed", " make no sense, so none were made"
	tests := []struct {
		name    string
		changes []string
		before  string // keys typed before asking
		between string // and before the answer
		disk    string // what is in the other file by then
		message string // or "" if it should work
	}{
		{"this version", []string{change("main.go", "1", first), change("sub/deep.txt", "null", inDeep)}, "", "", "", ""},
		{"a later version", []string{change("sub/deep.txt", "0", inDeep), change("main.go", "3", first)}, "xu", "", "", ""},
		{"no version", []string{change("main.go", "0", first), change("sub/deep.txt", "-1", inDeep)}, "", "", "", ""},
		{"an old version", []string{change("sub/deep.txt", "null", inDeep), change("main.go", "1", first)}, "xu", "", "", "main.go" + outdated},
		{"a version of a file that was closed", []string{change("main.go", "1", first), change("sub/deep.txt", "2", inDeep)}, "", "", "", "sub/deep.txt" + outdated},
		{"another open file", []string{change("main.go", "1", first), change("sub/deep.txt", "null", inDeep)}, ":e sub/deep.txt<Enter>:b1<Enter>", "", "", ""},
		{"another file with changes", []string{change("main.go", "1", first), change("sub/deep.txt", "null", inDeep)},
			":e sub/deep.txt<Enter>xu:b1<Enter>:b2<Enter>ddu:s/x/y/<Enter>:b1<Enter>", "", "", "sub/deep.txt" + outdated},
		{"another file that is changed meanwhile", []string{change("main.go", "1", first), change("sub/deep.txt", "null", inDeep)},
			":e sub/deep.txt<Enter>:b1<Enter>", ":b2<Enter>x:w<Enter>:b1<Enter>", "", "sub/deep.txt" + outdated},
		{"another file that is opened and changed meanwhile", []string{change("main.go", "1", first), change("sub/deep.txt", "null", inDeep)},
			"", ":e sub/deep.txt<Enter>x:b1<Enter>", "", "sub/deep.txt" + outdated},
		{"another file that is different on disk", []string{change("main.go", "1", first), change("sub/deep.txt", "null", inDeep)},
			":e sub/deep.txt<Enter>:b1<Enter>", "", "y\nneedle one\n", "sub/deep.txt" + outdated},
		{"no such line", []string{change("main.go", "1", first), change("sub/deep.txt", "null", textEdit(3, 0, 3, 0, "x"))}, "", "", "", "the changes to sub/deep.txt" + nonsense},
		{"before the first line", []string{change("main.go", "1", textEdit(-1, 0, 0, 0, "x"))}, "", "", "", "the changes to main.go" + nonsense},
		{"before the start of a line", []string{change("main.go", "1", textEdit(1, -1, 1, 0, "x"))}, "", "", "", "the changes to main.go" + nonsense},
		{"backwards", []string{change("main.go", "1", textEdit(1, 1, 1, 0, "x"))}, "", "", "", "the changes to main.go" + nonsense},
		{"overlapping", []string{change("main.go", "1", textEdit(0, 2, 0, 4, "x"), first)}, "", "", "", "the changes to main.go" + nonsense},
		{"side by side", []string{change("main.go", "1", textEdit(0, 3, 0, 4, " "), first), change("sub/deep.txt", "null", inDeep)}, "", "", "", ""},
		{"one on top of the other", []string{
			change("main.go", "1", textEdit(0, 0, 0, 0, "a\nb\nc\nd\n")), change("sub/deep.txt", "null", textEdit(1, 7, 1, 10, "")),
			change("main.go", "1", textEdit(4, 0, 4, 3, "uno")), change("sub/deep.txt", "null", textEdit(1, 7, 1, 7, "uno")), change("main.go", "1", textEdit(0, 0, 4, 0, "")),
		}, "", "", "", ""},
		{"files to delete", []string{change("main.go", "1", first), `{"kind":"delete","uri":"$DIR/sub/deep.txt"}`}, "", "", "", "this would delete files, which isn't supported"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, _ := coding(t, main, answers{"textDocument/rename": `{"documentChanges":[` + strings.Join(tt.changes, ",") + `]}`})
			typeSlowly(e, tt.before)
			total := len(e.files)
			typeKeys(e, " r<C-u>uno<Enter>"+tt.between)
			if tt.disk != "" {
				write(t, "sub/deep.txt", tt.disk)
			}
			if tt.between != "" {
				total = 2
			}
			settle(e)
			msg, bad := e.Message()
			if tt.message == "" {
				if !strings.HasPrefix(msg, "Changed ") || bad {
					t.Errorf("got message %q", msg)
				}
				typeKeys(e, ":wa<Enter>")
				if a, b := contents(t, "main.go"), contents(t, "sub/deep.txt"); a != "uno two\ntwo one\n" || b != "x\nneedle uno\n" {
					t.Errorf("main.go has %q, the other %q", a, b)
				}
				return
			}
			if msg != tt.message || !bad {
				t.Errorf("got message %q, want %q", msg, tt.message)
			}
			if got := string(e.files[0].Bytes()); got != main || e.files[0].Modified() && tt.before == "" {
				t.Errorf("main.go became %q", got)
			}
			if len(e.files) != total {
				t.Errorf("%d files are open, want %d", len(e.files), total)
			}
			if f := e.opened("sub/deep.txt"); f != nil && strings.Contains(string(f.Bytes()), "uno") {
				t.Errorf("the other file became %q", f.Bytes())
			}
		})
	}
}

// A server may know a file by two names, and give the changes to it for each.
func TestTwoNames(t *testing.T) {
	link := func(t *testing.T) {
		t.Helper()
		if err := os.Symlink(".", "alias"); err != nil {
			t.Skip(err) // on Windows it needs extra privileges
		}
	}
	main, deep := textEdit(1, 0, 1, 3, "total"), textEdit(1, 7, 1, 10, "total")
	onDisk := textEdit(0, 0, 0, 3, "total") // where it was before a line was added above
	tests := []struct{ name, changes string }{
		{"by file", `"changes":{"$DIR/alias/main.go":[` + onDisk + `],"$DIR/main.go":[` + main + `],"$DIR/alias/sub/deep.txt":[` + deep + `],"$DIR/sub/deep.txt":[` + deep + `]}`},
		{"in order", `"documentChanges":[` + strings.Join([]string{
			change("alias/main.go", "null", onDisk), change("sub/deep.txt", "null", deep), change("main.go", "null", main), change("alias/sub/deep.txt", "null", deep),
		}, ",") + `]`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, _ := coding(t, "|add\n", answers{"textDocument/rename": "{" + tt.changes + "}"})
			link(t)
			typeSlowly(e, "Onew<Esc>j0 r<C-u>total<Enter>")
			if msg, _ := e.Message(); msg != "Changed 2 places in 2 files (:wa saves them)" || len(e.files) != 2 {
				t.Errorf("got message %q, with %d files open", msg, len(e.files))
			}
			typeKeys(e, ":wa<Enter>")
			if a, b := contents(t, "main.go"), contents(t, "sub/deep.txt"); a != "new\ntotal\n" || b != "x\nneedle total\n" {
				t.Errorf("main.go has %q, the other %q", a, b)
			}
		})
	}

	place := func(name string, line int) string {
		return fmt.Sprintf(`{"uri":"$DIR/%s","range":%s}`, name, between(line, 0, line, 1))
	}
	e, _ := coding(t, "one\ntwo\n", answers{"textDocument/references": "[" + strings.Join([]string{
		place("alias/main.go", 0), place("main.go", 0), place("main.go", 1), place("sub/deep.txt", 0), place("alias/sub/deep.txt", 0),
	}, ",") + "]"})
	link(t)
	typeSlowly(e, "gr")
	if got, want := list(e.Picker()), "> main.go:1: one\n  main.go:2: two\n  sub/deep.txt:1: x"; got != want {
		t.Errorf("the list shows\n%s\nwant\n%s", got, want)
	}
}

func TestApplyEdits(t *testing.T) {
	tests := []struct{ name, text, edits, want string }{
		{"one", "a|bc\n", textEdit(0, 1, 0, 2, "X"), "a|Xc"},
		{"before the cursor", "abc|d\n", textEdit(0, 0, 0, 1, "XYZ"), "XYZbc|d"},
		{"in the order given", "|a\n", textEdit(0, 1, 0, 1, "1") + "," + textEdit(0, 1, 0, 1, "2"), "|a12"},
		{"in any order", "|abc\n", textEdit(0, 2, 0, 3, "3") + "," + textEdit(0, 0, 0, 1, "1"), "|1b3"},
		{"a new line above", "one\nt|wo\n", textEdit(0, 0, 0, 0, "zero\n"), "zero\none\nt|wo"},
		{"line breaks from elsewhere", "|a\n", textEdit(0, 1, 0, 1, "\r\nb"), "|a\nb"},
		{"everything, much the same", "one\ntwo\nth|ree\nfour\n", textEdit(0, 0, 4, 0, "one\nTWO\nthree\nfour\n"), "one\nTWO\nth|ree\nfour"},
		{"everything, no different", "one\nt|wo\n", textEdit(0, 0, 2, 0, "one\ntwo\n"), "one\nt|wo"},
		{"shorter", "one\nt|wo\nthree\n", textEdit(0, 0, 3, 0, "one\ntwo\n"), "one\nt|wo"},
		{"longer", "one\nt|wo\n", textEdit(0, 0, 2, 0, "one\ntwo\nthree\n"), "one\nt|wo\nthree"},
		{"added after the last line", "|one\n", textEdit(1, 0, 1, 0, "two\n"), "|one\ntwo"},
		{"the last line removed", "|one\ntwo\n", textEdit(1, 0, 2, 0, ""), "|one"},
		{"everything removed", "o|ne\n", textEdit(0, 0, 1, 0, ""), "|"},
		{"nothing at all", "o|ne\n", textEdit(1, 0, 1, 0, ""), "o|ne"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, _ := coding(t, tt.text, answers{"textDocument/formatting": "[" + tt.edits + "]"})
			typeSlowly(e, " =")
			if got := marked(e); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
			if typeKeys(e, "u"); string(e.View().Bytes()) != strings.Replace(tt.text, "|", "", 1) {
				t.Errorf("undo gave %q", e.View().Bytes())
			}
		})
	}
}

func TestTrim(t *testing.T) {
	tests := []struct{ text, to, want string }{
		{"a\nb\nc", "a\nb\nc", ""},
		{"a\nb\nc", "a\nX\nc", "1:0-1:1 X"},
		{"a\nb\nc", "X\nb\nc", "0:0-0:1 X"},
		{"a\nb\nc", "a\nb\nX", "2:0-2:1 X"},
		{"a\nb\nc", "X", "0:0-2:1 X"},
		{"a\nb\nc", "a\nb\nb\nc", "2:0-2:1 b\nc"},
		{"a", "b", "0:0-0:1 b"},
		{"a", "a\nb", "0:1-0:1 \nb"},
		{"a\nb", "a", "0:1-1:1 "},
		{"a\nb", "ab", "0:0-1:1 ab"},
	}
	for _, tt := range tests {
		f := open(t, tt.text).View().File
		from, to, s := f.trim(buffer.Pos{}, f.End(), tt.to)
		got := fmt.Sprintf("%d:%d-%d:%d %s", from.Line, from.Col, to.Line, to.Col, s)
		if tt.want == "" {
			tt.want = "2:1-2:1 "
		}
		if got != tt.want {
			t.Errorf("%q to %q: got %q, want %q", tt.text, tt.to, got, tt.want)
		}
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
		{"backwards", "[" + textEdit(0, 1, 0, 0, "A") + "]", " =", "|abc", "abc\n", "gopls: the changes to main.go make no sense, so none were made"},
		{"saved without nonsense", "[" + textEdit(0, 1, 0, 0, "A") + "]", ":set fos<Enter>x:w<Enter>", "|bc", "bc\n",
			`"main.go" saved, 1 line, not formatted: the changes to main.go make no sense`},
		{"saved regardless", "!syntax error", ":set fos<Enter>$x:w<Enter>", "a|b", "ab\n", `"main.go" saved, 1 line, not formatted: syntax error`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, s := coding(t, "abc\n", answers{"textDocument/formatting": tt.answer})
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
			if got := s.last("textDocument/formatting"); tt.name == "asked" && !strings.Contains(got, `"options":{"insertSpaces":false,"tabSize":4}`) {
				t.Errorf("it was asked %s", got)
			}
		})
	}
	runMessages(t, "one", []messageTest{{" =", noServer, true}})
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
		if msg, bad := e.Message(); !bad || !strings.HasPrefix(msg, "Can't save main.go: file has changed on disk") {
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
