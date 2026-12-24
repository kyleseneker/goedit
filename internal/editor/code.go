package editor

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/kyleseneker/goedit/internal/buffer"
	"github.com/kyleseneker/goedit/internal/lsp"
	"github.com/kyleseneker/goedit/internal/syntax"
)

// codeActions are the commands that need a language server.
func codeActions() map[string]action {
	goes := func(capability, method, what string) action {
		return action{run: func(e *Editor, v *View, _ command) { e.askWhere(v, capability, method, what) }}
	}
	return map[string]action{
		"gd": goes("definitionProvider", "textDocument/definition", "definitions"),
		"gD": goes("declarationProvider", "textDocument/declaration", "declarations"),
		"gy": goes("typeDefinitionProvider", "textDocument/typeDefinition", "types"),
		"gI": goes("implementationProvider", "textDocument/implementation", "implementations"),
		"gr": goes("referencesProvider", "textDocument/references", "references"),
		"K":  {run: func(e *Editor, v *View, _ command) { e.explain(v) }},
		"]d": {run: nextProblem(1)},
		"[d": {run: nextProblem(-1)},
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
// several.
func (e *Editor) askWhere(v *View, capability, method, what string) {
	params := e.placeOf(v)
	if method == "textDocument/references" && params != nil {
		params["context"] = map[string]bool{"includeDeclaration": true}
	}
	s, here := v.doc.server, e.staying()
	e.ask(v.File, capability, method, params, func(answer json.RawMessage) {
		all, err := lsp.ParseLocations(answer)
		switch {
		case !here():
		case err != nil:
			e.fail(err.Error())
		case len(all) == 0:
			e.info("No " + what + " found")
		case len(all) == 1:
			e.goToLocation(s, all[0])
		default:
			e.pickPlace(strings.ToUpper(what[:1])+what[1:], e.choices(s, all))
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
		v.moveTo(s.fromServer(v.File, l.Range.Start))
		v.cursorAtRow(v.height / 3)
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
			p.busy = false
			all, parseErr := lsp.ParseSymbols(answer)
			if err != nil || parseErr != nil {
				return
			}
			p.all = nil
			for _, sym := range all {
				path, err := lsp.Path(sym.URI)
				if err != nil {
					continue
				}
				p.all = append(p.all, choice{text: sym.Name + "  " + sym.Kind + "  " + short(path), path: short(path), run: func() {
					e.goToLocation(s, sym.Location)
				}})
			}
			p.filter()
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
			_ = e.applyEverywhere(s, w, steady)
		})
	}}
}

// applyEverywhere makes a server's changes to any number of files, or none of
// them if there is anything wrong. Files that weren't open are opened, so that
// nothing is written before the user says so. steady reports whether a file is
// still as it was when the server was asked.
func (e *Editor) applyEverywhere(s *server, w lsp.WorkspaceEdit, steady func(*File) bool) error {
	targets, err := e.rehearse(s, w, steady)
	if err != nil {
		e.fail(oneLine(err.Error()))
		return err
	}
	places, files := 0, map[*File]bool{}
	for _, t := range targets {
		if !slices.Contains(e.files, t.file) {
			e.files = append(e.files, t.file)
		}
		_ = e.applyEdits(s, t.file, t.edits) // it went well on the copy
		places += len(t.edits)
		files[t.file] = true
	}
	switch {
	case places == 0:
		e.info("Nothing to change")
	case len(files) > 1:
		e.info(fmt.Sprintf("Changed %s in %s (:wa saves them)", plural(places, "place"), plural(len(files), "file")))
	default:
		e.info("Changed " + plural(places, "place"))
	}
	return nil
}

type target struct {
	file  *File
	edits []lsp.TextEdit
}

// rehearse finds the files that a server wants to change, and tries it out on
// copies of them.
func (e *Editor) rehearse(s *server, w lsp.WorkspaceEdit, steady func(*File) bool) ([]target, error) {
	if !slices.Contains(e.servers, s) {
		return nil, errors.New(s.name + " is no longer running")
	}
	changes, err := w.Files()
	if err != nil {
		return nil, err
	}
	// A file may be listed under several names, such as by way of a symlink and
	// without it. Only one can count, or it would be changed twice. If the
	// server was given the text, it is for the name that came with it.
	var loaded []*File
	files, names := make([]*File, len(changes)), map[*File]string{}
	for i, c := range changes {
		f, err := e.load(c.URI, loaded)
		if err != nil {
			return nil, err
		}
		if names[f] == "" || c.URI == f.id().URI {
			names[f] = c.URI
		}
		files[i], loaded = f, append(loaded, f)
	}
	var targets []target
	copies := map[*File]*File{}
	for i, c := range changes {
		f := files[i]
		if c.URI != names[f] {
			continue
		}
		if copies[f] == nil {
			if !steady(f) || !s.upToDate(f, c.Version) {
				return nil, fmt.Errorf("%s isn't as %s last saw it, so nothing was changed", f.Name(), s.name)
			}
			copies[f] = &File{Buffer: f.Copy()}
		}
		if err := e.applyEdits(s, copies[f], c.Edits); err != nil {
			return nil, err
		}
		targets = append(targets, target{f, c.Edits})
	}
	return targets, nil
}

// upToDate reports whether a file's text is what a server believes it to be.
// version is what the server says it is, or 0.
func (s *server) upToDate(f *File, version int) bool {
	if d := &f.doc; d.server == s && d.open {
		return version == 0 || version == d.version
	}
	return version == 0 && !f.Modified() && f.CheckDisk() == nil // it can only have read the file
}

// load returns a file that is open or among those loaded already, or else reads
// it. It is up to the caller to add it to the open ones.
func (e *Editor) load(uri string, loaded []*File) (*File, error) {
	path, err := lsp.Path(uri)
	if err != nil {
		return nil, err
	}
	if f := cmp.Or(e.opened(path), withPath(loaded, path)); f != nil {
		return f, nil
	}
	b, err := buffer.Load(short(path))
	if err != nil {
		return nil, err
	}
	if b.IsNew() {
		return nil, fmt.Errorf("%s doesn't exist", b.Path)
	}
	return e.newFile(b), nil
}

// checkEdits makes sure that changes are to places that a file has, and to
// different ones.
func checkEdits(f *File, edits []lsp.TextEdit) error {
	sorted := slices.Clone(edits)
	slices.SortStableFunc(sorted, func(a, b lsp.TextEdit) int {
		return falseFirst(b.Range.Start.Before(a.Range.Start), a.Range.Start.Before(b.Range.Start))
	})
	var last lsp.Position // where the one before ends
	for _, t := range sorted {
		from, to := t.Range.Start, t.Range.End
		if from.Before(last) || to.Before(from) || from.Character < 0 || from.Line > f.Len() {
			return errors.New("the changes to " + f.Name() + " make no sense, so none were made")
		}
		last = to
	}
	return nil
}

// applyEdits makes a server's changes to a file as one that can be undone, or
// none of them if they make no sense. The cursor stays with the text it is on.
func (e *Editor) applyEdits(s *server, f *File, edits []lsp.TextEdit) error {
	if err := checkEdits(f, edits); err != nil {
		return err
	}
	type edit struct {
		from, to buffer.Pos
		text     string
	}
	var all []edit
	for _, t := range edits {
		one := edit{s.fromServer(f, t.Range.Start), s.fromServer(f, t.Range.End), normalizeBreaks(t.NewText)}
		if t.Range.End.Line >= f.Len() {
			// Servers see an empty line after the last one, which we don't have.
			one.text = strings.TrimSuffix(one.text, "\n")
			if t.Range.Start.Line >= f.Len() && one.text != "" {
				one.text = "\n" + one.text
			} else if one.text == "" && one.from.Col == 0 && one.from.Line > 0 {
				one.from = f.lineEnd(one.from.Line - 1)
			}
		}
		all = append(all, one)
	}
	// From the end backwards, so that each leaves the places of the rest alone.
	slices.SortStableFunc(all, func(a, b edit) int {
		return falseFirst(b.from.Before(a.from), a.from.Before(b.from))
	})
	v := e.View()
	cursor := v.Cursor
	f.Begin(cursor)
	defer f.Commit()
	for _, t := range slices.Backward(all) {
		from, to, text := f.trim(t.from, t.to, t.text)
		end := f.Replace(from, to, text)
		if v.File == f {
			cursor = buffer.Change{From: from, To: to, End: end}.Adjust(cursor)
		}
	}
	if v.File == f {
		v.moveTo(cursor)
	}
	return nil
}

// trim narrows a replacement down to the lines it really changes. Some servers
// answer with the whole file, which would lose the cursor's place.
func (f *File) trim(from, to buffer.Pos, s string) (buffer.Pos, buffer.Pos, string) {
	for from.Line < to.Line {
		old := f.Slice(from, f.lineEnd(from.Line)) + "\n"
		rest, same := strings.CutPrefix(s, old)
		if !same {
			break
		}
		from, s = buffer.Pos{Line: from.Line + 1}, rest
	}
	for from.Line < to.Line && to.Line > 0 {
		old := "\n" + f.Slice(buffer.Pos{Line: to.Line}, to)
		rest, same := strings.CutSuffix(s, old)
		if !same {
			break
		}
		to, s = f.lineEnd(to.Line-1), rest
	}
	end := f.lineEnd(from.Line)
	if to.Before(end) {
		end = to
	}
	if rest, same := strings.CutPrefix(s, f.Slice(from, end)); same && (rest == "" || rest[0] == '\n') {
		from, s = end, rest // only what follows the line changes
	}
	return from, to, s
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
	e.call(f.doc.server, limit, "textDocument/formatting", map[string]any{
		"textDocument": f.id(), "options": map[string]any{"tabSize": f.TabWidth, "insertSpaces": f.ExpandTab},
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
	if a.Edit != nil && e.applyEverywhere(s, *a.Edit, steady) != nil {
		return
	}
	if a.Command != nil {
		a.Command.Title = ""
		e.call(s, patience, "workspace/executeCommand", a.Command, func(_ json.RawMessage, err error) {
			if err != nil {
				e.fail(s.name + ": " + oneLine(err.Error()))
			}
		})
	}
}
