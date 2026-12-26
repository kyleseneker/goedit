package editor

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/kyleseneker/goedit/internal/buffer"
	"github.com/kyleseneker/goedit/internal/diff"
	"github.com/kyleseneker/goedit/internal/lsp"
	"github.com/kyleseneker/goedit/internal/text"
)

// target is a file to change.
type target struct {
	file   *File
	change func(*File) error // does that, to the file or to a copy of it

	copy *File  // has it done already
	made []span // the places where the copy was changed
}

// rehearsal tries out a change to any number of files. It returns those that it is
// to, or an error if there is anything wrong with it.
type rehearsal func() ([]*target, error)

// applyEverywhere makes a change to any number of files, or to none of them if
// there is anything wrong. Files that weren't open are opened, so that nothing is
// written before the user says so.
func (e *Editor) applyEverywhere(rehearse rehearsal) error {
	targets, err := rehearse()
	if err != nil {
		e.fail(oneLine(err.Error()))
		return err
	}
	places, v := 0, e.View()
	var made []part
	for _, t := range targets {
		if !slices.Contains(e.files, t.file) {
			e.files = append(e.files, t.file)
		}
		cursor := t.made[0].from
		if v.File == t.file {
			cursor = v.Cursor
		}
		t.file.Begin(cursor)
		_ = t.change(t.file) // it went well on the copy
		t.file.Commit()
		places += len(t.made)
		made = append(made, part{t.file, t.file.Undoable()})
	}
	switch {
	case places == 0:
		e.info("Nothing to change")
	case len(made) > 1:
		e.wide = made
		e.info(fmt.Sprintf("Changed %s in %s (:wa saves, Space u takes it back)", plural(places, "place"), plural(len(made), "file")))
	case made[0].file != v.File: // which nobody is looking at
		e.info(fmt.Sprintf("Changed %s in %s (:wa saves)", plural(places, "place"), made[0].file.Name()))
	default:
		e.info("Changed " + plural(places, "place"))
	}
	return nil
}

// rehearse returns a target for a change to a file, once it is made to the copy.
func rehearse(f *File, change func(*File) error) (*target, error) {
	t := &target{file: f, change: change, copy: &File{Buffer: f.Copy(), TabWidth: f.TabWidth}}
	t.copy.OnChange = t.changed
	return t, change(t.copy)
}

// serverEdits is what a server wants to change. steady reports whether a file is
// still as it was when the server was asked.
func (e *Editor) serverEdits(s *server, w lsp.WorkspaceEdit, steady func(*File) bool) rehearsal {
	return func() ([]*target, error) { return e.rehearseEdits(s, w, steady) }
}

// rehearseEdits finds the files that a server wants to change, and tries it out on
// copies of them. It leaves out those that would stay as they are.
func (e *Editor) rehearseEdits(s *server, w lsp.WorkspaceEdit, steady func(*File) bool) ([]*target, error) {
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
	var order []*File
	edits := map[*File][][]lsp.TextEdit{} // to make one after the other
	for i, c := range changes {
		f := files[i]
		if c.URI != names[f] {
			continue
		}
		if edits[f] == nil {
			if !steady(f) || !s.upToDate(f, c.Version) {
				return nil, fmt.Errorf("%s isn't as %s last saw it, so nothing was changed", f.Name(), s.name)
			}
			order = append(order, f)
		}
		edits[f] = append(edits[f], c.Edits)
	}
	var all []*target
	for _, f := range order {
		t, err := rehearse(f, func(to *File) error {
			for _, some := range edits[f] {
				if err := e.applyEdits(s, to, some); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
		if len(t.made) > 0 {
			all = append(all, t)
		}
	}
	return all, nil
}

// changed notes where the copy was changed.
func (t *target) changed(c buffer.Change) {
	for i, m := range t.made {
		t.made[i].from, t.made[i].to = c.Adjust(m.from), c.Adjust(m.to)
	}
	t.made = append(t.made, span{from: c.From, to: c.End})
}

// propose makes a change to any number of files, and then goes on to something
// else. If it is to more than the file being edited, it shows that first.
func (e *Editor) propose(title string, rehearse rehearsal, then func()) {
	targets, err := rehearse()
	accept := func() {
		if e.applyEverywhere(rehearse) == nil {
			then()
		}
	}
	if err != nil || len(targets) == 0 || len(targets) == 1 && targets[0].file == e.View().File {
		accept() // which says so if there is something wrong
		return
	}
	if !e.idle() {
		e.fail("Nothing was changed, as you were doing something else (" + title + ")")
		return
	}
	var all []choice
	for _, t := range targets {
		t.copy.OnChange = nil
		t.copy.setLanguage(t.file.language)
		slices.SortFunc(t.made, func(a, b span) int {
			return cmp.Or(cmp.Compare(a.from.Line, b.from.Line), cmp.Compare(a.from.Col, b.from.Col))
		})
		for _, m := range t.made {
			c := found(t.file.Name(), m.from.Line, t.copy.Line(m.from.Line), m)
			c.show = t.copy
			all = append(all, c)
		}
	}
	p := e.pick(title, all)
	p.accept = accept
	p.note = fmt.Sprintf("Enter changes %s in %s, Esc none", plural(len(all), "place"), plural(len(targets), "file"))
}

// part is what a change to several files did to one of them.
type part struct {
	file   *File
	change int
}

// made reports whether the change is the last one made to the file.
func (p part) made() bool { return p.file.Undoable() == p.change }

// undone reports whether it is the last one that was undone.
func (p part) undone() bool { return p.file.Redoable() == p.change }

// undoWide takes back the last change to several files, in all of them or not
// at all. It may have been undone in some already.
func (e *Editor) undoWide() {
	if len(e.wide) == 0 {
		e.fail("No change to several files to take back")
		return
	}
	var left []part
	for _, p := range e.wide {
		switch {
		case !slices.Contains(e.files, p.file):
			e.fail(p.file.Name() + " was closed since, so nothing was taken back")
			return
		case p.made():
			left = append(left, p)
		case !p.undone():
			e.fail(p.file.Name() + " was changed since, so nothing was taken back")
			return
		}
	}
	if len(left) == 0 {
		e.info("That was taken back already")
		return
	}
	v := e.View()
	for _, p := range left {
		if at, _ := p.file.Undo(); p.file == v.File {
			v.moveTo(at)
		}
	}
	e.info("Took it back in " + plural(len(left), "file") + " (:wa saves)")
}

// mentionWide says so if what was just undone in a file is still there in
// others.
func (e *Editor) mentionWide(f *File) {
	here, others := false, 0
	for _, p := range e.wide {
		if p.file == f {
			here = p.undone()
		} else if p.made() {
			others++
		}
	}
	if here && others > 0 {
		e.info("Undone in this file only (Space u takes it back in " + plural(others, "other") + ")")
	}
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
// none of them if they make no sense.
func (e *Editor) applyEdits(s *server, f *File, edits []lsp.TextEdit) error {
	if err := checkEdits(f, edits); err != nil {
		return err
	}
	var all []swap
	for _, t := range edits {
		one := swap{s.fromServer(f, t.Range.Start), s.fromServer(f, t.Range.End), normalizeBreaks(t.NewText)}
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
	slices.SortStableFunc(all, func(a, b swap) int {
		return falseFirst(b.from.Before(a.from), a.from.Before(b.from))
	})
	e.swapAll(f, all)
	return nil
}

// swapAll makes changes to a file, which are in order, as one that can be undone.
// The cursor stays with the text it is on.
func (e *Editor) swapAll(f *File, all []swap) {
	v := e.View()
	cursor := v.Cursor
	f.Begin(cursor)
	defer f.Commit()
	// From the end backwards, so that each leaves the places of the rest alone.
	for _, t := range slices.Backward(all) {
		for _, t := range slices.Backward(f.split(f.whole(t))) {
			end := f.Replace(t.from, t.to, t.text)
			if v.File == f {
				cursor = buffer.Change{From: t.from, To: t.to, End: end}.Adjust(cursor)
			}
		}
	}
	if v.File == f {
		v.moveTo(cursor)
	}
}

// swap is a change to make to a file.
type swap struct {
	from, to buffer.Pos
	text     string
}

// whole widens a change that starts or ends inside a character to all of it, as
// no position can be in there. The last change may have made two into one.
func (f *File) whole(t swap) swap {
	line := f.Line(t.from.Line)
	if start := text.Snap(line, t.from.Col); start < t.from.Col {
		t.text = line[start:t.from.Col] + t.text
		t.from.Col = start
	}
	line = f.Line(t.to.Line)
	if start := text.Snap(line, t.to.Col); start < t.to.Col {
		end := text.Next(line, start)
		t.text += line[t.to.Col:end]
		t.to.Col = end
	}
	return t
}

// split narrows a change down to what is really different, in order. Some
// servers answer with the whole file, which would lose the cursor's place and
// tell the user nothing. A change within a line is left as it is.
func (f *File) split(t swap) []swap {
	if t.from.Line == t.to.Line && !strings.Contains(t.text, "\n") {
		return []swap{t}
	}
	const most = 1000 // lines to look at one by one
	old, now := strings.Split(f.Slice(t.from, t.to), "\n"), strings.Split(t.text, "\n")
	start := func(i int) buffer.Pos {
		if i == 0 {
			return t.from
		}
		return buffer.Pos{Line: t.from.Line + i}
	}
	end := func(i int) buffer.Pos {
		if i == len(old)-1 {
			return t.to
		}
		return f.lineEnd(t.from.Line + i)
	}
	var all []swap
	for _, h := range diff.Lines(old, now) {
		with := strings.Join(now[h.NewFrom:h.NewTo], "\n")
		switch n := h.OldTo - h.OldFrom; {
		case n == h.NewTo-h.NewFrom && n <= most:
			for i := range n {
				all = append(all, f.narrow(swap{start(h.OldFrom + i), end(h.OldFrom + i), now[h.NewFrom+i]}))
			}
		case n == 0 && h.OldFrom < len(old):
			all = append(all, swap{start(h.OldFrom), start(h.OldFrom), with + "\n"})
		case n == 0:
			all = append(all, swap{t.to, t.to, "\n" + with})
		case h.NewFrom < h.NewTo:
			all = append(all, f.narrow(swap{start(h.OldFrom), end(h.OldTo - 1), with}))
		case h.OldTo < len(old):
			all = append(all, swap{start(h.OldFrom), start(h.OldTo), ""})
		default:
			all = append(all, swap{end(h.OldFrom - 1), t.to, ""})
		}
	}
	return all
}

// narrow leaves out what is the same at both ends of a change, but keeps words
// whole.
func (f *File) narrow(t swap) swap {
	old, now := f.Slice(t.from, t.to), t.text
	inWord := func(s string, i int) bool {
		return i > 0 && i < len(s) && text.ClassOf(s, text.Prev(s, i), false) == text.Word && text.ClassOf(s, i, false) == text.Word
	}
	first := 0
	for first < min(len(old), len(now)) {
		i := text.Next(old, first)
		if i != text.Next(now, first) || old[first:i] != now[first:i] {
			break
		}
		first = i
	}
	for inWord(old, first) || inWord(now, first) {
		first = text.Prev(old, first)
	}
	a, b := len(old), len(now) // where the same begins again
	for a > first && b > first {
		i, j := text.Prev(old, a), text.Prev(now, b)
		if i < first || j < first || old[i:a] != now[j:b] {
			break
		}
		a, b = i, j
	}
	for inWord(old, a) || inWord(now, b) {
		n := text.Next(old, a) - a
		a, b = a+n, b+n
	}
	after := func(p buffer.Pos, s string) buffer.Pos {
		if n := strings.Count(s, "\n"); n > 0 {
			return buffer.Pos{Line: p.Line + n, Col: len(s) - strings.LastIndexByte(s, '\n') - 1}
		}
		return buffer.Pos{Line: p.Line, Col: p.Col + len(s)}
	}
	from := after(t.from, old[:first])
	return swap{from, after(from, old[first:a]), now[first:b]}
}
