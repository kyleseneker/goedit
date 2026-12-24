package editor

import (
	"errors"
	"testing"
)

func TestRegisters(t *testing.T) {
	runKeys(t, []keyTest{
		{"named", "|one two", `"aywdw"aP`, "one| two"},
		{"yank survives a delete", "|one two", `ywdw"0P`, "one| two"},
		{"black hole", "|one two", `yw"_dwP`, "one| two"},
		{"explicit unnamed", "|ab", `""x""p`, "b|a"},
		{"append", "|a b", `"ayl"Ayl"ap`, "aa|a b"},
		{"append lines", "|a\nb", `"ayyj"Ayy"ap`, "a\nb\n|a\nb"},
		{"append to nothing", "|ab", `"Ayl"ap`, "a|ab"},
		{"append line to text", "|ab", `"ayl"Ayy"ap`, "ab\n|a\nab"},
		{"clipboard", "|ab", `"+yl"+p`, "a|ab"},
		{"clipboard lines", "|ab\nc", `"*yy"*p`, "ab\n|ab\nc"},
		{"append blocks", "|ab\ncd", `<C-v>j"ay<C-v>j"Ay$"ap`, "ab|a\ncdc\n  a\n  c"},
		{"append block to lines", "|ab\ncd", `"ayy<C-v>j"AyG"ap`, "ab\ncd\n|ab\na\nc"},
		{"block by way of the clipboard", "|ab\ncd", `<C-v>j"+y$"+p`, "ab|a\ncdc"},
		{"clipboard by default", "|ab", `:set clipboard<Enter>x"+p`, "b|a"},
		{"clipboard put by default", "|ab", ":set clipboard<Enter>xp", "b|a"},
	})
}

func TestRegisterFailures(t *testing.T) {
	broken := &fakeClipboard{err: errors.New("no display")}
	tests := []struct {
		name string
		clip Clipboard
		keys string
		want string
	}{
		{"empty", nil, `"zp`, "Nothing in register z"},
		{"nothing yanked", nil, "p", `Nothing in register "`},
		{"no clipboard to write", nil, `"+yl`, "No clipboard available"},
		{"no clipboard for a block", nil, `<C-v>"+d`, "No clipboard available"},
		{"no clipboard to read", nil, `"+p`, "No clipboard available"},
		{"clipboard write error", broken, `"+yl`, "Clipboard: no display"},
		{"clipboard read error", broken, `"+p`, "Clipboard: no display"},
		{"over a selection", nil, `v"zp`, "Nothing in register z"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := open(t, "|abc")
			e.clipboard = tt.clip
			typeKeys(e, tt.keys)
			if msg, isError := e.Message(); msg != tt.want || !isError {
				t.Errorf("got %q (error %v), want %q", msg, isError, tt.want)
			}
			if got := marked(e); got != "|abc" {
				t.Errorf("text became %q", got)
			}
		})
	}
}

func TestClipboardLineBreaks(t *testing.T) {
	e := open(t, "|x")
	e.clipboard = &fakeClipboard{text: "a\r\nb\rc\n"}
	typeKeys(e, `"+p`)
	if got := marked(e); got != "x\n|a\nb\nc" {
		t.Errorf("got %q", got)
	}
}
