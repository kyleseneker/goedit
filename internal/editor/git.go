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
	copy   []byte   // as it is there
	before []string // its lines

	compared bool // hunks are for the text at a version, and nothing else has changed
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
					f.git.has = ok
					f.git.holds(data)
				}
			}
		})
	}
}

// holds takes in what Git's copy is now.
func (g *tracked) holds(data []byte) {
	g.copy, g.before, g.compared = data, textLines(buffer.FromString(string(data))), false
}

// textLines returns the lines of a text, of which an empty one has none.
func textLines(b *buffer.Buffer) []string {
	if b.Len() == 1 && b.Line(0) == "" {
		return nil
	}
	return b.Lines()
}

// before returns the lines that a file is compared with, which are Git's unless
// the user asked for something else.
func (e *Editor) before(f *File) (lines []string, ok bool) {
	if f.other != nil {
		return f.other.lines, true
	}
	return f.git.before, f.git.has && e.Git
}

// hunks returns how a file differs from what it is compared with.
func (e *Editor) hunks(f *File) []diff.Hunk {
	before, ok := e.before(f)
	if !ok {
		return nil
	}
	g := &f.git
	if !g.compared || g.version != f.Version() {
		g.hunks, g.version, g.compared = diff.Lines(before, textLines(f.Buffer)), f.Version(), true
	}
	return g.hunks
}

// Sign returns how a line of a file differs from what the file is compared with.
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
	if f.other != nil {
		return f.other.same()
	}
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
	before, _ := e.before(v.File)
	add("-", before[h.OldFrom:h.OldTo])
	add("+", textLines(v.Buffer)[h.NewFrom:h.NewTo])
}

// undoHunk puts back what the change at the cursor replaced.
func (e *Editor) undoHunk() {
	v := e.View()
	h, ok := e.hunkHere(v)
	if !ok {
		return
	}
	end := h.NewTo
	if len(textLines(v.Buffer)) == 0 {
		end = 1 // there is an empty line all the same
	}
	before, _ := e.before(v.File)
	v.ReplaceLines(h.NewFrom, end, before[h.OldFrom:h.OldTo])
	v.moveTo(v.firstNonBlank(min(h.NewFrom, v.Len()-1)))
	if v.other != nil {
		e.info("This is as in " + v.other.name + " now")
		return
	}
	e.info(fmt.Sprintf("Took back a change to %s", plural(max(h.OldTo-h.OldFrom, h.NewTo-h.NewFrom), "line")))
}

// stageHunk makes the change at the cursor, and no other, part of what the next
// commit has.
func (e *Editor) stageHunk() {
	v := e.View()
	switch {
	case v.other != nil:
		e.fail("These are differences from " + v.other.name + ", not from Git (:diffoff goes back)")
		return
	case !v.git.has && v.Path != "" && e.Git:
		e.fail("Git doesn't have this file (:!git add % adds it)")
		return
	}
	h, ok := e.hunkHere(v)
	if !ok {
		return
	}
	lines, before := textLines(v.Buffer), v.git.before
	b := buffer.FromString(string(v.git.copy))
	b.ReplaceLines(h.OldFrom, max(h.OldTo, 1-len(before)), lines[h.NewFrom:h.NewTo]) // an empty text has a line too
	if h.OldTo == len(before) && h.NewTo == len(lines) {
		b.EndLike(v.Buffer)
	}
	if err := e.Stage(v.Path, v.git.copy, b.Bytes()); err != nil {
		e.fail("Can't stage this: " + err.Error())
		v.git.asked = false // it may be because that isn't Git's copy any more
		return
	}
	v.git.times++ // what is on its way is from before
	v.git.holds(b.Bytes())
	says := "Staged " + plural(max(h.OldTo-h.OldFrom, h.NewTo-h.NewFrom), "line")
	if v.Modified() {
		says += ", but the file isn't saved"
	}
	e.info(says)
}

// blame shows who last changed the current line, and what they had to say.
func (e *Editor) blame() {
	v := e.View()
	if v.Path == "" || e.Blame == nil {
		e.fail("Git doesn't have this file")
		return
	}
	here, ask := e.staying(), e.Blame
	path, text, line := v.Path, v.Bytes(), v.Cursor.Line
	e.background(func() func() {
		s, err := ask(path, text, line)
		return func() {
			switch {
			case !here():
			case err != nil:
				e.fail(err.Error())
			case s == "":
				e.info("This line isn't committed yet")
			default:
				for line := range strings.SplitSeq(strings.TrimSpace(s), "\n") {
					e.popup = append(e.popup, PopupLine{Text: line})
				}
			}
		}
	})
}
