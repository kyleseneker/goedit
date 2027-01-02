package editor

import (
	"strings"
	"testing"
)

func TestInsert(t *testing.T) {
	const spaces = "if:\n    a\n    |b"
	runKeys(t, []keyTest{
		{"", "a|b", "ix<Esc>", "a|xb"},
		{"", "a|b", "iéx<Esc>", "aé|xb"},
		{"", "|ab", "i<Tab><Esc>", "|\tab"},
		{"", "a|b", "i<Enter><Esc>", "a\n|b"},
		{"Enter copies the indent", "\ta|b", "i<Enter><Esc>", "\ta\n|\tb"},
		{"Enter inside the indent", "\t|\tb", "i<Enter>x<Esc>", "\t\n\t|x\tb"},
		{"unused indent is dropped", "\ta|", "a<Enter><Enter>b<Esc>", "\ta\n\n\t|b"},
		{"unused indent is dropped on Esc", "\t|a", "o<Esc>", "\ta\n|"},

		{"", "a|b", "i<BS><Esc>", "|b"},
		{"BS joins lines", "a\n|b", "i<BS><Esc>", "|ab"},
		{"BS at the start", "|a", "i<BS><Esc>", "|a"},
		{"BS over an accent", "é|b", "i<BS><Esc>", "|b"},
		{"", "a|b", "i<C-h><Esc>", "|b"},
		{"BS removes a step of spaces", spaces, "i<BS><Esc>", "if:\n    a\n|b"},
		{"BS after text removes one space", spaces, "ix <BS><Esc>", "if:\n    a\n    |xb"},
		{"Tab gives spaces", spaces, "i<Tab><Esc>", "if:\n    a\n       | b"},
		{"", "a|b", "i<Del><Esc>", "|a"},
		{"Del joins lines", "a|\nb", "a<Del><Esc>", "|ab"},
		{"Del at the end", "a|b", "A<Del><Esc>", "a|b"},

		{"", "one two|x", "i<C-w><Esc>", "one| x"},
		{"C-w stops at the line start", "a\n  |b", "i<C-w><Esc>", "a\n|b"},
		{"C-w at the line start", "a\n|b", "i<C-w><Esc>", "|ab"},
		{"", "\tab|c", "i<C-u><Esc>", "|\tc"},
		{"C-u twice", "\tab|c", "i<C-u><C-u><Esc>", "|c"},
		{"unknown control key", "a|b", "i<C-z><Esc>", "|ab"},

		{"arrows", "ab\n|cd", "i<Left>x<Esc>", "ab|x\ncd"},
		{"", "a|b\ncd", "i<Right><Right>x<Esc>", "ab\n|xcd"},
		{"", "ab\nc|d", "i<Up>x<Esc>", "a|xb\ncd"},
		{"", "a|b\ncd", "i<Down>x<Esc>", "ab\nc|xd"},
		{"", "a|b", "i<Home>x<End>y<Esc>", "xab|y"},
		{"", "one.two |x", "i<C-Left><S-Left>y<Esc>", "one|y.two x"},
		{"words over lines", "one\n|two", "i<C-Left>x<Esc>", "|xone\ntwo"},
		{"", "|one two", "i<S-Right>x<C-Right>y<Esc>", "one xtwo|y"},
		{"", "a\n b|c", "i<C-Home>x<C-End>y<Esc>", "xa\n bc|y"},
		{"Up at the top", "a|b", "i<Up>x<Esc>", "a|xb"},

		{"", "|z", "3iab<Esc>", "ababa|bz"},
		{"counted with other keys", "|z", "2ia<Enter><Esc>", "a\na\n|z"},
		{"", "|z", "2oa<Esc>", "z\na\n|a"},
		{"", "\t|z", "2oa<Esc>", "\tz\n\ta\n\t|a"},
	})
}

func TestReplaceMode(t *testing.T) {
	runKeys(t, []keyTest{
		{"", "a|bcd", "Rxy<Esc>", "ax|yd"},
		{"past the end", "a|b", "Rxyz<Esc>", "axy|z"},
		{"other widths", "|世b", "Raé<Esc>", "a|é"},
		{"a tab", "|abc", "R<Tab><Esc>", "|\tbc"},
		{"over a tab", "|\tb", "Ra<Esc>", "|ab"},
		{"Enter replaces nothing", "\ta|bc", "Rx<Enter>y<Esc>", "\tax\n\t|y"},
		{"nothing typed", "a|b", "R<Esc>", "|ab"},
		{"with a count", "|abcdef", "2Rxy<Esc>", "xyx|yef"},
		{"repeated", "|abcdef", "Rxy<Esc>l.", "xyx|yef"},

		{"BS brings back", "a|bcd", "Rxy<BS><Esc>", "a|xcd"},
		{"BS brings back everything", "a|bcd", "Rxy<BS><BS><Esc>", "|abcd"},
		{"BS goes on", "ab|cd", "Rx<BS><BS>y<Esc>", "a|ycd"},
		{"BS past the end", "a|b", "Rxyz<BS><BS><Esc>", "a|x"},
		{"BS after Enter", "a|bc", "Rx<Enter>y<BS><BS><BS>z<Esc>", "a|zc"},
		{"C-h", "a|bcd", "Rxy<C-h><Esc>", "a|xcd"},
		{"C-w", "a |bcd efg", "Rxyz uvw<C-w><Esc>", "a xyz| efg"},
		{"C-u", "a |bcd", "Rxy<C-u><Esc>", "|a bcd"},
		{"BS after moving away", "|abcd", "Rxy<Right><Left><BS><Esc>", "|xycd"},
		{"typing on after moving", "|abcd", "Rx<Right>y<Esc>", "xb|yd"},
		{"Del", "|abcd", "Rx<Del>y<Esc>", "x|yd"},
	})

	e := open(t, "|abcdef")
	typeKeys(e, "R")
	if got := e.Mode(); got != Replace || got.String() != "REPLACE" {
		t.Errorf("the mode is %v", got)
	}
	e.HandleKey(Key{Code: Paste, Text: "xy\r\nz"})
	if typeKeys(e, "<BS>"); marked(e) != "xy\n|cdef" {
		t.Errorf("pasting and BS gave %q", marked(e))
	}
	if typeKeys(e, "<Esc>i"); e.Mode() != Insert {
		t.Errorf("the mode is %v after that", e.Mode())
	}

	// A closing bracket stays where it is put, and there are no suggestions.
	e = open(t, "if x {\n\ta|b")
	if typeKeys(e, ":set ft=go<Enter>0R}<Esc>"); marked(e) != "if x {\n|}ab" {
		t.Errorf("got %q", marked(e))
	}
	e, _ = coding(t, "fmt.\n", answers{"textDocument/completion": printers})
	if typeSlowly(e, "$RP"); offered(e) != "" {
		t.Errorf("offered %q", offered(e))
	}
}

func TestInsertPaste(t *testing.T) {
	e := open(t, "\t|z")
	typeKeys(e, "i")
	e.HandleKey(Key{Code: Paste, Text: "if x {\r\ty\r}"})
	typeKeys(e, "<Esc>")
	if got, want := marked(e), "\tif x {\n\ty\n|}z"; got != want {
		t.Errorf("a paste must go in as it is: got %q, want %q", got, want)
	}
}

func TestTypeRegister(t *testing.T) {
	runKeys(t, []keyTest{
		{"", "|one two", "ywA <C-r>0<C-r>\"!<Esc>", "one two one one |!"},
		{"lines", "|\tone\ntwo", "yyjI<C-r>0<Esc>", "\tone\n\tone\n|two"},
		{"lines aren't indented again", "|if {\n\tx", "yjjo<C-r>0<Esc>", "if {\n\tx\n\tif {\n\tx\n|"},
		{"over text", "|one two", "ywwR<C-r>0<Esc>", "one one| "},
		{"typed over and back", "|one two", "ywwR<C-r>0<BS><BS><BS><BS><Esc>", "one| two"},
		{"several times", "|ab", "yl3i<C-r>0-<Esc>", "a-a-a|-ab"},
		{"again", "|ab\ncd", "ylA<C-r>0<Esc>j.", "aba\ncd|a"},
		{"in a block", "|ab\ncd", "yl<C-v>jI<C-r>0<Esc>", "|aab\nacd"},
		{"none", "|ab", "i<C-r><Esc>x<Esc>", "|xab"},
		{"none, with the line's indentation", "\t|a", "o<C-r><Esc><Esc>", "\ta\n|"},
		{"empty", "|ab", "i<C-r>zx<Esc>", "|xab"},
		{"in a macro", "|ab", "ylqqa<C-r>0<Esc>q@q", "aa|ab"},
	})
	runMessages(t, "a", []messageTest{
		{"i<C-r>z", "Nothing in register z", true},
	})
	e := open(t, "|ab")
	typeKeys(e, ":imap 0 zero<Enter>yli<C-r>")
	if got := e.Pending(); got != "<C-r>" {
		t.Errorf("waiting for %q", got)
	}
	typeKeys(e, "0")
	if got := marked(e); got != "a|ab" || e.Pending() != "" {
		t.Errorf("a mapping in the way gives %q, waiting for %q", got, e.Pending())
	}
}

func TestTypeLiterally(t *testing.T) {
	runKeys(t, []keyTest{
		{"a tab", "|a", ":set et<Enter>i<C-v><Tab><Esc>", "|\ta"},
		{"with Ctrl-Q", "|a", ":set et<Enter>i<C-q><Tab><Esc>", "|\ta"},
		{"a number", "|a", "i<C-v>u00e9<Esc>", "|éa"},
		{"a short one", "|a", "i<C-v>ue9x<Esc>", "é|xa"},
		{"a short one at the end", "|a", "i<C-v>ue9<Esc>", "|éa"},
		{"digits after it", "|a", "i<C-v>u00412<Esc>", "A|2a"},
		{"no number", "|a", "i<C-v>ux<Esc>", "u|xa"},
		{"a letter", "|a", "i<C-v>x<Esc>", "|xa"},
		{"a bracket stays there", "{\n\t|", ":set ft=go<Enter>A<C-v>}<Esc>", "{\n\t|}"},
		{"Esc", "|a", "i<C-v><Esc>x<Esc>", "\x1b|xa"},
		{"Ctrl and a letter", "|a", "i<C-v><C-l><Esc>", "|\fa"},
		{"keys that aren't characters", "|a", "i<C-v><Up>x<Esc>", "|xa"},
		{"several times", "|a", "3i<C-v>u41<Esc>", "AA|Aa"},
		{"again", "|a\nb", "i<C-v>u41<Esc>j.", "Aa\n|Ab"},
		{"over text", "|abc", "R<C-v>u41x<Esc>", "A|xc"},
	})
	e := open(t, "|a")
	typeKeys(e, "i<C-v>u0")
	if got := e.Pending(); got != "<C-v>u0" {
		t.Errorf("waiting for %q", got)
	}
}

func TestIndentWhileTyping(t *testing.T) {
	runKeys(t, []keyTest{
		{"further in", "a|b", "i<C-t>x<Esc>", "\ta|xb"},
		{"twice, with spaces", "a|b", ":set et sw=2<Enter>i<C-t><C-t>x<Esc>", "    a|xb"},
		{"to the next step", "   a|b", ":set et sw=2<Enter>i<C-t>x<Esc>", "    a|xb"},
		{"back", "\t\ta|b", "i<C-d>x<Esc>", "\ta|xb"},
		{"back to the last step", "     a|b", ":set et sw=4<Enter>i<C-d>x<Esc>", "    a|xb"},
		{"no further back", "a|b", "i<C-d>x<Esc>", "a|xb"},
		{"in the indentation", "    |    ab", ":set et sw=4<Enter>i<C-d>x<Esc>", "    |xab"},
		{"on a line that is only indentation", "\t|a", "o<C-t>x<Esc>", "\ta\n\t\t|x"},
		{"without typing after it", "\t|a", "o<C-t><Esc>", "\ta\n|"},
		{"several times", "|a", "2ix<C-t><Esc>", "\t\tx|xa"},
		{"again", "|a\nb", "A<C-t>x<Esc>j.", "\tax\n\tb|x"},
		{"while typing over text", "|abc", "Rx<C-t>y<BS><BS><Esc>", "|\txbc"},
	})
}

func TestPagingWhileInserting(t *testing.T) {
	e := open(t, "|1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n11\n12")
	typeKeys(e, "i<PageDown>x")
	if got := e.View().Line(8); got != "x9" {
		t.Errorf("line 9 is %q", got)
	}
	typeKeys(e, "<PageUp>y")
	if got := e.View().Line(0); got != "1y" {
		t.Errorf("line 1 is %q", got)
	}
}

func TestPagingWithShift(t *testing.T) {
	text := "|" + strings.Repeat("x\n", 40)
	tests := []struct {
		keys string
		want int // the line, from 0
	}{
		{"<S-Down>", 8},
		{"2<S-Down>", 16},
		{"2<S-Down><S-Up>", 8},
		{"i<S-Down><Esc>", 8},
		{"i<S-Down><S-Down><S-Up><Esc>", 8},
		{"v<S-Down><Esc>", 8},
	}
	for _, tt := range tests {
		t.Run(tt.keys, func(t *testing.T) {
			e := open(t, text)
			typeKeys(e, tt.keys)
			if got := e.View().Cursor.Line; got != tt.want {
				t.Errorf("on line %d, want %d", got, tt.want)
			}
		})
	}
}

func TestHugeInsertCountIsLimited(t *testing.T) {
	e := open(t, "|")
	typeKeys(e, "99999ia<Esc>")
	if got := len(e.View().Line(0)); got != maxRepeat {
		t.Errorf("inserted %d characters, want %d", got, maxRepeat)
	}
}
