package editor

import (
	"errors"
	"io/fs"
	"slices"
	"time"

	"github.com/kyleseneker/goedit/internal/buffer"
)

const (
	copyDelay = 5 * time.Second // from a change to the copy that has it
	noVersion = -1              // which no text has
)

// kept is what is known about the copy of a file's unsaved text.
type kept struct {
	id      int
	there   bool
	version int  // of the text in there
	busy    bool // the background is seeing to it
	took    time.Duration
}

// syncCopy sees to it that there is a copy of a file's text for as long as it
// isn't saved, in case goedit gets no chance to rescue it.
func (e *Editor) syncCopy(f *File) {
	k := &f.kept
	if e.Copies == nil || k.busy {
		return // to come back later
	}
	switch wanted := e.Recovery && f.Modified() && slices.Contains(e.files, f); {
	case wanted && k.version != f.Version():
		// A large file takes a while, so it isn't copied as often.
		wait := max(e.copyDelay, 20*k.took)
		e.keep(f, func() func() {
			time.Sleep(wait)
			return func() { e.copyNow(f) }
		})
	case !wanted && k.there:
		k.there, k.version = false, noVersion
		copies := e.Copies
		e.keep(f, func() func() {
			copies.Drop(k.id)
			return func() {}
		})
	}
}

// keep does something about a copy in the background, one thing at a time.
func (e *Editor) keep(f *File, work func() (done func())) {
	f.kept.busy = true
	e.background(func() func() {
		done := work()
		return func() {
			f.kept.busy = false
			done()
			e.syncCopy(f)
		}
	})
}

// copyNow copies a file's text as it is now, if that is still to be done.
func (e *Editor) copyNow(f *File) {
	if !e.Recovery || !f.Modified() || !slices.Contains(e.files, f) {
		return
	}
	k, copies := &f.kept, e.Copies
	path, text, version := f.rescueName(), f.Copy(), f.Version()
	e.keep(f, func() func() {
		start := time.Now()
		err := copies.Write(k.id, path, text.Bytes())
		took := time.Since(start)
		return func() {
			k.version, k.took = version, took
			if err == nil {
				k.there = true
			} else if !e.copyFails {
				e.copyFails = true
				var at *fs.PathError
				if errors.As(err, &at) {
					err = at.Err // the path would leave no room for this
				}
				e.Warn("Can't keep a copy of what isn't saved: " + err.Error())
			}
		}
	})
}

// rescueName returns the full path of a file, or the one that it goes by if it
// has none.
func (f *File) rescueName() string {
	if f.Path == "" {
		return realPath(buffer.Untitled)
	}
	return f.realPath()
}
