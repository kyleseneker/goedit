package tui

import (
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/vt"

	"github.com/kyleseneker/goedit/internal/editor"
	"github.com/kyleseneker/goedit/internal/lsp"
)

// showCode shows a Go file that has a language server with fixed answers. The
// problems are as a server gives them, and reported before any keys are typed.
func showCode(t *testing.T, w, h int, content, problems, keys string, answers map[string]string) *terminal {
	t.Helper()
	t.Chdir(t.TempDir())
	if err := os.WriteFile("f.go", []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	path, err := filepath.Abs("f.go")
	if err != nil {
		t.Fatal(err)
	}
	answers["initialize"] = `{"capabilities":{"hoverProvider":true,"completionProvider":{},"signatureHelpProvider":{"triggerCharacters":["("]}}}`
	term := newTerminal(t, w, h, "")
	var server *lsp.Conn
	term.ed.StartServer = func([]string, string) (io.ReadWriteCloser, error) {
		client, there := net.Pipe()
		server = lsp.NewConn(there, func(method string, _ json.RawMessage) any { return json.RawMessage(cmp.Or(answers[method], "null")) })
		return client, nil
	}
	t.Cleanup(term.ed.Close)
	if err := term.ed.Open("f.go"); err != nil {
		t.Fatal(err)
	}
	term.ed.Execute("b 1")
	term.ed.Execute("bd") // leaves only the new one
	draw(term.screen, term.ed)
	settle := func(done func() bool) {
		for !done() {
			term.ed.Do(<-term.ed.Tasks())
		}
	}
	term.ed.Do(func() {})
	settle(func() bool { return term.ed.Busy(term.ed.View().File) == "" })
	if problems != "" {
		server.Notify("textDocument/publishDiagnostics", json.RawMessage(`{"uri":"`+lsp.URI(path)+`","diagnostics":[`+problems+`]}`))
		settle(func() bool { errors, others := term.ed.View().Problems(); return errors+others > 0 })
	}
	for _, k := range editor.ParseKeys(keys) {
		term.ed.HandleKey(k)
	}
	settle(func() bool {
		all, _ := term.ed.Suggestions(1)
		call, _, _ := term.ed.Signature()
		there := map[string]bool{"completion": len(all) > 0, "hover": len(term.ed.Popup()) > 0, "signatureHelp": call != ""}
		for method, there := range there {
			if answers["textDocument/"+method] != "" && !there {
				return false
			}
		}
		return true
	})
	draw(term.screen, term.ed)
	term.screen.Show()
	return term
}

const (
	undefined = `{"severity":1,"range":{"start":{"line":0,"character":0},"end":{"line":0,"character":3}},"message":"undefined: one"}`
	unused    = `{"severity":2,"range":{"start":{"line":1,"character":2},"end":{"line":1,"character":3}},"message":"unused"}`
	spread    = `{"severity":2,"range":{"start":{"line":0,"character":2},"end":{"line":2,"character":1}},"message":"all of it"}`
)

func TestCodeScreens(t *testing.T) {
	status := func(left, right string, w int) string {
		return left + strings.Repeat(" ", w-1-len(left)-len(right)) + right
	}
	prints := map[string]string{"textDocument/completion": `[{"label":"Printf","kind":3,"sortText":"1"},{"label":"Println","kind":3,"detail":"func(a ...any)","sortText":"2"}]`}
	hover := func(s string) map[string]string {
		data, err := json.Marshal(map[string]string{"contents": s})
		if err != nil {
			t.Fatal(err)
		}
		return map[string]string{"textDocument/hover": string(data)}
	}
	calls := func(label, argument string) map[string]string {
		return map[string]string{"textDocument/signatureHelp": fmt.Sprintf(`{"signatures":[{"label":%q,"parameters":[{"label":%q}]}]}`, label, argument)}
	}
	both := calls("f(a int)", "a int")
	both["textDocument/completion"] = prints["textDocument/completion"]
	long := "f(one int, two int, three int, four int, five int)"
	tests := []struct {
		name, content, problems, keys string
		answers                       map[string]string
		w, h                          int
		want                          []string
	}{
		{"problems", "one\ntwo\n", undefined + "," + unused, "jk", nil, 40, 5, []string{
			"  1 one  undefined: one", "  2 two  unused", "~", status(" NORMAL  f.go", "E1 W1  1/2:1", 40), "undefined: one",
		}},
		{"only a warning", "one\ntwo\n", unused, "l", nil, 40, 5, []string{
			"  1 one", "  2 two  unused", "~", status(" NORMAL  f.go", "W1  1/2:2", 40), "",
		}},
		{"at the cursor", "one\ntwo\n", undefined, "l", nil, 40, 5, []string{
			"  1 one  undefined: one", "  2 two", "~", status(" NORMAL  f.go", "E1  1/2:2", 40), "undefined: one",
		}},
		{"over several lines", "one\ntwo\nthree\n", spread, "j", nil, 40, 6, []string{
			"  1 one  all of it", "  2 two", "  3 three", "~", status(" NORMAL  f.go", "W1  2/3:1", 40), "all of it",
		}},
		{"not on the line being typed", "one\ntwo\n", undefined + "," + unused, "i", nil, 40, 5, []string{
			"  1 one", "  2 two  unused", "~", status(" INSERT  f.go", "E1 W1  1/2:1", 40), "undefined: one",
		}},
		{"after the last row", "one two three\n", undefined, "l", nil, 16, 5, []string{
			"  1 one two", "    three  undef", "~", " NORMAL  f.go", "undefined: one",
		}},
		{"scrolled past the end", "one\ntwo two two two two\n", undefined, ":set nowrap<Enter>j$", nil, 18, 5, []string{
			"  1 undefined: one", "  2  two two", "~", " NORMAL  f.go", "",
		}},
		{"suggestions", "\n", "", "iP", prints, 40, 9, []string{
			"  1 P", "~  ╭───────────────────────╮", "~  │Printf  function       │", "~  │Println  func(a ...any)│",
			"~  ╰───────────────────────╯", "~", "~", status(" INSERT  f.go +", "1/1:2", 40), "",
		}},
		{"suggestions above", "\n\n\n\n\n\n", "", "GiP", prints, 40, 9, []string{
			"  1", "  2╭───────────────────────╮", "  3│Printf  function       │", "  4│Println  func(a ...any)│",
			"  5╰───────────────────────╯", "  6 P", "~", status(" INSERT  f.go +", "6/6:2", 40), "",
		}},
		{"no room for suggestions", "\n", "", "iP", prints, 40, 4, []string{
			"  1 P", "~", status(" INSERT  f.go +", "1/1:2", 40), "",
		}},
		{"too narrow for suggestions", "\n", "", "iP", prints, 4, 8, []string{"P", "~", "~", "~", "~", "~", " INS", ""}},
		{"call", "\n\n\n\n\n", "", "Gif(", calls("f(a int)", "a int"), 40, 8, []string{
			"  1", "  2 ╭──────────╮", "  3 │ f(a int) │", "  4 ╰──────────╯", "  5 f(", "~", status(" INSERT  f.go +", "5/5:3", 40), "",
		}},
		{"call on the first line", "\n", "", "if(", calls("f(a int)", "a int"), 40, 8, []string{
			"  1 f(", "~   ╭──────────╮", "~   │ f(a int) │", "~   ╰──────────╯", "~", "~", status(" INSERT  f.go +", "1/1:3", 40), "",
		}},
		{"no room for a call", "\n", "", "if(", calls("f(a int)", "a int"), 40, 5, []string{
			"  1 f(", "~", "~", status(" INSERT  f.go +", "1/1:3", 40), "",
		}},
		{"too narrow for a call", "\n", "", "if(", calls("f(a int)", "a int"), 11, 8, []string{"f(", "~", "~", "~", "~", "~", " INSERT  f.", ""}},
		{"call and suggestions", "\n\n\n\n", "", "Gif(P", both, 40, 10, []string{
			"  1  ╭──────────╮", "  2  │ f(a int) │", "  3  ╰──────────╯", "  4 f(P", "~    ╭───────────────────────╮", "~    │Printf  function       │",
			"~    │Println  func(a ...any)│", "~    ╰───────────────────────╯", status(" INSERT  f.go +", "4/4:4", 40), "",
		}},
		{"suggestions where the call would be", "\n", "", "if(P", both, 40, 8, []string{
			"  1 f(P", "~    ╭───────────────────────╮", "~    │Printf  function       │", "~    │Println  func(a ...any)│", "~    ╰───────────────────────╯",
			"~", status(" INSERT  f.go +", "1/1:4", 40), "",
		}},
		{"suggestions above and the call below", "\n\n\n\n\n", "", "Gif(P", both, 40, 10, []string{
			"  1  ╭───────────────────────╮", "  2  │Printf  function       │", "  3  │Println  func(a ...any)│", "  4  ╰───────────────────────╯",
			"  5 f(P", "~    ╭──────────╮", "~    │ f(a int) │", "~    ╰──────────╯", status(" INSERT  f.go +", "5/5:4", 40), "",
		}},
		{"call that has to wrap", "\n", "", "if(", calls("f(one int, two int)", "one int"), 18, 8, []string{
			"  1 f(", "╭────────────────╮", "│ f(one int, two │", "│ int)           │", "╰────────────────╯", "~", " INSERT  f.go +", "",
		}},
		{"part of a long call", "\n", "", "if(", calls(long, "four int"), 18, 8, []string{
			"  1 f(", "╭────────────────╮", "│ int, three     │", "│ int, four int, │", "│ five int)      │", "╰────────────────╯", " INSERT  f.go +", "",
		}},
		{"note", "one\n", "", "llK", hover("func f()\n\nIt does."), 40, 9, []string{
			"  1 one", "~   ╭──────────╮", "~   │ func f() │", "~   │          │", "~   │ It does. │", "~   ╰──────────╯", "~",
			status(" NORMAL  f.go", "1/1:3", 40), "",
		}},
		{"note that has to wrap", "one\n", "", "K", hover("one two three four"), 16, 8, []string{
			"  1 one", "~ ╭────────────╮", "~ │ one two    │", "~ │ three four │", "~ ╰────────────╯", "~", " NORMAL  f.go", "",
		}},
		{"note that doesn't fit", "one\n", "", "K", hover("a\nb\nc\nd\ne"), 40, 7, []string{
			"  1 one", "~ ╭───╮", "~ │ a │", "~ │ b │", "~ ╰──…╯", status(" NORMAL  f.go", "1/1:1", 40), "",
		}},
		{"no room for a note", "one\n", "", "K", hover("a"), 40, 4, []string{
			"  1 one", "~", status(" NORMAL  f.go", "1/1:1", 40), "",
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			answers := map[string]string{}
			for k, v := range tt.answers {
				answers[k] = v
			}
			term := showCode(t, tt.w, tt.h, tt.content, tt.problems, tt.keys, answers)
			var got []string
			ok := func() bool { got = term.rows(); return slices.Equal(got, tt.want) }
			eventually(t, "the screen", ok)
			if !ok() {
				t.Errorf("screen shows\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(tt.want, "\n"))
			}
		})
	}
}

// The argument being typed stands out.
func TestCallColors(t *testing.T) {
	term := showCode(t, 40, 8, "\n", "", "if(", map[string]string{"textDocument/signatureHelp": `{"signatures":[{"label":"f(a, b)","parameters":[{"label":"a"}]}]}`})
	for x, want := range map[int]bool{6: false, 7: false, 8: true, 9: false, 11: false} { // in "f(a, b)"
		eventually(t, fmt.Sprintf("column %d", x), func() bool {
			return (term.GetCell(vt.Coord{X: vt.Col(x), Y: 2}).S.Attr()&vt.Reverse != 0) == want
		})
	}
}

func TestProblemColors(t *testing.T) {
	past := `{"severity":1,"range":{"start":{"line":2,"character":5},"end":{"line":2,"character":5}},"message":"m"}`
	term := showCode(t, 40, 6, "one\ntwo\nthree\n", undefined+","+unused+","+past, "", map[string]string{})
	tests := []struct {
		what       string
		x, y       int
		want       tcell.Style
		underlined bool
	}{
		{"line number of an error", 2, 0, failure, false},
		{"line number of a warning", 2, 1, warning, false},
		{"what is wrong", 4, 0, plain, true},
		{"the end of it", 6, 0, plain, true},
		{"what the error is", 9, 0, failure, false},
		{"text beside a problem", 5, 1, plain, false},
		{"one character", 6, 1, plain, true},
		{"what the warning is", 9, 1, warning, false},
	}
	for _, tt := range tests {
		eventually(t, tt.what, func() bool {
			st := term.GetCell(vt.Coord{X: vt.Col(tt.x), Y: vt.Row(tt.y)}).S
			return (tt.want == plain || st.Fg() == tt.want.GetForeground()) && st.Attr()&vt.Underline != 0 == tt.underlined
		})
	}
}

// The chosen suggestion, which Enter would take, stands out all the way across.
func TestSuggestionColors(t *testing.T) {
	tests := []struct {
		presses, x, y int
		chosen        bool
	}{
		{0, 4, 2, false}, {1, 4, 2, true}, {1, 10, 2, true}, {1, 4, 3, false}, {2, 4, 2, false}, {2, 10, 3, true},
	}
	for _, tt := range tests {
		term := showCode(t, 40, 9, "\n", "", "iP", map[string]string{"textDocument/completion": `[{"label":"Print","sortText":"1"},{"label":"Panic","sortText":"2"}]`})
		for range tt.presses {
			term.ed.HandleKey(editor.ParseKeys("<C-n>")[0])
		}
		draw(term.screen, term.ed)
		term.screen.Show()
		eventually(t, fmt.Sprint(tt), func() bool {
			return term.row(2) != "" && term.GetCell(vt.Coord{X: vt.Col(tt.x), Y: vt.Row(tt.y)}).S.Attr()&vt.Reverse != 0 == tt.chosen
		})
	}
}

// What the server is doing shows if there is room for it.
func TestBusyServer(t *testing.T) {
	tests := []struct {
		w    int
		want string
	}{{50, "gopls starting  1/1:1"}, {30, ""}}
	for _, tt := range tests {
		t.Chdir(t.TempDir())
		term := newTerminal(t, tt.w, 4, "")
		term.ed.StartServer = func([]string, string) (io.ReadWriteCloser, error) { return nil, os.ErrPermission }
		if err := term.ed.Open("f.go"); err != nil {
			t.Fatal(err)
		}
		term.ed.Do(func() {})
		draw(term.screen, term.ed)
		term.screen.Show()
		eventually(t, "the status bar", func() bool {
			row := term.row(2)
			return strings.Contains(row, "1/1:1") && strings.Contains(row, tt.want) && strings.Contains(row, "starting") == (tt.want != "")
		})
		term.ed.Do(<-term.ed.Tasks())
	}
}
