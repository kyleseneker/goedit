package editor

import (
	"context"
	"errors"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/kyleseneker/goedit/internal/buffer"
)

// fakeShell knows a few commands, and remembers what it was asked to do.
type fakeShell struct {
	asked  []string
	during func() // happens while a command has the terminal
}

func (s *fakeShell) filter(line, input string) (string, error) {
	s.asked = append(s.asked, line)
	name, arg, _ := strings.Cut(line, " ")
	switch name {
	case "sort":
		lines := strings.SplitAfter(strings.TrimSuffix(input, "\n")+"\n", "\n")
		slices.Sort(lines)
		return strings.Join(lines, ""), nil
	case "upper":
		return strings.ToUpper(input), nil
	case "twice":
		return input + input, nil
	case "echo":
		return strings.ReplaceAll(arg, "|", "\r\n"), nil
	case "stop":
		return "half", context.Canceled
	case "fail":
		return "half", errors.New("it broke\nin two lines")
	}
	return "", nil
}

func (s *fakeShell) visit(line string, input *string, note string) error {
	if input != nil {
		line += " < " + *input
	}
	if note != "" {
		line += " (" + note + ")"
	}
	s.asked = append(s.asked, line)
	if s.during != nil {
		s.during()
	}
	if strings.HasPrefix(line, "fail") {
		return errors.New("exit status 1")
	}
	return nil
}

func (s *fakeShell) serve(e *Editor) *Editor {
	e.Filter, e.Visit = s.filter, s.visit
	return e
}

func TestFilterLines(t *testing.T) {
	const text = "|c\n  b\na\nd"
	tests := []struct{ name, text, keys, want, message string }{
		{"a line", "x\n|b\na", ":.!upper<Enter>", "x\n|B\na", "1 line filtered"},
		{"some lines", text, ":2,3!sort<Enter>", "c\n  |b\na\nd", "2 lines filtered"},
		{"all of them", "|c\nb\na", ":%!sort<Enter>", "|a\nb\nc", "3 lines filtered"},
		{"more come out", "|a\nb\nc", ":1,2!twice<Enter>", "|a\nb\na\nb\nc", "2 lines became 4"},
		{"fewer come out", "a\nb\n|c", ":1,2!echo x<Enter>", "|x\nc", "2 lines became 1"},
		{"nothing comes out", "a\n|b\n  c", ":2!none<Enter>", "a\n  |c", "1 line gone, as nothing came out"},
		{"nothing comes out for the last lines", "  a\n|b\nc", ":2,$!none<Enter>", "  |a", "2 lines gone, as nothing came out"},
		{"nothing comes out at all", "a\n|b", ":%!none<Enter>", "|", "2 lines gone, as nothing came out"},
		{"other line breaks", "|a", ":.!echo x|y<Enter>", "|x\ny", "1 line became 2"},
		{"an empty line comes out", "|a\nb", ":.!echo |<Enter>", "|\nb", "1 line filtered"},
		{"it fails", "|a\nb", ":%!fail<Enter>", "|a\nb", "it broke"},
		{"it is stopped", "|a\nb", ":%!stop<Enter>", "|a\nb", "Stopped, and nothing was changed"},
		{"no name to give it", "|a", ":.!echo %<Enter>", "|a", `This file has no name to put in place of % (\% is an ordinary one)`},
		{"the same again", "|b\na", ":.!upper<Enter>j:.!!<Enter>", "B\n|A", "1 line filtered"},
		{"the same with more added", "|b\na", ":.!echo x<Enter>:.!!y<Enter>", "|x y\na", "1 line filtered"},
		{"every line that matches", "|b1\na\nb2", ":g/b/.!upper<Enter>", "B1\na\n|B2", ""},

		{"motion", "|c\nb\na\nd", "!jsort<Enter>", "|b\nc\na\nd", "2 lines filtered"},
		{"motion upwards", "c\nb\n|a\nd", "!ksort<Enter>", "c\n|a\nb\nd", "2 lines filtered"},
		{"object", "x\n\nc\n|b\na\n\ny", "!ipsort<Enter>", "x\n\n|a\nb\nc\n\ny", "3 lines filtered"},
		{"to the end", "x\n|c\nb", "!Gsort<Enter>", "x\n|b\nc", "2 lines filtered"},
		{"its own line", "|a\nb", "!!upper<Enter>", "|A\nb", "1 line filtered"},
		{"a few lines", "|c\nb\na", "2!!sort<Enter>", "|b\nc\na", "2 lines filtered"},
		{"selected lines", "|c\nb\na", "Vj!sort<Enter>", "|b\nc\na", "2 lines filtered"},
		{"selected text", "c|c\nbb\na", "vj!sort<Enter>", "|bb\ncc\na", "2 lines filtered"},
		{"called off", "|a", "!!upper<Esc>", "|a", ""},
		{"repeated", "|a\nb", "!!upper<Enter>j.", "A\n|B", "1 line filtered"},
		{"selected lines, repeated", "|b\na\nd\nc", "Vj!sort<Enter>jj.", "a\nb\n|c\nd", "2 lines filtered"},
		{"in a macro", "|a\nb\nc", "qq!!upper<Enter>jq2@q", "A\nB\n|C", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := new(fakeShell).serve(open(t, tt.text))
			typeKeys(e, tt.keys)
			if got := marked(e); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
			if msg, _ := e.Message(); tt.message != "" && msg != tt.message {
				t.Errorf("it says %q, want %q", msg, tt.message)
			}
			typeKeys(e, "<Esc>999u")
			if got, orig := string(e.View().Bytes()), strings.Replace(tt.text, "|", "", 1); got != orig {
				t.Errorf("undoing it gave %q, want %q", got, orig)
			}
		})
	}
}

// What the prompt has before anything is typed.
func TestAskFilter(t *testing.T) {
	tests := []struct{ keys, want string }{
		{"!!", ".!"},
		{"3!!", ".,.+2!"},
		{"!j", ".,.+1!"},
		{"!k", ".,.+1!"},
		{"Vj!", ".,.+1!"},
		{"<C-v>k!", ".,.+1!"},
	}
	for _, tt := range tests {
		e := open(t, "a\n|b\nc\nd")
		typeKeys(e, tt.keys)
		if label, text, cursor, ok := e.Prompt(); !ok || label+text != ":"+tt.want || cursor != len(text) {
			t.Errorf("%s asks with %q, the cursor at %d", tt.keys, label+text, cursor)
		}
	}
}

// Marks stay with the lines that come out as they went in.
func TestFilterKeepsMarks(t *testing.T) {
	e := new(fakeShell).serve(open(t, "|b\na\nx\ny"))
	typeKeys(e, "Gma:%!sort<Enter>`a")
	if got := marked(e); got != "a\nb\nx\n|y" {
		t.Errorf("got %q", got)
	}
}

func TestVisitCommand(t *testing.T) {
	tests := []struct{ name, keys, want, message string }{
		{"a command", ":!make it<Enter>", "make it", ""},
		{"spaces around it", ":! make <Enter>", "make", ""},
		{"with changes that aren't saved", "x:!make<Enter>", "make (a has changes that aren't saved)", ""},
		{"it fails", ":!fail now<Enter>", "fail now", "fail: exit status 1"},
		{"again", ":!make<Enter>:!!<Enter>", "make|make", ""},
		{"again with more added", ":!make<Enter>:!! it<Enter>:!!<Enter>", "make|make it|make it", ""},
		{"again before anything", ":!!<Enter>", "", "Nothing to repeat yet"},
		{"nothing", ":!<Enter>", "", "Usage: :!command"},
		{"the file", ":!wc %<Enter>", "wc a", ""},
		{"another file by then", ":!wc %<Enter>:e b<Enter>:!!<Enter>", "wc a|wc b", ""},

		{"all lines sent", "yyp:w !wc<Enter>", "wc < aaa\naaa\n", ""},
		{"some lines sent", "yyp:2w !wc -l<Enter>", "wc -l < aaa\n", ""},
		{"sending fails", ":w !fail<Enter>", "fail < aaa\n", "fail: exit status 1"},
		{"sent to nothing", ":w !<Enter>", "", "Usage: :w !command"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var s fakeShell
			e := s.serve(workspace(t))
			typeKeys(e, ":e a<Enter>")
			e.message = "" // about opening it
			typeKeys(e, tt.keys)
			if got := strings.Join(s.asked, "|"); got != tt.want {
				t.Errorf("it ran %q, want %q", got, tt.want)
			}
			if msg, _ := e.Message(); tt.message != "" && msg != tt.message {
				t.Errorf("it says %q, want %q", msg, tt.message)
			}
			if got := contents(t, "a"); got != "aaa\n" {
				t.Errorf("the file has %q", got)
			}
		})
	}
}

// A command may well change the file, or write it for the user.
func TestFileChangedByCommand(t *testing.T) {
	tests := []struct{ name, keys, writes, want string }{
		{"it was formatted", ":!fmt %<Enter>", "a a a\n", "a a a\n"},
		{"it was written with more rights", "x:w !sudo tee %<Enter>", "aa\n", "aa\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := fakeShell{during: func() { write(t, "a", tt.writes) }}
			e := s.serve(workspace(t))
			typeKeys(e, ":e a<Enter>")
			typeSlowly(e, tt.keys)
			if got := string(e.View().Bytes()); got != tt.want || e.View().Modified() {
				t.Errorf("it is %q, and that it has changes is %v", got, e.View().Modified())
			}
		})
	}
}

func TestReadCommand(t *testing.T) {
	tests := []struct{ name, text, keys, want, message string }{
		{"below the cursor", "|a\nb", ":r !echo x|y<Enter>", "a\n|x\ny\nb", "2 lines read from echo x|y"},
		{"without a space", "|a\nb", ":r!echo x<Enter>", "a\n|x\nb", "1 line read from echo x"},
		{"above the first line", "|a", ":0r !echo x<Enter>", "|x\na", "1 line read from echo x"},
		{"nothing comes out", "|a", ":r !none<Enter>", "|a", "Nothing came out"},
		{"it fails", "|a", ":r !fail<Enter>", "|a", "it broke"},
		{"nothing to run", "|a", ":r !<Enter>", "|a", "Usage: :r name, or :r !command"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := new(fakeShell).serve(open(t, tt.text))
			typeKeys(e, tt.keys)
			if got := marked(e); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
			if msg, _ := e.Message(); msg != tt.message {
				t.Errorf("it says %q, want %q", msg, tt.message)
			}
		})
	}
}

// Without anything to run commands with, as in these tests.
func TestNothingToRunWith(t *testing.T) {
	runMessages(t, "a", []messageTest{
		{":!x<Enter>", "Can't run anything from here", true},
		{":.!x<Enter>", "Can't run anything from here", true},
		{":r !x<Enter>", "Can't run anything from here", true},
		{":w !x<Enter>", "Can't run anything from here", true},
		{":!x %<Enter>", "This file has no name", true},
	})
}

func TestFillIn(t *testing.T) {
	full, err := filepath.Abs("src/main.test.go")
	if err != nil {
		t.Fatal(err)
	}
	inQuotes := `x "a b"`
	if runtime.GOOS != "windows" {
		inQuotes = `x ""'a b'""` // what is between double quotes could still mean something
	}
	tests := []struct{ path, line, want string }{
		{"a", "wc", "wc"},
		{"a", "wc %", "wc a"},
		{"a", "diff % %.orig", "diff a a.orig"},
		{"a", "x '%' (%)", "x 'a' (a)"},
		{"a", `x \% \\ \`, `x % \\ \`},
		{"a", "date +%Y-%m-%d", "date +%Y-%m-%d"},
		{"a", "echo 100% 5%3 %%", "echo 100% 5%3 %%"},
		{"src/main.test.go", "x %:h", "x src"},
		{"src/main.test.go", "x %:t", "x main.test.go"},
		{"src/main.test.go", "x %:r", "x src/main.test"},
		{"src/main.test.go", "x %:e", "x go"},
		{"src/main.test.go", "x %:t:r:r", "x main"},
		{"src/main.test.go", "x %:p", "x " + filepath.ToSlash(full)},
		{"src/main.test.go", "x %:h/%:t", "x src/main.test.go"},
		{"src/main.test.go", "scp % host:%:here", "scp src/main.test.go host:src/main.test.go:here"},
		{"src/main.test.go", "x %:", "x src/main.test.go:"},
		{"main.go", "x %:h", "x ."},
		{"a b", "x % %", `x "a b" "a b"`},
		{"a b", `x "%"`, inQuotes},
	}
	for _, tt := range tests {
		got, ok := open(t, "").fillIn(tt.path, tt.line)
		if runtime.GOOS != "windows" && tt.path == "a b" {
			tt.want = strings.ReplaceAll(tt.want, `"a b"`, "'a b'")
		}
		if filepath.ToSlash(got) != filepath.ToSlash(tt.want) || !ok { // Windows has them the other way round
			t.Errorf("%q in %s became %q, want %q", tt.line, tt.path, got, tt.want)
		}
	}
}

// If a name could turn into a command, nothing runs at all.
func TestCantFillIn(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("cmd has nothing like it")
	}
	e, sh := workspace(t), new(fakeShell)
	sh.serve(e)
	if err := e.Open("a`b"); err != nil {
		t.Fatal(err)
	}
	typeKeys(e, ":!echo `cat %`<Enter>")
	if msg, bad := e.Message(); !bad || !strings.Contains(msg, "Can't tell what the shell would make") || len(sh.asked) > 0 {
		t.Errorf("it says %q (%v), and ran %q", msg, bad, sh.asked)
	}
}

func BenchmarkFilter(b *testing.B) {
	text := strings.Repeat("some line or other\n", 100_000)
	for b.Loop() {
		e := new(fakeShell).serve(New(DefaultSettings(), nil))
		e.reset(buffer.FromString(text))
		typeKeys(e, ":%!upper<Enter>")
	}
}
