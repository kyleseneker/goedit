package lsp

import (
	"encoding/json"
	"errors"
	"fmt"
	"testing"
)

// parseTest compares what is read from JSON, printed in short.
type parseTest struct{ name, in, want string }

func runParse(t *testing.T, parse func(json.RawMessage) (string, error), tests []parseTest) {
	t.Helper()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parse(json.RawMessage(tt.in))
			if err != nil {
				got = "error"
			}
			if got != tt.want {
				t.Errorf("got %s, want %s (%v)", got, tt.want, err)
			}
		})
	}
}

func TestEncoding(t *testing.T) {
	const line = "aé世👩\xffb" // 1, 2, 3, 4, 1 and 1 bytes; 1, 1, 1, 2, 1 and 1 units
	tests := []struct {
		e                 Encoding
		offset, character int
	}{
		{UTF8, 0, 0}, {UTF8, 6, 6}, {UTF8, 12, 14},
		{UTF16, 0, 0}, {UTF16, 1, 1}, {UTF16, 3, 2}, {UTF16, 6, 3}, {UTF16, 10, 5}, {UTF16, 11, 6}, {UTF16, 12, 7},
	}
	for _, tt := range tests {
		if got := tt.e.Character(line, tt.offset); got != tt.character {
			t.Errorf("%s: offset %d is character %d, want %d", tt.e, tt.offset, got, tt.character)
		}
		if got := tt.e.Offset(line, tt.character); got != tt.offset {
			t.Errorf("%s: character %d is at %d, want %d", tt.e, tt.character, got, tt.offset)
		}
	}
	for _, e := range []Encoding{UTF8, UTF16} {
		if e.Character(line, 99) != e.Character(line, 12) || e.Offset(line, 99) != 12 {
			t.Errorf("%s: the end of the line isn't the limit", e)
		}
	}
}

func TestParseLocations(t *testing.T) {
	const r = `{"start":{"line":1,"character":2},"end":{"line":1,"character":3}}`
	runParse(t, func(data json.RawMessage) (string, error) {
		all, err := ParseLocations(data)
		return fmt.Sprint(all), err
	}, []parseTest{
		{"null", `null`, "[]"},
		{"empty", ``, "[]"},
		{"one", `{"uri":"a","range":` + r + `}`, "[{a {{1 2} {1 3}}}]"},
		{"several", `[{"uri":"a","range":` + r + `},{"uri":"b"}]`, "[{a {{1 2} {1 3}}} {b {{0 0} {0 0}}}]"},
		{"links", `[{"targetUri":"a","targetSelectionRange":` + r + `}]`, "[{a {{1 2} {1 3}}}]"},
		{"nowhere", `[{}]`, "[]"},
		{"nonsense", `[3]`, "error"},
	})
}

func TestParseHover(t *testing.T) {
	runParse(t, func(data json.RawMessage) (string, error) { return ParseHover(data) }, []parseTest{
		{"null", `null`, ""},
		{"markup", `{"contents":{"kind":"markdown","value":"**a**\n"}}`, "**a**"},
		{"text", `{"contents":"a"}`, "a"},
		{"code and text", `{"contents":[{"language":"go","value":"x int"},"about x",""]}`, "```go\nx int\n```\n\nabout x"},
		{"nonsense", `3`, "error"},
	})
}

func TestParseSymbols(t *testing.T) {
	runParse(t, func(data json.RawMessage) (string, error) {
		all, err := ParseSymbols(data)
		s := ""
		for _, sym := range all {
			s += fmt.Sprintf("%d %s %s %s:%d;", sym.Depth, sym.Kind, sym.Name, sym.URI, sym.Range.Start.Line)
		}
		return s, err
	}, []parseTest{
		{"null", `null`, ""},
		{"flat", `[{"name":"f","kind":12,"location":{"uri":"a","range":{"start":{"line":4}}}}]`, "0 function f a:4;"},
		{"nested", `[{"name":"T","kind":23,"selectionRange":{"start":{"line":1}},"children":[{"name":"x","kind":8,"selectionRange":{"start":{"line":2}}}]},{"name":"?","kind":99}]`,
			"0 struct T :1;1 field x :2;0  ? :0;"},
		{"nonsense", `[3]`, "error"},
		{"nonsense inside", `[{"children":[3]}]`, "error"},
	})
}

func TestParseCompletions(t *testing.T) {
	runParse(t, func(data json.RawMessage) (string, error) {
		all, more, err := ParseCompletions(data)
		s := fmt.Sprint(more)
		for _, c := range all {
			s += " " + c.Label + "/" + c.KindName()
			if c.Edit != nil {
				s += fmt.Sprintf("=%s@%d-%d", c.Edit.NewText, c.Edit.Range.Start.Character, c.Edit.Range.End.Character)
			}
			if len(c.Raw) == 0 {
				return "", errors.New("the original is missing")
			}
		}
		return s, err
	}, []parseTest{
		{"null", `null`, "false"},
		{"list", `[{"label":"b","kind":3},{"label":"a","kind":99}]`, "false a/ b/function"},
		{"sorted by the server", `{"isIncomplete":true,"items":[{"label":"a","sortText":"2"},{"label":"b","sortText":"1"}]}`, "true b/ a/"},
		{"edit", `[{"label":"a","textEdit":{"newText":"ab","range":{"start":{"character":1},"end":{"character":2}}}}]`, "false a/=ab@1-2"},
		{"insert or replace", `[{"label":"a","textEdit":{"newText":"ab","insert":{},"replace":{"start":{"character":1},"end":{"character":4}}}}]`, "false a/=ab@1-4"},
		{"nonsense", `3`, "error"},
		{"nonsense in the list", `[3]`, "error"},
	})
}

func TestCompletionText(t *testing.T) {
	const suggest = `"command":{"title":"x","command":"editor.action.triggerSuggest"}`
	runParse(t, func(data json.RawMessage) (string, error) {
		c, err := ParseCompletion(data)
		before, after := c.Text()
		return fmt.Sprintf("%s|%s %v", before, after, c.Leads()), err
	}, []parseTest{
		{"label", `{"label":"a"}`, "a| false"},
		{"text", `{"label":"a","insertText":"b$1"}`, "b$1| false"},
		{"edit", `{"label":"a","insertText":"b","textEdit":{"newText":""}}`, "| false"},
		{"snippet", `{"label":"a","insertText":"b$1c","insertTextFormat":2}`, "b|c false"},
		{"snippet in an edit", `{"label":"a","textEdit":{"newText":"b$1c"},"insertTextFormat":2}`, "b|c false"},
		{"more to follow", `{"label":"a",` + suggest + `}`, "a| true"},
		{"another command", `{"label":"a","command":{"command":"b"}}`, "a| false"},
	})
}

func TestParseSignature(t *testing.T) {
	runParse(t, func(data json.RawMessage) (string, error) {
		s, err := ParseSignature(data)
		return s.Label[:s.From] + "<" + s.Label[s.From:s.To] + ">" + s.Label[s.To:], err
	}, []parseTest{
		{"null", `null`, "<>"},
		{"none", `{"signatures":[]}`, "<>"},
		{"no arguments", `{"signatures":[{"label":"f()"}]}`, "<>f()"},
		{"the first by default", `{"signatures":[{"label":"f(a, b)","parameters":[{"label":"a"},{"label":"b"}]}]}`, "f(<a>, b)"},
		{"the second", `{"signatures":[{"label":"f(a, b)","parameters":[{"label":"a"},{"label":"b"}]}],"activeParameter":1}`, "f(a, <b>)"},
		{"as it says itself", `{"signatures":[{"label":"f(a, b)","parameters":[{"label":"a"},{"label":"b"}],"activeParameter":1}],"activeParameter":0}`, "f(a, <b>)"},
		{"beyond the last", `{"signatures":[{"label":"f(a)","parameters":[{"label":"a"}]}],"activeParameter":1}`, "<>f(a)"},
		{"none of them", `{"signatures":[{"label":"f(a)","parameters":[{"label":"a"}]}],"activeParameter":-1}`, "<>f(a)"},
		{"by place", `{"signatures":[{"label":"é𝄞(a, b)","parameters":[{"label":[4,5]},{"label":[7,8]}]}],"activeParameter":1}`, "é𝄞(a, <b>)"},
		{"named like the function", `{"signatures":[{"label":"a(a)","parameters":[{"label":"a"}]}]}`, "a(<a>)"},
		{"named alike", `{"signatures":[{"label":"f(int, int)","parameters":[{"label":"int"},{"label":"int"}]}],"activeParameter":1}`, "f(int, <int>)"},
		{"not in there", `{"signatures":[{"label":"f(a)","parameters":[{"label":"x"},{"label":3}]}]}`, "<>f(a)"},
		{"place outside", `{"signatures":[{"label":"f(a)","parameters":[{"label":[9,12]}]}]}`, "<>f(a)"},
		{"the best of several", `{"signatures":[{"label":"f()"},{"label":"f(a)","parameters":[{"label":"a"}]}],"activeSignature":1}`, "f(<a>)"},
		{"best of none", `{"signatures":[{"label":"f()"}],"activeSignature":7}`, "<>f()"},
		{"several lines", `{"signatures":[{"label":"f(\n\ta)","parameters":[{"label":"a"}]}]}`, "f(  <a>)"},
		{"nonsense", `3`, "error"},
	})
}

func TestBefore(t *testing.T) {
	at := Position{Line: 2, Character: 3}
	tests := []struct {
		line, character int
		want            bool
	}{{1, 9, true}, {2, 2, true}, {2, 3, false}, {2, 4, false}, {3, 0, false}}
	for _, tt := range tests {
		if p := (Position{tt.line, tt.character}); p.Before(at) != tt.want {
			t.Errorf("%v before %v is %v", p, at, !tt.want)
		}
	}
}

func TestWorkspaceEdit(t *testing.T) {
	const edits = `[{"newText":"x"}]`
	runParse(t, func(data json.RawMessage) (string, error) {
		var w WorkspaceEdit
		if err := json.Unmarshal(data, &w); err != nil {
			return "", err
		}
		files, err := w.Files()
		s := ""
		for _, f := range files {
			s += fmt.Sprintf("%s:%d ", f.URI, len(f.Edits))
			if f.Version != 0 {
				s += fmt.Sprintf("v%d ", f.Version)
			}
		}
		return s, err
	}, []parseTest{
		{"nothing", `{}`, ""},
		{"changes", `{"changes":{"b":` + edits + `,"a":` + edits + `}}`, "a:1 b:1 "},
		{"documents", `{"changes":{"z":[]},"documentChanges":[{"textDocument":{"uri":"b"},"edits":` + edits + `},{"textDocument":{"uri":"a"},"edits":[]}]}`, "b:1 a:0 "},
		{"versions", `{"documentChanges":[{"textDocument":{"uri":"a","version":3}},{"textDocument":{"uri":"b","version":null}},{"textDocument":{"uri":"c","version":-1}}]}`,
			"a:0 v3 b:0 c:0 "},
		{"the same file twice", `{"documentChanges":[{"textDocument":{"uri":"a"},"edits":` + edits + `},{"textDocument":{"uri":"a"},"edits":[]}]}`, "a:1 a:0 "},
		{"new files", `{"documentChanges":[{"kind":"create","uri":"a"}]}`, "error"},
	})
}

func TestParseActions(t *testing.T) {
	runParse(t, func(data json.RawMessage) (string, error) {
		all, err := ParseActions(data)
		s := ""
		for _, a := range all {
			s += a.Title
			if a.Edit != nil {
				s += "+edit"
			}
			if a.Command != nil {
				s += "+" + a.Command.Command
			}
			if a.Disabled {
				s += "+disabled"
			}
			s += ";"
		}
		return s, err
	}, []parseTest{
		{"null", `null`, ""},
		{"edit", `[{"title":"Fix","edit":{}}]`, "Fix+edit;"},
		{"command", `[{"title":"Run","command":"go.run","arguments":[1]}]`, "Run+go.run;"},
		{"both", `[{"title":"Fix","edit":{},"command":{"title":"x","command":"go.fix"}}]`, "Fix+edit+go.fix;"},
		{"disabled", `[{"title":"No","disabled":{"reason":"x"}}]`, "No+disabled;"},
		{"nonsense", `[3]`, "error"},
		{"nonsense command", `[{"command":3}]`, "error"},
	})
}
