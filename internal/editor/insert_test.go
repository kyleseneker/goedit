package editor

import "testing"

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

func TestHugeInsertCountIsLimited(t *testing.T) {
	e := open(t, "|")
	typeKeys(e, "99999ia<Esc>")
	if got := len(e.View().Line(0)); got != maxRepeat {
		t.Errorf("inserted %d characters, want %d", got, maxRepeat)
	}
}
