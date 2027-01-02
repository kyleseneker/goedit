package editor

import (
	"strings"
	"testing"

	"github.com/kyleseneker/goedit/internal/buffer"
)

func TestCharacter(t *testing.T) {
	tests := []struct{ text, keys, want string }{
		{"|abc", "ga", "a: U+0061 (97)"},
		{"|é", "ga", "é: U+00E9 (233)"},
		{"|e\u0301x", "ga", "e\u0301: U+0065 (101) U+0301 (769)"},
		{"|\tx", "ga", "U+0009 (9)"},
		{"|\xffx", "ga", "0xff isn't a character"},
		{"|\ufffdx", "ga", "\ufffd: U+FFFD (65533)"},
		{"|abc", "g8", "a: 61"},
		{"|e\u0301x", "g8", "e\u0301: 65 cc 81"},
		{"|\xffx", "g8", "ff"},
		{"|abc", "vlga", "b: U+0062 (98)"},
		{"|", "ga", "There's no character here"},
		{"|abc", "v$g8", "There's no character here"},
	}
	for _, tt := range tests {
		t.Run(tt.keys+" "+tt.text, func(t *testing.T) {
			e := open(t, tt.text)
			typeKeys(e, tt.keys)
			if got, isError := e.Message(); got != tt.want || isError != strings.HasPrefix(tt.want, "There's") {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestCountWords(t *testing.T) {
	const text = "one two\n\té three\n\nfour\n"
	tests := []struct{ name, text, keys, want string }{
		{"start", text, "", "Line 1/4, column 1/7, word 1/5, character 1/23, byte 1/24"},
		{"between words", text, "3l", "Line 1/4, column 4/7, word 1/5, character 4/23, byte 4/24"},
		{"after a tab and an accent", text, "jww", "Line 2/4, column 7/11, word 4/5, character 12/23, byte 13/24"},
		{"an empty line", text, "jj", "Line 3/4, column 0/0, word 4/5, character 18/23, byte 19/24"},
		{"no line break at the end", "a b", "$", "Line 1/1, column 3/3, word 2/2, character 3/3, byte 3/3"},
		{"longer line breaks", "ab\r\ncd\r\n", "j", "Line 2/2, column 1/2, word 2/2, character 4/6, byte 5/8"},
		{"characters selected", text, "wvj", "Selected: 2/4 lines, 2/5 words, 6/23 characters, 7/24 bytes"},
		{"lines selected", text, "Vj", "Selected: 2/4 lines, 4/5 words, 17/23 characters, 18/24 bytes"},
		{"a block selected", text, "l<C-v>jl", "Selected: 2/4 lines, 3/5 words, 5/23 characters, 6/24 bytes"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := open(t, "")
			e.reset(buffer.FromString(tt.text))
			typeKeys(e, tt.keys+"g<C-g>")
			if got, _ := e.Message(); got != tt.want {
				t.Errorf("got %q\nwant %q", got, tt.want)
			}
		})
	}
}
