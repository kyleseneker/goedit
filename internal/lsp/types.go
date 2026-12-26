package lsp

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// Position is a place in a file. Character counts in units that depend on what
// was agreed with the server: see Encoding.
type Position struct {
	Line      int `json:"line"`
	Character int `json:"character"`
}

// Before reports whether p comes before q.
func (p Position) Before(q Position) bool {
	return p.Line < q.Line || p.Line == q.Line && p.Character < q.Character
}

type Range struct {
	Start Position `json:"start"`
	End   Position `json:"end"`
}

type Location struct {
	URI   string `json:"uri"`
	Range Range  `json:"range"`
}

type TextEdit struct {
	Range   Range  `json:"range"`
	NewText string `json:"newText"`
}

// Severity says how bad a diagnostic is.
type Severity int

const (
	SeverityError Severity = iota + 1
	SeverityWarning
	SeverityInfo
	SeverityHint
)

type Diagnostic struct {
	Range    Range    `json:"range"`
	Severity Severity `json:"severity,omitempty"`
	Message  string   `json:"message"`
	Source   string   `json:"source,omitempty"`

	// Kept only to give back when asking for ways to fix it.
	Code json.RawMessage `json:"code,omitempty"`
	Data json.RawMessage `json:"data,omitempty"`
}

type PublishDiagnostics struct {
	URI         string       `json:"uri"`
	Diagnostics []Diagnostic `json:"diagnostics"`
}

// Encoding is how a server counts characters within a line.
type Encoding string

const (
	UTF8  Encoding = "utf-8"
	UTF16 Encoding = "utf-16" // what servers use unless they agree to better
)

// Character converts a byte offset in a line to a server's count.
func (e Encoding) Character(line string, offset int) int {
	n := 0
	for _, r := range line[:min(offset, len(line))] {
		n += e.size(r)
	}
	return n
}

// size returns how much a character counts for. Bytes that aren't text arrive
// at the server as U+FFFD, so they count as that.
func (e Encoding) size(r rune) int {
	if e == UTF8 {
		return utf8.RuneLen(r)
	}
	return utf16.RuneLen(r)
}

// Offset converts a server's count to a byte offset in a line.
func (e Encoding) Offset(line string, character int) int {
	i := 0
	for i < len(line) && character > 0 {
		r, n := utf8.DecodeRuneInString(line[i:])
		character -= e.size(r)
		i += n
	}
	return i
}

// ParseLocations reads the places in an answer, which may hold one, several,
// or links to them.
func ParseLocations(data json.RawMessage) ([]Location, error) {
	type link struct {
		Location
		TargetURI   string `json:"targetUri"`
		TargetRange Range  `json:"targetSelectionRange"`
	}
	links, err := oneOrMore[link](data)
	var all []Location
	for _, l := range links {
		if l.TargetURI != "" {
			l.Location = Location{l.TargetURI, l.TargetRange}
		}
		if l.URI != "" {
			all = append(all, l.Location)
		}
	}
	return all, err
}

// oneOrMore reads a value that may or may not come in a list. null gives none.
func oneOrMore[T any](data json.RawMessage) ([]T, error) {
	data = bytes.TrimSpace(data)
	if len(data) == 0 || string(data) == "null" {
		return nil, nil
	}
	var all []T
	if data[0] == '[' {
		return all, json.Unmarshal(data, &all)
	}
	all = make([]T, 1)
	return all, json.Unmarshal(data, &all[0])
}

// ParseHover reads the text of a hover, as Markdown.
func ParseHover(data json.RawMessage) (string, error) {
	var hover struct {
		Contents json.RawMessage `json:"contents"`
	}
	if err := json.Unmarshal(data, &hover); err != nil {
		return "", err
	}
	parts, err := oneOrMore[json.RawMessage](hover.Contents)
	var all []string
	for _, part := range parts {
		var s string
		var marked struct{ Language, Value string }
		if json.Unmarshal(part, &s) != nil && json.Unmarshal(part, &marked) == nil {
			s = marked.Value
			if marked.Language != "" {
				s = "```" + marked.Language + "\n" + s + "\n```"
			}
		}
		if s = strings.TrimSpace(s); s != "" {
			all = append(all, s)
		}
	}
	return strings.Join(all, "\n\n"), err
}

// Symbol is something with a name in the code.
type Symbol struct {
	Name     string
	Kind     string // such as "function"
	Depth    int    // how many other symbols it is inside
	Location        // the URI is empty if it is the file that was asked about
}

var symbolKinds = []string{
	"", "file", "module", "namespace", "package", "class", "method", "property", "field", "constructor", "enum",
	"interface", "function", "variable", "constant", "string", "number", "boolean", "array", "object", "key", "null",
	"enum member", "struct", "event", "operator", "type parameter",
}

func kindName(names []string, kind int) string {
	if kind < 0 || kind >= len(names) {
		return ""
	}
	return names[kind]
}

// ParseSymbols reads a list of symbols, with those inside others following
// them.
func ParseSymbols(data json.RawMessage) ([]Symbol, error) {
	type symbol struct {
		Name     string            `json:"name"`
		Kind     int               `json:"kind"`
		Location Location          `json:"location"`
		Range    *Range            `json:"selectionRange"`
		Children []json.RawMessage `json:"children"`
	}
	var all []Symbol
	var add func(items []json.RawMessage, depth int) error
	add = func(items []json.RawMessage, depth int) error {
		for _, item := range items {
			var s symbol
			if err := json.Unmarshal(item, &s); err != nil {
				return err
			}
			if s.Range != nil {
				s.Location.Range = *s.Range
			}
			all = append(all, Symbol{s.Name, kindName(symbolKinds, s.Kind), depth, s.Location})
			if err := add(s.Children, depth+1); err != nil {
				return err
			}
		}
		return nil
	}
	items, err := oneOrMore[json.RawMessage](data)
	return all, errors.Join(err, add(items, 0))
}

// Completion is a suggestion for what to type.
type Completion struct {
	Label  string     `json:"label"`
	Detail string     `json:"detail"`
	Kind   int        `json:"kind"`
	Sort   string     `json:"sortText"`
	Filter string     `json:"filterText"`
	Insert string     `json:"insertText"`
	Edit   *TextEdit  `json:"-"`
	More   []TextEdit `json:"additionalTextEdits"` // elsewhere, such as an import
	Format int        `json:"insertTextFormat"`
	Then   Command    `json:"command"`

	Raw json.RawMessage `json:"-"` // for asking the server for the rest of it
}

var completionKinds = []string{
	"", "text", "method", "function", "constructor", "field", "variable", "class", "interface", "module", "property",
	"unit", "value", "enum", "keyword", "snippet", "color", "file", "reference", "folder", "enum member", "constant",
	"struct", "event", "operator", "type parameter",
}

// KindName describes what is being suggested.
func (c Completion) KindName() string { return kindName(completionKinds, c.Kind) }

// Text returns what a suggestion puts in place of the word, as what goes before
// the cursor and what goes after it.
func (c Completion) Text() (before, after string) {
	s := cmp.Or(c.Insert, c.Label)
	if c.Edit != nil {
		s = c.Edit.NewText
	}
	if c.Format == 2 {
		return ParseSnippet(s)
	}
	return s, ""
}

// Leads reports whether there will be more to suggest after this, such as what
// a property can be after its name.
func (c Completion) Leads() bool { return c.Then.Command == "editor.action.triggerSuggest" }

// ParseCompletions reads suggestions, best first. incomplete means that there
// would be others after typing more.
func ParseCompletions(data json.RawMessage) (all []Completion, incomplete bool, err error) {
	var list struct {
		Incomplete bool              `json:"isIncomplete"`
		Items      []json.RawMessage `json:"items"`
	}
	if bytes.HasPrefix(bytes.TrimSpace(data), []byte("[")) {
		err = json.Unmarshal(data, &list.Items)
	} else {
		err = json.Unmarshal(data, &list)
	}
	for _, item := range list.Items {
		c, itemErr := ParseCompletion(item)
		if itemErr != nil {
			return nil, false, itemErr
		}
		all = append(all, c)
	}
	slices.SortStableFunc(all, func(a, b Completion) int {
		return cmp.Compare(cmp.Or(a.Sort, a.Label), cmp.Or(b.Sort, b.Label))
	})
	return all, list.Incomplete, err
}

// ParseCompletion reads a single suggestion.
func ParseCompletion(data json.RawMessage) (Completion, error) {
	c := struct {
		Completion
		Edit *struct {
			TextEdit
			Replace *Range `json:"replace"`
		} `json:"textEdit"`
	}{}
	if err := json.Unmarshal(data, &c); err != nil {
		return Completion{}, err
	}
	if c.Edit != nil {
		if c.Edit.Replace != nil {
			c.Edit.Range = *c.Edit.Replace
		}
		c.Completion.Edit = &c.Edit.TextEdit
	}
	c.Raw = data
	return c.Completion, nil
}

// Signature is how to call a function.
type Signature struct {
	Label    string // such as "add(a int, b int)"
	From, To int    // where the argument being typed is in that, if it is known
}

// ParseSignature reads what a server says about a call. If there are several
// functions of that name, it is about the one that fits best. The label is
// empty if there is no call.
func ParseSignature(data json.RawMessage) (Signature, error) {
	var help struct {
		Signatures []struct {
			Label      string
			Parameters []struct{ Label json.RawMessage }
			Active     *int `json:"activeParameter"`
		}
		Best   int  `json:"activeSignature"`
		Active *int `json:"activeParameter"`
	}
	if err := json.Unmarshal(data, &help); err != nil || len(help.Signatures) == 0 {
		return Signature{}, err
	}
	if help.Best < 0 || help.Best >= len(help.Signatures) {
		help.Best = 0
	}
	s := help.Signatures[help.Best]
	out := Signature{Label: strings.NewReplacer("\n", " ", "\t", " ").Replace(s.Label)}
	active := 0
	if n := cmp.Or(s.Active, help.Active); n != nil {
		active = *n
	}
	at := strings.Index(s.Label, "(") + 1 // the name may look like an argument
	for i, p := range s.Parameters {
		var span []int
		var name string
		from, to := at, at
		if json.Unmarshal(p.Label, &span) == nil && len(span) == 2 {
			from, to = UTF16.Offset(s.Label, span[0]), UTF16.Offset(s.Label, span[1])
		} else if json.Unmarshal(p.Label, &name) == nil && strings.Contains(s.Label[at:], name) {
			from += strings.Index(s.Label[at:], name)
			to = from + len(name)
		}
		if i == active && from < to {
			out.From, out.To = from, to
		}
		at = max(at, to)
	}
	return out, nil
}

// WorkspaceEdit is a change to any number of files.
type WorkspaceEdit struct {
	Changes  map[string][]TextEdit `json:"changes"`
	Document []struct {
		Kind         string `json:"kind"` // set if this isn't about text
		TextDocument struct {
			URI     string `json:"uri"`
			Version int    `json:"version"`
		} `json:"textDocument"`
		Edits []TextEdit `json:"edits"`
	} `json:"documentChanges"`
}

// FileEdits are the changes to one file.
type FileEdits struct {
	URI     string
	Version int // of the text they are for, or 0 if the server doesn't say
	Edits   []TextEdit
}

// Files returns the changes for each file, in a fixed order. A file that comes
// up again has the later changes made to the result of the earlier ones. It
// fails if the edit also wants to create, rename or delete files.
func (w WorkspaceEdit) Files() ([]FileEdits, error) {
	var all []FileEdits
	for _, d := range w.Document {
		if d.Kind != "" {
			return nil, errors.New("this would " + d.Kind + " files, which isn't supported")
		}
		all = append(all, FileEdits{d.TextDocument.URI, max(0, d.TextDocument.Version), d.Edits})
	}
	if len(all) == 0 {
		for uri, edits := range w.Changes {
			all = append(all, FileEdits{URI: uri, Edits: edits})
		}
		slices.SortFunc(all, func(a, b FileEdits) int { return cmp.Compare(a.URI, b.URI) })
	}
	return all, nil
}

// Command is something to ask the server to do.
type Command struct {
	Title     string            `json:"title,omitempty"`
	Command   string            `json:"command"`
	Arguments []json.RawMessage `json:"arguments,omitempty"`
}

// Action is a change the server offers to make.
type Action struct {
	Title    string
	Edit     *WorkspaceEdit
	Command  *Command
	Disabled bool

	Raw json.RawMessage // for asking the server for the rest of it
}

// ParseActions reads a list of actions, some of which may be bare commands.
func ParseActions(data json.RawMessage) ([]Action, error) {
	items, err := oneOrMore[json.RawMessage](data)
	var all []Action
	for _, item := range items {
		a, itemErr := ParseAction(item)
		if itemErr != nil {
			return nil, itemErr
		}
		all = append(all, a)
	}
	return all, err
}

// ParseAction reads a single action.
func ParseAction(data json.RawMessage) (Action, error) {
	var a struct {
		Title    string          `json:"title"`
		Edit     *WorkspaceEdit  `json:"edit"`
		Command  json.RawMessage `json:"command"`
		Disabled *struct{}       `json:"disabled"`
	}
	if err := json.Unmarshal(data, &a); err != nil {
		return Action{}, err
	}
	out := Action{Title: a.Title, Edit: a.Edit, Disabled: a.Disabled != nil, Raw: data}
	var name string
	switch {
	case len(a.Command) == 0:
		return out, nil
	case json.Unmarshal(a.Command, &name) == nil: // the whole thing is a command
		out.Command = &Command{}
		return out, json.Unmarshal(data, out.Command)
	default:
		out.Command = &Command{}
		return out, json.Unmarshal(a.Command, out.Command)
	}
}
