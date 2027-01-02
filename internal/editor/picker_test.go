package editor

import (
	"fmt"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/kyleseneker/goedit/internal/buffer"
)

// library is a workspace with a few more files to find things in.
func library(t *testing.T) *Editor {
	t.Helper()
	e := workspace(t)
	write(t, "sub/deep.txt", "x\nneedle one\n")
	write(t, "sub/image", "\x89PNG\x00")
	return e
}

func write(t *testing.T, name, s string) {
	t.Helper()
	if dir, _, ok := strings.Cut(name, "/"); ok {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(name, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

// list returns what a picker shows, with ">" by the current choice.
func list(p *Picker) string {
	var out []string
	for _, r := range p.Rows(10) {
		mark := "  "
		if r.Chosen {
			mark = "> "
		}
		out = append(out, mark+r.Text)
	}
	return strings.Join(out, "\n")
}

func TestPickers(t *testing.T) {
	const files = "> a\n  b\n  crlf\n  sub/deep.txt\n  sub/image"
	const deep, needle = "> sub/deep.txt", "> sub/deep.txt:2: needle one"
	tests := []struct{ name, keys, want string }{
		{"files", "<C-p>", files},
		{"files from the menu", " f", files},
		{"down", "<C-p><Down><C-n>", "  a\n  b\n> crlf\n  sub/deep.txt\n  sub/image"},
		{"up past the top", "<C-p><Up>", "  a\n  b\n  crlf\n  sub/deep.txt\n> sub/image"},
		{"down past the bottom", "<C-p><Up><Tab>", files},
		{"a page down", "<C-p><PageDown>", "  a\n  b\n  crlf\n  sub/deep.txt\n> sub/image"},
		{"a page up", "<C-p><PageDown><PageUp>", files},
		{"narrowed down", "<C-p>dt", deep},
		{"moving in the text changes nothing", "<C-p>s<Down><Left>", "  sub/image\n> sub/deep.txt"},
		{"nothing matches", "<C-p>zzz", ""},
		{"up and down with nothing", "<C-p>zzz<Up><Down>", ""},
		{"widened again", "<C-p>zzz<C-u>", files},

		{"a directory", ":e sub<Enter>", "> deep.txt\n  image"},
		{"a directory by another way", ":e sub/../sub/<Enter>", "> deep.txt\n  image"},

		{"open files", ":e a<Enter>:e b<Enter>ix<Esc> b", "> a\n  b +"},

		{"search", " /needle", needle},
		{"search with a pattern", " /^ne+d", needle},
		{"search ignores case", " /ONE", ""},
		{"search for part of a pattern", " /needle(", ""},
		{"search for nothing", " /needle<C-u>", ""},
		{"search finds what isn't saved", ":e sub/deep.txt<Enter>jcwhaystack<Esc> /haystack", "> sub/deep.txt:2: haystack one"},
		{"search leaves out what is gone", ":e sub/deep.txt<Enter>jcwhaystack<Esc> /needle", ""},
		{"search finds a new file", ":e sub/new<Enter>ineedle two<Esc> /needle", "> sub/new:1: needle two\n  sub/deep.txt:2: needle one"},
		{"search leaves out unnamed files", "ineedle two<Esc> /needle", needle},
		{"search leaves out files elsewhere", ":e ../other<Enter>ineedle two<Esc> /needle", needle},
		{"search for a word", ":e sub/deep.txt<Enter>jw *", needle},

		{"again", "<C-p>dt<Esc> '", deep},
		{"again after choosing", " /needle<Enter> '", needle},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := library(t)
			typeSlowly(e, tt.keys)
			if e.Picker() == nil {
				t.Fatal("no list is showing")
			}
			if got := list(e.Picker()); got != tt.want {
				t.Errorf("got\n%s\nwant\n%s", got, tt.want)
			}
			if _, _, busy := e.Picker().Count(); busy {
				t.Error("still busy")
			}
			if s, at := e.Picker().Input(); at < 0 || at > len(s) {
				t.Errorf("the cursor is at %d in %q", at, s)
			}
		})
	}
}

func TestPickedOut(t *testing.T) {
	tests := []struct{ keys, want string }{
		{"<C-p>dt", "sub/[d]eep.[t]xt"},
		{"<C-p>", "a"},
		{" /eedle", "sub/deep.txt:2: n[eedle] one"},
		{" /indented", "tabs:1: [indented]"},
		{" /\\s+indented", "tabs:1: [indented]"},
		{" /q.*", "tabs:2: [" + strings.Repeat("q", maxShown) + "]"},
		{" /last$", "tabs:3: " + strings.Repeat("r", maxShown)},
		{" /caf\xe9", "tabs:4: [caf\ufffd] noir"},
		{":e tabs<Enter>Gyy /<C-r>\"<BS>", "tabs:4: [caf\ufffd noi]r"},
	}
	for _, tt := range tests {
		t.Run(tt.keys, func(t *testing.T) {
			e := library(t)
			write(t, "tabs", "\t\tindented  \n"+strings.Repeat("q", 3*maxShown)+"\n"+strings.Repeat("r", maxShown)+"last\ncaf\xe9 noir\n")
			typeSlowly(e, tt.keys)
			row, got := e.Picker().Rows(1)[0], ""
			for i, r := range row.Text {
				if slices.Contains(row.At, i) {
					got += "[" + string(r) + "]"
				} else {
					got += string(r)
				}
			}
			if got = strings.ReplaceAll(got, "][", ""); got != tt.want {
				t.Errorf("got %s, want %s", got, tt.want)
			}
		})
	}
}

func TestChoosing(t *testing.T) {
	tests := []struct{ name, keys, want string }{ // want is file:line, windows, and any error
		{"file", "<C-p>dt<Enter>", "sub/deep.txt:1 1"},
		{"file seen before", ":e sub/deep.txt<Enter>j:e a<Enter><C-p>dt<Enter>", "sub/deep.txt:2 1"},
		{"match", " /needle<Enter>", "sub/deep.txt:2 1"},
		{"down with Shift", ":e a<Enter>:e b<Enter> b<S-Down><Enter>", "b:1 1"},
		{"match that isn't saved", ":e sub/deep.txt<Enter>Onew<Enter>needle two<Esc>:e a<Enter> /two<Enter>", "sub/deep.txt:2 1"},
		{"file in a directory", ":e a<Enter>:e sub<Enter><Enter>", "sub/deep.txt:1 1"},
		{"file in a directory called ~", "<C-p>home<Enter>", "~/home:1 1"},
		{"side by side", "<C-p>dt<C-v>", "sub/deep.txt:1 2"},
		{"one above the other", " /needle<C-s>", "sub/deep.txt:2 2"},
		{"nothing", ":e a<Enter><C-p>zzz<Enter>", "a:1 1"},
		{"cancelled", ":e a<Enter><C-p>dt<Esc>", "a:1 1"},
		{"back afterwards", ":e a<Enter> /needle<Enter><C-o>", "a:1 1"},
		{"back and forth", ":e a<Enter> /needle<Enter><C-o><Tab>", "sub/deep.txt:2 1"},
		{"back after a file", ":e a<Enter><C-p>dt<Enter><C-o>", "a:1 1"},
		{"nothing to go back to", "<C-p>dt<Enter><C-o>", "sub/deep.txt:1 1"},
		{"nothing to go back to in another window", ":sp<Enter><C-p>dt<Enter><C-w>w<C-p>home<Enter><C-w>w<C-o>", "sub/deep.txt:1 2"},
		{"an empty file that another window shows", ":sp<Enter><C-p>dt<Enter><C-o>", ":1 2"},
		{"open file", ":e a<Enter>:e b<Enter> ba<Enter>", "a:1 1"},
		{"open file closed since", ":e a<Enter>:e b<Enter> ba<Esc>:b a<Enter>:bd<Enter> '<Enter>", "b:1 1"},
		{"back to a file closed since", ":e a<Enter> /needle<Enter>:b a<Enter>:bd<Enter><C-o>", "sub/deep.txt:2 1"},
		{"no room", ":e a<Enter>" + strings.Repeat(":sp<Enter>", 20) + "<C-p>dt<C-s>", "a:1 5 Not enough room"},
		{"no word", ":e a<Enter>dd *", "a:1 1 No word under the cursor"},
		{"no list", ":e a<Enter> '", "a:1 1 No list to go back to"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := library(t)
			write(t, "~/home", "x")
			typeSlowly(e, tt.keys)
			v := e.View()
			got := v.Path + ":" + strconv.Itoa(v.Cursor.Line+1) + " " + strconv.Itoa(len(e.Windows()))
			if msg, isError := e.Message(); isError {
				got += " " + msg
			}
			if got != tt.want || e.Picker() != nil {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

// Someone who types fast is ahead of the list.
func TestChoosingAhead(t *testing.T) {
	tests := []struct{ name, keys, want string }{ // want is what is showing once the list is there
		{"file", " fdt<Enter>", "sub/deep.txt:1 1"},
		{"match", " /needle<Enter>", "sub/deep.txt:2 1"},
		{"match in a new window", " /needle<C-s>", "sub/deep.txt:2 2"},
		{"nothing found", " /nothing<Enter>", ":1 1 list"},
		{"thought better of it", " fdt<Enter><Esc>", ":1 1"},
		{"typed on", " fdt<Enter>x", ":1 1 list"},
		{"moved on to another list", " fdt<Enter><Esc> b", ":1 1 list"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := library(t)
			typeKeys(e, tt.keys)
			settle(e)
			got := e.View().Path + ":" + itoa(e.View().Cursor.Line+1) + " " + itoa(len(e.Windows()))
			if e.Picker() != nil {
				got += " list"
			}
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}

	// Results of an earlier search are still showing while the next one runs.
	e := library(t)
	write(t, "c", "nee\nneedle\n")
	typeSlowly(e, " /nee")
	typeKeys(e, "dle<Enter>")
	settle(e)
	if v := e.View(); v.Path != "c" || v.Cursor.Line != 1 {
		t.Errorf("went to %s:%d", v.Path, v.Cursor.Line+1)
	}
	e = library(t)
	write(t, "c", "nee\nneedle\n")
	typeSlowly(e, " /nee")
	typeKeys(e, "dle<Down><Enter>") // but then it is this one that was meant
	settle(e)
	if v := e.View(); v.Path != "c" || v.Cursor.Line != 1 {
		t.Errorf("went to %s:%d", v.Path, v.Cursor.Line+1)
	}
}

func TestNextResult(t *testing.T) {
	const all = ":e a<Enter> /two|one<Enter>"     // which gives a:2, a:4, b:1 and sub/deep.txt:2
	tests := []struct{ name, keys, want string }{ // want is file:line:column, and the message
		{"next", all + "]q", "a:4:1 2 of 4: a:4: two"},
		{"in another file", all + "3]q", "sub/deep.txt:2:8 4 of 4: sub/deep.txt:2: needle one"},
		{"round to the start", all + "4]q", "a:2:1 1 of 4: a:2: one"},
		{"round to the end", all + "[q", "sub/deep.txt:2:8 4 of 4: sub/deep.txt:2: needle one"},
		{"there and back", all + "]q]q[q", "a:4:1 2 of 4: a:4: two"},
		{"many times round", all + "4001[q", "sub/deep.txt:2:8 4 of 4: sub/deep.txt:2: needle one"},
		{"as commands", all + ":cn<Enter>:cn<Enter>:cp<Enter>", "a:4:1 2 of 4: a:4: two"},
		{"Ctrl-O afterwards", all + "]q]q<C-o>", "a:4:1 "},
		{"after lines came before", all + "Onew<Enter>new<Esc>]q", "a:6:1 2 of 4: a:4: two"},
		{"after a change and undo", all + "Onew<Esc>u]q", "a:4:1 2 of 4: a:4: two"},
		{"after changes in a file opened since", all + "2]qOnew<Esc>[q]q", "b:2:1 3 of 4: b:1: one"},
		{"from the last list that was chosen from", all + " /needle<Esc>]q", "a:4:1 2 of 4: a:4: two"},
		{"not from a list of files", all + "<C-p>dt<Enter>]q", "a:4:1 2 of 4: a:4: two"},
		{"narrowed down since", all + " '<C-u>needle<Esc>]q", "sub/deep.txt:2:1 1 of 1: sub/deep.txt:2: needle one"},
		{"nothing found since", all + " '<C-u>zzz<Esc>]q", "a:2:1 No results to go through"},
		{"no results yet", ":e a<Enter>]q", "a:1:1 No results to go through"},
		{"crash recovered", ":e a<Enter> /rescue<Enter>]q", "saved:1:1 There are unsaved changes from a crash (:recover brings them back)"},
		{"crash recovered, seen already", ":e a<Enter> /rescue<Enter>]q[q]q", "saved:1:1 2 of 3: saved:1: rescue"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := library(t)
			for name, s := range map[string]string{
				"a": "x\none\nx\ntwo\n", "b": "one\n", "saved": "rescue\n", "saved.goedit-save": "rescue\n", "first": "rescue\n",
			} {
				write(t, name, s)
			}
			typeSlowly(e, tt.keys)
			v := e.View()
			msg, _ := e.Message()
			got := fmt.Sprintf("%s:%d:%d %s", v.Path, v.Cursor.Line+1, v.Cursor.Col+1, msg)
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestChoosingAFileThatIsGone(t *testing.T) {
	for _, keys := range []string{"<C-p>dt", " /needle"} {
		e := library(t)
		typeSlowly(e, keys)
		if err := os.Remove("sub/deep.txt"); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink("deep.txt", "sub/deep.txt"); err != nil { // can't be opened, unlike a missing file
			t.Skip(err)
		}
		typeSlowly(e, "<Enter>")
		if msg, isError := e.Message(); !isError || !strings.HasPrefix(msg, "Can't open sub/deep.txt") {
			t.Errorf("after %q the message is %q", keys, msg)
		}
	}
}

// Results that come in after the list was closed are for nobody.
func TestPickerClosedEarly(t *testing.T) {
	e := library(t)
	typeKeys(e, "<C-p><Esc>")
	settle(e)
	if n, _, busy := e.picked.Count(); n != 0 || !busy {
		t.Errorf("%d results arrived", n)
	}
	typeSlowly(e, " '")
	if n, _, busy := e.Picker().Count(); n != 5 || busy {
		t.Errorf("%d results after opening it again, busy %v", n, busy)
	}
}

// The list being shown may also be the last one that there was, or that a place was
// chosen from. The places in it move once all the same, here because of what the
// server makes of a file while it is saved.
func TestChangeUnderList(t *testing.T) {
	tests := []struct{ name, before string }{
		{"opened again", " /needle<Esc>"},
		{"chosen from, and opened again", " /needle<Enter>"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, _ := coding(t, "x\nneedle\ny\nz\n", answers{"textDocument/formatting": "[" + textEdit(0, 0, 0, 0, "new\n") + "]"})
			e.FormatOnSave = true
			typeSlowly(e, tt.before)
			typeKeys(e, ":w<Enter> '")
			settle(e)
			typeSlowly(e, "<Enter>")
			if got := marked(e); got != "new\nx\n|needle\ny\nz" {
				t.Errorf("it goes to %q", got)
			}
		})
	}
}

// Files without a name have the same path, "", but a list is only about one of them.
func TestChangeUnderListWithoutAName(t *testing.T) {
	e := open(t, "|x\nneedle")
	e.Resize(40, 20)
	line := func() int {
		typeKeys(e, " '")
		_, from, _ := e.Preview(20, 5)
		typeKeys(e, "<Esc>")
		return from.Line + 1
	}
	typeKeys(e, ":g/needle/<Enter><Esc>")
	tests := []struct {
		keys string
		want int
	}{{"", 2}, {"ggOnew<Esc>", 3}, {":new<Enter>Oanother<Esc>", 3}, {":q!<Enter>ggdd", 2}}
	for _, tt := range tests {
		if typeKeys(e, tt.keys); line() != tt.want {
			t.Errorf("after %q, the list shows line %d, want %d", tt.keys, line(), tt.want)
		}
	}
}

func TestLongList(t *testing.T) {
	e := library(t)
	for i := range 30 {
		write(t, "many/f"+strconv.Itoa(100+i), "")
	}
	tests := []struct{ keys, first, chosen string }{
		{"", "many/f100", "many/f100"},
		{"<PageDown>", "many/f101", "many/f110"},
		{"<Up>", "many/f101", "many/f109"},
		{"<PageUp>", "many/f100", "many/f100"},
		{"<Up>", "many/f120", "many/f129"},
	}
	typeSlowly(e, "<C-p>many")
	for _, tt := range tests {
		typeSlowly(e, tt.keys)
		rows := e.Picker().Rows(10)
		chosen := ""
		for _, r := range rows {
			if r.Chosen {
				chosen = r.Text
			}
		}
		if len(rows) != 10 || rows[0].Text != tt.first || chosen != tt.chosen {
			t.Errorf("after %q: %d rows from %q, on %q", tt.keys, len(rows), rows[0].Text, chosen)
		}
	}
}

func TestPreview(t *testing.T) {
	big := strings.Repeat("x\n", 40) + "needle two\n" + strings.Repeat("x\n", 40)
	tests := []struct {
		name, keys string
		want       string // the first row shown, or "" for no preview
		from, to   buffer.Pos
	}{
		{"file", "<C-p>dt", "x", buffer.Pos{}, buffer.Pos{}},
		{"match", " /one", "x", buffer.Pos{Line: 1, Col: 7}, buffer.Pos{Line: 1, Col: 10}},
		{"match far down", " /two", "x", buffer.Pos{Line: 40, Col: 7}, buffer.Pos{Line: 40, Col: 10}},
		{"unsaved changes", ":e a<Enter>inew <Esc> b", "new aaa", buffer.Pos{}, buffer.Pos{}},
		{"binary", "<C-p>image", "", buffer.Pos{}, buffer.Pos{}},
		{"too big", "<C-p>huge", "", buffer.Pos{}, buffer.Pos{}},
		{"not allowed", "<C-p>private", "", buffer.Pos{}, buffer.Pos{}},
		{"unnamed", " b", "", buffer.Pos{}, buffer.Pos{}},
		{"nothing chosen", "<C-p>zzz", "", buffer.Pos{}, buffer.Pos{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.name == "not allowed" && runtime.GOOS == "windows" {
				t.Skip("there, a mode can't keep anyone from reading a file")
			}
			e := library(t)
			write(t, "big", big)
			write(t, "huge", strings.Repeat("x", maxPreview+1))
			write(t, "private", "x")
			if err := os.Chmod("private", 0); err != nil {
				t.Fatal(err)
			}
			typeSlowly(e, tt.keys)
			v, from, to := e.Preview(30, 7)
			if (v == nil) != (tt.want == "") {
				t.Fatalf("got a preview: %v", v != nil)
			}
			if v == nil {
				return
			}
			rows := v.Rows()
			if got := v.Line(rows[0].Line); got != tt.want || from != tt.from || to != tt.to {
				t.Errorf("starts with %q, points out %v to %v", got, from, to)
			}
			if from.Line < rows[0].Line || from.Line > rows[len(rows)-1].Line {
				t.Error("the match isn't in view")
			}
			if again, _, _ := e.Preview(30, 7); again.File != v.File {
				t.Error("the file was loaded again")
			}
		})
	}
}

// A file without a name can't be found by its path, but its places must be gone to
// all the same: where they are by now, and in the window being used.
func TestChoosingInAFileWithoutAName(t *testing.T) {
	const closed = "[No Name] isn't open any more"
	const start = ":enew<Enter>ione<Enter>two needle<Enter>three needle<Esc>gg"
	tests := []struct{ name, keys, want, message string }{
		{"from the list", ":g/needle/<Enter><Enter>", "[No Name]:2:5", ""},
		{"the next one", ":g/needle/<Enter><Enter>]q", "[No Name]:3:7", "2 of 2: [No Name]:3: three needle"},
		{"after adding a line above", ":g/needle/<Enter><Enter>ggOnew<Esc>]q", "[No Name]:4:7", ""},
		{"after deleting one", ":g/needle/<Enter><Enter>ggdd]q", "[No Name]:2:7", ""},
		{"after adding one, from the list", ":g/needle/<Enter><Esc>ggOnew<Esc> '<Enter>", "[No Name]:3:5", ""},
		{"from another file", ":g/needle/<Enter><Enter>:e a<Enter>]q", "[No Name]:3:7", ""},
		{"and back", ":g/needle/<Enter><Enter>:e a<Enter>l]q<C-o>", "a:1:2", ""},
		{"and back another way", ":g/needle/<Enter><Enter>:e a<Enter>l]qgg<C-t>", "a:1:2", ""},
		{"in a new window", ":g/needle/<Enter><Down><C-v>", "[No Name]:3:7", ""},
		{"leaving the other one alone", ":g/needle/<Enter><Down><C-v><C-w>p", "[No Name]:1:1", ""},
		{"once it has a name", ":g/needle/<Enter><Enter>:w named<Enter>ggOnew<Esc>]q", "named:4:7", ""},
		{"once it is named and closed", ":g/needle/<Enter><Enter>:w named<Enter>:e a<Enter><C-^>:bd<Enter>]q", "named:3:7", ""},
		{"once it is closed", ":g/needle/<Enter><Enter>:e a<Enter><C-^>:bd!<Enter>]q", "a:1:1", closed},
		{"which Ctrl-T doesn't count", ":g/needle/<Enter><Enter>:e a<Enter><C-^>:bd!<Enter>]q<C-t>", "a:1:1", "There's nowhere to go back to"},
		{"a mark", "jmAggOnew<Esc>:marks<Enter><Enter>", "[No Name]:3:1", ""},
		{"a mark, after adding a line", "jmA:marks<Enter><Esc>ggOnew<Esc> '<Enter>", "[No Name]:3:1", ""},
		{"a mark in a file that is closed", "mA:marks<Enter><Esc>:e a<Enter><C-^>:bd!<Enter> '<Enter>", "a:1:1", closed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := workspace(t)
			typeKeys(e, start+tt.keys)
			msg, _ := e.Message()
			if got := where(e); got != tt.want || tt.message != "" && msg != tt.message {
				t.Errorf("at %s with message %q, want %s with %q", got, msg, tt.want, tt.message)
			}
		})
	}
}
