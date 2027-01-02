package editor

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/kyleseneker/goedit/internal/buffer"
	"github.com/kyleseneker/goedit/internal/syntax"
)

// File is an open file: its text, and what the editor knows about it. It stays
// open whether or not a window is showing it.
type File struct {
	*buffer.Buffer

	// Indentation, detected from the file or taken from the settings.
	TabWidth   int
	ShiftWidth int
	ExpandTab  bool

	language *syntax.Language // nil if it isn't known
	colors   *syntax.Highlighter

	doc      document // what the language server knows
	problems []Problem
	git      tracked
	other    *other // what the user asked to compare it with, if anything
	disk     disk
	kept     kept
	rescued  *rescue // what its text came from, until that is saved
	help     string  // the title, if this is a page of the documentation
	waiting  *saving // to be done once the language server has formatted the text

	paths struct{ of, full, real string } // see File.locate

	marks   map[string]buffer.Pos
	changes changes
	follow  *follow // lines that something is still to be done on
	known   readings
	parked  *View // from the last window to stop showing it, to come back to
}

func (e *Editor) newFile(b *buffer.Buffer) *File {
	e.copyIDs++
	f := &File{Buffer: b, marks: map[string]buffer.Pos{}, kept: kept{id: e.copyIDs, version: noVersion}}
	b.OnChange = func(c buffer.Change) { e.changed(f, c) }
	b.BeforeChange = func() { e.finishSaving(f) }
	f.detectLanguage()
	e.chooseIndent(f)
	return f
}

// detectLanguage works out what a file is written in, unless that is known. It
// reports whether it found out something new.
func (f *File) detectLanguage() bool {
	if f.language == nil {
		f.setLanguage(syntax.Detect(f.Path, f.Line(0)))
		return f.language != nil
	}
	return false
}

func (f *File) setLanguage(l *syntax.Language) {
	if l != f.language {
		f.doc.closed(f) // it may be for a different server now
		f.problems = nil
	}
	f.language, f.colors = l, nil
	if l != nil {
		f.colors = syntax.NewHighlighter(l, f.Line)
	}
}

// Colors returns the parts of a line to color, in order.
func (e *Editor) Colors(f *File, line int) []syntax.Span {
	if !e.Syntax || f.colors == nil {
		return nil
	}
	return f.colors.Line(line)
}

// steady returns a function that reports whether a file still has the text that
// it has now.
func (f *File) steady() func() bool {
	version := f.Version()
	return func() bool { return f.Version() == version }
}

// changed keeps every position in a file pointing at the same text when the
// text around it changes. The cursor of the current window is left alone, as
// whatever is making the change will place it.
func (e *Editor) changed(f *File, c buffer.Change) {
	if f.colors != nil {
		f.colors.Edited(c.From.Line, c.To.Line, c.End.Line)
	}
	f.known.changed(c)
	f.doc.edited(f, c)
	if f.follow != nil {
		f.follow.changed(c)
	}
	if g := e.suggest; g != nil && g.file == f && c.To.Before(g.start) {
		g.start, g.word = c.Adjust(g.start), c.Adjust(g.word)
	}
	for i, p := range f.problems {
		f.problems[i].From, f.problems[i].To = c.Adjust(p.From), c.Adjust(p.To)
	}
	for name, p := range f.marks {
		f.marks[name] = c.Adjust(p)
	}
	for i, p := range f.changes.places {
		f.changes.places[i] = c.Adjust(p)
	}
	f.touch(c.From, c.End)
	for _, p := range e.lists() {
		p.changed(f, c)
	}
	hidden := f.parked
	for _, w := range e.windows() {
		v := w.view
		if v == hidden {
			hidden = nil
		}
		for _, jumps := range [][]jump{v.jumps, v.followed} {
			for i, j := range jumps {
				if j.file == f {
					jumps[i].Pos = c.Adjust(j.Pos)
				}
			}
		}
		if v.File != f {
			continue
		}
		v.last.changed(c)
		if w != e.focus {
			v.changed(c)
		}
	}
	if hidden != nil {
		hidden.last.changed(c)
		hidden.changed(c)
	}
}

// Name returns the file's path, or a stand-in if it has none.
func (f *File) Name() string {
	switch {
	case f.isHelp():
		return "Help: " + f.help
	case f.Path == "":
		return "[No Name]"
	}
	return f.Path
}

// describe summarises a file, for Ctrl-G and after opening it.
func (f *File) describe() string {
	s := fmt.Sprintf("%q %s", f.Name(), plural(f.Len(), "line"))
	if f.IsNew() {
		s = fmt.Sprintf("%q new file", f.Name())
	}
	if format := f.Format(); format != "" {
		s += " [" + format + "]"
	}
	if note := f.Note(); note != "" {
		s += " [" + note + "]"
	}
	return s
}

// unused reports whether a file is an empty one that was never written in.
func (f *File) unused() bool {
	return f.Path == "" && !f.Modified() && f.Len() == 1 && f.Line(0) == ""
}

// current returns the position in e.files of the file being edited.
func (e *Editor) current() int { return slices.Index(e.files, e.View().File) }

// Files returns how many files are open and which one is showing, from 1.
func (e *Editor) Files() (current, total int) { return e.current() + 1, len(e.files) }

// Show switches to an open file, counting from 0 in the order they were opened.
func (e *Editor) Show(n int) { e.showFile(e.files[max(0, min(n, len(e.files)-1))]) }

// showFile puts a file in the current window.
func (e *Editor) showFile(f *File) {
	old := e.focus.view.File
	if f == old {
		return
	}
	old.parked = e.focus.view
	e.note(old.parked)
	e.focus.show(e.viewOf(f))
	e.View().before = old
}

// show puts a view in a window, which keeps its trail.
func (p *pane) show(v *View) { v.trail, p.view = p.view.trail, v }

// reveal goes to a window showing a file, or shows it in this one.
func (e *Editor) reveal(f *File) {
	for _, w := range e.windows() {
		if w.view.File == f {
			e.focusOn(w)
			return
		}
	}
	e.showFile(f)
}

// viewOf returns a view of a file for a window that isn't showing it yet. If
// another window is, it starts at the same place. Otherwise it picks up where
// the file was last left, which may have been long ago.
func (e *Editor) viewOf(f *File) *View {
	for _, w := range e.windows() {
		if w.view.File == f {
			return w.view.copy()
		}
	}
	if f.parked != nil {
		return f.parked
	}
	now := e.View() // as the new view is likely to be as large
	v := &View{File: f, width: now.width, height: now.height, wrap: now.wrap}
	e.resume(v)
	return v
}

// visible reports whether any window is showing a file.
func (e *Editor) visible(f *File) bool {
	return slices.ContainsFunc(e.windows(), func(w *pane) bool { return w.view.File == f })
}

// add opens a file after the current one and shows it. It takes the place of
// an empty one that was never used.
func (e *Editor) add(b *buffer.Buffer) *File {
	f, old := e.newFile(b), e.View().File
	e.findMarks(f)
	e.files = slices.Insert(e.files, e.current()+1, f)
	e.showFile(f)
	if old.unused() && !e.visible(old) {
		e.files = slices.DeleteFunc(e.files, func(f *File) bool { return f == old })
		e.dropJumps(old)
	}
	return f
}

// dropJumps has no window go back to a file that isn't open any more. One that has
// gone back already stays where it is in its list.
func (e *Editor) dropJumps(f *File) {
	gone := func(j jump) bool { return j.file == f }
	for _, w := range e.windows() {
		v := w.view
		v.at = len(slices.DeleteFunc(slices.Clone(v.jumps[:v.at]), gone))
		v.jumps, v.followed = slices.DeleteFunc(v.jumps, gone), slices.DeleteFunc(v.followed, gone)
	}
}

// Open loads a file and shows it, or switches to it if it is already open. If
// it is a directory, it lists the files in there to choose from.
func (e *Editor) Open(path string) error {
	if info, err := os.Stat(path); err == nil && info.IsDir() {
		e.pickFile(tidy(path))
		return nil
	}
	return e.openFile(path)
}

func (e *Editor) openFile(path string) error {
	path = tidy(path)
	if f := e.opened(path); f != nil {
		e.showFile(f)
		return nil
	}
	b, err := buffer.Load(path)
	if err != nil {
		return err
	}
	f := e.add(b)
	e.info(f.describe())
	e.mentionRescued(f)
	return nil
}

// tidy returns a path in the form that goedit shows: the shortest one, and with
// forward slashes, which Windows takes as well.
func tidy(path string) string { return filepath.ToSlash(filepath.Clean(path)) }

// opened returns the file with the given path, if it is open.
func (e *Editor) opened(path string) *File { return withPath(e.files, path) }

func withPath(files []*File, path string) *File {
	if path == "" {
		return nil
	}
	full := fullPath(path)
	for _, f := range files {
		if f.Path != "" && (f.Path == path || f.fullPath() == full) {
			return f
		}
	}
	path = realPath(path)
	for _, f := range files {
		if f.Path != "" && (f.realPath() == path || strings.EqualFold(f.realPath(), path) && sameFile(f.realPath(), path)) {
			return f
		}
	}
	return nil
}

// sameFile asks the system whether two paths lead to one file, as only it knows
// whether capitals make a difference.
func sameFile(a, b string) bool {
	infoA, errA := os.Stat(a)
	infoB, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(infoA, infoB)
}

// realPath returns where a file is once symlinks have been followed, as there
// may be several ways to it. The file itself needn't exist.
func realPath(path string) string {
	full := fullPath(path)
	if real, err := filepath.EvalSymlinks(full); err == nil {
		return real
	}
	if dir, err := filepath.EvalSymlinks(filepath.Dir(full)); err == nil {
		return filepath.Join(dir, filepath.Base(full))
	}
	return full
}

// fullPath returns a path that starts at the root, if there is still a current
// directory to tell it from.
func fullPath(path string) string {
	full, _ := filepath.Abs(path)
	return cmp.Or(full, filepath.Clean(path))
}

// realPath remembers its answer, because it is needed for every place that a
// language server mentions, and to find a file among all that are open.
func (f *File) realPath() string {
	f.locate()
	return f.paths.real
}

func (f *File) fullPath() string {
	f.locate()
	return f.paths.full
}

func (f *File) locate() {
	if f.paths.of != f.Path {
		f.paths.of, f.paths.full, f.paths.real = f.Path, fullPath(f.Path), realPath(f.Path)
	}
}

func samePath(a, b string) bool { return a == b || fullPath(a) == fullPath(b) }

// goTo opens a file at a position, which Ctrl-O and Ctrl-T come back from.
func (e *Editor) goTo(path string, p buffer.Pos) bool {
	return e.leaveFor(func() bool { return e.goInto(path, p) })
}

// leaveFor goes somewhere, remembering where from unless it fails.
func (e *Editor) leaveFor(somewhere func() bool) bool {
	v := e.View()
	v.addJump()
	n := len(v.followed)
	v.followed = append(v.followed, jump{v.File, v.Cursor})
	if !somewhere() {
		v.followed = v.followed[:n]
		return false
	}
	if v = e.View(); len(v.followed) > maxJumps {
		v.followed = v.followed[1:]
	}
	return true
}

// goBack is Ctrl-T, which goes back to where goTo was the last time, or the nth last.
func goBack(e *Editor, v *View, c command) {
	at := len(v.followed) - c.times()
	if at < 0 {
		e.fail("There's nowhere to go back to")
		return
	}
	v.addJump()
	to := v.followed[at]
	v.followed = v.followed[:at]
	e.showFile(to.file)
	e.View().moveTo(to.Pos)
}

// goInto is goTo without remembering where it came from.
func (e *Editor) goInto(path string, p buffer.Pos) bool {
	if err := e.openFile(path); err != nil {
		e.fail("Can't open " + path + ": " + err.Error())
		return false
	}
	e.View().arriveAt(p)
	return true
}

// goIntoFile is goInto for a file that may have no name to open it by.
func (e *Editor) goIntoFile(f *File, p buffer.Pos) bool {
	switch {
	case slices.Contains(e.files, f):
		e.showFile(f)
		e.View().arriveAt(p)
		return true
	case f.Path != "": // it has been given one, and closed since
		return e.goInto(f.Path, p)
	}
	e.fail(f.Name() + " isn't open any more")
	return false
}

// closeFile forgets a file. Windows showing it move on to the one before.
func (e *Editor) closeFile(f *File) {
	f.doc.closed(f)
	e.noteMarks(f)
	for _, w := range e.windows() {
		if w.view.File == f {
			e.note(w.view)
		}
	}
	i := slices.Index(e.files, f)
	e.files = slices.Delete(e.files, i, i+1)
	e.syncCopy(f)
	if len(e.files) == 0 {
		e.files = []*File{e.newFile(buffer.New(""))}
	}
	next := e.files[max(0, i-1)]
	for _, w := range e.windows() {
		if w.view.File == f {
			w.show(e.viewOf(next))
		}
	}
	e.dropJumps(f)
}
