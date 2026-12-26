package syntax

import (
	"strings"
	"testing"
)

// paint shows spans as one letter for each byte of the line, so that expected
// colors can be written underneath the text they belong to.
func paint(line string, spans []Span) string {
	const letters = ".csnktCfKh+-"
	out := []byte(strings.Repeat(".", len(line)))
	for _, sp := range spans {
		for i := sp.Start; i < sp.End; i++ {
			out[i] = letters[sp.Kind]
		}
	}
	return string(out)
}

// colorTest gives lines of text alternating with their expected colors:
//
//	. plain     c comment   s string   n number  k keyword  t type
//	C constant  f function  K key      h heading + added    - removed
type colorTest struct {
	name, lang string
	lines      []string
}

func runColors(t *testing.T, tests []colorTest) {
	t.Helper()
	for _, tt := range tests {
		t.Run(tt.lang+" "+tt.name, func(t *testing.T) {
			l, st := Named(tt.lang), State{}
			if l == nil {
				t.Fatalf("no language called %q", tt.lang)
			}
			for i := 0; i < len(tt.lines); i += 2 {
				var spans []Span
				spans, st = l.Line(tt.lines[i], st)
				if got := paint(tt.lines[i], spans); got != tt.lines[i+1] {
					t.Errorf("\n text %s\n  got %s\n want %s", tt.lines[i], got, tt.lines[i+1])
				}
			}
			if st != (State{}) {
				t.Errorf("left in state %+v", st)
			}
		})
	}
}

func TestLine(t *testing.T) {
	runColors(t, []colorTest{
		{"function", "go", []string{
			`func add(a int) error { return nil }`,
			`kkkk.fff...ttt..ttttt...kkkkkk.CCC..`,
		}},
		{"strings and comments", "go", []string{
			`x := "a\"b" + 'c' // "d"`,
			`.....ssssss...sss.cccccc`,
		}},
		{"block comment over lines", "go", []string{
			`a /* one`, `..cccccc`,
			``, ``,
			`two */ if`, `cccccc.kk`,
		}},
		{"raw string over lines", "go", []string{
			"s = `a\\", "....sss",
			"if` + 1", "sss...n",
		}},
		{"unclosed string stops at the line end", "go", []string{
			`x = "abc`, `....ssss`,
			`if`, `kk`,
		}},
		{"numbers", "go", []string{
			`0x1F 1_000 1.5e-3 0xe+1 x2 -1`,
			`nnnn.nnnnn.nnnnnn.nnn.n.....n`,
		}},
		{"fields aren't keywords", "go", []string{
			`x.type.len(y.int)`,
			`.......fff.......`,
		}},
		{"accents in names", "go", []string{
			`été := "é"`,
			`.........ssss`,
		}},
		{"directive", "c", []string{
			`#include <a.h>`, `kkkkkkkk......`,
			`  # define X 1`, `..kkkkkkkk...n`,
			`   `, `...`,
			`a # b`, `.....`,
		}},
		{"continued string", "c", []string{
			`"a\`, `sss`,
			`b" 1`, `ss.n`,
		}},
		{"nested comments", "rust", []string{
			`/* a /* b */ c`, `cccccccccccccc`,
			`*/ let`, `cc.kkk`,
		}},
		{"raw strings", "rust", []string{
			`r"\" br##"a"#b`, `ssss.sssssssss`,
			`"## for r#x`, `sss.kkk....`,
		}},
		{"lifetimes aren't strings", "rust", []string{
			`&'a str 'x' '\n' '`,
			`....ttt.sss.ssss..`,
		}},
		{"regular expression", "javascript", []string{
			`x = /a[/"]\/b/g + y / 2 / z`,
			`....sssssssssss.......n....`,
		}},
		{"slash that starts nothing", "javascript", []string{`(/ab`, `....`}},
		{"template in a template", "javascript", []string{
			"`${a ? `b` : {c: '`'}}` + 1", `sssssssssssssssssssssss...n`,
			"`${a ? `\\``}` x", `sssssssssssss..`,
			"`${`${'\\''}`}` 1", `ssssssssssssss.n`,
			"`${/\\}/}` 1", `sssssssss.n`,
			"`${a", `ssss`, // the rest is on the next line
			"}` 1", `ss.n`,
			"`${`${a", `ssss...`,
		}},
		{"tags that end after code", "javascript", []string{
			"<A b={c} />} / 1", `...............n`,
		}},
		{"template over lines", "javascript", []string{
			"$x = `a", ".....ss",
			"${b}` ", "sssss.",
		}},
		{"decorator and docstring", "python", []string{
			`@cached`, `CCCCCCC`,
			`"""One`, `ssssss`,
			`if""" # x`, `sssss.ccc`,
		}},
		{"variables", "shell", []string{
			`if echo "$#" $HOME # c`,
			`kk.tttt.ssss.CCCCC.ccc`,
		}},
		{"a comment needs a space before it", "shell", []string{
			`x=a#b;# c`,
			`......ccc`,
		}},
		{"long comment", "lua", []string{
			`--[[ a`, `cccccc`,
			`]] -- b`, `cc.cccc`,
		}},
		{"any case", "sql", []string{
			`SELECT Max(a) from t`,
			`kkkkkk.fff....kkkk..`,
		}},
		{"keys", "json", []string{
			`{"a": "b", "c" : [1, true]}`,
			`.KKK..sss..KKK....n..CCCC..`,
		}},
		{"keys", "yaml", []string{
			`a-key: x # c`, `KKKKK....ccc`,
			`u: http://x/#y`, `K.............`,
		}},
		{"keys", "toml", []string{`a.b = "c"`, `KKK...sss`}},
		{"properties", "css", []string{
			`a { margin-top: 2px; }`,
			`....KKKKKKKKKK..nnn...`,
		}},
		{"instructions", "dockerfile", []string{
			`RUN echo "$X" # c`,
			`kkk......ssss.ccc`,
		}},
		{"NUL isn't a letter", "go", []string{"\x00if", ".kk"}},
		{"enormous line", "go", []string{
			`/*`, `cc`,
			strings.Repeat("*/", maxLine), strings.Repeat("..", maxLine),
			`*/ if`, `cc.kk`,
		}},
		{"nothing", "text", []string{`"a" 1 // b`, `..........`}},
		{"at sign", "java", []string{`@Test void a()`, `CCCCC.tttt.f..`}},
	})
}

// Each of these would have the rest of the line searched for an end.
func TestLineOfBeginnings(t *testing.T) {
	for _, start := range []string{"`${", "(/[", "`${`", "${"} {
		line := strings.Repeat(start, maxLine/len(start))
		s := scanner{l: Named("javascript"), line: line}
		if s.run(); s.misses > maxMisses {
			t.Errorf("%s: searched %d times", start, s.misses)
		}
	}
}

func TestBlocks(t *testing.T) {
	tests := []struct {
		language         string
		brackets, colons bool
	}{{"go", true, false}, {"python", true, true}, {"yaml", true, true}, {"markdown", false, false}, {"text", false, false}}
	for _, tt := range tests {
		if brackets, colons := Named(tt.language).Blocks(); brackets != tt.brackets || colons != tt.colons {
			t.Errorf("%s: got %v, %v", tt.language, brackets, colons)
		}
	}
}
