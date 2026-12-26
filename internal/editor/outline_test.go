package editor

import (
	"strings"
	"testing"
)

func TestOutline(t *testing.T) {
	// Each line has a letter: t for text, l for an item in a list, @ for a tag,
	// a dot for what has to stay, and a dash for a blank line.
	tests := []struct{ name, language, text, want string }{
		{"text", "text", "a\n\n- b\n  c\n# d", "t-lt."},
		{"a fence", "text", "```\na\n\n- b\n```\nc", "..-..t"},
		{"a longer one", "text", "````\n```\na\n````\nb", "....t"},
		{"another kind", "text", "~~~ a\n```\n~~~ b\n~~~~\nc", "....t"},
		{"quotes between fences", "text", "```\n> a\nb\n```\nc", "....t"},
		{"fences in quotes", "text", "> ```\n> a\n> > b\n> ```\n> c", "....t"},
		{"one that ends with its quote", "text", "> ```\n> a\nb", "..t"},
		{"in an item", "text", "- ```\n  a\n  ```\n- b", "...l"},
		{"backquotes in a line", "text", "```a``` b\nc", "tt"},
		{"a table", "text", "a | b\n--|--\nc | d\ne\n\nf", "....-t"},
		{"bars without one", "text", "a | b\nc | d", "tt"},
		{"a bar at the end", "text", "a | b", "t"},
		{"columns", "python", "\"\"\"\n=== ==\na   b\n=== ==\n\nc\n\"\"\"", "....-t."},
		{"the number at the end of a sentence", "text", "a in\n3. b\n\n3. c\nd\n4. e", "tt-ltl"},
		{"a number after a heading", "text", "# a\n2. b", ".l"},

		{"settings", "markdown", "---\na: b\n\nc\n---\nd", "..-..t"},
		{"none", "markdown", "a\n---\nb", "t.t"},
		{"HTML", "markdown", "<div>\na\n\nb\n<div>\nc", "..-t.."},
		{"HTML in a paragraph", "markdown", "a\n<b\nc>", "ttt"},
		{"HTML that ends one", "markdown", "a\n<P>\nb", "t.."},
		{"a comment", "markdown", "<!-- a\n\nb -->\nc\n<!-- a --> b\nc", ".-.t.t"},
		{"text to keep", "markdown", "<pre>a\nb\n\nc</pre>\nd\n<pre>a</pre>\nb", "..-.t.t"},
		{"no quotes in code", "markdown", "a\n\n    > b\n    c", "t-tt"},

		{"comments", "go", "// a\n// b\nc()\n// d", "tt.t"},
		{"one that starts with stars", "c", "/*\n * a\n * b\n */", ".tt."},
		{"one that doesn't", "c", "/*\n a\n * b\n * c\n*/", ".tll."},
		{"examples", "javascript", "/**\n * @example\n * a\n * - b\n * @c d\n * e\n */", "....@t."},
		{"a tag that is no example", "javascript", "/**\n * @see a\n * b\n */", ".@t."},

		{"docstrings", "python", "def a():\n  \"\"\"b\n  c\n\n  d: e\n  \"\"\"", "..t-l."},
		{"at the top", "python", "\n\"\"\"a\nb\n\"\"\"", "-.t."},
		{"after a line that goes on", "python", "a(\n\n'''\nb\n\nc\n''')\n# d", ".-..-..t"},
		{"with something in front", "python", "a = '''\nb\nc\n'''\n'''\nd\n'''", ".....t."},
		{"a session", "python", "\"\"\"\n>>> a\nb\n\nc\n\"\"\"", "...-t."},
		{"code after colons", "python", "\"\"\"\na::\n\n  b\n\n  c\nd\n\"\"\"", ".t-.-.t."},
		{"after a heading", "python", "\"\"\"\nExample:\n  a\nb\n\"\"\"", ".t.t."},
		{"after dots", "python", "\"\"\"\n.. note::\n\n  a\n\nb\n\"\"\"", "..-.-t."},
	}
	letters := map[passageKind]string{ordinaryText: "t", noText: "-", listText: "l", tagText: "@", ownText: "."}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := inLanguage(t, tt.language, "|"+tt.text).View()
			for from := range v.Len() {
				var got strings.Builder
				l, n := v.outlineBefore(from)
				got.WriteString(tt.want[:n])
				for ; n < v.Len(); n++ {
					_, _, kind := l.next(v.File, n)
					got.WriteString(letters[kind])
				}
				if got.String() != tt.want {
					t.Errorf("from line %d: got %s, want %s", from, got.String(), tt.want)
				}
			}
		})
	}
}
