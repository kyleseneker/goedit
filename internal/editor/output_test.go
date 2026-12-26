package editor

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadOutput(t *testing.T) {
	t.Chdir(t.TempDir())
	files := []string{
		"main.go", "main_test.go", "calc/calc_test.go", "calc/sub/calc_test.go", "calc/only.go", "my notes.txt",
		"src/app.ts", "src/lib.rs", "src/com/x/App.java", "Makefile",
	}
	for _, name := range append([]string{"node_modules/lib/index.js", "node_modules/lib/top.js", ".venv/site.py", "env/site-packages/pkg.py"}, files...) {
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			t.Fatal(err)
		}
		write(t, name, "")
	}
	full := func(name string) string {
		path, err := filepath.Abs(filepath.FromSlash(name))
		if err != nil {
			t.Fatal(err)
		}
		return path
	}
	outside := filepath.Join(t.TempDir(), "outside.go")
	if err := os.WriteFile(outside, nil, 0o644); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name, out string
		want      string // where each line leads
	}{
		{"nothing", "", ""},
		{"blank lines", "\n a \n\n\n b\t\n", "-,-"},
		{"Windows' line breaks", "a\r\nmain.go:1: b\r\n", "-,main.go:1:1"},

		{"Go", "# example.com/x/calc\ncalc/only.go:3:9: undefined: foo\nvet: ./main.go:7:2: oh", "-,calc/only.go:3:9,main.go:7:2"},
		{"C", "In file included from main.go:1:\nmain.go: In function 'x':\nmain.go:4:13: error: bad", "main.go:1:1,-,main.go:4:13"},
		{"Rust", "error[E0308]: mismatched types\n --> src/lib.rs:2:18\n  |\n2 | fn", "-,src/lib.rs:2:18 (error[E0308]: mismatched types),-,-"},
		{"TypeScript", "src/app.ts(3,5): error TS2322: Type\nsrc/app.ts:3:5 - error", "src/app.ts:3:5,src/app.ts:3:5"},
		{"C#", "src/app.ts(3): warning CS0219", "src/app.ts:3:1"},
		{"Python", "Traceback:\n  File \"main.go\", line 12, in <module>\n    x()\nNameError", "-,main.go:12:1,-,-"},
		{"JavaScript", "    at Object.<anonymous> (src/app.ts:5:3)\n    at async src/app.ts:6:1", "src/app.ts:5:3,src/app.ts:6:1"},
		{"Java", "\tat com.x.App.main(App.java:12)", "src/com/x/App.java:12:1"},
		{"Maven", "[ERROR] " + full("src/com/x/App.java") + ":[12,5] cannot find symbol", "src/com/x/App.java:12:5"},
		{"make", "main.go:4: error\nmake: *** [Makefile:12: all] Error 2\nmake[1]: *** [Makefile:3: x] Error 1\ngmake: *** x", "main.go:4:1,-,-,-"},

		{"in the package that is named afterwards",
			"--- FAIL: TestA\n    calc_test.go:3: a\nFAIL\texample.com/x/calc\t0.1s\n    calc_test.go:4: b\nok  \texample.com/x/calc/sub\t0.1s\n    main_test.go:5: c\nFAIL\texample.com/x\t0.1s",
			"-,calc/calc_test.go:3:1,-,calc/sub/calc_test.go:4:1,-,main_test.go:5:1,-"},
		{"a package that is somewhere else", "    calc_test.go:3: a\n    main_test.go:3: b\nFAIL\texample.com/other\t0.1s", "-,main_test.go:3:1,-"},
		{"the only one of that name", "only.go:3: a", "calc/only.go:3:1"},
		{"one of several", "calc_test.go:3: a\nsub/calc_test.go:3: a", "-,calc/sub/calc_test.go:3:1"},

		{"a whole path", "\t" + full("calc/only.go") + ":3 +0x1d", "calc/only.go:3:1"},
		{"a space in the name", "my notes.txt:3: a", "my notes.txt:3:1"},
		{"further along", "12:30:45 10:20 in main.go:3, then main.go:4", "main.go:3:1"},
		{"no such file", "nothing.go:3: a", "-"},
		{"no line", "main.go: a", "-"},
		{"line 0", "main.go:0:0: a", "main.go:1:1"},
		{"a folder", "calc:3: a", "-"},
		{"outside the project", outside + ":3: a", "-"},
		{"in a library", "node_modules/lib/index.js:3\n.venv/site.py:3\nenv/site-packages/pkg.py:3", "-,-,-"},
		{"nothing on the line before", " --> main.go:3:4", "main.go:3:4"},
		{"a place on the line before", "main.go:3: a\n --> main.go:3:4", "main.go:3:1,main.go:3:4"},

		{"colors", "\x1b[1m\x1b[31mmain.go:3:\x1b[0m a\x1b]8;;http://x\x1b\\b", "main.go:3:1"},
		{"progress", "10%\r50%\rmain.go:3: a", "main.go:3:1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			o := output{dir: ".", files: func() []string { return files }}
			var got []string
			for _, c := range o.read(tt.out) {
				s := "-"
				if !c.plain {
					s = fmt.Sprintf("%s:%d:%d", c.path, c.from.Line+1, c.from.Col+1)
				}
				if c.about != "" {
					s += " (" + c.about + ")"
				}
				got = append(got, s)
				if strings.ContainsAny(c.text, "\t\r\x1b") {
					t.Errorf("there is something odd in %q", c.text)
				}
			}
			if s := strings.Join(got, ","); s != tt.want {
				t.Errorf("got  %s\nwant %s", s, tt.want)
			}
		})
	}
}

// What is picked out in a line is the place.
func TestOutputPicksOutPlace(t *testing.T) {
	t.Chdir(t.TempDir())
	write(t, "main.go", "")
	o := output{dir: ".", files: func() []string { return nil }}
	c := o.read("in\tmain.go:3:4: a")[0]
	if got := c.text[c.at[0] : c.at[len(c.at)-1]+1]; got != "main.go:3:4" {
		t.Errorf("it is %q", got)
	}
}

// A command that ran in another folder names files from there.
func TestOutputFromElsewhere(t *testing.T) {
	t.Chdir(t.TempDir())
	write(t, "sub/main.go", "")
	write(t, "main.go", "")
	o := output{dir: "sub", files: func() []string { return nil }}
	if c := o.read("main.go:3: a")[0]; c.path != "sub/main.go" {
		t.Errorf("it leads to %q", c.path)
	}
}
