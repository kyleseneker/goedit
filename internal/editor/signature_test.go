package editor

import (
	"fmt"
	"strings"
	"testing"
)

// calling returns an editor whose server knows about calls. Each answer is
// about a function, with the argument that is being typed.
func calling(t *testing.T, marked string, all ...string) (*Editor, *fakeServer) {
	t.Helper()
	return coding(t, marked, answers{
		"initialize": `{"capabilities":{"positionEncoding":"utf-8","textDocumentSync":2,
			"signatureHelpProvider":{"triggerCharacters":["(",","]},"completionProvider":{}}}`,
		"textDocument/completion":    `[{"label":"add","insertText":"add("}]`,
		"textDocument/signatureHelp": strings.Join(all, "||"),
	})
}

// call is an answer about "add(a, b)".
func call(argument int) string {
	return fmt.Sprintf(`{"signatures":[{"label":"add(a, b)","parameters":[{"label":"a"},{"label":"b"}]}],"activeParameter":%d}`, argument)
}

// signed returns the signature on screen, with the current argument in "<>".
func signed(e *Editor) string {
	s, from, to := e.Signature()
	if from == to {
		return s
	}
	return s[:from] + "<" + s[from:to] + ">" + s[to:]
}

func TestSignature(t *testing.T) {
	const none = "null"
	first, second := call(0), call(1)
	tests := []struct {
		name    string
		answers []string
		keys    string
		want    string
		asked   int
	}{
		{"not yet", []string{first}, "iadd", "", 0},
		{"begun", []string{first}, "iadd(", "add(<a>, b)", 1},
		{"in the first", []string{first}, "iadd(1", "add(<a>, b)", 2},
		{"in the second", []string{first, second}, "iadd(,", "add(a, <b>)", 2},
		{"done", []string{first, none}, "iadd()", "", 2},
		{"and going on", []string{first, none}, "iadd() + 1", "", 2},
		{"moved back", []string{first, second, second, first}, "iadd(1,<Left>", "add(<a>, b)", 4},
		{"from a suggestion", []string{first}, "ia<Tab>", "add(<a>, b)", 1},
		{"from a mapping", []string{first}, ":imap x add(<Enter>ix", "add(<a>, b)", 1},
		{"next to one", []string{first}, "a<Right>", "", 0},
		{"not in a call", []string{none}, "i(", "", 1},
		{"refused", []string{first, "!no"}, "iadd(1", "", 2},
		{"nonsense", []string{first, "3"}, "iadd(1", "", 2},
		{"stopped", []string{first}, "iadd(<Esc>", "", 1},
		{"asked for by itself", []string{first}, "iadd<Esc>r(", "", 0},
		{"another window", []string{first}, "iadd(<Esc>:sp<Enter>i", "", 1},
		{"turned off", []string{first}, ":set nosuggest<Enter>iadd(", "", 0},
		{"by a macro", []string{first}, "qaiadd(<Esc>q@a", "", 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, s := calling(t, "|\nx\n", tt.answers...)
			typeSlowly(e, tt.keys)
			if got := signed(e); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
			if n := strings.Count(s.told(), "signatureHelp"); n != tt.asked {
				t.Errorf("it was asked %d times, want %d", n, tt.asked)
			}
		})
	}
}

// Answers may come after any amount of further typing.
func TestSignatureLate(t *testing.T) {
	first, second := call(0), call(1)
	tests := []struct {
		name    string
		answers []string
		keys    string
		want    string
	}{
		{"typed on", []string{first, second}, "iadd(1,", "add(a, <b>)"},
		{"typed on until it was done", []string{first, "null"}, "iadd(1)", ""},
		{"stopped", []string{first}, "iadd(<Esc>", ""},
		{"elsewhere", []string{first}, "iadd(<Esc>:e other.go<Enter>i", ""},
		{"without a server", []string{first}, "iadd(<Esc>:set nolsp<Enter>i", ""},
		{"restarted", []string{first}, "iadd(<Esc>:lsp restart<Enter>i", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, _ := calling(t, "|\nx\n", tt.answers...)
			typeKeys(e, tt.keys)
			settle(e)
			if got := signed(e); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
			// It isn't stuck waiting for an answer that never comes.
			if e.askingCall {
				t.Error("it is still asking")
			}
		})
	}
}
