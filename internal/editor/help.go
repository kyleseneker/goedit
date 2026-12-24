package editor

import (
	"slices"
	"strings"

	"github.com/kyleseneker/goedit/internal/buffer"
	"github.com/kyleseneker/goedit/internal/help"
	"github.com/kyleseneker/goedit/internal/syntax"
)

// findHelp lists the keys, commands, settings, and sections that the
// documentation has something about.
func (e *Editor) findHelp(query string) {
	if e.Docs == nil {
		e.fail("There is no help here")
		return
	}
	pages, err := help.Load(e.Docs)
	if err != nil {
		e.fail("Can't open the help: " + err.Error())
		return
	}
	var all []choice
	for _, page := range pages {
		f := e.helpFile(page)
		for _, t := range page.Topics {
			at := buffer.Pos{Line: min(t.Line, f.Len()-1)} // someone may have written in it
			all = append(all, choice{
				text: t.Text, show: f, placed: true, from: at, to: f.lineEnd(at.Line),
				apart: true, run: func() { e.showHelp(f, at) },
			})
		}
	}
	p := e.pick("Help", all)
	p.ordered = true                                            // the pages that explain the most come first
	p.input.insert(strings.ReplaceAll(query, "CTRL-", "Ctrl-")) // as Vim has it
	p.filter()
}

// helpFile returns the file for a page, which is the same one as long as that
// is open.
func (e *Editor) helpFile(page help.Page) *File {
	for _, f := range e.files {
		if f.isHelp() && f.help == page.Title {
			return f
		}
	}
	f := e.newFile(buffer.FromString(strings.Join(page.Lines, "\n") + "\n"))
	f.help = page.Title
	f.setLanguage(syntax.Named("markdown"))
	return f
}

// isHelp reports whether a file is a page of the documentation. It isn't any
// more if it was saved under a name.
func (f *File) isHelp() bool { return f.help != "" && f.Path == "" }

// Modified reports whether a file has changes to save, which don't matter in a
// page of the documentation.
func (f *File) Modified() bool { return !f.isHelp() && f.Buffer.Modified() }

func (e *Editor) showHelp(f *File, at buffer.Pos) {
	if !slices.Contains(e.files, f) {
		e.files = append(e.files, f)
	}
	e.View().addJump()
	e.showFile(f)
	v := e.View()
	v.moveTo(at)
	v.cursorAtRow(v.height / 3)
}

// splitForHelp finds a window for a page: the one that has one already, or else
// a new one, so that closing it leads back to where the user was.
func (e *Editor) splitForHelp() {
	for _, w := range e.windows() {
		if w.view.isHelp() {
			e.focusOn(w)
			return
		}
	}
	if !e.split(false) { // then it has to be in this one
		e.message, e.isError, e.failed = "", false, false
	}
}

// dropHelp closes the pages that no window is showing or could go back to.
func (e *Editor) dropHelp() {
	for _, f := range slices.Clone(e.files) {
		if f.isHelp() && !e.visible(f) && !slices.ContainsFunc(e.windows(), func(w *pane) bool {
			return slices.ContainsFunc(w.view.jumps, func(j jump) bool { return j.file == f })
		}) {
			e.closeFile(f)
		}
	}
}
