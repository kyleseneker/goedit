package editor

import (
	"slices"
	"testing"
)

func TestParseKeys(t *testing.T) {
	tests := []struct {
		in   string
		want []Key
	}{
		{"ab", []Key{{Text: "a"}, {Text: "b"}}},
		{"<Esc><C-r><PageUp>", []Key{{Code: Esc}, {Text: "r", Ctrl: true}, {Code: PageUp}}},
		{"<C-Left><S-Down><C-End>", []Key{{Code: Left, Ctrl: true}, {Code: Down, Shift: true}, {Code: End, Ctrl: true}}},
		{"<<", []Key{{Text: "<"}, {Text: "<"}}},
		{"<b>", []Key{{Text: "<"}, {Text: "b"}, {Text: ">"}}},
		{"<C->", []Key{{Text: "<"}, {Text: "C"}, {Text: "-"}, {Text: ">"}}},
		{"é👩‍🚀", []Key{{Text: "é"}, {Text: "👩‍🚀"}}},
		{"<C-é", []Key{{Text: "<"}, {Text: "C"}, {Text: "-"}, {Text: "é"}}},
		{"<C-xy>", []Key{{Text: "<"}, {Text: "C"}, {Text: "-"}, {Text: "x"}, {Text: "y"}, {Text: ">"}}},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			got := ParseKeys(tt.in)
			if !slices.Equal(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
			s := ""
			for _, k := range got {
				s += k.String()
			}
			if s != tt.in {
				t.Errorf("String gave back %q", s)
			}
		})
	}
	for in, want := range map[string]string{
		"<cr><SPACE><lt>Esc><c-R><Del>": "<Enter> <Esc><C-r><Del>",
		"<Bar><Backspace><c-i><C-[>":    "|<BS><Tab><Esc>",
		"<c-LEFT><s-Up>":                "<C-Left><S-Up>",
		"<C-Up>":                        "<C-Up>", // which isn't a key of its own
		"<İ>":                           "<İ>",    // longer in small letters
	} {
		s := ""
		for _, k := range ParseKeys(in) {
			s += k.String()
		}
		if s != want {
			t.Errorf("%q gives %q, want %q", in, s, want)
		}
	}
	if got := (Key{Code: Paste, Text: "x"}).String(); got != "<Paste>" {
		t.Errorf("a paste prints as %q", got)
	}
}

func TestSpecial(t *testing.T) {
	tests := []struct {
		code        Code
		ctrl, shift bool
		want        string
	}{
		{Left, false, false, "<Left>"},
		{Left, true, false, "<C-Left>"},
		{Left, false, true, "<S-Left>"},
		{Left, true, true, "<C-Left>"},
		{Home, false, true, "<Home>"},
		{Home, true, true, "<C-Home>"},
		{Up, true, true, "<S-Up>"},
		{Enter, true, true, "<Enter>"},
	}
	for _, tt := range tests {
		k := Special(tt.code, tt.ctrl, tt.shift)
		if got := k.String(); got != tt.want {
			t.Errorf("%v, %v, %v gives %s, want %s", tt.code, tt.ctrl, tt.shift, got, tt.want)
		}
		if got := k.bare(); got != (Key{Code: tt.code}) {
			t.Errorf("%s is %v without Ctrl or Shift", k, got)
		}
	}
	if k := (Key{Text: "a", Ctrl: true}); k.bare() != k {
		t.Error("Ctrl-A is another key without Ctrl, but not another name for it")
	}
}
