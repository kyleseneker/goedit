package editor

import (
	"strings"
	"testing"

	"github.com/kyleseneker/goedit/internal/syntax"
)

func TestToggleComments(t *testing.T) {
	tests := []struct{ name, language, text, keys, want string }{
		{"one line", "go", "a|b", "gcc", "// a|b"},
		{"and back", "go", "// a|b", "gcc", "a|b"},
		{"spelled out", "go", "a|b", "gcgc", "// a|b"},
		{"without a space", "go", "//a|b", "gcc", "a|b"},
		{"inside the mark", "go", "/|/ ab", "gcc", "|ab"},
		{"keeps the indentation", "go", "\ta|b", "gcc", "\t// a|b"},
		{"several", "go", "|a\nb\nc", "2gcc", "// |a\n// b\nc"},
		{"at the least indentation", "go", "\t|a\n\t\tb\n\tc", "gcG", "\t|// a\n\t// \tb\n\t// c"},
		{"with little in common", "python", "  |a\n\tb", "gcj", "|#   a\n# \tb"},
		{"blank lines stay blank", "go", "|a\n\n  \nb", "gcG", "|// a\n\n  \n// b"},
		{"only blank lines", "go", "a\n|\nb", "gcc", "a\n|\nb"},
		{"some are already", "go", "|a\n// b", "gcj", "|// a\n// // b"},
		{"all are already", "go", "|// a\n\n//b", "gcG", "|a\n\nb"},
		{"a paragraph", "go", "a\n|b\n\nc", "gcip", "|// a\n// b\n\nc"},
		{"selected", "go", "|a\nb\nc", "Vjgc", "|// a\n// b\nc"},
		{"a selected block", "go", "|a\nb\nc", "<C-v>jgc", "|// a\n// b\nc"},
		{"again", "go", "|a\nb", "gccj.", "// a\n// |b"},
		{"hash", "yaml", "|a: 1", "gcc", "# |a: 1"},
		{"dashes", "lua", "|a", "gcc", "-- |a"},
		{"around", "css", "  a|: b;  ", "gcc", "  /* a|: b; */  "},
		{"around and back", "css", "  /* a|: b; */  ", "gcc", "  a|: b;  "},
		{"around without spaces", "html", "<!--|a-->", "gcc", "|a"},
		{"around nothing", "css", "|/**/", "gcc", "|"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := open(t, tt.text)
			e.View().setLanguage(syntax.Named(tt.language))
			typeKeys(e, tt.keys)
			if got := marked(e); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
			if typeKeys(e, "9u"); string(e.View().Bytes()) != strings.Replace(tt.text, "|", "", 1) {
				t.Errorf("undo gave %q", e.View().Bytes())
			}
		})
	}
}

func TestNoComments(t *testing.T) {
	tests := []struct{ language, text, want string }{
		{"", "a", "This kind of file has no comments"},
		{"diff", "a", "This kind of file has no comments"},
		{"css", "a\nb: c; /* why */", "Line 2 has a comment in it already"},
		{"css", "/*/", "Line 1 has a comment in it already"},
	}
	for _, tt := range tests {
		e := open(t, "|"+tt.text)
		if tt.language != "" {
			e.View().setLanguage(syntax.Named(tt.language))
		}
		typeKeys(e, "gcG")
		if msg, isError := e.Message(); msg != tt.want || !isError {
			t.Errorf("%s: got message %q, want %q", tt.language, msg, tt.want)
		}
		if got := marked(e); got != "|"+tt.text {
			t.Errorf("%s: the text became %q", tt.language, got)
		}
	}
}
