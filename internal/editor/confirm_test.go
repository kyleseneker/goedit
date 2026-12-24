package editor

import (
	"strings"
	"testing"

	"github.com/kyleseneker/goedit/internal/buffer"
)

func TestConfirm(t *testing.T) {
	const text, gc = "|a a\nx\na a", ":%s/a/b/gc<Enter>"
	runKeys(t, []keyTest{
		{"yes to each", text, gc + "yyyy", "b b\nx\nb |b"},
		{"no to each", text, gc + "nnnn", "a a\nx\na |a"},
		{"some", text, gc + "nyyn", "a b\nx\nb |a"},
		{"all", text, gc + "a", "b b\nx\nb |b"},
		{"all of the rest", text, gc + "na", "a b\nx\nb |b"},
		{"this and no more", text, gc + "nl", "a |b\nx\na a"},
		{"stopped", text, gc + "yq", "b |a\nx\na a"},
		{"stopped with Esc", text, gc + "yy<Esc>", "b b\nx\n|a a"},
		{"stopped with Ctrl-C", text, gc + "y<C-c>", "b |a\nx\na a"},
		{"anything else is ignored", text, gc + "z<Enter>x yq", "b |a\nx\na a"},
		{"carries on afterwards", text, gc + "nqx", "a| \nx\na a"},

		{"first in each line", text, ":%s/a/b/c<Enter>yy", "b a\nx\n|b a"},
		{"some lines", text, ":3s/a/b/gc<Enter>a", "a a\nx\nb |b"},
		{"selected lines", text, "Vj:s/a/b/gc<Enter>a", "b |b\nx\na a"},
		{"other case", "|a A", ":s/A/b/gci<Enter>yy", "b |b"},
		{"last pattern", "|x a", "/a<Enter>:s//b/c<Enter>y", "x |b"},
		{"back to where it began", text, gc + "yyq``", "|b b\nx\na a"},
		{"not repeated", "|a a\nc c", "$x0:%s/a/b/gc<Enter>yj.", "b \n| c"},

		{"longer", "|aa", ":s/a/bcd/gc<Enter>yy", "bcd|bcd"},
		{"shorter", "|abab", ":s/ab/c/gc<Enter>yy", "c|c"},
		{"deleted", "|abab", ":s/a//gc<Enter>yy", "b|b"},
		{"not searched again", "|aa", ":s/a/aa/gc<Enter>yy", "aa|aa"},
		{"only at the start", "|aa", ":s/^a//gc<Enter>y", "|a"},
		{"groups", "|ab cd", `:s/(\w)(\w)/\2\1/gc<Enter>yy`, "ba |dc"},
		{"line breaks", "|a,b,c\nd,e", `:%s/,/\n/gc<Enter>yyy`, "a\nb\nc\n|d\ne"},
		{"line breaks and more", "|a,b,c\nd,e", `:%s/,/;\n-/gc<Enter>yny`, "a;\n-b,c\nd|;\n-e"},
		{"empty matches", "|ab", ":s/x*/-/gc<Enter>yyy", "-a-b|-"},
		{"part of a character", "|e\u0301e", ":s/e/a/gc<Enter>yy", "a\u0301|a"},
	})
}

// Saying yes to everything comes to the same as not being asked.
func TestConfirmingEverything(t *testing.T) {
	const text = "one two, three\n\n\tfour e\u0301 five\nsix, seven"
	for _, s := range []string{`/e/E/`, `/\w+/<&>/`, `/,\s*/\n/`, `/$/\n/`, `/^/\t/`, `/x*/-/`, `/(\w)(\w)/\2\1/`, `/\s//`, `/e/\n\n&/`} {
		t.Run(s, func(t *testing.T) {
			plain, asked := open(t, text), open(t, text)
			plain.Execute("%s" + s + "g")
			asked.Execute("%s" + s + "gc")
			n := 0
			for ; asked.prompt != nil; n++ {
				typeKeys(asked, "y")
			}
			if got, want := string(asked.View().Bytes()), string(plain.View().Bytes()); got != want {
				t.Errorf("got %q, want %q", got, want)
			}
			got, _ := asked.Message()
			if want, _ := plain.Message(); got != want || !strings.HasPrefix(got, itoa(n)+" ") {
				t.Errorf("after %d matches it says %q, want %q", n, got, want)
			}
		})
	}
}

func TestConfirmMessages(t *testing.T) {
	runMessages(t, "a a\nb\na", []messageTest{
		{":%s/a/b/gc<Enter>yyy", "3 replacements on 2 lines", false},
		{":%s/a/b/gc<Enter>nyn", "1 replacement on 1 line", false},
		{":%s/a/b/gc<Enter>nnn", "Nothing replaced", false},
		{":%s/a/b/gc<Enter><Esc>", "Nothing replaced", false},
		{":%s/z/b/gc<Enter>", "Not found: z", true},
		{":2s/a/b/gc<Enter>", "Not found: a", true},
	})
}

func TestConfirmQuestion(t *testing.T) {
	tests := []struct{ name, text, keys, label, marked string }{ // marked is the line with the match in brackets
		{"first", "one two", `:s/\w+/<&>/gc<Enter>`, "Replace with <one>? ", "[one] two"},
		{"second", "one two", `:s/\w+/<&>/gc<Enter>y`, "Replace with <two>? ", "<one> [two]"},
		{"empty match", "ab", `:s/$/!/c<Enter>`, "Replace with !? ", "ab[ ]"},
		{"empty match in the middle", "ab", `:s/x*/-/gc<Enter>n`, "Replace with -? ", "a[b]"},
		{"part of a character", "e\u0301x", ":s/\u0301/!/c<Enter>", "Replace with !? ", "[e\u0301]x"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := open(t, tt.text)
			typeKeys(e, tt.keys)
			label, input, _, ok := e.Prompt()
			if !ok || !strings.HasPrefix(label, tt.label) || input != "" {
				t.Errorf("it asks %q %q", label, input)
			}
			from, to, ok := e.SelectedIn(e.View(), 0)
			line := e.View().Line(0) + " "
			if got := line[:from] + "[" + line[from:to] + "]" + line[to:]; !ok || strings.TrimSuffix(got, " ") != tt.marked {
				t.Errorf("points out %q, want %q", got, tt.marked)
			}
			if _, _, ok := e.SelectedIn(e.View(), 1); ok {
				t.Error("something in the next line is marked too")
			}
		})
	}
}

// A language server may change the text while a question is up.
func TestConfirmOverTakenByChange(t *testing.T) {
	e := open(t, "a a a")
	typeKeys(e, ":s/a/b/gc<Enter>y")
	e.View().Insert(buffer.Pos{}, "new ")
	typeKeys(e, "y")
	if got := string(e.View().Bytes()); got != "new b a a" {
		t.Errorf("the text is %q", got)
	}
	if msg, isError := e.Message(); !isError || !strings.HasPrefix(msg, "Stopped") || e.prompt != nil {
		t.Errorf("got message %q", msg)
	}
}
