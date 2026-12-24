package editor

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/kyleseneker/goedit/internal/buffer"
)

// diagnostic returns a problem as a server would describe it.
func diagnostic(severity, line, from, toLine, to int, message string) string {
	return fmt.Sprintf(`{"severity":%d,"range":{"start":{"line":%d,"character":%d},"end":{"line":%d,"character":%d}},"message":%q}`,
		severity, line, from, toLine, to, message)
}

// troubled returns an editor whose file has the given problems.
func troubled(t *testing.T, marked, diagnostics string, a answers) (*Editor, *fakeServer) {
	t.Helper()
	e, s := coding(t, marked, a)
	publish(t, e, s, diagnostics)
	return e, s
}

func publish(t *testing.T, e *Editor, s *fakeServer, diagnostics string) {
	t.Helper()
	before := fmt.Sprint(e.View().problems)
	s.Notify("textDocument/publishDiagnostics", json.RawMessage(`{"uri":"`+here(t)+`/main.go","diagnostics":[`+diagnostics+`]}`))
	until(t, e, "the problems", func() bool { return fmt.Sprint(e.View().problems) != before })
}

var (
	unused  = diagnostic(2, 1, 0, 1, 3, "two is\nunused")
	missing = diagnostic(1, 1, 4, 1, 4, "missing thing")
	long    = diagnostic(1, 0, 1, 2, 1, "all wrong")
	hint    = diagnostic(4, 3, 0, 3, 1, "try harder")
)

func TestPublish(t *testing.T) {
	e, s := troubled(t, "one\ntwo x\nthree\nfour\n", hint+","+missing+","+unused, nil)
	v := e.View()
	want := []Problem{
		{From: buffer.Pos{Line: 1}, To: buffer.Pos{Line: 1, Col: 3}, Message: "two is unused"},
		{From: buffer.Pos{Line: 1, Col: 4}, To: buffer.Pos{Line: 1, Col: 4}, Error: true, Message: "missing thing"},
		{From: buffer.Pos{Line: 3}, To: buffer.Pos{Line: 3, Col: 1}, Message: "try harder"},
	}
	for i, p := range v.problems {
		p.original = want[i].original
		if fmt.Sprint(p) != fmt.Sprint(want[i]) {
			t.Errorf("problem %d is %+v, want %+v", i, p, want[i])
		}
	}
	if errors, others := v.Problems(); errors != 1 || others != 2 {
		t.Errorf("%d errors and %d others", errors, others)
	}

	// They move along with the text.
	typeKeys(e, "ggOnew<Esc>")
	if got := v.problems[0].From; got != (buffer.Pos{Line: 2}) {
		t.Errorf("the first moved to %v", got)
	}

	// Other files' problems, and nonsense, change nothing.
	for _, uri := range []string{here(t) + "/other.go", "http://x", "%"} {
		s.Notify("textDocument/publishDiagnostics", json.RawMessage(`{"uri":"`+uri+`","diagnostics":[]}`))
	}
	s.Notify("textDocument/publishDiagnostics", json.RawMessage(`[]`))
	s.Notify("$/progress", json.RawMessage(`{"token":1,"value":{"kind":"begin","title":"after"}}`))
	until(t, e, "the last", func() bool { return e.Busy(v.File) == "after" })
	if len(v.problems) != 3 {
		t.Errorf("%d problems are left", len(v.problems))
	}
	publish(t, e, s, "")
	if len(v.problems) != 0 {
		t.Errorf("%d problems are left", len(v.problems))
	}
}

func TestProblemsAt(t *testing.T) {
	tests := []struct {
		at, all, here string // here is what is said when the cursor is there
	}{
		{"o|ne\ntwo x\nthree\nfour\n", "[all wrong]", "all wrong"},
		{"|one\ntwo x\nthree\nfour\n", "[all wrong]", "all wrong"},
		{"one\n|two x\nthree\nfour\n", "[missing thing two is unused all wrong]", "two is unused"},
		{"one\ntwo |x\nthree\nfour\n", "[missing thing two is unused all wrong]", "missing thing"},
		{"one\ntwo x\nth|ree\nfour\n", "[all wrong]", "all wrong"},
		{"one\ntwo x\nthree\nfour\n|last", "[]", ""},
	}
	for _, tt := range tests {
		t.Run(tt.at, func(t *testing.T) {
			e, _ := troubled(t, tt.at, unused+","+missing+","+long+","+hint, nil)
			v := e.View()
			all := []string{}
			for _, p := range v.ProblemsAt(v.Cursor.Line) {
				all = append(all, p.Message)
			}
			if got := fmt.Sprint(all); got != tt.all {
				t.Errorf("got %s, want %s", got, tt.all)
			}
			if p, ok := v.Problem(); p.Message != tt.here || ok != (tt.here != "") {
				t.Errorf("at the cursor there is %q, want %q", p.Message, tt.here)
			}
		})
	}
}

func TestNextProblem(t *testing.T) {
	past := diagnostic(1, 1, 9, 1, 9, "after the end")
	tests := []struct{ text, keys, want string }{
		{"|one\ntwo x\nthree\nfour", "]d", "one\n|two x\nthree\nfour"},
		{"|one\ntwo x\nthree\nfour", "]d]d", "one\ntwo |x\nthree\nfour"},
		{"|one\ntwo x\nthree\nfour", "]d]d]d", "one\ntwo x\nthree\n|four"},
		{"|one\ntwo x\nthree\nfour", "]d]d]d]d", "one\n|two x\nthree\nfour"},
		{"|one\ntwo x\nthree\nfour", "[d", "one\ntwo x\nthree\n|four"},
		{"|one\ntwo x\nthree\nfour", "[d[d", "one\ntwo |x\nthree\nfour"},
		{"one\nt|wo x\nthree\nfour", "[d", "one\n|two x\nthree\nfour"},
		{"|one\ntwo x\nthree\nfour", "]d<C-o>", "|one\ntwo x\nthree\nfour"},
	}
	for _, tt := range tests {
		t.Run(tt.keys, func(t *testing.T) {
			e, _ := troubled(t, tt.text, unused+","+missing+","+past+","+hint, nil)
			typeKeys(e, tt.keys)
			if got := marked(e); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestPickProblem(t *testing.T) {
	e, _ := troubled(t, "|one\ntwo x\nthree\nfour", missing+","+unused, nil)
	typeKeys(e, ":enew<Enter> d")
	const want = "> main.go:2: warning: two is unused\n  main.go:2: error: missing thing"
	if got := list(e.Picker()); got != want {
		t.Errorf("the list shows\n%s\nwant\n%s", got, want)
	}
	typeKeys(e, "<Down><Enter>")
	if got := marked(e); got != "one\ntwo |x\nthree\nfour" {
		t.Errorf("went to %q", got)
	}
}

func TestNoProblems(t *testing.T) {
	runMessages(t, "one", []messageTest{
		{"]d", "No problems found", true},
		{"[d", "No problems found", true},
		{" d", "No problems found", false},
	})
}

func TestShort(t *testing.T) {
	t.Chdir(t.TempDir())
	tests := []struct{ path, want string }{
		{"a/b", "a/b"}, {"../b", ""}, {".", "."},
	}
	for _, tt := range tests {
		full, err := filepath.Abs(tt.path)
		if err != nil {
			t.Fatal(err)
		}
		want := tt.want
		if want == "" {
			want = filepath.ToSlash(full)
		}
		if got := short(full); got != want {
			t.Errorf("%s: got %s, want %s", full, got, want)
		}
	}

	write(t, "real/f", "")
	real, err := filepath.Abs("real")
	if err == nil {
		real, err = filepath.EvalSymlinks(real)
	}
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real", "way"); err != nil {
		t.Skip(err)
	}
	t.Chdir("way")
	if got := short(filepath.Join(real, "f")); got != "f" {
		t.Errorf("by way of a link: got %s", got)
	}
}
