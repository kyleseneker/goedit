package editor

import (
	"slices"

	"github.com/kyleseneker/goedit/internal/buffer"
	"github.com/kyleseneker/goedit/internal/diff"
)

// disk is what is known about other programs having changed a file.
type disk struct {
	looks int            // how often it was looked at
	now   *buffer.Buffer // what it holds, if that isn't what was last read or saved
	told  bool           // the user knows about that
	dirty bool           // there were changes to save the last time around
}

// Refresh looks again at what other programs may have changed, for when the
// user has been away.
func (e *Editor) Refresh() {
	for _, f := range e.files {
		f.git.asked = false
	}
	e.syncGit()
	e.look(e.files, false)
}

// look checks in the background whether files are still as they were last read
// or saved. told means that the user knows already if they aren't.
func (e *Editor) look(files []*File, told bool) {
	type visit struct {
		file  *File
		looks int
		read  func() (*buffer.Buffer, error)
		now   *buffer.Buffer
		err   error
	}
	var all []*visit
	for _, f := range files {
		if f.Path != "" {
			f.disk.looks++
			all = append(all, &visit{file: f, looks: f.disk.looks, read: f.Newer()})
		}
	}
	if len(all) == 0 {
		return
	}
	e.background(func() func() {
		for _, a := range all {
			a.now, a.err = a.read()
		}
		return func() {
			for _, a := range all {
				d := &a.file.disk
				// Leave it if there is a newer answer, or one on its way. A file
				// that can't be read at the moment may be back before long.
				if a.err != nil || d.looks != a.looks {
					continue
				}
				if d.now == nil || a.now == nil || !d.now.SameAs(a.now) {
					d.now, d.told = a.now, told
				}
				a.file.compareWithDisk()
			}
		}
	})
}

// settled forgets what was on disk, because the text has been read or saved
// since.
func (f *File) settled() {
	f.disk = disk{looks: f.disk.looks + 1, dirty: f.disk.dirty}
	if f.other != nil && f.other.disk {
		f.compare(nil)
	}
}

// syncDisk follows up on other programs having changed files. It reads them
// again if that loses nothing, and otherwise leaves it to the user.
func (e *Editor) syncDisk() {
	var touched, again, clash, gone []*File
	for _, f := range e.files {
		dirty := f.Modified()
		if dirty && !f.disk.dirty {
			touched = append(touched, f)
		}
		f.disk.dirty = dirty
		now := f.disk.now
		switch {
		case now == nil:
		case now.IsNew():
			if !f.disk.told {
				gone = append(gone, f)
			}
		case (e.idle() || !f.disk.told) && sameText(now, f.Buffer):
			e.reread(f, now) // which only notes that there is nothing to save
		case dirty || f.Redoable() != 0:
			if !f.disk.told {
				clash = append(clash, f)
			}
		case e.idle() && f.waiting == nil:
			e.reread(f, now)
			again = append(again, f)
		}
	}
	e.look(touched, false) // better to know now than when it is time to save
	for _, f := range slices.Concat(clash, gone) {
		f.disk.told = true
	}
	// Only one can be mentioned, and the one in front of the user comes first.
	first := func(files []*File) string {
		if f := e.View().File; slices.Contains(files, f) {
			return f.Name()
		}
		return files[0].Name()
	}
	switch {
	case len(clash) > 0:
		e.Warn(first(clash) + " changed on disk (:diff compares, :e! takes that, :w! keeps yours)")
	case len(gone) > 0:
		e.Warn(first(gone) + " isn't on disk any more (:w puts it back)")
	case len(again) > 1:
		e.info(plural(len(again), "file") + " changed on disk and were read again")
	case len(again) > 0:
		e.info(first(again) + " changed on disk and was read again (u takes that back)")
	}
}

// reread gives a file the text that it was found to have on disk.
func (e *Editor) reread(f *File, now *buffer.Buffer) {
	e.rewrite(f, func(at buffer.Pos) []diff.Hunk { return f.Reread(now, at) })
	f.settled()
	f.git.asked = false
	if f.detectLanguage() {
		e.chooseIndent(f)
	}
}

// rewrite changes much of a file at once, keeping the cursors at the lines they
// are on. change is given the one to come back to when that is undone, and
// returns what it did.
func (e *Editor) rewrite(f *File, change func(cursor buffer.Pos) []diff.Hunk) {
	var views []*View
	for _, w := range e.windows() {
		if w.view.File == f {
			views = append(views, w.view)
		}
	}
	if f.parked != nil && !slices.Contains(views, f.parked) {
		views = append(views, f.parked)
	}
	var at buffer.Pos
	var before []View
	for i, v := range views {
		before = append(before, *v)
		if i == 0 || v == e.View() {
			at = v.Cursor
		}
	}
	hunks := change(at)
	now := func(line int) int { return min(diff.Follow(hunks, line), f.Len()-1) }
	for i, v := range views {
		was := before[i]
		v.Top = now(was.Top)
		v.moveTo(buffer.Pos{Line: now(was.Cursor.Line), Col: was.Cursor.Col})
	}
}

func sameText(a, b *buffer.Buffer) bool {
	return slices.Equal(a.Lines(), b.Lines()) && a.Format() == b.Format()
}

// Note returns what else there is to say about a file, or "".
func (f *File) Note() string {
	switch now := f.disk.now; {
	case f.other != nil:
		return "compared with " + f.other.short
	case now == nil:
		return ""
	case now.IsNew():
		return "not on disk"
	}
	return "changed on disk"
}
