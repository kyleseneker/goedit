package editor

import (
	"maps"
	"math/rand"
	"slices"
	"strings"
	"testing"

	"github.com/kyleseneker/goedit/internal/buffer"
)

// inLanguage opens some code, which "=" is to know the language of.
func inLanguage(t *testing.T, lang, code string) *Editor {
	t.Helper()
	e := open(t, code)
	typeKeys(e, ":set ft="+lang+"<Enter>")
	return e
}

func TestReindent(t *testing.T) {
	const text = "func f() {\nif a {\nb()\n|c()\n}\n}"
	tests := []struct{ name, lang, text, keys, want string }{
		{"a line", "go", text, "==", "func f() {\nif a {\nb()\n|c()\n}\n}"},
		{"a line goes by the ones above", "go", "func f() {\n\tif a {\n|b()\n}\n}", "==", "func f() {\n\tif a {\n\t\t|b()\n}\n}"},
		{"some lines", "go", "|func f() {\nif a {\nb()\n}\n}", "=3j", "|func f() {\n\tif a {\n\t\tb()\n\t}\n}"},
		{"a count", "go", "|func f() {\nif a {\nb()\n}\n}", "2==", "|func f() {\n\tif a {\nb()\n}\n}"},
		{"a block", "go", "func f() {\n\tif a {\n|b()\nc()\n}\n}", "=i{", "func f() {\n\tif a {\n\t\t|b()\n\t\tc()\n}\n}"},
		{"everything", "go", text, "gg=G", "|func f() {\n\tif a {\n\t\tb()\n\t\tc()\n\t}\n}"},
		{"Visual mode", "go", "|{\na\nb\n}", "jVj=", "{\n\t|a\n\tb\n}"},
		{"again", "go", "{\n|a\nb\n}", "==j.", "{\n\ta\n\t|b\n}"},
		{"further out", "go", "{\n\t\t\t|a\n}", "==", "{\n\t|a\n}"},
		{"spaces in a blank line", "go", "{\n|\n\t \na\n}", "=G", "{\n|\n\n\ta\n}"},
		{"the file's own width", "go", "{\n  a {\n|b\n  }\n}", "==", "{\n  a {\n    |b\n  }\n}"},
		{"the end of something before", "go", "\t\tb\n\t}\n|c\n}", "=G", "\t\tb\n\t}\n\t|c\n}"},
		{"nothing there", "go", "|", "==", "|"},
		{"the lines above are taken as they are", "go", "{\n\t\ta\n|b\n}", "==", "{\n\t\ta\n\t\t|b\n}"},
		{"a closing bracket too many", "go", "a\n}\n}\n|  b", "==", "a\n}\n}\n|b"},
		{"a comment at the end", "go", "{\n|// a", "==", "{\n\t|// a"},
		{"only a closing bracket", "go", "\t|}", "==", "|}"},
		{"comments go by what is below", "go", "{\n|// a\nb\n// c\n}", "=G", "{\n\t|// a\n\tb\n\t// c\n}"},
		{"comments over several lines", "go", "{\n|/* a\n * b\n   c */\nd\n}", "=G", "{\n\t|/* a\n\t * b\n\t   c */\n\td\n}"},
		{"code after such a comment", "go", "{\n|/* a\n*/ b {\nc\n}\n}", "=G", "{\n\t|/* a\n\t*/ b {\n\t\tc\n\t}\n}"},
		{"comments below one beside code", "go", "{\n|a  // b\n\t// c\n\t// d\ne\n}", "=G", "{\n\t|a  // b\n\t// c\n\t// d\n\te\n}"},
		{"a comment at the very top", "go", "|  // a\nb", "=G", "|// a\nb"},
		{"strings stay", "go", "{\n|a(`\n  b\n    c`)\nd\n}", "=G", "{\n\t|a(`\n  b\n    c`)\n\td\n}"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := inLanguage(t, tt.lang, tt.text)
			before := string(e.View().Bytes())
			typeKeys(e, tt.keys)
			if got := marked(e); got != tt.want {
				t.Errorf("%s on\n%s\ngave\n%s\nwant\n%s", tt.keys, tt.text, got, tt.want)
			}
			typeKeys(e, "<Esc>999u")
			if got := string(e.View().Bytes()); got != before {
				t.Errorf("undoing gave %q, want %q", got, before)
			}
		})
	}
}

func TestReindentMessages(t *testing.T) {
	const unknown = "= only knows languages that put brackets around blocks (Space = has the language server format the file)"
	tests := []struct {
		lang, keys, want string
		isError          bool
	}{
		{"go", "gg=G", "4 lines indented", false},
		{"go", "==", "", false},
		{"python", "==", unknown, true},
		{"text", "gg=G", unknown, true},
	}
	for _, tt := range tests {
		e := inLanguage(t, "go", "|{\na\nb\n}")
		typeKeys(e, ":set ft="+tt.lang+"<Enter>"+tt.keys)
		if got, isError := e.Message(); got != tt.want || isError != tt.isError {
			t.Errorf("%s in %s: said %q, %v", tt.keys, tt.lang, got, isError)
		}
	}
}

// Only so many lines before are read, which has to be fine without the start
// of what they are in.
func TestReindentFarDown(t *testing.T) {
	e := inLanguage(t, "go", "func f() {\n"+strings.Repeat("\ta\n", maxLook+5)+"b {\nc\n}\n}")
	typeKeys(e, "Gkkk=G")
	if got := string(e.View().Bytes()); !strings.HasSuffix(got, "\ta\n\tb {\n\t\tc\n\t}\n}") {
		t.Errorf("ends in %q", got[len(got)-30:])
	}
}

// What "=" remembers mustn't make a difference to what it does, whatever has changed
// since.
func TestReindentAgain(t *testing.T) {
	lines := map[string][]string{
		"go":         {"switch a {", "case b:", "default:", "x := []int{", "1,", "})", "// c", "return a,", "`", "", "if a {", "}", "a(", ")"},
		"c":          {"#if a", "#else", "#endif", "namespace a {", "switch (a) {", "case 1:", "if (a)", "else", "{", "}", "/* a", "*/", "#define a \\", "a = b +", "a;", "", "x:"},
		"javascript": {"return (", "<A>", "</A>", ")", "const a = b", "? c", ": d", "}", "if (a) {", "`", "a.b()", ".c()", "// d", "", "switch (a) {", "case 1:", "let a =", "b,"},
	}
	for lang, lines := range lines {
		t.Run(lang, func(t *testing.T) {
			r := rand.New(rand.NewSource(1))
			line := func() string { return strings.Repeat(" ", r.Intn(9)) + lines[r.Intn(len(lines))] }
			for range 60 {
				var text []string
				for range 5 + r.Intn(60) {
					text = append(text, line())
				}
				e := inLanguage(t, lang, strings.Join(text, "\n"))
				for range 40 {
					n := 1 + r.Intn(e.View().Len())
					switch r.Intn(8) {
					case 0:
						e.Execute(itoa(n) + "d")
					case 1:
						typeKeys(e, itoa(n)+"GO"+line()+"<Esc>")
					case 2:
						typeKeys(e, itoa(n)+"GA x<Esc>")
					case 3:
						typeKeys(e, "u")
					case 4:
						e.Execute("set sw=" + itoa(1+r.Intn(8)) + " ts=" + itoa(1+r.Intn(8)))
					}
					v, keys := e.View(), itoa(1+r.Intn(e.View().Len()))+"G"+itoa(1+r.Intn(3))+"=="
					before := strings.Join(v.Lines(), "\n") + "\n" // also if the last line is empty
					fresh := inLanguage(t, lang, before)
					fresh.View().TabWidth, fresh.View().ShiftWidth, fresh.View().ExpandTab = v.TabWidth, v.ShiftWidth, v.ExpandTab
					typeKeys(e, keys)
					typeKeys(fresh, keys)
					if got, want := strings.Join(v.Lines(), "\n"), strings.Join(fresh.View().Lines(), "\n"); got != want {
						t.Fatalf("%s on\n%s\ngave\n%s\nwant\n%s", keys, before, got, want)
					}
				}
			}
		})
	}
}

// These are rare enough for TestReindentAgain to miss them.
func TestReindentAfter(t *testing.T) {
	above := "{\n" + strings.Repeat("\ta\n", 8) // so that the next line is the last before one that "=" remembers
	tests := []struct{ name, text, keys, want string }{
		{"a blank line changed", above + "\n|b\nc\n}", "j==kkA<Tab>if a {<Esc>j==", above + "\tif a {\n\t\t|b\nc\n}"},
		{"tabs got wider", above + "\ta\n|b\nc\n}", "j==k:set ts=8<Enter>==", above + "\ta\n\t|b\nc\n}"},
		{"another language", above + "\t#if {\n|b\nc\n}", "j==k:set ft=c<Enter>==", above + "\t#if {\n\t|b\nc\n}"},
		{"another #if was read since", above + "#if a\n\tb;\n#else\n|c;\n#endif\n\td {\n#if e\nf;\n#endif\n}\n}", ":set ft=c<Enter>4j==4k==",
			above + "#if a\n\tb;\n#else\n\t|c;\n#endif\n\td {\n#if e\n\t\tf;\n#endif\n}\n}"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := inLanguage(t, "go", tt.text)
			typeKeys(e, tt.keys)
			if got := marked(e); got != tt.want {
				t.Errorf("got\n%s\nwant\n%s", got, tt.want)
			}
		})
	}
}

// Only what depends on a line may be forgotten when that changes, or else doing many
// lines one by one takes very long.
func TestReindentRemembers(t *testing.T) {
	e := inLanguage(t, "go", "{\n"+strings.Repeat("\ta\n", 5*maxLook)+"}")
	known := func() (from, to int) {
		all := e.View().known.all
		return all[0].line, all[len(all)-1].line
	}
	tests := []struct {
		name, keys string
		from, to   int
	}{
		{"one line", "5501G==", 3000, 5490},
		{"further up", "5406G==", 3000, 5490},
		{"further down", "5701G==", 3000, 5690},
		{"after a change", "5601GA x<Esc>", 3000, 5600},
		{"and again", "5651G==", 3000, 5640},
		{"where it begins elsewhere", "6001G==", 4000, 5990},
		{"with another width", ":set sw=2<Enter>6001G3==", 4000, 5990},
		{"near the top", "101G==", 0, 90},
	}
	for _, tt := range tests {
		typeKeys(e, tt.keys)
		if from, to := known(); from != tt.from || to != tt.to {
			t.Errorf("%s: knows lines %d to %d, want %d to %d", tt.name, from, to, tt.from, tt.to)
		}
	}
}

// JSX isn't laid out, but moves along with what it is in.
func TestReindentJSX(t *testing.T) {
	e := inLanguage(t, "javascript", "if (a) {\n|return (\n<A>\n  <B c={d(\n    e)} />\n</A>\n)\n}")
	typeKeys(e, "gg=G")
	want := "|if (a) {\n  return (\n    <A>\n      <B c={d(\n        e)} />\n    </A>\n  )\n}"
	if got := marked(e); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

// Whatever the code is, only the space in front of it changes.
func FuzzReindent(f *testing.F) {
	for _, code := range []string{"func f() {\na(`\n b`)\n}", "if (a)\n{\n}\nelse b(<c>\n</c>)", "}\n)\n#if a\n/* {\n*/ x <\n>", "case a:\n? b\n: c,\n\\"} {
		f.Add(code)
	}
	langs := slices.Sorted(maps.Keys(styles))
	f.Fuzz(func(t *testing.T, code string) {
		if len(code) > 2000 {
			t.Skip()
		}
		for _, lang := range langs {
			e := New(DefaultSettings(), nil)
			e.View().Replace(buffer.Pos{}, buffer.Pos{}, code)
			typeKeys(e, ":set ft="+lang+"<Enter>")
			v := e.View()
			before := trimmed(v)
			typeKeys(e, "gg=G")
			if after := trimmed(v); !slices.Equal(before, after) {
				t.Errorf("%s: %q turned into %q", lang, before, after)
			}
		}
	})
}

// trimmed returns the lines without the space in front of them.
func trimmed(v *View) []string {
	var lines []string
	for n := range v.Len() {
		lines = append(lines, strings.TrimLeft(v.Line(n), " \t"))
	}
	return lines
}
