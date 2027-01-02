package editor

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPromptEditing(t *testing.T) {
	tests := []struct {
		keys, want string // "|" marks the cursor; "" means no prompt
	}{
		{":ab", ":ab|"},
		{":ab<Left>c", ":ac|b"},
		{":ab<Left><Left><Right>c", ":ac|b"},
		{":ab<Home>c", ":c|ab"},
		{":ab<Home><End>c", ":abc|"},
		{":ab cd ef<C-Left>x", ":ab cd x|ef"},
		{":ab cd ef<S-Left><S-Left>x", ":ab x|cd ef"},
		{":ab cd<C-Left><C-Left><C-Left>x", ":x|ab cd"},
		{":ab cd<Home><C-Right>x", ":abx| cd"},
		{":ab cd<Home><S-Right><S-Right>x", ":ab cdx|"},
		{":ab<C-Home>c", ":c|ab"},
		{":ab<BS>", ":a|"},
		{":ab<C-h>", ":a|"},
		{":é<BS>x", ":x|"},
		{":ab<C-b>c", ":c|ab"},
		{":ab<C-b><C-e>c", ":abc|"},
		{":ab<Home><Del>", ":|b"},
		{":ab<Del>", ":ab|"},
		{":ab<C-u>", ":|"},
		{":e a/bc<C-w>", ":e a/|"},
		{":e abc <C-w>", ":e |"},
		{":ab<C-z>", ":ab|"},
		{":<BS>", ""},
		{":ab<Esc>", ""},
		{"/ab", "/ab|"},
		{"/a<Tab>", "/a|"},
		{"3:", ":.,.+2|"},
		{"V:", ":'<,'>|"},

		{":foo<Enter>:bar<Enter>:<Up>", ":bar|"},
		{":foo<Enter>:bar<Enter>:<Up><Up>", ":foo|"},
		{":foo<Enter>:<Up><Up><Up>", ":foo|"},
		{":foo<Enter>:dr<Up><Down>", ":dr|"},
		{":foo<Enter>:dr<Down>", ":dr|"},
		{":foo<Enter>/<Up>", "/|"},
		{":foo<Enter>:<S-Up>", ":foo|"},
		{":foo<Enter>:bar<Enter>:<C-p><C-p>", ":foo|"},
		{":foo<Enter>:bar<Enter>:<C-p><C-p><C-n>", ":bar|"},

		{"yl:x<C-r>0y", ":xay|"},
		{"yy:<C-r>0", ":abc|"},
		{":x<Left><C-r><C-w>", ":abc|x"},
		{":<C-r><Esc>x", ":x|"},
		{":<C-r><BS>x", ":x|"},
		{":<C-r>zx", ":x|"},
		{"yl:<C-r><C-r>0<C-r><C-o>0", ":aa|"},
		{":foo<Enter>:<C-r>:", ":foo|"},
		{":foo<C-j>:<C-p>", ":foo|"},
		{"/b<Enter>:s/<C-r>//x/", ":s/b/x/|"},
	}
	for _, tt := range tests {
		t.Run(tt.keys, func(t *testing.T) {
			e := open(t, "abc")
			typeKeys(e, tt.keys)
			got := ""
			if label, text, cursor, ok := e.Prompt(); ok {
				got = label + text[:cursor] + "|" + text[cursor:]
			}
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestPromptPaste(t *testing.T) {
	e := open(t, "abc")
	typeKeys(e, ":")
	e.HandleKey(Key{Code: Paste, Text: "a\r\nb"})
	if _, text, _, _ := e.Prompt(); text != "a b" {
		t.Errorf("got %q", text)
	}
}

// What Ctrl-R puts in counts as typed.
func TestPromptRegister(t *testing.T) {
	e := open(t, "|x abc\ny abc")
	typeKeys(e, "wyw0/<C-r>0")
	if got := e.View().Cursor.Col; got != 2 {
		t.Errorf("the search shows column %d", got)
	}
	e = library(t)
	typeSlowly(e, "isub/<Esc>0yw<C-p><C-r>0<C-r><Esc>")
	if n, _, _ := e.Picker().Count(); n != 2 || e.Picker().input.text != "sub" {
		t.Errorf("%d match %q", n, e.Picker().input.text)
	}
	typeSlowly(e, "<Esc>:e sub/deep.txt<Enter> /<C-r><C-w>")
	if n, _, _ := e.Picker().Count(); n == 0 {
		t.Errorf("nothing is found for %q", e.Picker().input.text)
	}
}

func TestPathCompletion(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
	for _, name := range []string{"apple.go", "apple.txt", ".hidden", "été1", "êta", "box;touch y", "box  z", "wide one"} {
		if err := os.WriteFile(name, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll("src/deep", 0o755); err != nil {
		t.Fatal(err)
	}
	tests := []struct{ in, want string }{
		{"e ap", "e apple."},
		{"e apple.g", "e apple.go"},
		{"e s", "e src/"},
		{"e src/", "e src/deep/"},
		{"e ~/apple.g", "e ~/apple.go"},
		{"e .h", "e .hidden"},
		{"e zzz", "e zzz"},
		{"e missing/", "e missing/"},
		{"e ét", "e été1"},
		{"e ", "e "}, // nothing in common, and hidden files don't count
		{"ap", "ap"},
		{"e wi", "e wide one"},
		// The shell would take these names for something else.
		{"!cat wi", "!cat wi"},
		{"!cat box", "!cat box"},
		{"%!sort wi", "%!sort wi"},
		{"'a,'b!sort wi", "'a,'b!sort wi"},
		{"r !cat wi", "r !cat wi"},
		{"make wi", "make wi"},
		{"test wi", "test wi"},
		{"!cat s", "!cat src/"},
		{"!cat apple.g", "!cat apple.go"},
		{"w! wi", "w! wide one"},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			p := &prompt{text: tt.in, cursor: len(tt.in)}
			p.completePath()
			if p.text != tt.want {
				t.Errorf("got %q, want %q", p.text, tt.want)
			}
		})
	}
	e := open(t, "")
	typeKeys(e, ":e apple.g<Tab>")
	if _, text, _, _ := e.Prompt(); text != "e apple.go" {
		t.Errorf("Tab gave %q", text)
	}
}

func TestExpandHome(t *testing.T) {
	t.Setenv("HOME", "/home/me")
	t.Setenv("USERPROFILE", "/home/me")
	sep := string(filepath.Separator)
	tests := []struct{ in, want string }{
		{"~", "/home/me"},
		{"~" + sep + "a", "/home/me" + sep + "a"},
		{"~other", "~other"},
		{"a~", "a~"},
	}
	for _, tt := range tests {
		if got := expandHome(tt.in); got != tt.want {
			t.Errorf("expandHome(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
	t.Setenv("HOME", "")
	t.Setenv("USERPROFILE", "")
	t.Setenv("home", "")
	if got := expandHome("~"); got != "~" {
		t.Errorf("with no home directory got %q", got)
	}
}
