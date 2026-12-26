package editor

import (
	"cmp"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"

	"github.com/kyleseneker/goedit/internal/buffer"
	"github.com/kyleseneker/goedit/internal/lsp"
	"github.com/kyleseneker/goedit/internal/text"
)

// Problem is something a language server found wrong with a file.
type Problem struct {
	From, To buffer.Pos
	Error    bool // as opposed to a warning or a suggestion
	Message  string

	asked    bool // the server only said so when asked
	original lsp.Diagnostic
}

// publish takes in the problems with a file, replacing any there were.
func (e *Editor) publish(s *server, p lsp.PublishDiagnostics) {
	path, err := lsp.Path(p.URI)
	if err != nil {
		return
	}
	if f := e.opened(path); f != nil && s.ready() {
		f.report(s, p.Diagnostics, false)
	}
}

// outdate notes that what a server has said about its files may be wrong now.
func (e *Editor) outdate(s *server) {
	for _, f := range e.files {
		if f.doc.server == s {
			f.doc.stale = true
		}
	}
}

// askProblems asks what is wrong with a file, if its server waits for that.
func (e *Editor) askProblems(f *File) {
	d, s := &f.doc, f.doc.server
	hurry := e.visible(f) || e.mode != Insert // others can wait until the typing is over
	if !d.open || !d.stale || d.asking || !hurry || !s.Can("diagnosticProvider") {
		return
	}
	d.stale, d.asking = false, true
	steady := f.steady()
	e.call(s, patience, "textDocument/diagnostic", map[string]any{"textDocument": f.id()}, func(answer json.RawMessage, err error) {
		if f.doc.server != s { // it was closed, or the server stopped
			return
		}
		f.doc.asking = false
		var p struct{ Items []lsp.Diagnostic }
		if err == nil && steady() && json.Unmarshal(answer, &p) == nil { // if not, the next change asks again
			f.report(s, p.Items, true)
		}
	})
}

// report takes in what a server says is wrong with a file. Some servers say
// one part of it when asked, and another of their own accord. Each replaces
// only what was said that way before.
func (f *File) report(s *server, all []lsp.Diagnostic, asked bool) {
	f.problems = slices.DeleteFunc(f.problems, func(p Problem) bool { return p.asked == asked })
	for _, d := range all {
		f.problems = append(f.problems, Problem{
			From: s.fromServer(f, d.Range.Start), To: s.fromServer(f, d.Range.End),
			Error: d.Severity <= lsp.SeverityError, Message: oneLine(d.Message), asked: asked, original: d,
		})
	}
	slices.SortStableFunc(f.problems, func(a, b Problem) int {
		return cmp.Or(cmp.Compare(a.From.Line, b.From.Line), cmp.Compare(a.From.Col, b.From.Col))
	})
}

// Problems counts what is wrong with a file.
func (f *File) Problems() (errors, others int) {
	for _, p := range f.problems {
		if p.Error {
			errors++
		} else {
			others++
		}
	}
	return errors, others
}

// ProblemsAt returns the problems that start on or cover a line, with those
// that start on it first and errors before others.
func (f *File) ProblemsAt(line int) []Problem {
	var all []Problem
	for _, p := range f.problems {
		if p.From.Line <= line && line <= p.To.Line {
			all = append(all, p)
		}
	}
	slices.SortStableFunc(all, func(a, b Problem) int {
		return cmp.Or(falseFirst(a.From.Line != line, b.From.Line != line), falseFirst(!a.Error, !b.Error))
	})
	return all
}

// problemsUnder returns the problems with the text at a position.
func (f *File) problemsUnder(p buffer.Pos) []Problem {
	return slices.DeleteFunc(f.ProblemsAt(p.Line), func(o Problem) bool {
		return p.Before(o.From) || p != o.From && !p.Before(o.To)
	})
}

// Problem returns what is wrong at the cursor or, failing that, elsewhere in
// its line.
func (v *View) Problem() (p Problem, ok bool) {
	all := append(v.problemsUnder(v.Cursor), v.ProblemsAt(v.Cursor.Line)...)
	if len(all) == 0 {
		return Problem{}, false
	}
	return all[0], true
}

func falseFirst(a, b bool) int {
	switch {
	case a == b:
		return 0
	case b:
		return -1
	default:
		return 1
	}
}

// nextProblem goes to the problem after or before the cursor, and round again
// at the ends of the file.
func nextProblem(dir int) func(*Editor, *View, command) {
	return func(e *Editor, v *View, _ command) {
		n := len(v.problems)
		if n == 0 {
			e.fail("No problems found")
			return
		}
		i := nextOf(n, dir, func(i int) int {
			at := v.Clamp(v.problems[i].From)
			if line := v.Line(at.Line); at.Col == len(line) { // the cursor would go before that
				at.Col = text.Prev(line, at.Col)
			}
			return cmp.Or(cmp.Compare(at.Line, v.Cursor.Line), cmp.Compare(at.Col, v.Cursor.Col))
		})
		v.addJump()
		v.moveTo(v.problems[i].From)
	}
}

// pickProblem lists what is wrong with every open file.
func (e *Editor) pickProblem() {
	var all []choice
	for _, f := range e.files {
		for _, p := range f.problems {
			kind := "warning"
			if p.Error {
				kind = "error"
			}
			all = append(all, choice{
				text: fmt.Sprintf("%s:%d: %s: %s", f.Name(), p.From.Line+1, kind, p.Message),
				path: f.Path, placed: true, from: p.From, to: p.To,
			})
		}
	}
	if len(all) == 0 {
		e.info("No problems found")
		return
	}
	e.pickPlace("Problems", all)
}

// short returns a path relative to the current directory, if it is inside.
func short(path string) string {
	here, _ := filepath.Abs(".") // or nothing, which path isn't relative to
	for _, dir := range []string{here, realPath(here)} {
		if rel, err := filepath.Rel(dir, path); err == nil && filepath.IsLocal(rel) {
			return tidy(rel)
		}
	}
	return tidy(path)
}
