package editor

import (
	"fmt"
	"strings"
	"testing"

	"github.com/kyleseneker/goedit/internal/buffer"
)

// What a new line is indented with depends on the language, on what the user
// asked for, and above all on what is in the file.
func TestChooseIndent(t *testing.T) {
	const tab = "\t"
	tests := []struct{ name, config, file, content, want string }{
		{"no language", "", "x", "", tab},
		{"no habit", "", "x.sql", "", tab},
		{"tabs", "", "x.go", "", tab},
		{"spaces", "", "x.py", "", "    "},
		{"fewer spaces", "", "x.json", "", "  "},
		{"asked for tabs", "noexpandtab", "x.py", "", tab},
		{"asked for spaces", "expandtab", "x", "", "    "},
		{"asked for a width", "shiftwidth=3", "x.py", "", "   "},
		{"asked for both", "expandtab shiftwidth=8", "x.js", "", "        "},
		{"tabs whatever was asked", "expandtab shiftwidth=2", "Makefile", "", tab},
		{"spaces whatever was asked", "noexpandtab", "x.yaml", "", "  "},
		{"spaces of the width that was asked", "shiftwidth=4", "x.yaml", "", "    "},
		{"what is there", "", "x.py", "a\n  b\n", "  "},
		{"what is there, whatever was asked", "expandtab", "x.py", "a\n\tb\n", tab},
		{"what is there, whatever is right", "", "x.go", "a\n  b\n", "  "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := workspace(t)
			if err := e.Configure(tt.config); err != nil {
				t.Fatal(err)
			}
			if tt.content != "" {
				write(t, tt.file, tt.content)
			}
			typeKeys(e, ":e "+tt.file+"<Enter>Onew<Esc>>>")
			if got := strings.TrimSuffix(e.View().Line(0), "new"); got != tt.want {
				t.Errorf("indented with %q, want %q", got, tt.want)
			}
		})
	}
}

// The language may only become clear later on.
func TestIndentLater(t *testing.T) {
	tests := []struct{ keys, want string }{
		{":enew<Enter>:w new.py<Enter>", "et 4"},
		{":enew<Enter>ia<Enter>  b<Esc>:w new.py<Enter>", "et 2"},
		{":enew<Enter>:set ft=json<Enter>", "et 2"},
		{":enew<Enter>:set sw=3 ft=json<Enter>", "et 3"},
		{":enew<Enter>:set ft=json sw=3<Enter>", "et 3"},
		{":e a.py<Enter>:set noet<Enter>:w<Enter>", "noet 4"},
	}
	for _, tt := range tests {
		e := workspace(t)
		typeKeys(e, tt.keys+":set et?<Enter>")
		got, _ := e.Message()
		if got = fmt.Sprint(got, " ", e.View().ShiftWidth); got != tt.want {
			t.Errorf("%s: got %s, want %s", tt.keys, got, tt.want)
		}
	}
}

func TestDetectIndent(t *testing.T) {
	tests := []struct {
		name, text string
		expand     bool
		shift      int
	}{
		{"nothing to go by", "a\nb", false, 4},
		{"tabs", "a\n\tb\n\tc", false, 4},
		{"two spaces", "a\n  b\n    c", true, 2},
		{"four spaces", "a\n    b\n        c", true, 4},
		{"mostly tabs", "\ta\n\tb\n  c", false, 4},
		{"mostly spaces", "\ta\n  b\n  c", true, 2},
		{"comment alignment", "/*\n * a\n */", false, 4},
		{"blank lines", "  \n   \na", false, 4},
		{"far too deep", "a\n            b", true, 4},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := New(DefaultSettings(), nil).newFile(buffer.FromString(tt.text))
			if v.ExpandTab != tt.expand || v.ShiftWidth != tt.shift {
				t.Errorf("got ExpandTab %v, ShiftWidth %d", v.ExpandTab, v.ShiftWidth)
			}
		})
	}
}
