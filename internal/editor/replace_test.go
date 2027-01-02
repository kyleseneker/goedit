package editor

import (
	"os"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/kyleseneker/goedit/internal/buffer"
	"github.com/kyleseneker/goedit/internal/regex"
)

func TestReplaceEverywhere(t *testing.T) {
	const usual = "one two\ntwo one one\n"
	tests := []struct {
		name  string
		files map[string]string // besides a, which is open and has the usual
		keys  string
		list  string // or the message, if there is no list
		want  map[string]string
	}{
		{"in several files", map[string]string{"b": "One\n", "sub/c": "none\nother\n"}, " Rone<Enter>1<Enter>",
			"Replace one with 1: Enter changes 5 places in 3 files, Esc none\n> a:1: 1 two\n  a:2: two 1 1\n  a:2: two 1 1\n  b:1: 1\n  sub/c:1: n1",
			map[string]string{"a": usual, "b": "One\n", "sub/c": "none\nother\n"}},
		{"accepted", map[string]string{"b": "One\n", "sub/c": "none\nother\n"}, " Rone<Enter>1<Enter><Enter>:wa<Enter>",
			"3 files saved", map[string]string{"a": "1 two\ntwo 1 1\n", "b": "1\n", "sub/c": "n1\nother\n"}},
		{"accepted, but not saved", map[string]string{"b": "one\n"}, " Rone<Enter>1<Enter><Enter>",
			"Changed 4 places in 2 files (:wa saves, Space u takes it back)", map[string]string{"a": usual, "b": "one\n"}},
		{"refused", map[string]string{"b": "one\n"}, " Rone<Enter>1<Enter><Esc>:wa<Enter>",
			"0 files saved", map[string]string{"a": usual, "b": "one\n"}},
		{"taken back", map[string]string{"b": "one\n"}, " Rone<Enter>1<Enter><Enter> u:wa<Enter>",
			"0 files saved", map[string]string{"a": usual, "b": "one\n"}},
		{"only in this file", nil, " Rone<Enter>1<Enter>:w<Enter>", `"a" saved, 2 lines`, map[string]string{"a": "1 two\ntwo 1 1\n"}},
		{"with what isn't saved", map[string]string{"b": "new\n"}, "Onew<Esc> Rnew<Enter>1<Enter><Enter>:wa<Enter>",
			"2 files saved", map[string]string{"a": "1\n" + usual, "b": "1\n"}},
		{"in a file that isn't on disk", nil, ":e x<Enter>ione<Esc>:e a<Enter> Rone<Enter>1<Enter><Enter>:wa<Enter>",
			"2 files saved", map[string]string{"a": "1 two\ntwo 1 1\n", "x": "1\n"}},
		{"with nothing", nil, " R one<Enter><Enter>:w<Enter>", `"a" saved, 2 lines`, map[string]string{"a": "one two\ntwo\n"}},
		{"with a line break", map[string]string{"crlf": "a one b\r\n"}, " R one <Enter>\\n<Enter><Enter>:wa<Enter>",
			"2 files saved", map[string]string{"a": "one two\ntwo\none\n", "crlf": "a\r\nb\r\n"}},
		{"with parts of it", nil, ` R(\w+) (two)<Enter>\2 &<Enter>:w<Enter>`, `"a" saved, 2 lines`, map[string]string{"a": "two one two\ntwo one one\n"}},
		{"with the same", map[string]string{"b": "one\n"}, " Rone<Enter>one<Enter>", "Nothing to change", nil},
		{"capitals count", map[string]string{"b": "One one\n"}, " ROne<Enter>1<Enter><Enter>:wa<Enter>", "1 file saved", map[string]string{"a": usual, "b": "1 one\n"}},

		{"what was searched for in the project", map[string]string{"b": "one\n"}, " /two<Esc> R<Enter>2<Enter>:w<Enter>", `"a" saved, 2 lines`,
			map[string]string{"a": "one 2\n2 one one\n"}},
		{"what was searched for in the file", nil, "/two<Enter> R<Enter>2<Enter>:w<Enter>", `"a" saved, 2 lines`, map[string]string{"a": "one 2\n2 one one\n"}},
		{"nothing", nil, " R<Enter>", "", nil},
		{"called off", nil, " Rone<Enter>1<Esc>", "", nil},
		{"not there", nil, " Rnowhere<Enter>1<Enter>", "Not found: nowhere", nil},
		{"no pattern", nil, " R(<Enter>", "Invalid pattern: (", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := workspace(t)
			for _, name := range []string{"b", "crlf"} { // which workspace makes
				if err := os.Remove(name); err != nil {
					t.Fatal(err)
				}
			}
			write(t, "a", usual)
			for name, s := range tt.files {
				write(t, name, s)
			}
			typeSlowly(e, ":e a<Enter>")
			e.message = ""
			typeSlowly(e, tt.keys)
			got, _ := e.Message()
			if p := e.Picker(); p != nil {
				got = p.Title + ": " + p.Note() + "\n" + list(p)
			}
			if got != tt.list {
				t.Errorf("there is\n%s\nwant\n%s", got, tt.list)
			}
			for name, want := range tt.want {
				if got := contents(t, name); got != want {
					t.Errorf("%s has %q, want %q", name, got, want)
				}
			}
		})
	}
}

// Things may change between the search and the user's agreeing to it.
func TestReplaceTooLate(t *testing.T) {
	const changed = " has changed in the meantime, so nothing was replaced"
	tests := []struct {
		name string
		then func(*testing.T, *Editor)
		want string
	}{
		{"a file on disk", func(t *testing.T, _ *Editor) { write(t, "b", "one more\n") }, "b" + changed},
		{"an open file", func(_ *testing.T, e *Editor) { e.View().InsertLines(0, "new") }, "a" + changed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := workspace(t)
			write(t, "a", "one\n")
			write(t, "b", "one\n")
			typeSlowly(e, ":e a<Enter> Rone<Enter>1<Enter>")
			tt.then(t, e)
			typeSlowly(e, "<Enter>")
			if msg, isError := e.Message(); msg != tt.want || !isError {
				t.Errorf("it says %q, want %q", msg, tt.want)
			}
			if len(e.files) != 1 || strings.Contains(string(e.View().Bytes()), "1") {
				t.Errorf("something was replaced in %q", e.View().Bytes())
			}
		})
	}
}

// A file that comes up under two names is changed once.
func TestReplaceByTwoNames(t *testing.T) {
	e := workspace(t)
	write(t, "a", "one\n")
	if err := os.Symlink("a", "link"); err != nil {
		t.Skip(err)
	}
	typeSlowly(e, " Rone<Enter>one one<Enter><Enter>:wa<Enter>")
	if got := contents(t, "a"); got != "one one\n" {
		t.Errorf("it has %q", got)
	}
}

func TestReplaceUnreadable(t *testing.T) {
	e := workspace(t)
	typeSlowly(e, ":e x<Enter>inew<Esc>")
	if err := os.Mkdir("x", 0o755); err != nil {
		t.Fatal(err)
	}
	typeSlowly(e, " Rnew<Enter>1<Enter>")
	if msg, isError := e.Message(); msg != "x is a directory" || !isError {
		t.Errorf("it says %q", msg)
	}
}

func TestReplaceTooMany(t *testing.T) {
	e := workspace(t)
	write(t, "a", strings.Repeat("one\n", maxReplaced+1))
	typeSlowly(e, " Rone<Enter>1<Enter>")
	if msg, isError := e.Message(); !isError || !strings.Contains(msg, "too many") {
		t.Errorf("it says %q", msg)
	}
}

func TestReplacements(t *testing.T) {
	tests := []struct{ name, text, pattern, repl, want string }{
		{"several in a line", "a b a", "a", "x", "0-1 x,4-5 x"},
		{"none", "a", "b", "x", ""},
		{"nothing at the start", "a", "^", "x", "0-0 x"},
		{"some that stay the same", "a A", "(?i)a", "a", "2-3 a"},
		{"a part of a character", "a e\u0301 a", "a|e", "x", "0-1 x,2-3 x,6-7 x"},
	}
	for _, tt := range tests {
		var got []string
		for _, s := range replacements(open(t, tt.text).View().File, regex.MustCompile(tt.pattern), tt.repl) {
			got = append(got, itoa(s.from.Col)+"-"+itoa(s.to.Col)+" "+s.text)
		}
		if s := strings.Join(got, ","); s != tt.want {
			t.Errorf("%s: got %q, want %q", tt.name, s, tt.want)
		}
	}
}

// Replacing in the project does to a file what ":%s" with a "g" would.
func FuzzReplacements(f *testing.F) {
	for _, s := range [][3]string{
		{"a b a\n\nA", "a", "x&"}, {"e\u0301e", "e", ""}, {"ab\ncd", "(.)(.)", `\2\n\1`}, {"a", "$|^", "-"}, {"a  ", " ", "\u0301b"}, {"🇩🇪🇫🇷🇩🇪", "🇪", "x"}, {"\ta", `\s*`, `\t`},
	} {
		f.Add(s[0], s[1], s[2])
	}
	f.Fuzz(func(t *testing.T, before, pattern, repl string) {
		const apart = "\x01"
		if !utf8.ValidString(before+pattern+repl) || strings.ContainsAny(before, "\r") || strings.ContainsAny(pattern+repl, "\r\n"+apart) || pattern == "" ||
			strings.HasSuffix(pattern, `\`) || strings.HasSuffix(repl, `\`) { // which :s takes with what comes next
			t.Skip()
		}
		re, err := compile(pattern)
		if err != nil {
			t.Skip()
		}
		result := func(change func(*Editor)) string {
			e := New(DefaultSettings(), nil)
			file := e.View().File
			file.Insert(buffer.Pos{}, before)
			change(e)
			return file.Slice(buffer.Pos{}, file.End())
		}
		got := result(func(e *Editor) { e.swapAll(e.View().File, replacements(e.View().File, re, repl)) })
		want := result(func(e *Editor) { e.Execute("%s" + apart + pattern + apart + repl + apart + "g") })
		if got != want {
			t.Errorf("replacing %q with %q in %q gave %q, but :s gives %q", pattern, repl, before, got, want)
		}
	})
}
