package editor

import (
	"fmt"
	"slices"
	"strings"

	"github.com/kyleseneker/goedit/internal/buffer"
	"github.com/kyleseneker/goedit/internal/diff"
	"github.com/kyleseneker/goedit/internal/syntax"
)

// tracked is what is known about Git's copy of a file.
type tracked struct {
	asked  bool     // there is no need to look at it again
	times  int      // how often it was asked for
	has    bool     // Git has the file
	before []string // its lines

	compared bool // hunks are for the text at a version
	version  int
	hunks    []diff.Hunk
}

// Sign says how a line differs from Git's copy of the file.
type Sign int

const (
	Same Sign = iota
	Added
	Changed
	RemovedBelow // something between this line and the next is gone
	RemovedAbove // the same, before the first line
)

func gitActions() map[string]action {
	return map[string]action{"]c": {run: nextHunk(1)}, "[c": {run: nextHunk(-1)}}
}

// Refresh looks again at what other programs may have changed, for when the
// user has been away.
func (e *Editor) Refresh() {
	for _, f := range e.files {
		f.git.asked = false
	}
	e.syncGit()
}

// syncGit fetches Git's copy of the files on screen.
func (e *Editor) syncGit() {
	if e.GitCopy == nil || !e.Git {
		return
	}
	for _, f := range e.files {
		if f.git.asked || f.Path == "" || !e.visible(f) {
			continue
		}
		f.git.asked = true
		f.git.times++
		path, times, get := f.Path, f.git.times, e.GitCopy
		e.background(func() func() {
			data, ok := get(path)
			return func() {
				if f.Path == path && f.git.times == times { // or else there is a newer one on its way
					f.git.has, f.git.before, f.git.compared = ok, textLines(buffer.FromString(string(data))), false
				}
			}
		})
	}
}

// textLines returns the lines of a text, of which an empty one has none.
func textLines(b *buffer.Buffer) []string {
	if b.Len() == 1 && b.Line(0) == "" {
		return nil
	}
	return b.Lines()
}

// hunks returns how a file differs from Git's copy.
func (e *Editor) hunks(f *File) []diff.Hunk {
	g := &f.git
	if !g.has || !e.Git {
		return nil
	}
	if !g.compared || g.version != f.Version() {
		g.hunks, g.version, g.compared = diff.Lines(g.before, textLines(f.Buffer)), f.Version(), true
	}
	return g.hunks
}

// Sign returns how a line of a file differs from Git's copy.
func (e *Editor) Sign(f *File, line int) Sign {
	for _, h := range e.hunks(f) {
		switch {
		case h.NewFrom <= line && line < h.NewTo && h.OldFrom == h.OldTo:
			return Added
		case h.NewFrom <= line && line < h.NewTo:
			return Changed
		case h.NewFrom == h.NewTo && h.NewFrom == line+1:
			return RemovedBelow
		case h.NewFrom == h.NewTo && h.NewFrom == 0 && line == 0:
			return RemovedAbove
		}
	}
	return Same
}

// hunkLines returns the lines that a hunk is shown at, which for lines that were
// removed is the one before.
func hunkLines(h diff.Hunk) (first, last int) {
	if h.NewFrom == h.NewTo {
		n := max(0, h.NewFrom-1)
		return n, n
	}
	return h.NewFrom, h.NewTo - 1
}

// nextHunk goes to the change after or before the cursor.
func nextHunk(dir int) func(*Editor, *View, command) {
	return func(e *Editor, v *View, _ command) {
		all := e.hunks(v.File)
		if len(all) == 0 {
			e.fail(e.unchanged(v.File))
			return
		}
		i := nextOf(len(all), dir, func(i int) int {
			first, _ := hunkLines(all[i])
			return first - v.Cursor.Line
		})
		first, _ := hunkLines(all[i])
		v.addJump()
		v.moveTo(v.firstNonBlank(first))
	}
}

// nextOf returns which of n places, which are in order, is the nearest after
// the cursor, or before it if dir is negative. It starts over at the ends. The
// function returns where a place is relative to the cursor.
func nextOf(n, dir int, from func(i int) int) int {
	if dir > 0 {
		for i := range n {
			if from(i) > 0 {
				return i
			}
		}
		return 0
	}
	for i := n - 1; i >= 0; i-- {
		if from(i) < 0 {
			return i
		}
	}
	return n - 1
}

// unchanged says why there are no changes to show.
func (e *Editor) unchanged(f *File) string {
	if !f.git.has || !e.Git {
		return "Git doesn't have this file"
	}
	return "No changes since Git's copy"
}

// hunkHere returns the change at the cursor, or says that there is none.
func (e *Editor) hunkHere(v *View) (h diff.Hunk, ok bool) {
	all := e.hunks(v.File)
	i := slices.IndexFunc(all, func(h diff.Hunk) bool {
		first, last := hunkLines(h)
		return first <= v.Cursor.Line && v.Cursor.Line <= last
	})
	switch {
	case i >= 0:
		return all[i], true
	case len(all) == 0:
		e.fail(e.unchanged(v.File))
	default:
		e.fail("No change here (]c goes to the next)")
	}
	return h, false
}

// showHunk shows what the change at the cursor did.
func (e *Editor) showHunk() {
	v := e.View()
	h, ok := e.hunkHere(v)
	if !ok {
		return
	}
	add := func(mark string, lines []string) {
		for _, line := range lines {
			l := PopupLine{Text: mark + line}
			l.Spans, _ = syntax.Named("diff").Line(l.Text, syntax.State{})
			e.popup = append(e.popup, l)
		}
	}
	add("-", v.git.before[h.OldFrom:h.OldTo])
	add("+", textLines(v.Buffer)[h.NewFrom:h.NewTo])
}

// undoHunk puts back what the change at the cursor replaced.
func (e *Editor) undoHunk() {
	v := e.View()
	h, ok := e.hunkHere(v)
	if !ok {
		return
	}
	old := strings.Join(v.git.before[h.OldFrom:h.OldTo], "\n")
	switch {
	case h.OldFrom == h.OldTo:
		v.DeleteLines(h.NewFrom, h.NewTo-1)
	case h.NewFrom == h.NewTo && len(textLines(v.Buffer)) > 0:
		v.InsertLines(h.NewFrom, old)
	default:
		v.Replace(buffer.Pos{Line: h.NewFrom}, v.lineEnd(max(h.NewFrom, h.NewTo-1)), old)
	}
	v.moveTo(v.firstNonBlank(min(h.NewFrom, v.Len()-1)))
	e.info(fmt.Sprintf("Took back a change to %s", plural(max(h.OldTo-h.OldFrom, h.NewTo-h.NewFrom), "line")))
}
