package help

import (
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

func TestLoad(t *testing.T) {
	docs := os.DirFS("../../docs")
	pages, err := Load(docs)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range pages {
		if p.Title == "" || len(p.Topics) == 0 {
			t.Errorf("page %q has %d topics", p.Title, len(p.Topics))
		}
		for _, o := range p.Topics {
			if o.Line >= len(p.Lines) || p.Lines[o.Line] == "" {
				t.Errorf("%s: there is nothing at line %d for %q", p.Title, o.Line, o.Text)
			}
		}
		for n, line := range p.Lines {
			for _, bad := range []string{"](", "<br>", "code>", "&#", "|--", "\r"} {
				if strings.Contains(line, bad) {
					t.Errorf("%s:%d: %q is left in %q", p.Title, n, bad, line)
				}
			}
		}
	}

	// Every page is there, other than the ones that aren't about using goedit.
	all, err := fs.Glob(docs, "*.md")
	if err != nil {
		t.Fatal(err)
	}
	others := []string{"index", "architecture", "speed"}
	for _, name := range all {
		if name = strings.TrimSuffix(name, ".md"); !slices.Contains(names, name) && !slices.Contains(others, name) {
			t.Errorf("%s.md is missing", name)
		}
	}

	some := fstest.MapFS{}
	for _, name := range names[1:] {
		some[name+".md"] = &fstest.MapFile{Data: []byte("# x\r\n\r\none\r\ntwo\r\n")}
	}
	if _, err := Load(some); err == nil {
		t.Error("no error for a page that isn't there")
	}
	some[names[0]+".md"] = some[names[1]+".md"]
	if all, err := Load(some); err != nil || !slices.Equal(all[0].Lines, []string{"# x", "", "one two"}) {
		t.Errorf("got %+v, %v", all, err)
	}
}

func TestParse(t *testing.T) {
	const line = "─"
	tests := []struct{ name, in, want, topics string }{ // topics are "line: text"
		{"paragraphs", "one\ntwo\n\n\nthree", "one two\n\nthree", ""},
		{"list", "- one\n  two\n- three\n1. four\n10. five", "- one two\n- three\n1. four\n10. five", ""},
		{"list after text", "one\n- two\n\nthree", "one\n- two\n\nthree", ""},
		{"links", "a [b](c.md#d) e [f](g)", "a b e f", ""},
		{"code for a browser", "<code>a&#124;b</code> &amp;", "`a|b` &", ""},
		{"sections", "# One\n\n## Two\n### Three\nx\n# Four", "# One\n\n## Two\n### Three\nx\n# Four", "2: Two  (One)\n3: Three  (One)\n5: Four  (One)"},
		{"code", "a\n```sh\n# b\n\n\nc\n```\nd", "a\n```sh\n# b\n\n\nc\n```\nd", ""},
		{"code that doesn't end", "```\na", "```\na\n```", ""},
		{"diagram", "a\n\n```mermaid\nb\n```\n\nc", "a\n\nc", ""},
		{"picture", "a\n\n![b](c.png)\n\nd", "a\n\nd", ""},
		{"table", "# T\n\n## Keys\n\n| Key | Does |\n|---|---|\n| `a` | One |\n| `bb` `c` | [Two](x) |\nx",
			"# T\n\n## Keys\n\nKey       Does\n" + strings.Repeat(line, 8) + "  " + strings.Repeat(line, 4) + "\n`a`       One\n`bb` `c`  Two\nx",
			"2: Keys  (T)\n6: a  One  (Keys)\n7: bb c  Two  (Keys)"},
		{"wide table", "| A | B |\n|---|---|\n| 世 | " + strings.Repeat("b", 50) + " |\n| c | d |",
			"A   B\n" + strings.Repeat(line, 2) + "  " + strings.Repeat(line, 40) + "\n世  " + strings.Repeat("b", 50) + "\nc   d",
			"2: 世  " + strings.Repeat("b", 50) + "  ()\n3: c  d  ()"},
		{"empty cells", "| A | B | C |\n|---|---|---|\n| a | | c |", "A  B  C\n─  ─  ─\na     c", "2: a  c  ()"},
		{"uneven table", "| A | B |\n|---|---|---|\n| a |\n| a | b | c |", "A  B\n─  ─  ─\na\na  b  c", "2: a  ()\n3: a  b  c  ()"},
		{"backquote", "| A | B |\n|---|---|\n| `` ` `` `x` and | b |", "A                B\n───────────────  ─\n`` ` `` `x` and  b", "2: ` x and  b  ()"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := parse(tt.in + "\n")
			if got := strings.Join(p.Lines, "\n"); got != tt.want {
				t.Errorf("got\n%s\nwant\n%s", got, tt.want)
			}
			var topics []string
			for _, o := range p.Topics {
				topics = append(topics, fmt.Sprintf("%d: %s", o.Line, o.Text))
			}
			if got := strings.Join(topics, "\n"); got != tt.topics {
				t.Errorf("the topics are\n%s\nwant\n%s", got, tt.topics)
			}
		})
	}
}
