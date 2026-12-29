package editor

import (
	"fmt"
	"strings"
	"testing"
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
		{"text in a string", "package a\n\nvar a = `\n  b\n  c\n  d`\n\nfunc f() {\n\tg()\n}", false, 4},
		{"text in a comment", "package a\n\n/*\n  b\n  c\n  d */\n\nfunc f() {\n\tg()\n}", false, 4},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := workspace(t)
			write(t, "x.go", tt.text)
			typeKeys(e, ":e x.go<Enter>")
			v := e.View()
			if v.ExpandTab != tt.expand || v.ShiftWidth != tt.shift {
				t.Errorf("got ExpandTab %v, ShiftWidth %d", v.ExpandTab, v.ShiftWidth)
			}
		})
	}
}

func TestSmartIndent(t *testing.T) {
	far := strings.Repeat("a\n", maxLook+1)
	tests := []struct{ name, language, text, keys, want string }{
		{"after an open brace", "go", "if x |{", "A<Enter>y<Esc>", "if x {\n\t|y"},
		{"further in", "go", "\tif x |{", "A<Enter>y<Esc>", "\tif x {\n\t\t|y"},
		{"o", "go", "|if x {", "oy<Esc>", "if x {\n\t|y"},
		{"o with a count", "go", "|if x {", "2oy<Esc>", "if x {\n\ty\n\t|y"},
		{"O above a closing brace", "go", "if x {\n|}", "Oy<Esc>", "if x {\n\t|y\n}"},
		{"O above anything else", "go", "\t|a", "Oy<Esc>", "\t|y\n\ta"},
		{"O above an empty line", "go", "\ta\n|\nb", "Oy<Esc>", "\ta\n|y\n\nb"},
		{"only one step for several", "go", "f(func() |{", "A<Enter>y<Esc>", "f(func() {\n\t|y"},
		{"everything closed", "go", "\tf(a[1]|)", "A<Enter>y<Esc>", "\tf(a[1])\n\t|y"},
		{"closed and opened", "go", "if x {\n\ty\n} else |{", "A<Enter>z<Esc>", "if x {\n\ty\n} else {\n\t|z"},
		{"arguments on several lines", "go", "x := f(a,\n\tb|)", "A<Enter>y<Esc>", "x := f(a,\n\tb)\n|y"},
		{"parameters on several lines", "go", "func f(a int,\n\tb int) |{", "A<Enter>y<Esc>", "func f(a int,\n\tb int) {\n\t|y"},
		{"in the middle of a line", "go", "f(|a)", "i<Enter><Esc>", "f(\n|\ta)"},
		{"between brackets", "go", "\tf{|}", "i<Enter><Esc>", "\tf{\n|\t}"},
		{"before the bracket that closes a block", "go", "f(\n\ta|)", "i<Enter><Esc>", "f(\n\ta\n|)"},
		{"before a bracket that closes nothing", "go", "\ta|)", "i<Enter><Esc>", "\ta\n|\t)"},
		{"nothing but indentation", "go", "{\n\t|", "a<Enter>y<Esc>", "{\n\t\n\t|y"},

		{"a bracket in a string", "go", "\tx := \"{|\"", "A<Enter>y<Esc>", "\tx := \"{\"\n\t|y"},
		{"a bracket in a comment", "go", "x // |{", "A<Enter>y<Esc>", "x // {\n|y"},
		{"a comment after a bracket", "go", "if x { // }|", "A<Enter>y<Esc>", "if x { // }\n\t|y"},
		{"a bracket in a key", "json", "{\n  \"a}\": |{", "A<Enter>1<Esc>", "{\n  \"a}\": {\n    |1"},

		{"closing a block", "go", "|if x {", "oy<Enter>}<Esc>", "if x {\n\ty\n|}"},
		{"closing an empty block", "go", "|if x {", "o}<Esc>", "if x {\n|}"},
		{"closing and going on", "go", "|f(func() {", "oy<Enter>})<Enter>z<Esc>", "f(func() {\n\ty\n})\n|z"},
		{"closing arguments", "go", "\t|f(", "oa,<Enter>)<Esc>", "\tf(\n\t\ta,\n\t|)"},
		{"closing from further out", "go", "\tif x {\n\t\ty\n|\nz", "i}<Esc>", "\tif x {\n\t\ty\n\t|}\nz"},
		{"closing around others", "go", "f(func() {\n\ta(b[1])\n\tc{}\n|\nz", "i}<Esc>", "f(func() {\n\ta(b[1])\n\tc{}\n|}\nz"},
		{"before other text", "go", "if x {\n\t|else", "i} <Esc>", "if x {\n}| else"},
		{"closing before an accent", "go", "f(\n|\u0301", "i)<Esc>", "f(\n|)\u0301"},
		{"closing what isn't open", "go", "\t|a", "o}<Esc>", "\ta\n\t|}"},
		{"closing something else", "go", "|if x {", "o)<Esc>", "if x {\n\t|)"},
		{"closing after text", "go", "|if x {", "oy}<Esc>", "if x {\n\ty|}"},
		{"closing in a string", "go", "{\nx := `{\n\t|`", "i}<Esc>", "{\nx := `{\n\t|}`"},
		{"too far to look", "go", "{\n" + far + "\t|x", "i}<Esc>", "{\n" + far + "\t|}x"},
		{"repeated", "go", "|a", "of {<Enter>b<Enter>}<Esc>.", "a\nf {\n\tb\n}\nf {\n\tb\n|}"},
		{"in a block of columns", "go", "{\n|\ta\n\tb", "<C-v>jI}<Esc>", "{\n|}\ta\n}\tb"},

		{"a case in a shell script", "shell", "f() {\n\ta|)", "A<Enter>b<Esc>", "f() {\n\ta)\n\t|b"},
		{"two spaces", "javascript", "a {\n  b\n}\nc |{", "A<Enter>d<Esc>", "a {\n  b\n}\nc {\n  |d"},
		{"python", "python", "if x|:", "A<Enter>y<Esc>", "if x:\n    |y"},
		{"python, with a comment", "python", "if x:  # why|:", "A<Enter>y<Esc>", "if x:  # why:\n    |y"},
		{"python, a colon in a string", "python", "x = 'a|:'", "A<Enter>y<Esc>", "x = 'a:'\n|y"},
		{"python, a colon in brackets", "python", "x[1|:", "A<Enter>y<Esc>", "x[1:\n    |y"},
		{"python, a colon after brackets from further in", "python", "        if f(a,\n\tb)|:", "A<Enter>y<Esc>", "        if f(a,\n\tb):\n            |y"},
		{"python, a colon elsewhere", "python", "x: in|t", "A<Enter>y<Esc>", "x: int\n|y"},
		{"a colon where that means nothing", "go", "case x|:", "A<Enter>y<Esc>", "case x:\n|y"},
		{"yaml", "yaml", "a|:", "A<Enter>b<Esc>", "a:\n  |b"},
		{"yaml, with a value", "yaml", "a: b|", "A<Enter>c<Esc>", "a: b\n|c"},
		{"yaml, brackets in a list", "yaml", "  - [a,\nb]|:", "A<Enter>c<Esc>", "  - [a,\nb]:\n      |c"},
		{"yaml, in a list", "yaml", "  - a|:", "A<Enter>b<Esc>", "  - a:\n      |b"},

		{"prose", "markdown", "\ta |(", "A<Enter>b)<Esc>", "\ta (\n\tb|)"},
		{"text", "text", "a |{", "A<Enter>}<Esc>", "a {\n|}"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := open(t, tt.text)
			typeKeys(e, ":set ft="+tt.language+"<Enter>")
			before := string(e.View().Bytes())
			typeKeys(e, tt.keys)
			if got := marked(e); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
			if typeKeys(e, strings.Repeat("u", strings.Count(tt.keys, ".")+1)); string(e.View().Bytes()) != before {
				t.Errorf("undo gave %q, want %q", e.View().Bytes(), before)
			}
		})
	}
}

func TestSmartIndentOff(t *testing.T) {
	tests := []struct{ setup, want string }{
		{":set ft=go nosmartindent<Enter>", "\tif x {\n\ty\n\t|}"},
		{"", "\tif x {\n\ty\n\t|}"}, // no language
		{":set ft=go nosi si<Enter>", "\tif x {\n\t\ty\n\t|}"},
	}
	for _, tt := range tests {
		e := open(t, "\t|if x {")
		if typeKeys(e, tt.setup+"oy<Enter>}<Esc>"); marked(e) != tt.want {
			t.Errorf("%s: got %q, want %q", tt.setup, marked(e), tt.want)
		}
	}
}
