package editor

import (
	"strings"
	"testing"

	"github.com/kyleseneker/goedit/internal/syntax"
)

// In front of each line is whether a section starts and ends there: "[" and "]" at
// the left edge, and "(" and ")" one step further in.
func TestSections(t *testing.T) {
	tests := []struct{ name, language, text string }{
		{"functions", "go", `
  |package main
  |
[ |import (
  |	"fmt"
 ]|)
  |
  |// one is a function {
  |//	with an example
[ |func one(s string) {
  |	if s == "{" {
  |		fmt.Println(s)
  |	}
  |outer:
  |	for {
  |		x()
  |	}
 ]|}
  |
[ |func (t T) Len() int { return 1 }
[ |type T struct{}
  |var a = b{}.c
  |
[ |func two(
  |	a, b int,
  |) {
  |	c()
 ]|}`},
		{"C, with both places for the bracket", "c", `
  |#include <stdio.h>
  |
  |/* A comment
  | * about it
  | */
[ |struct point {
  |  int x;
 ]|};
  |
  |int main(int argc, char **argv)
[ |{
  |  if (argc > 1)
  |  {
  |    goto out;
  |  }
  |#ifdef DEBUG
  |  puts("hi");
  |#endif
  |  while (x) {
  |    y();
  |  }
  |out:
  |  return 0;
 ]|}
  |
[ |class Shape {
  | public:
( |  Shape() {}
( |  void draw(int a,
  |            int b) {
  |    go();
 )|  }
  |private:
  |  int area()
( |  {
  |    return 1;
 )|  }
 ]|};`},
		{"methods", "java", `
  |package x;
  |
  |@Service
[ |public class A extends B {
  |    private static final int X = 1;
  |
  |    /**
  |     * Says so.
  |     */
  |    @Override
( |    public void run() {
  |        try {
  |            x();
  |        } catch (E e) {
  |            y();
  |        }
 )|    }
  |
( |    void two(
  |        int a
  |    ) {
  |        z();
 )|    }
 ]|}`},
		{"nothing but indentation", "python", `
  |import os
  |
[ |X = [
  |    1,
 ]|]
  |
  |
[ |def one(a,
  |        b):
  |    """Doc
  |at the edge
  |    """
  |    if a:
  |        b()
  |    else:
 ]|        c()
  |
  |# Says so.
  |@dec
[ |class Two:
  |    """Doc."""
  |
( |    def three(self):
  |        for a in b:
  |            pass
 )|        return 1
  |
( |    def four(
  |        self,
  |    ) -> int:
  |        try:
  |            x()
  |        except E:
 )|            y()
  |
 ]|    five = 5
  |
  |
[ |if __name__ == "__main__":
 ]|    main()`},
		{"functions of all kinds", "javascript", `
  |import { a } from 'b';
  |
[ |export const f = async () => {
  |  await g();
 ]|};
  |
[ |export default class X {
( |  constructor() {
  |    super();
 )|  }
  |
( |  get y() { return 1 }
 ]|}
  |
[ |describe('x', () => {
( |  it('y', () => {
  |    z();
 )|  });
 ]|});`},
		{"words that close", "ruby", `
[ |module A
( |  class B
  |    def c
  |      1
  |    end
 )|  end
  |
  |  private
  |
( |  def d
  |    if x
  |      y
  |    end
 )|  end
 ]|end`},
		{"tags", "html", `
  |<!DOCTYPE html>
[ |<html>
( |  <head>
  |    <title>x</title>
 )|  </head>
( |  <body>
  |    <p>x</p>
 )|  </body>
 ]|</html>`},
		{"settings", "yaml", `
  |# Says so
  |name: x
[ |on:
( |  push:
 ]|    branches: [a]
[ |jobs:
( |  one:
  |    steps:
 )|      - run: x
( |  two:
 ]|    x: y`},
		{"headings", "markdown", `
[ |# One
  |
  |Text
  |- a
 ]|  - b
  |
[ |## Two
  |` + "`" + `` + "`" + `` + "`" + `sh
  |# not one
 ]|` + "`" + `` + "`" + `` + "`" + `
[ |### Three
  |More`},
		{"tables", "toml", `
 ]|a = 1
  |
[ |[one]
  |b = 2
  |c = [
  |  1,
 ]|]
  |
[ |[[two]]
  |d = 1`},
		{"files and hunks", "diff", `
[ |diff --git a/x b/x
  |index 1..2
  |--- a/x
 ]|+++ b/x
[ |@@ -1 +1 @@
  | a
  |-b
 ]|+c
[ |@@ -9 +9 @@
  | d`},
		{"rules", "css", `
[ |a { color: red }
[ |.b {
  |  color: red;
 ]|}
[ |@media print {
( |  .c {
  |    x: y;
 )|  }
 ]|}`},
		{"loops too", "shell", `
  |set -e
[ |f() {
  |  if a; then
  |    b
  |  else
  |    c
  |  fi
 ]|}
[ |for a in b; do
  |  c
 ]|done`},
		{"targets", "make", `
[ |all: x
 ]|	go build
  |
[ |x:
 ]|	touch x`},
		{"brackets that close nothing", "go", `
  |	}
[ |x := 1
  |	}
  |	}`},
		{"a file of no known kind", "", `
[ |{
[ |one
 ]|  two`},
		{"text", "text", `
[ |One
 ]|  two
  |
[ |Three
 ]|  four
  |five`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var all []string
			want := strings.Split(strings.TrimPrefix(tt.text, "\n"), "\n")
			for _, line := range want {
				all = append(all, line[3:])
			}
			e := open(t, strings.Join(all, "\n"))
			v := e.View()
			v.setLanguage(syntax.Named(tt.language))
			v.detectIndent()
			for n := range v.Len() {
				got := [2]byte{' ', ' '}
				for i, is := range []func(int, bool) bool{v.opens, v.closes} {
					if is(n, true) {
						got[i] = "()"[i]
					}
					if is(n, false) {
						got[i] = "[]"[i]
					}
				}
				if string(got[:]) != want[n][:2] {
					t.Errorf("got %q for %q", got, want[n])
				}
			}
		})
	}
}

func TestToSections(t *testing.T) {
	const code = "import (\n\t\"a\"\n)\n\n// one\nfunc one() {\n\tif a {\n\t\tb()\n\t}\n}\n\n// two\nfunc two() {\n\tc()\n}"
	at := func(line string) string { return strings.Replace(code, line, "|"+line, 1) }
	in := func(line string) string { return strings.Replace(code, line, line[:2]+"|"+line[2:], 1) }
	tests := []struct{ name, text, keys, want string }{
		{"", at("import"), "]]", at("func one")},
		{"", at("import"), "2]]", at("func two")},
		{"past the last", at("func two"), "]]", strings.TrimSuffix(code, "}") + "|}"},
		{"", in("\tc()"), "[[", at("func two")},
		{"", in("\tc()"), "2[[", at("func one")},
		{"from the middle of its line", in("func two"), "[[", at("func two")},
		{"from its start", at("func two"), "[[", at("func one")},
		{"before the first", at("import"), "j[[[[", at("import")},
		{"", at("import"), "][", at(")\n\n// one")},
		{"", at("func one"), "][", at("}\n\n// two")},
		{"", in("\tc()"), "[]", at("}\n\n// two")},
		{"no end before", at("func one"), "3[]", at("import")},
		{"and back", in("\tc()"), "[[<C-o>", in("\tc()")},

		{"a whole function", at("func one"), "d]]", strings.Replace(code, "func one() {\n\tif a {\n\t\tb()\n\t}\n}\n", "|", 1)},
		{"the last function", at("func two"), "d]]", strings.Replace(code, "func two() {\n\tc()\n}", "|", 1)},
		{"what comes before one", at("// two"), "d]]", strings.Replace(code, "// two\n", "|", 1)},
		{"from the last line of one", at("}\n\n// two"), "d]]", strings.Replace(code, "}\n\n// two\n", "|", 1)},
		{"up to the bracket", at("func two"), "d][", strings.Replace(code, "func two() {\n\tc()\n", "|", 1)},
		{"back to the start", in("\tc()"), "d[[", strings.Replace(code, "func two() {\n\tc", "|", 1)},
		{"all of it", in("\tc()"), "v[[o][d", strings.Replace(code, "func two() {\n\tc()\n}", "|", 1)},

		{"methods", "|class A {\n\tb() {\n\t\tx()\n\t}\n\tc() {\n\t\ty()\n\t}\n}", "2]m", "class A {\n\tb() {\n\t\tx()\n\t}\n\t|c() {\n\t\ty()\n\t}\n}"},
		{"back to the class", "class A {\n\tb() {\n\t\t|x()\n\t}\n}", "2[m", "|class A {\n\tb() {\n\t\tx()\n\t}\n}"},
		{"their ends", "|class A {\n\tb() {\n\t\tx()\n\t}\n}", "]M", "class A {\n\tb() {\n\t\tx()\n\t|}\n}"},
		{"the one before", "class A {\n\tb() {\n\t\tx()\n\t}\n}|", "[M", "class A {\n\tb() {\n\t\tx()\n\t|}\n}"},
	}
	for _, tt := range tests {
		t.Run(tt.keys+" "+tt.name, func(t *testing.T) {
			e := open(t, tt.text)
			e.View().setLanguage(syntax.Named("go"))
			typeKeys(e, tt.keys)
			if got := marked(e); got != tt.want {
				t.Errorf("%q on %q\n got %q\nwant %q", tt.keys, tt.text, got, tt.want)
			}
		})
	}
}
