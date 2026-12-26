package editor

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/kyleseneker/goedit/internal/buffer"
)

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
			if e.Picker() != nil {
				typeKeys(e, "<Enter>")
			}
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
			typeSlowly(e, "Onew<Esc>j0 r<C-u>total<Enter><Enter>")
			if msg, _ := e.Message(); msg != "Changed 2 places in 2 files (:wa saves, Space u takes it back)" || len(e.files) != 2 {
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
		{"in the middle of a character", "|xe\u0301y\n", textEdit(0, 1, 0, 2, "a"), "|xa\u0301y"},
		{"to the middle of the next one", "|xe\u0301y\n", textEdit(0, 0, 0, 2, "a"), "|a\u0301y"},
		{"in any order", "|abc\n", textEdit(0, 2, 0, 3, "3") + "," + textEdit(0, 0, 0, 1, "1"), "|1b3"},
		{"a new line above", "one\nt|wo\n", textEdit(0, 0, 0, 0, "zero\n"), "zero\none\nt|wo"},
		{"line breaks from elsewhere", "|a\n", textEdit(0, 1, 0, 1, "\r\nb"), "|a\nb"},
		{"everything, much the same", "one\ntwo\nth|ree\nfour\n", textEdit(0, 0, 4, 0, "one\nTWO\nthree\nfour\n"), "one\nTWO\nth|ree\nfour"},
		{"everything, on both sides", "{\none\n  t|wo\nthree\n}\n", textEdit(0, 0, 5, 0, "{\n\tone\n\ttwo\n\tthree\n}\n"), "{\n\tone\n\tt|wo\n\tthree\n}"},
		{"everything, with more lines above", "a;b\nc\nd|d\ne\n", textEdit(0, 0, 4, 0, "a\nb\nc\ndd\n  e\n"), "a\nb\nc\nd|d\n  e"},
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

func TestSplit(t *testing.T) {
	tests := []struct{ name, text, to, want string }{
		{"the same", "a\nb\nc", "a\nb\nc", ""},
		{"a line", "a\nb\nc", "a\nX\nc", "1:0-1:1 X"},
		{"the first", "a\nb\nc", "X\nb\nc", "0:0-0:1 X"},
		{"the last", "a\nb\nc", "a\nb\nX", "2:0-2:1 X"},
		{"two apart", "a\nb\nc", "X\nb\nY", "0:0-0:1 X|2:0-2:1 Y"},
		{"two together", "a\nb\nc", "a\nX\nY", "1:0-1:1 X|2:0-2:1 Y"},
		{"all into one", "a\nb\nc", "X", "0:0-2:1 X"},
		{"a new line", "a\nb\nc", "a\nb\nX\nc", "2:0-2:0 X\n"},
		{"a new first line", "a\nb", "X\na\nb", "0:0-0:0 X\n"},
		{"a new last line", "a", "a\nb", "0:1-0:1 \nb"},
		{"a line less", "a\nb\nc", "a\nc", "1:0-2:0 "},
		{"without the first", "a\nb\nc", "b\nc", "0:0-1:0 "},
		{"without the last", "a\nb", "a", "0:1-1:1 "},
		{"without anything", "a\nb", "", "0:0-1:1 "},
		{"within a line", "a b", "a c", "0:0-0:3 a c"},
		{"part of a line", "f(a, b)\nx", "f(a, c)\nx", "0:5-0:6 c"},
		{"more indentation", "\ta b\nx", "\t\ta b\nx", "0:1-0:1 \t"},
		{"less indentation", "    a\nx", "  a\nx", "0:2-0:4 "},
		{"whole words", "say(greeting)\nx", "say(greeter)\nx", "0:4-0:12 greeter"},
		{"whole words from the end", "say(regreet)\nx", "say(greet)\nx", "0:4-0:11 greet"},
		{"a longer word", "say(greet)\nx", "say(greeting)\nx", "0:4-0:9 greeting"},
		{"the same again", "aa\nx", "aaa\nx", "0:0-0:2 aaa"},
		{"what repeats", "((\nx", "(((\nx", "0:2-0:2 ("},
		{"accents", "e\u0301.\nx", "e.\nx", "0:0-0:3 e"},
		{"accents at the end", ".e\u0301\nx", ".e\nx", "0:1-0:4 e"},
		{"lines joined", "f(a,\n  b)\nx", "f(a, b)\nx", "0:4-1:1 "},
		{"a line in two", "f(a, b)\nx", "f(a,\n  b)\nx", "0:4-0:4 \n "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := open(t, tt.text).View().File
			var all []string
			edits := f.split(swap{buffer.Pos{}, f.End(), tt.to})
			for _, t := range edits {
				all = append(all, fmt.Sprintf("%d:%d-%d:%d %s", t.from.Line, t.from.Col, t.to.Line, t.to.Col, t.text))
			}
			if got := strings.Join(all, "|"); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
			for _, t := range slices.Backward(edits) {
				f.Replace(t.from, t.to, t.text)
			}
			if got := f.Slice(buffer.Pos{}, f.End()); got != tt.to {
				t.Errorf("it became %q", got)
			}
		})
	}
}

func FuzzSplit(f *testing.F) {
	for _, s := range [][2]string{{"a\nb\nc", "a\nc\nd"}, {"f(a,\n  b)", "f(a, b)"}, {"\na", "a\n"}, {"e\u0301\nx", "e\n\u0301"}, {"🇩🇪🇫🇷\n", "🇫🇷\n"}} {
		f.Add(s[0], s[1])
	}
	f.Fuzz(func(t *testing.T, before, after string) {
		if !utf8.ValidString(before) || !utf8.ValidString(after) || strings.Contains(before+after, "\r") {
			t.Skip()
		}
		e := New(DefaultSettings(), nil)
		file := e.View().File
		file.Insert(buffer.Pos{}, before)
		for _, t := range slices.Backward(file.split(swap{buffer.Pos{}, file.End(), after})) {
			file.Replace(t.from, t.to, t.text)
		}
		if got := file.Slice(buffer.Pos{}, file.End()); got != after {
			t.Errorf("%q became %q instead of %q", before, got, after)
		}
	})
}

// Changes to several files are shown before they are made.
func TestPropose(t *testing.T) {
	const main = "|one + one\ntwo\n"
	inMain := change("main.go", "1", textEdit(0, 6, 0, 9, "uno"), textEdit(0, 0, 0, 3, "uno"))
	inDeep := change("sub/deep.txt", "null", textEdit(1, 7, 1, 10, "uno"), textEdit(0, 0, 0, 0, "new\n"))
	const all = "> main.go:1: uno + uno\n  main.go:1: uno + uno\n  sub/deep.txt:1: new\n  sub/deep.txt:3: needle uno"
	const kept, made = "|one + one\ntwo", "|uno + uno\ntwo"
	tests := []struct {
		name    string
		changes []string
		keys    string // typed after the new name
		list    string // the list by then, or "" for none
		note    string
		want    string
		message string
		files   int
	}{
		{"shown", []string{inMain, inDeep}, "", all, "Enter changes 4 places in 2 files, Esc none", kept, "", 1},
		{"accepted", []string{inMain, inDeep}, "<Enter>", "", "", made, "Changed 4 places in 2 files (:wa saves, Space u takes it back)", 2},
		{"refused", []string{inMain, inDeep}, "<Esc>", "", "", kept, "Nothing was changed", 1},
		{"looked through", []string{inMain, inDeep}, "<Down><Down>", "  main.go:1: uno + uno\n  main.go:1: uno + uno\n> sub/deep.txt:1: new\n  sub/deep.txt:3: needle uno",
			"Enter changes 4 places in 2 files, Esc none", kept, "", 1},
		{"other keys do nothing", []string{inMain, inDeep}, "deep<C-u><C-v><C-s><BS>", all, "Enter changes 4 places in 2 files, Esc none", kept, "", 1},
		{"not a list to go back to", []string{inMain, inDeep}, "<Esc> '", "", "", kept, "No list to go back to", 1},
		{"only in another file", []string{inDeep}, "", "> sub/deep.txt:1: new\n  sub/deep.txt:3: needle uno", "Enter changes 2 places in 1 file, Esc none", kept, "", 1},
		{"only in another file, accepted", []string{inDeep}, "<Enter>", "", "", kept, "Changed 2 places in sub/deep.txt (:wa saves)", 2},
		{"only in this file", []string{inMain}, "", "", "", made, "Changed 2 places", 1},
		{"no different in another file", []string{inMain, change("sub/deep.txt", "null", textEdit(0, 0, 0, 1, "x"))}, "", "", "", made, "Changed 2 places", 1},
		{"no different anywhere", []string{change("sub/deep.txt", "null", textEdit(0, 0, 0, 1, "x"))}, "", "", "", kept, "Nothing to change", 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, _ := coding(t, main, answers{"textDocument/rename": `{"documentChanges":[` + strings.Join(tt.changes, ",") + `]}`})
			typeSlowly(e, " r<C-u>uno<Enter>"+tt.keys)
			shown, note := "", ""
			if p := e.Picker(); p != nil {
				if p.Title != "Rename one to uno" {
					t.Errorf("the list is called %q", p.Title)
				}
				shown = list(p)
				note = p.Note()
			}
			if shown != tt.list || note != tt.note {
				t.Errorf("the list shows\n%s\n%s\nwant\n%s\n%s", note, shown, tt.note, tt.list)
			}
			if got := marked(e); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
			if msg, _ := e.Message(); msg != tt.message || len(e.files) != tt.files {
				t.Errorf("got message %q with %d files open, want %q with %d", msg, len(e.files), tt.message, tt.files)
			}
		})
	}
}

func TestProposedPreview(t *testing.T) {
	e, _ := coding(t, "|x\n", answers{"textDocument/rename": `{"documentChanges":[` +
		change("main.go", "1", textEdit(0, 0, 0, 1, "func")) + "," + change("sub/deep.txt", "null", textEdit(1, 7, 1, 10, "uno\ndue")) + `]}`})
	typeSlowly(e, " rfunc<Enter>")
	tests := []struct {
		name, line string
		from, to   buffer.Pos
		colored    bool
	}{
		{"main.go", "func", buffer.Pos{}, buffer.Pos{Col: 4}, true},
		{"sub/deep.txt", "x", buffer.Pos{Line: 1, Col: 7}, buffer.Pos{Line: 2, Col: 3}, false},
	}
	for _, tt := range tests {
		v, from, to := e.Preview(30, 7)
		if v == nil || v.Name() != tt.name || v.Line(0) != tt.line || from != tt.from || to != tt.to {
			t.Fatalf("%s: got %+v, pointing out %v to %v", tt.name, v, from, to)
		}
		if got := len(e.Colors(v.File, 0)) > 0; got != tt.colored {
			t.Errorf("%s: colored is %v", tt.name, got)
		}
		if at := e.Picker().Rows(5)[e.Picker().chosen].At; len(at) == 0 {
			t.Errorf("%s: nothing is picked out", tt.name)
		}
		typeKeys(e, "<Down>")
	}
}

// The answer may come at a bad time, or things may change while it is shown.
func TestProposedTooLate(t *testing.T) {
	const outdated = "main.go isn't as gopls last saw it, so nothing was changed"
	const busy = "Nothing was changed, as you were doing something else (Rename one to uno)"
	tests := []struct {
		name, keys string // typed before the answer comes
		meanwhile  func(e *Editor)
		then       string // typed after it
		want       string
	}{
		{"typing", "i", nil, "", busy},
		{"typing a command", ":", nil, "", busy},
		{"halfway through a command", "d", nil, "", busy},
		{"moved", "j", nil, "<Enter>", "Changed 2 places in 2 files (:wa saves, Space u takes it back)"},
		{"changed before", "x", nil, "", "The text changed before gopls answered"},
		{"changed while shown", "", func(e *Editor) { e.View().Insert(buffer.Pos{}, "x") }, "<Enter>", outdated},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, _ := coding(t, "|one\ntwo\n", answers{"textDocument/rename": `{"documentChanges":[` +
				change("main.go", "null", textEdit(0, 0, 0, 3, "uno")) + "," + change("sub/deep.txt", "null", textEdit(1, 7, 1, 10, "uno")) + `]}`})
			typeKeys(e, " r<C-u>uno<Enter>"+tt.keys)
			settle(e)
			if tt.meanwhile != nil {
				tt.meanwhile(e)
			}
			typeKeys(e, tt.then)
			if msg, _ := e.Message(); msg != tt.want {
				t.Errorf("got message %q, want %q", msg, tt.want)
			}
		})
	}
}

func TestUndoWide(t *testing.T) {
	const (
		rename  = " r<C-u>uno<Enter><Enter>"
		partly  = "Undone in this file only (Space u takes it back in 1 other)"
		already = "That was taken back already"
	)
	tests := []struct{ name, keys, main, deep, message string }{
		{"nothing to undo", " u", "one\ntwo\n", "x\nneedle one\n", "No change to several files to take back"},
		{"both", rename, "uno\ntwo\nuno\n", "x\nneedle uno\n", "Changed 3 places in 2 files (:wa saves, Space u takes it back)"},
		{"undone", rename + " u", "one\ntwo\n", "x\nneedle one\n", "Took it back in 2 files (:wa saves)"},
		{"undone twice", rename + " u u", "one\ntwo\n", "x\nneedle one\n", already},
		{"undone here", rename + "u", "one\ntwo\n", "x\nneedle uno\n", partly},
		{"undone here, then there", rename + "u u", "one\ntwo\n", "x\nneedle one\n", "Took it back in 1 file (:wa saves)"},
		{"undone there, then here", rename + ":b2<Enter>u u", "one\ntwo\n", "x\nneedle one\n", "Took it back in 1 file (:wa saves)"},
		{"undone one by one", rename + "u:b2<Enter>u", "one\ntwo\n", "x\nneedle one\n", ""},
		{"undone here and done again", rename + "u<C-r> u", "one\ntwo\n", "x\nneedle one\n", "Took it back in 2 files (:wa saves)"},
		{"after saving", rename + ":wa<Enter> u", "one\ntwo\n", "x\nneedle one\n", "Took it back in 2 files (:wa saves)"},
		{"after another change and undo", rename + "xu u", "one\ntwo\n", "x\nneedle one\n", "Took it back in 2 files (:wa saves)"},
		{"after another change", rename + "x u", "uno\nto\nuno\n", "x\nneedle uno\n", "main.go was changed since, so nothing was taken back"},
		{"after a change in the other file", rename + ":b2<Enter>x:b1<Enter> u", "uno\ntwo\nuno\n", "\nneedle uno\n", "sub/deep.txt was changed since, so nothing was taken back"},
		{"after reading one again", rename + ":w<Enter>:e<Enter> u", "one\ntwo\n", "x\nneedle one\n", "Took it back in 2 files (:wa saves)"},
		{"after dropping it in one", rename + ":e!<Enter> u", "one\ntwo\n", "x\nneedle uno\n", "main.go was changed since, so nothing was taken back"},
		{"after closing one", rename + ":b2<Enter>:bd!<Enter> u", "uno\ntwo\nuno\n", "", "sub/deep.txt was closed since, so nothing was taken back"},
		{"an undo of something else", rename + "xu", "uno\ntwo\nuno\n", "x\nneedle uno\n", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// The second change to main.go is for the text as the first leaves it.
			e, _ := coding(t, "one\nt|wo\n", answers{"textDocument/rename": `{"documentChanges":[` + strings.Join([]string{
				change("main.go", "null", textEdit(0, 0, 0, 3, "uno")), change("sub/deep.txt", "null", textEdit(1, 7, 1, 10, "uno")),
				change("main.go", "null", textEdit(2, 0, 2, 0, "uno\n")),
			}, ",") + `]}`})
			typeSlowly(e, tt.keys)
			if msg, _ := e.Message(); msg != tt.message {
				t.Errorf("got message %q, want %q", msg, tt.message)
			}
			if got := string(e.opened("main.go").Bytes()); got != tt.main {
				t.Errorf("main.go is %q, want %q", got, tt.main)
			}
			if f := e.opened("sub/deep.txt"); f != nil && string(f.Bytes()) != tt.deep || f == nil && tt.deep != "" && len(tt.keys) > 5 {
				t.Errorf("the other file isn't %q", tt.deep)
			}
		})
	}

	e, _ := coding(t, "one\nt|wo\n", answers{"textDocument/rename": `{"documentChanges":[` +
		change("main.go", "null", textEdit(0, 0, 0, 3, "uno")) + "," + change("sub/deep.txt", "null", textEdit(1, 7, 1, 10, "uno")) + `]}`})
	typeSlowly(e, rename+"gg u")
	if got := marked(e); got != "one\nt|wo" {
		t.Errorf("undoing it all leaves %q, want the cursor back", got)
	}
	typeSlowly(e, rename+":b2<Enter>ggu")
	if got := marked(e); got != "x\nneedle |one" {
		t.Errorf("undoing it in the other file leaves %q, want the cursor there", got)
	}
}
