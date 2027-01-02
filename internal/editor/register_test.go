package editor

import (
	"errors"
	"fmt"
	"strings"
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
		{"the file's name, when it has none", "|ab", `"%p`, "|ab"},
		{"the last search", "|ab b", `/B<Enter>?b<Enter>"/P`, "ab |bb"},
		{"the last command", "|ab", `:s/a/x<Enter>":P`, "s/a/|xxb"},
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

// The setting mustn't get in the way of editing where there is no clipboard, or
// one that doesn't work.
func TestClipboardByDefaultFails(t *testing.T) {
	const none, broken = "No clipboard available", "Clipboard: no display"
	tests := []struct {
		name, text, keys, want string
		says                   string // by a clipboard that doesn't work
	}{
		{"delete", "|ab", "x", "|b", broken},
		{"delete lines", "|a\nb", "dd", "|b", broken},
		{"delete a block", "|ab\ncd", "<C-v>jd", "|b\nd", broken},
		{"change", "|ab c", "cwx<Esc>", "|x c", ""},
		{"yank", "|ab", "yl", "|ab", broken},
		{"yank enough to say so", "|a\nb\nc", "yG", "|a\nb\nc", broken},
		{"put", "|ab", "xp", "b|a", ""},
		{"put with a command", "|a\nb", "dd:pu<Enter>", "b\n|a", ""},
		{"what was yanked before", "|ab", `ylx"0p`, "b|a", ""},
		{"it says so once", "|abc", "xx", "|c", ""},
		{"put what is in another register", "|ab", `"ayl"_xp`, "b|a", broken},
		{"put nothing", "|ab", "p", "|ab", broken},
		{"when asked for", "|ab", `"+x`, "|ab", broken},
		{"when asked for later", "|ab", `x"+p`, "|b", broken},
	}
	for _, tt := range tests {
		for _, clip := range []Clipboard{nil, &fakeClipboard{err: errors.New("no display")}} {
			t.Run(fmt.Sprintf("%s, there is one %v", tt.name, clip != nil), func(t *testing.T) {
				e := open(t, tt.text)
				e.Clipboard, e.clipboard = true, clip
				typeKeys(e, tt.keys)
				if got := marked(e); got != tt.want {
					t.Errorf("got %q, want %q", got, tt.want)
				}
				says := tt.says
				if clip == nil && says != "" {
					says = none
				}
				if msg, isError := e.Message(); msg != says || isError != (says != "") {
					t.Errorf("it says %q (error %v), want %q", msg, isError, says)
				}
			})
		}
	}
}

func TestClipboardWorksAgain(t *testing.T) {
	tests := []struct{ name, fails, works, want string }{ // the last two are typed once it works
		{"put what it didn't take", "x", "p", "b|ac"},
		{"put what it took since", "x", "xp", "c|b"},
		{"asked for since", "x", `"+xp`, "c|b"},
		{"failed while putting", "yl<Esc>", "p", "a|abc"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := open(t, "|abc")
			clip := &fakeClipboard{text: "old", err: errors.New("no display")}
			e.Clipboard, e.clipboard = true, clip
			typeKeys(e, tt.fails)
			clip.err = nil
			typeKeys(e, tt.works)
			if got := marked(e); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
	e := open(t, "|abc")
	clip := &fakeClipboard{}
	e.Clipboard, e.clipboard = true, clip
	typeKeys(e, "x")
	clip.err = errors.New("no display")
	typeKeys(e, "p")
	if msg, _ := e.Message(); marked(e) != "b|ac" || msg != "Clipboard: no display" {
		t.Errorf("if only reading fails, there is %q, and it says %q", marked(e), msg)
	}
	clip.text, clip.err = "new", nil // from another program
	if typeKeys(e, "p"); marked(e) != "bane|wc" {
		t.Errorf("after that there is %q", marked(e))
	}
}

func TestListRegisters(t *testing.T) {
	const all = "\"  three\n0  aaa\nb  three\nq  A!<Esc>\n%  a\n/  thr\n:  reg\n+  copied↵text"
	const start = `:e a<Enter>yyo<Enter>three<Esc>/thr<Enter>"by$qqA!<Esc>qu`
	tests := []struct{ keys, want string }{
		{":reg<Enter>", all},
		{":di<Enter>", strings.Replace(all, "reg", "di", 1)},
		{":reg q0B<Enter>", "0  aaa\nb  three\nq  A!<Esc>"},
		{":reg z<Enter>", ""},
	}
	for _, tt := range tests {
		e := workspace(t)
		e.clipboard = &fakeClipboard{text: "copied\ntext"}
		typeKeys(e, start+tt.keys)
		var rows []string
		if p := e.Picker(); p != nil {
			for _, r := range p.Rows(20) {
				rows = append(rows, r.Text)
			}
		} else if msg, isError := e.Message(); msg != "There's nothing in them" || isError {
			t.Errorf("%s says %q", tt.keys, msg)
		}
		if got := strings.Join(rows, "\n"); got != tt.want {
			t.Errorf("%s lists\n%s\nwant\n%s", tt.keys, got, tt.want)
		}
	}
	runMessages(t, "a", []messageTest{{":reg %<Enter>", "There's nothing in them", false}}) // as the file has no name
	e := workspace(t)                                                                       // which has no clipboard
	typeKeys(e, start+":reg<Enter>q<Enter>")
	if got := marked(e); got != "aaa\n\nthreeA!<Esc|>" && got != "aaa\n\ntA!<Esc|>hree" {
		t.Errorf("choosing one gives %q", got)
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

// Adding to a register takes a shortcut if it was the last one added to, which
// mustn't change any other that has or had the same text.
func TestAddToRegisters(t *testing.T) {
	e := open(t, "|one two three four")
	typeKeys(e, `"ayiw"byiww"Ayiw`)
	before := e.registers["a"]
	typeKeys(e, `"Byiww"Ayiw"ByiwbbP`)
	want := map[string]string{"a": "onetwothree", "b": "onetwothree", unnamed: "onetwothree"}
	for name, text := range want {
		if got := e.registers[name].Text; got != text {
			t.Errorf("register %s has %q, want %q", name, got, text)
		}
	}
	if before.Text != "onetwo" {
		t.Errorf("what was there before has become %q", before.Text)
	}
	typeKeys(e, `"aywwww"Ayiw`)
	if got := e.registers["a"].Text; !strings.HasSuffix(got, "four") || e.registers["b"].Text != "onetwothree" {
		t.Errorf("after starting again, a has %q and b has %q", got, e.registers["b"].Text)
	}
}
