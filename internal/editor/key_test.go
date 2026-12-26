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
		"<İ>":                           "<İ>", // longer in small letters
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
