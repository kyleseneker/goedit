package editor

import (
	"cmp"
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

	original lsp.Diagnostic
}

// publish takes in the problems with a file, replacing any there were.
func (e *Editor) publish(s *server, p lsp.PublishDiagnostics) {
	path, err := lsp.Path(p.URI)
	if err != nil {
		return
	}
	f := e.opened(path)
	if f == nil || !s.ready() {
		return
	}
	f.problems = nil
	for _, d := range p.Diagnostics {
		f.problems = append(f.problems, Problem{
			From: s.fromServer(f, d.Range.Start), To: s.fromServer(f, d.Range.End),
			Error: d.Severity <= lsp.SeverityError, Message: oneLine(d.Message), original: d,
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
		after := func(p Problem) bool {
			at := v.Clamp(p.From)
			if line := v.Line(at.Line); at.Col == len(line) { // the cursor would go before that
				at.Col = text.Prev(line, at.Col)
			}
			if at.Line < v.Cursor.Line || at.Line == v.Cursor.Line && at.Col < v.Cursor.Col {
				return false
			}
			return dir < 0 || at != v.Cursor
		}
		i := slices.IndexFunc(v.problems, after)
		if i < 0 {
			i = n
		}
		if dir < 0 {
			i--
		}
		v.addJump()
		v.moveTo(v.problems[(i+n)%n].From)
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
	e.pick("Problems", all)
}

// short returns a path relative to the current directory, if it is inside.
func short(path string) string {
	here, _ := filepath.Abs(".") // or nothing, which path isn't relative to
	if rel, err := filepath.Rel(here, path); err == nil && filepath.IsLocal(rel) {
		return rel
	}
	return path
}
