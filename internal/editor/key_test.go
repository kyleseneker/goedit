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
	if got := (Key{Code: Paste, Text: "x"}).String(); got != "<Paste>" {
		t.Errorf("a paste prints as %q", got)
	}
}
