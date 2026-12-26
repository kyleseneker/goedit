package editor

import (
	"slices"
	"testing"
)

func TestSearch(t *testing.T) {
	runKeys(t, []keyTest{
		{"", "|a foo\nfoo", "/foo<Enter>", "a |foo\nfoo"},
		{"", "|a foo\nfoo", "/foo<Enter>n", "a foo\n|foo"},
		{"wraps round", "|a foo\nfoo", "/foo<Enter>nn", "a |foo\nfoo"},
		{"", "|a foo\nfoo", "/foo<Enter>N", "a foo\n|foo"},
		{"", "|foo foo foo", "2/foo<Enter>", "foo foo |foo"},
		{"", "foo\n|x foo", "?foo<Enter>", "|foo\nx foo"},
		{"backward wraps round", "|x\nfoo a foo", "?foo<Enter>", "x\nfoo a |foo"},
		{"n after ? goes backward", "foo\nfoo\n|x", "?foo<Enter>n", "|foo\nfoo\nx"},
		{"only match is under the cursor", "|foo", "/foo<Enter>", "|foo"},
		{"empty pattern repeats", "|a foo\nfoo", "/foo<Enter>/<Enter>", "a foo\n|foo"},
		{"ignores case", "|a FOO", "/foo<Enter>", "a |FOO"},
		{"unless there is a capital", "|a foo Foo", "/Foo<Enter>", "a foo |Foo"},
		{"an escape is not a capital", "|a  FOO", `/\Soo<Enter>`, "a  |FOO"},
		{"regular expression", "|a x12", `/[0-9]+<Enter>`, "a x|12"},
		{"Esc goes back", "|a foo", "/foo<Esc>", "|a foo"},
		{"not found", "|a", "/zzz<Enter>", "|a"},
		{"invalid", "|a", "/(<Enter>", "|a"},
		{"n before searching", "|a", "n", "|a"},
		{"huge count, odd", "|a foo\nfoo", "99999/foo<Enter>", "a |foo\nfoo"},
		{"huge count, even", "|a foo\nfoo", "99998/foo<Enter>", "a foo\n|foo"},
		{"round and round", "|foo foo foo", "/foo<Enter>7n", "foo foo |foo"},

		{"operator to a match", "|a foo", "d/foo<Enter>", "|foo"},
		{"operator back to a match", "foo a|b", "d?oo<Enter>", "f|b"},
		{"operator cancelled", "|a foo", "d/foo<Esc>x", "| foo"},
		{"", "|a foo b", "/foo<Enter>ggdn", "|foo b"},
		{"selecting to a match", "|a foo", "v/foo<Enter>d", "|oo"},

		{"", "f|oo food foo", "*", "foo food |foo"},
		{"", "foo food f|oo", "#", "|foo food foo"},
		{"* finds the next word", "|(foo) foo", "*", "(foo) |foo"},
		{"* with accents", "|été x étés été", "*", "été x |étés été"},
		{"* without a word", "|()", "*", "|()"},
		{"g* finds parts of words", "f|oo food foo", "g*", "foo |food foo"},
		{"", "foo food f|oo", "g#", "foo |food foo"},
		{"the pattern stays", "f|oo afoo foo", "g*n", "foo afoo |foo"},

		{"gn takes the match that the cursor is in", "a f|oo b", "/oo<Enter>ldgn", "a f| b"},
		{"or the next one", "|a foo b foo", "/foo<Enter>0dgn", "a | b foo"},
		{"in a line further on", "|a\nb foo", "/foo<Enter>ggdgn", "a\nb| "},
		{"at the top again", "a foo\nb |c", "/foo<Enter>G$dgn", "a| \nb c"},
		{"backward", "a foo foo |b", "/foo<Enter>$dgN", "a foo | b"},
		{"backward, in it", "a foo f|oo b", "/foo<Enter>nldgN", "a foo | b"},
		{"backward, from the top", "|a\nb foo", "/foo<Enter>ggdgN", "a\nb| "},
		{"change one match after another", "|foo a foo b foo", "/foo<Enter>Ncgnxy<Esc>..", "xy a xy b x|y"},
		{"with a longer one", "|foo a foo", "/foo<Enter>Ncgnfoos<Esc>.", "foos a foo|s"},
		{"gn selects it", "|a foo b", "/foo<Enter>0gnd", "a | b"},
		{"and goes on", "|a foo b foo c", "/foo<Enter>0gngnd", "a | c"},
		{"gN selects back", "a foo b foo |c", "/foo<Enter>$gNgNd", "a | c"},
		{"with a selection", "|a foo b", "/foo<Enter>0vgnd", "| b"},
		{"a selection at both ends", "|foo", "/foo<Enter>vgNgngnd", "|"},
		{"no empty matches", "|ab b", "/b*<Enter>0dgn", "a| b"},
		{"no match", "|a", "/a<Enter>dddgn", "|"},
	})
	runMessages(t, "|a foo", []messageTest{
		{"/zzz<Enter>", "Not found: zzz", true},
		{"/(<Enter>", "Invalid pattern: (", true},
		{"n", "Nothing to search for yet", true},
		{"$*", "", false},
		{"/foo<Enter>n", "other end", false},
		{"/<Enter>", "Nothing to search for yet", true},
		{"gn", "Nothing to search for yet", true},
		{"dgN", "Nothing to search for yet", true},
		{"/foo<Enter>dddgn", "Not found: foo", true},
		{"/foo<Enter>ddgn", "Not found: foo", true},
	})
	runMessages(t, "|()", []messageTest{{"*", "No word under the cursor", true}})
}

func TestMatchesIn(t *testing.T) {
	const line = "foo Foo"
	tests := []struct {
		keys string
		want [][]int
	}{
		{"", nil},
		{"/foo<Enter>", [][]int{{0, 3}, {4, 7}}},
		{"/Foo<Enter>", [][]int{{4, 7}}},
		{"/foo", [][]int{{0, 3}, {4, 7}}}, // while still typing
		{"/fo(", nil},
		{"/foo<Enter>:noh<Enter>", nil},
		{"/foo<Enter>:noh<Enter>n", [][]int{{0, 3}, {4, 7}}},
		{"/foo<Enter>:set nohlsearch<Enter>", nil},
	}
	for _, tt := range tests {
		t.Run(tt.keys, func(t *testing.T) {
			e := open(t, line)
			typeKeys(e, tt.keys)
			if got := e.MatchesIn(line); !slices.EqualFunc(got, tt.want, slices.Equal) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestSearchPreviewMovesTheCursor(t *testing.T) {
	e := open(t, "|a foo\nbar")
	typeKeys(e, "/ba")
	if got := marked(e); got != "a foo\n|bar" {
		t.Errorf("while typing got %q", got)
	}
	typeKeys(e, "z")
	if got := marked(e); got != "|a foo\nbar" {
		t.Errorf("with no match got %q", got)
	}
}
