package lsp

import (
	"strings"
	"testing"
)

func TestParseSnippet(t *testing.T) {
	tests := []struct{ name, snippet, want string }{
		{"plain", "red", "red|"},
		{"nothing", "", "|"},
		{"end", "color: $0;", "color: |;"},
		{"place", `href="$1"`, `href="|"`},
		{"in braces", `href="${1}"`, `href="|"`},
		{"first before last", "f($2, $1)$0", "f(, |)"},
		{"place before the end", "$0<$1>", "<|>"},
		{"an example", `"private": ${1:false}`, `"private": false|`},
		{"empty example", "a${1:}b", "a|b"},
		{"several examples", "rgb(${1:red}, ${2:green}, ${3:blue})", "rgb(|, , )"},
		{"the same place twice", "${1:i} = $1", "i| = "},
		{"example within another", "${1:a ${2:b}}c", "|c"},
		{"choice", "${1|yes,no|}!", "yes|!"},
		{"choice of one", "${1|yes|}", "yes|"},
		{"change", "${1/a}b/c/}!", "|b/c/}!"},
		{"variable", "$TM_FILENAME.go$0", ".go|"},
		{"variable with a default", "${NAME:x}$0y", "x|y"},
		{"escapes", `"\$schema\\": $1\}`, `"$schema\": |}`},
		{"other backslashes", `\d$1\`, `\d|\`},
		{"dollars", "$ $! ${ $", "$ $! ${ $|"},
		{"two digits", "$10 $2", " |"},
		{"digits then letters", "$1a", "|a"},
		{"unfinished", "a${1:b", "ab|"},
		{"huge number", "${99999999999999999999}a$5", "a|"},
		{"other text", "é}${1:ü}", "é}ü|"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before, after := ParseSnippet(tt.snippet)
			if got := before + "|" + after; got != tt.want {
				t.Errorf("%q gives %q, want %q", tt.snippet, got, tt.want)
			}
		})
	}
}

// Going as deep as the text says would end goedit, with no way to save anything.
func TestDeepSnippet(t *testing.T) {
	const deep = 1_500_000
	before, after := ParseSnippet(strings.Repeat("${1:", deep) + "x" + strings.Repeat("}", deep))
	if !strings.Contains(before+after, "x") {
		t.Errorf("the text inside is lost: %d bytes are left", len(before)+len(after))
	}
}

func FuzzParseSnippet(f *testing.F) {
	f.Add("rgb(${1:red}, ${2|a,b|})$0")
	f.Fuzz(func(t *testing.T, s string) {
		before, after := ParseSnippet(s)
		if len(before)+len(after) > len(s) {
			t.Errorf("%q became longer: %q, %q", s, before, after)
		}
	})
}
