package editor

import (
	"cmp"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/kyleseneker/goedit/internal/buffer"
	"github.com/kyleseneker/goedit/internal/lsp"
	"github.com/kyleseneker/goedit/internal/syntax"
)

// saving is how to save a file.
type saving struct {
	name  string // to save it under, or "" for its own
	move  bool   // it is to have that name from now on
	force bool   // overwrite what is there
	note  string // to add to the message
}

// save is ":w", which asks for a name if the file has none. then runs if that
// succeeds; it may be nil.
func (e *Editor) save(v *View, x exCommand, then func()) {
	if x.ranged {
		if e.savePart(v.File, x) && then != nil {
			then()
		}
		return
	}
	how := saving{name: x.arg, force: x.bang}
	if x.arg != "" || v.Path != "" {
		e.saveFile(v, how, then)
		return
	}
	e.prompt = &prompt{
		label: "Save as: ",
		submit: func(name string) {
			if name == "" {
				e.fail("Not saved")
				return
			}
			how.name = name
			e.saveFile(v, how, then)
		},
		cancel: func() { e.fail("Not saved") },
	}
}

// saveUnder is ":saveas", which saves a file under another name and goes on with
// that one.
func saveUnder(e *Editor, v *View, x exCommand) {
	if x.arg == "" || x.ranged {
		e.fail("Usage: :sav name")
		return
	}
	e.saveFile(v, saving{name: x.arg, move: true, force: x.bang}, nil)
}

// saveFile saves a file, once the language server has formatted it if that is what
// the user wants. then runs if that succeeds; it may be nil.
func (e *Editor) saveFile(v *View, how saving, then func()) {
	f := v.File
	if !e.finishSaving(f) {
		return
	}
	s := f.doc.server
	if !e.FormatOnSave || !s.ready() || !s.Can(formatting) {
		if e.write(f, how) {
			e.afterSaving(f, then)
		}
		return
	}
	f.waiting = &how
	e.format(f, savingPatience, func(edits []lsp.TextEdit, err error) {
		if f.waiting != &how {
			return // it couldn't wait
		}
		f.waiting = nil
		if err == nil {
			err = e.applyEdits(s, f, edits)
		}
		if err != nil { // which is no reason not to save
			how.note = ", not formatted: " + oneLine(err.Error())
		}
		// By now it may no longer be the time to close anything.
		if idle := e.View() == v && e.idle(); e.write(f, how) && idle {
			e.afterSaving(f, then)
		}
	})
}

// finishSaving does a save that is still waiting, if there is one, without
// formatting. It has to come before anything that changes the text or lets go
// of it, as what is saved must be what was there when the user said so. It
// reports whether all is well.
func (e *Editor) finishSaving(f *File) bool {
	how := f.waiting
	if how == nil {
		return true
	}
	f.waiting = nil
	how.note = ", not formatted in time"
	return e.write(f, *how)
}

// write saves a file as it is, and reports whether that worked.
func (e *Editor) write(f *File, how saving) bool {
	path, err := f.Path, error(nil)
	if how.name != "" {
		path = filepath.ToSlash(expandHome(how.name))
	}
	switch {
	case how.move:
		err = e.moveTo(f, path, how.force)
	case how.name != "":
		err = f.SaveAs(path, how.force)
	default:
		err = f.Save(how.force)
	}
	if err != nil {
		e.saveFailed(f, cmp.Or(path, f.Name()), err)
		return false
	}
	if f.detectLanguage() { // it may have a name now, or a first line
		e.chooseIndent(f)
	}
	if f.Path == path { // or else it is only a copy
		e.saved(f)
	}
	e.info(fmt.Sprintf("%q saved, %s", path, plural(f.Len(), "line")) + how.note)
	return true
}

// moveTo saves a file under a name that is its own from then on.
func (e *Editor) moveTo(f *File, path string, force bool) error {
	if o := e.opened(path); o != nil && o != f {
		return errors.New("it's open already (:bd closes it)")
	}
	f.doc.closed(f) // the server knows it by its old name
	f.problems = nil
	if err := f.MoveTo(path, force); err != nil {
		return err
	}
	f.git = tracked{times: f.git.times}
	if l := syntax.Detect(path, f.Line(0)); l != f.language {
		f.setLanguage(l)
		e.chooseIndent(f)
	}
	return nil
}

// savePart writes some of a file's lines to another one.
func (e *Editor) savePart(f *File, x exCommand) bool {
	path := filepath.ToSlash(expandHome(x.arg))
	if x.arg == "" || e.opened(path) == f {
		e.fail("Say which other file these lines go in, as in :2,5w name")
		return false
	}
	part := f.Part(x.from, x.to+1)
	if err := part.SaveAs(path, x.bang); err != nil {
		e.saveFailed(f, path, err)
		return false
	}
	e.info(fmt.Sprintf("%q saved, %s", path, plural(part.Len(), "line")))
	return true
}

// saveAll saves every modified file, stopping at the first that fails.
func (e *Editor) saveAll(force bool) bool {
	n := 0
	for _, f := range e.files {
		if !e.finishSaving(f) {
			e.reveal(f)
			return false
		}
		if !f.Modified() {
			continue
		}
		if !e.write(f, saving{force: force}) {
			e.reveal(f) // it needs attention
			return false
		}
		n++
	}
	e.info(plural(n, "file") + " saved")
	return true
}

func (e *Editor) saveFailed(f *File, path string, err error) {
	hint := ""
	switch {
	case errors.Is(err, buffer.ErrChanged):
		hint = " (:diff compares, :w! overwrites)"
		e.look([]*File{f}, true)
	case errors.Is(err, buffer.ErrElsewhere):
		hint = " (:w! saves there)"
	case errors.Is(err, buffer.ErrExists):
		hint = " (add ! to overwrite)"
	}
	e.fail(fmt.Sprintf("Can't save %s: %v%s", path, err, hint))
}
