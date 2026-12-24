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
		{":ab<BS>", ":a|"},
		{":ab<C-h>", ":a|"},
		{":é<BS>x", ":x|"},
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

func TestPathCompletion(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
	for _, name := range []string{"apple.go", "apple.txt", ".hidden", "été1", "êta"} {
		if err := os.WriteFile(name, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll("src/deep", 0o755); err != nil {
		t.Fatal(err)
	}
	sep := string(filepath.Separator)
	tests := []struct{ in, want string }{
		{"e ap", "e apple."},
		{"e apple.g", "e apple.go"},
		{"e s", "e src" + sep},
		{"e src" + sep, "e src" + sep + "deep" + sep},
		{"e ~" + sep + "apple.g", "e ~" + sep + "apple.go"},
		{"e .h", "e .hidden"},
		{"e zzz", "e zzz"},
		{"e missing" + sep, "e missing" + sep},
		{"e ét", "e été1"},
		{"e ", "e "}, // nothing in common, and hidden files don't count
		{"ap", "ap"},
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
