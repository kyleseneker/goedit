package editor

import (
	"cmp"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/kyleseneker/goedit/internal/buffer"
	"github.com/kyleseneker/goedit/internal/lsp"
	"github.com/kyleseneker/goedit/internal/syntax"
)

// codeActions are the commands that need a language server.
func codeActions() map[string]action {
	goes := func(capability, method, what string) action {
		return action{run: func(e *Editor, v *View, _ command) { e.askWhere(v, capability, method, what, nil) }}
	}
	return map[string]action{
		"gd":    goes("definitionProvider", "textDocument/definition", "definitions"),
		"<C-]>": goes("definitionProvider", "textDocument/definition", "definitions"),
		"gD":    goes("declarationProvider", "textDocument/declaration", "declarations"),
		"gy":    goes("typeDefinitionProvider", "textDocument/typeDefinition", "types"),
		"gI":    goes("implementationProvider", "textDocument/implementation", "implementations"),
		"gr":    goes("referencesProvider", "textDocument/references", "references"),
		"K":     {run: func(e *Editor, v *View, _ command) { e.explain(v) }},
		"]d":    {run: nextProblem(1)},
		"[d":    {run: nextProblem(-1)},
	}
}

func (s *server) place(v *View) map[string]any {
	return map[string]any{"position": s.toServer(v.File, v.Cursor)}
}

// placeOf returns the parameters for asking about the cursor.
func (e *Editor) placeOf(v *View) map[string]any {
	if s := v.doc.server; s.ready() {
		return s.place(v)
	}
	return nil // ask will refuse
}

// askWhere goes to the place that a server gives, or lists them if there are
// several. If there is a split, it makes a new window for that.
func (e *Editor) askWhere(v *View, capability, method, what string, split func() bool) {
	params := e.placeOf(v)
	if method == "textDocument/references" && params != nil {
		params["context"] = map[string]bool{"includeDeclaration": true}
	}
	s, here := v.doc.server, e.staying()
	e.ask(v.File, capability, method, params, func(answer json.RawMessage) {
		all, err := lsp.ParseLocations(answer)
		var places []choice
		if len(all) > 1 {
			places = e.choices(s, all)
		}
		switch {
		case !here():
		case err != nil:
			e.fail(err.Error())
		case len(all) == 0:
			e.info("No " + what + " found")
		case split != nil && !split():
		case len(places) > 1:
			e.pickPlace(strings.ToUpper(what[:1])+what[1:], places)
		case len(places) == 1: // the others were the same, or can't be read
			if e.goTo(places[0].path, buffer.Pos{}) {
				e.View().arriveAt(places[0].from)
			}
		default:
			e.goToLocation(s, all[0])
		}
	})
}

func (e *Editor) goToLocation(s *server, l lsp.Location) {
	path, err := lsp.Path(l.URI)
	if err != nil {
		e.fail(err.Error())
		return
	}
	if e.goTo(short(path), buffer.Pos{}) {
		v := e.View()
		v.arriveAt(s.fromServer(v.File, l.Range.Start))
	}
}

// choices lists places along with the text that is there.
func (e *Editor) choices(s *server, all []lsp.Location) []choice {
	type place struct {
		file     *File
		from, to buffer.Pos
	}
	var out []choice
	var loaded []*File
	files, seen := map[string]*File{}, map[place]bool{} // a file may come up under several names
	for _, l := range all {
		path, err := lsp.Path(l.URI)
		if err != nil {
			continue
		}
		f := files[path]
		if f == nil {
			f = cmp.Or(e.opened(path), withPath(loaded, path))
		}
		if f == nil {
			b, err := buffer.Load(path)
			if err != nil {
				continue
			}
			f = &File{Buffer: b}
			loaded = append(loaded, f)
		}
		files[path] = f
		from, to := s.fromServer(f, l.Range.Start), s.fromServer(f, l.Range.End)
		if seen[place{f, from, to}] {
			continue
		}
		seen[place{f, from, to}] = true
		out = append(out, choice{
			text: fmt.Sprintf("%s:%d: %s", short(f.Path), from.Line+1, strings.TrimSpace(f.Line(from.Line))),
			path: short(f.Path), placed: true, from: from, to: to,
		})
	}
	return out
}

// PopupLine is a line of a note and how to color it.
type PopupLine struct {
	Text  string
	Spans []syntax.Span
}

// Popup returns a note to show beside the cursor until the next key, if there
// is one.
func (e *Editor) Popup() []PopupLine { return e.popup }

// explain shows what a server knows about the thing under the cursor, after
// anything that is wrong with it.
func (e *Editor) explain(v *View) {
	here := e.staying()
	e.ask(v.File, "hoverProvider", "textDocument/hover", e.placeOf(v), func(answer json.RawMessage) {
		s, err := lsp.ParseHover(answer)
		var all []PopupLine
		for _, p := range v.problemsUnder(v.Cursor) {
			all = append(all, PopupLine{Text: p.Message}, PopupLine{})
		}
		all = append(all, note(s)...)
		switch {
		case !here():
		case err != nil:
			e.fail(err.Error())
		case len(all) == 0:
			e.info("Nothing is known about this")
		default:
			e.popup = all
		}
	})
}

var (
	markdownLink   = regexp.MustCompile(`\[([^\[\]]+)\]\([^()]*\)`)
	markdownEscape = regexp.MustCompile("\\\\([!-/:-@\\[-`{-~])")
)

// note lays out Markdown for a popup, without the marks that say how it should
// look.
func note(markdown string) []PopupLine {
	var all []PopupLine
	var code *syntax.Language
	var st syntax.State
	inCode := false
	for line := range strings.SplitSeq(markdown, "\n") {
		if name, ok := strings.CutPrefix(strings.TrimSpace(line), "```"); ok {
			inCode, code, st = !inCode, syntax.Named(name), syntax.State{}
			continue
		}
		l := PopupLine{Text: line}
		switch {
		case inCode && code != nil:
			l.Spans, st = code.Line(line, st)
		case inCode:
		case strings.Trim(line, "-*_ ") == "" && line != "": // a rule
			l.Text = ""
		default:
			l.Text = markdownEscape.ReplaceAllString(markdownLink.ReplaceAllString(line, "$1"), "$1")
			l.Spans, _ = syntax.Named("markdown").Line(l.Text, syntax.State{})
		}
		if n := len(all); l.Text != "" || n > 0 && all[n-1].Text != "" { // one blank line at a time
			all = append(all, l)
		}
	}
	return all
}

// pickSymbol lists the names defined in a file.
func (e *Editor) pickSymbol() {
	v := e.View()
	s, here := v.doc.server, e.staying()
	e.ask(v.File, "documentSymbolProvider", "textDocument/documentSymbol", map[string]any{}, func(answer json.RawMessage) {
		all, err := lsp.ParseSymbols(answer)
		switch {
		case !here():
			return
		case err != nil:
			e.fail(err.Error())
			return
		}
		var out []choice
		for _, sym := range all {
			out = append(out, choice{
				text: strings.Repeat("  ", sym.Depth) + sym.Name + "  " + sym.Kind,
				path: v.Path, placed: true, from: s.fromServer(v.File, sym.Range.Start), to: s.fromServer(v.File, sym.Range.End),
			})
		}
		e.pick("Symbols", out)
	})
}

// pickProjectSymbol searches for a name anywhere in the project.
func (e *Editor) pickProjectSymbol() {
	s := e.View().doc.server
	if !e.offers(e.View().File, "workspaceSymbolProvider") {
		return
	}
	p := e.pick("Project symbols", nil)
	p.search = func(query string) {
		p.busy = true
		e.call(s, patience, "workspace/symbol", map[string]string{"query": query}, func(answer json.RawMessage, err error) {
			if p.input.text != query {
				return // there is a newer one on its way
			}
			all, parseErr := lsp.ParseSymbols(answer)
			if err != nil || parseErr != nil {
				p.busy = false
				return
			}
			var symbols []choice
			for _, sym := range all {
				path, err := lsp.Path(sym.URI)
				if err != nil {
					continue
				}
				symbols = append(symbols, choice{text: sym.Name + "  " + sym.Kind + "  " + short(path), path: short(path), run: func() {
					e.goToLocation(s, sym.Location)
				}})
			}
			e.arrived(p, symbols)
		})
	}
	p.again = func() { p.search(p.input.text) }
	p.search("")
}

// rename asks for a new name for what is under the cursor.
func (e *Editor) rename() {
	v := e.View()
	pattern, from := v.wordPattern()
	if pattern == "" {
		e.fail(noWord)
		return
	}
	if !e.offers(v.File, "renameProvider") {
		return
	}
	old := v.Slice(from, v.runEnd(from, false))
	s, params := v.doc.server, e.placeOf(v)
	e.prompt = &prompt{label: "Rename to: ", text: old, cursor: len(old), submit: func(name string) {
		if name == "" || name == old {
			return
		}
		params["newName"] = name
		steady := e.steady()
		e.ask(v.File, "renameProvider", "textDocument/rename", params, func(answer json.RawMessage) {
			var w lsp.WorkspaceEdit
			if err := json.Unmarshal(answer, &w); err != nil {
				e.fail(err.Error())
				return
			}
			e.propose("Rename "+old+" to "+name, e.serverEdits(s, w, steady), func() {})
		})
	}}
}

const formatting = "documentFormattingProvider"

func (e *Editor) formatFile() {
	if v := e.View(); e.offers(v.File, formatting) {
		s, steady := v.doc.server, v.steady()
		e.format(v.File, patience, func(edits []lsp.TextEdit, err error) {
			if err == nil && steady() { // otherwise these would go in the wrong places
				err = e.applyEdits(s, v.File, edits)
			}
			if err != nil {
				e.fail(s.name + ": " + oneLine(err.Error()))
			}
		})
	}
}

// format asks a file's server, which must offer that, how to lay it out.
func (e *Editor) format(f *File, limit time.Duration, then func([]lsp.TextEdit, error)) {
	e.sync(f)
	step := f.TabWidth
	if f.ExpandTab { // servers take this to be how far to indent
		step = f.ShiftWidth
	}
	e.call(f.doc.server, limit, "textDocument/formatting", map[string]any{
		"textDocument": f.id(), "options": map[string]any{"tabSize": step, "insertSpaces": f.ExpandTab},
	}, func(answer json.RawMessage, err error) {
		var edits []lsp.TextEdit
		if err == nil {
			err = json.Unmarshal(answer, &edits)
		}
		then(edits, err)
	})
}

// fix lists changes that the server offers to make at the cursor.
func (e *Editor) fix() {
	v := e.View()
	s, here, steady := v.doc.server, e.staying(), e.steady()
	var params map[string]any
	if s.ready() {
		about := []lsp.Diagnostic{}
		for _, p := range v.ProblemsAt(v.Cursor.Line) {
			about = append(about, p.original)
		}
		at := s.toServer(v.File, v.Cursor)
		params = map[string]any{"range": lsp.Range{Start: at, End: at}, "context": map[string]any{"diagnostics": about}}
	}
	e.ask(v.File, "codeActionProvider", "textDocument/codeAction", params, func(answer json.RawMessage) {
		all, err := lsp.ParseActions(answer)
		switch {
		case !here():
			return
		case err != nil:
			e.fail(err.Error())
			return
		}
		var out []choice
		for _, a := range all {
			if !a.Disabled {
				out = append(out, choice{text: a.Title, run: func() { e.carryOut(s, a, steady) }})
			}
		}
		if len(out) == 0 {
			e.info("Nothing to suggest here")
			return
		}
		e.pick("Actions", out)
	})
}

// carryOut makes a change that a server offered. steady is about when it did.
func (e *Editor) carryOut(s *server, a lsp.Action, steady func(*File) bool) {
	if a.Edit == nil && a.Command == nil && s.CanResolve("codeActionProvider") {
		e.call(s, patience, "codeAction/resolve", a.Raw, func(answer json.RawMessage, err error) {
			if err == nil {
				a, err = lsp.ParseAction(answer)
			}
			switch {
			case err != nil:
				e.fail(s.name + ": " + oneLine(err.Error()))
			case a.Edit == nil && a.Command == nil:
				e.fail(s.name + " didn't say how")
			default:
				e.carryOut(s, a, steady)
			}
		})
		return
	}
	command := func() {
		if a.Command == nil {
			return
		}
		a.Command.Title = ""
		e.call(s, patience, "workspace/executeCommand", a.Command, func(_ json.RawMessage, err error) {
			if err != nil {
				e.fail(s.name + ": " + oneLine(err.Error()))
			}
		})
	}
	if a.Edit == nil {
		command()
		return
	}
	e.propose(a.Title, e.serverEdits(s, *a.Edit, steady), command)
}
