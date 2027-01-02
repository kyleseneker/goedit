package editor

import (
	"strings"
	"testing"

	"github.com/kyleseneker/goedit/internal/buffer"
)

func TestReflow(t *testing.T) {
	tests := []struct{ name, language, text, keys, want string }{
		{"a line", "text", "|one two three four", "gqq", "one two\n|three four"},
		{"lines are joined", "text", "|one\ntwo\nthree", "gqG", "one two\n|three"},
		{"it fits already", "text", "|one two\nthree", "gqG", "one two\n|three"},
		{"a count", "text", "|one\ntwo\nthree\nfour", "3gqq", "one two\n|three\nfour"},
		{"a paragraph", "text", "one\n|two\n\nthree\nfour", "gqip", "|one two\n\nthree\nfour"},
		{"with the lines after it", "text", "|one\ntwo\n\nthree\nfour", "gqap", "one two\n|\nthree\nfour"},
		{"Visual mode", "text", "one\n|two\nthree\nfour", "Vjgq", "one\n|two three\nfour"},
		{"again", "text", "|one\ntwo\n\nthree\nfour", "gqipjj.", "one two\n\n|three four"},
		{"several paragraphs", "text", "|one\ntwo\n\nthree\nfour\n\n\nfive\nsix", "gqG", "one two\n\nthree four\n\n\n|five six"},
		{"a long word", "text", "|a abcdefghijklmnop b", "gqq", "a\nabcdefghijklmnop\n|b"},
		{"spaces between words", "text", "|a.  b\tc\n d  ", "gqG", "a.  b\tc\n |d"},
		{"spaces that would push a word out", "text", "|one two   s", "gqq", "|one two s"},
		{"a tab that would", "text", "|one twos\ts", "gqq", "|one twos s"},
		{"spaces at the ends", "text", "|one  \ntwo\t", "gqG", "|one two"},
		{"indented", "text", "|  one\n  two three", "gqG", "  one two\n  |three"},
		{"further in", "text", "|one\n  two\n  six\nten", "gqG", "one\n  two six\n|ten"},
		{"nothing there", "text", "|", "gqq", "|"},
		{"a width of its own", "text", "|a b c", ":set tw=3<Enter>gqq", "a b\n|c"},
		{"wide characters", "text", "|日本 語が 出る", "gqq", "日本 語\n|が 出る"},

		{"and the cursor stays", "text", "one two three f|our", "gww", "one two\nthree f|our"},
		{"in an earlier paragraph", "text", "o|ne two three\n\nfour\nfive", "gwG", "o|ne two\nthree\n\nfour five"},
		{"in a later one", "text", "one two three\n\nfour\nfi|ve", "gwgg", "one two\nthree\n\nfour fi|ve"},
		{"where the lines are joined", "text", "one\n|two\nthree", "gwip", "one |two\nthree"},
		{"between words", "text", "one two| three four", "gwgw", "one tw|o\nthree four"},
		{"before the first", "text", "| one two three", "gww", "| one two\n three"},
		{"in a comment", "go", "// one two six\n// th|ree", "gwip", "// one two\n// six\n// th|ree"},
		{"nothing to do", "text", "one t|wo", "gww", "one t|wo"},

		{"a list", "text", "|- one two three\n- four\n  five", "gqG", "- one two\n  three\n- four\n  |five"},
		{"a numbered list", "text", "|1. one two\n10. three four", "gqG", "1. one two\n10. three\n    |four"},
		{"an item that goes on elsewhere", "text", "|- one\n    two\n    three", "gqG", "- one two\n    |three"},
		{"an item that goes on all over", "text", "|- one\n   a\n b\n    c", "gqG", "- one a b\n   |c"},
		{"an item without text", "text", "|-\n- a\n-\n  b", "gqG", "-\n- a\n-\n  |b"},
		{"after a list", "text", "|- one\n- two\nthree\nfour", "gqG", "- one\n- two\n|three four"},
		{"quotes", "text", "|> one\n> two three\n>> four\n>> five", "gqG", "> one two\n> three\n>> four\n|>> five"},
		{"headings", "text", "|# one two three\nfour\nfive", "gqG", "# one two three\n|four five"},
		{"tables", "text", "|| a | b | c |\n| d | e | f |", "gqG", "| a | b | c |\n|| d | e | f |"},
		{"code between marks", "text", "|```\na\nb\n\n```\nc\nd", "gqG", "```\na\nb\n\n```\n|c d"},
		{"from inside such code", "text", "```\na\n|b\nc\n```\nd\ne", "gqG", "```\na\nb\nc\n```\n|d e"},
		{"other marks inside", "text", "|~~~\n```\na\nb\n~~~\nc\nd", "gqG", "~~~\n```\na\nb\n~~~\n|c d"},
		{"no new items", "text", "|one two x - y", "gqq", "one two\n|x - y"},
		{"no new items at the start", "text", "|a - b - c - d - e", "gqq", "a - b -\n|c - d - e"},
		{"no new headings", "text", "|one two x # y", "gqq", "one two\n|x # y"},
		{"no new quotes", "text", "|one two x > y", "gqq", "one two\n|x > y"},
		{"the first line stays text", "text", "|<b a> abcdefg abc", "gqq", "<b a> abcdefg\n|abc"},

		{"indented code", "markdown", "|one\ntwo\n\n    a\n    b\n\none\ntwo", "gqG", "one two\n\n    a\n    b\n\n|one two"},
		{"an item's second paragraph", "markdown", "|- one\n\n  two\n  six\n\n      a\n      b", "gqG", "- one\n\n  two six\n\n      a\n      |b"},
		{"items in items", "markdown", "|- one\n    - two\n      six", "gqG", "- one\n    - two\n      |six"},
		{"items in code", "markdown", "|a\n\n    - one\n    two", "gqG", "a\n\n    - one\n    |two"},
		{"lines that end on purpose", "markdown", "|one  \ntwo\nsix\\\nten", "gqG", "one  \ntwo six\\\n|ten"},
		{"an item without indentation", "markdown", "|- one\ntwo\nsix\n- ten", "gqG", "- one two\n  six\n|- ten"},
		{"an empty item", "markdown", "|-\ntwo\nsix", "gqG", "-\n|two six"},
		{"a number at the end of a sentence", "text", "|in\n10. a\nb\n1. a\n2. b", "gqG", "in 10. a b\n1. a\n|2. b"},
		{"numbers after an item's second paragraph", "markdown", "|1. a\n\n   b\n2. c\n3. d", "gqG", "1. a\n\n   b\n2. c\n|3. d"},
		{"HTML", "markdown", "|<p a=\"b\">\n  <a>\n  </a> c\n</p>\n\n<B\n  a />\n\n<b>a</b>\nd e", "gqG", "<p a=\"b\">\n  <a>\n  </a> c\n</p>\n\n<B\n  a />\n\n<b>a</b> d\n|e"},
		{"no new HTML", "markdown", "|one two x <p> <!--", "gqq", "one two\n|x <p> <!--"},
		{"HTML over blank lines", "markdown", "|<!-- a\n\nb\nc -->\n<!-- a -->\n<pre>\na\n\nb\nc\n</pre>\na\nb", "gqG", "<!-- a\n\nb\nc -->\n<!-- a -->\n<pre>\na\n\nb\nc\n</pre>\n|a b"},
		{"ragged text", "markdown", "|one\n   two\n six\n\nten", "gqG", "one two\n   six\n\n|ten"},
		{"a longer one", "markdown", "|one two three  \nten", "gqG", "one two\nthree  \n|ten"},
		{"settings at the top", "markdown", "|---\na: b\nc: d\n\ne: f\n---\none\ntwo", "gqG", "---\na: b\nc: d\n\ne: f\n---\n|one two"},

		{"a commit", "commit", "|one\ntwo\n# a\n# b", "gqG", "one two\n# a\n|# b"},

		{"no lines that Git leaves out", "commit", "|one two #12", "gqq", "one\n|two #12"},

		{"comments", "go", "|\t// one two\n\t// three", "gqG", "\t// one\n\t// two\n\t|// three"},
		{"code isn't touched", "go", "|// one\n// two\na(b, c, d, e, f)\n// one\n// two", "gqG", "// one two\na(b, c, d, e, f)\n|// one two"},
		{"comments beside code", "go", "|a // one\n// two\n// six", "gqG", "a // one\n|// two six"},
		{"empty comment lines", "go", "|// one\n// two\n//\n// ten\n// six", "gqG", "// one two\n//\n|// ten six"},
		{"without a space", "go", "|//one\n//two three", "gqG", "//one two\n|//three"},
		{"the mark stays the same", "go", "|//one two /six", "gqq", "//one\n|//two /six"},
		{"for programs", "go", "|// one\n//go:build a\n// two", "gqG", "// one\n//go:build a\n|// two"},
		{"kinds of comments", "rust", "|/// one\n/// two\n// ten\n// six", "gqG", "/// one\n/// two\n|// ten six"},
		{"code in comments", "go", "|// one:\n//   a\n//   b\n//\tc\n//\td\n// ten", "gqG", "// one:\n//   a\n//   b\n//\tc\n//\td\n|// ten"},
		{"lists in comments", "go", "|//  - one two\n//  - six", "gqG", "//  - one\n//    two\n|//  - six"},
		{"code marked in comments", "rust", "/// ```\n|/// a\n/// b\n/// ```", "gqG", "/// ```\n/// a\n/// b\n|/// ```"},
		{"tags", "javascript", "|/**\n * @a one two\n * @b two\n * six\n */", "gqG", "/**\n * @a one\n * two\n * @b two\n * six\n |*/"},
		{"a tag's text goes further in", "java", "|/*\n * @a b\n *  c d\n */", "gqG", "/*\n * @a b c\n *  d\n |*/"},
		{"examples", "javascript", "|/**\n * @example\n * a()\n * b()\n * @b c\n * d\n */", "gqG", "/**\n * @example\n * a()\n * b()\n * @b c d\n |*/"},
		{"code in an item", "go", "|// - one\n//   a\n//     b\n//     c", "gqG", "// - one a\n//     b\n|//     c"},
		{"without stars", "c", "|/*\n one\n two\n\n six\n*/", "gqG", "/*\n one two\n\n six\n|*/"},
		{"in CSS", "css", "|/*\n one\n two\n*/\na {}", "gqG", "/*\n one two\n*/\n|a {}"},
		{"docstrings", "python", "|def f():\n  \"\"\"One.\n\n  two\n  six\n\n  Args:\n    a: b c d\n    e (f): g\n  >>> 1\n  1\n  \"\"\"", "gqG",
			"def f():\n  \"\"\"One.\n\n  two six\n\n  Args:\n    a: b c\n        d\n    e (f):\n        g\n  >>> 1\n  1\n  |\"\"\""},
		{"fields with dashes", "python", "|\"\"\"\na -- b\n*c -- d\n\"\"\"", "gqG", "\"\"\"\na -- b\n*c -- d\n|\"\"\""},
		{"strings that aren't docstrings", "python", "|# a\n# b\na = \"\"\"\n\none\ntwo\n\"\"\"\nb(\n\n\"\"\"\none\ntwo\n\"\"\")\n# a\n# b", "gqG",
			"# a b\na = \"\"\"\n\none\ntwo\n\"\"\"\nb(\n\n\"\"\"\none\ntwo\n\"\"\")\n|# a b"},
		{"docstrings after something", "python", "|a = 1\n\nr\"\"\"\none\ntwo\n\"\"\"", "gqG", "a = 1\n\nr\"\"\"\none two\n|\"\"\""},
		{"other strings", "go", "|a(`\none\ntwo`)\n// a\n// b", "gqG", "a(`\none\ntwo`)\n|// a b"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := inLanguage(t, tt.language, tt.text)
			before := string(e.View().Bytes())
			typeKeys(e, ":set tw=10<Enter>"+tt.keys)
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

func TestReflowRefuses(t *testing.T) {
	const refused = "gq fills text and comments, not code"
	tests := []struct{ language, text, want string }{
		{"go", "|a b c d e f g h", refused},
		{"go", "|a // b c d e f g h", refused},
		{"go", "|", ""},
		{"go", "|// a", ""},
		{"html", "|<p>\na", refused},
		{"diff", "|+a b", refused},
		{"json", "|/* a", refused},
	}
	for _, tt := range tests {
		e := inLanguage(t, tt.language, tt.text)
		typeKeys(e, ":set tw=10<Enter>gqG")
		if got, isError := e.Message(); got != tt.want || isError != (tt.want != "") || marked(e) != tt.text {
			t.Errorf("%s in %s: said %q, %v and left %q", tt.text, tt.language, got, isError, marked(e))
		}
	}
}

func TestReflowWidth(t *testing.T) {
	tests := []struct {
		language, set string
		want          int
	}{
		{"text", "", 80},
		{"text", ":set tw=100<Enter>", 100},
		{"commit", "", 72},
		{"commit", ":set tw=100<Enter>", 72},
		{"commit", ":set tw=50<Enter>", 50},
	}
	for _, tt := range tests {
		e := inLanguage(t, tt.language, "|"+strings.Repeat("a ", 200))
		typeKeys(e, tt.set+"gggqq")
		if got := (len(e.View().Line(0)) + 1) / 2 * 2; got != tt.want {
			t.Errorf("%s with %q: %d wide, want %d", tt.language, tt.set, got, tt.want)
		}
	}
}

func TestWordsOf(t *testing.T) {
	tests := []struct{ text, want string }{ // "/" is where a line may end
		{"", ""},
		{"a b", "a/b"},
		{"a  b", "a/b"},
		{"日本語", "日/本/語"},
		{"「日本」。", "「日/本」。"},
		{"Goで書く", "Goで/書/く"},
		{"ちょっと", "ちょっ/と"},
		{"한국 말", "한국/말"},
		{"日́本", "日́/本"},
		{"日`日本`日", "日`日本`日"},
		{"`日本`日本 日", "`日本`日/本 日"},
		{"日 本", "日 本"},
		{"日  a 本", "日/a/本"},
	}
	for _, tt := range tests {
		var got []string
		for _, w := range wordsOf(tt.text) {
			got = append(got, w.text)
		}
		if s := strings.Join(got, "/"); s != tt.want {
			t.Errorf("%q: got %s, want %s", tt.text, s, tt.want)
		}
	}
}

// Whatever is there, "gq" only changes the space between the words, and there
// is nothing left to do the second time.
func FuzzReflow(f *testing.F) {
	for _, s := range []string{"one two - three\n\n- a\n  b", "// a\n//  b `\n/* c\n * d */", "> a\n>> b  \n```", "日本\n語。 a", "# a: b\n\"\"\"\n x: y\n@a 1. b"} {
		f.Add(s, uint8(9))
	}
	letters := func(v *View) string {
		var all strings.Builder
		for n := range v.Len() {
			p, _ := v.passageAt(n)
			all.WriteString(strings.Join(strings.Fields(p.body), ""))
		}
		return all.String()
	}
	f.Fuzz(func(t *testing.T, s string, width uint8) {
		if len(s) > 1000 {
			t.Skip()
		}
		for _, language := range []string{"text", "markdown", "go", "python", "javascript"} {
			e := New(DefaultSettings(), nil)
			e.TextWidth = 1 + int(width)
			v := e.View()
			v.Replace(buffer.Pos{}, buffer.Pos{}, s)
			typeKeys(e, ":set ft="+language+"<Enter>")
			before := letters(v)
			typeKeys(e, "gggqG")
			if after := letters(v); after != before {
				t.Fatalf("%s: %q turned into %q", language, before, after)
			}
			once := string(v.Bytes())
			typeKeys(e, "gggqG")
			if twice := string(v.Bytes()); twice != once {
				t.Fatalf("%s: %q, first\n%q\nthen\n%q", language, s, once, twice)
			}
		}
	})
}
