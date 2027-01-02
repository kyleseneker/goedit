package editor

import (
	"cmp"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/kyleseneker/goedit/internal/buffer"
	"github.com/kyleseneker/goedit/internal/state"
	"github.com/kyleseneker/goedit/internal/text"
)

// Marks belong to a file. There is only one of each capital letter though, in
// whichever file that is, which may not be open.

func isCapital(name string) bool {
	r, _ := utf8.DecodeRuneInString(name)
	return unicode.IsUpper(r)
}

func isSmall(name string) bool {
	r, _ := utf8.DecodeRuneInString(name)
	return unicode.IsLetter(r) && !unicode.IsUpper(r)
}

// mark finds a mark in this file. Some depend on where the cursor is.
func (v *View) mark(name string) (buffer.Pos, bool) {
	switch name {
	case "'":
		name = "`"
	case "{":
		return v.paragraphUp(v.Cursor, false), true
	case "}":
		return v.paragraphDown(v.Cursor, false), true
	case "(":
		return v.prevSentence(v.Cursor, false), true
	case ")":
		return v.nextSentence(v.Cursor, false), true
	}
	p, ok := v.marks[name]
	return v.Clamp(p), ok
}

func setMark(e *Editor, v *View, c command) {
	if r, _ := utf8.DecodeRuneInString(c.arg); !unicode.IsLetter(r) {
		e.fail("Marks are named with a letter")
		return
	}
	if isCapital(c.arg) {
		e.forgetMark(c.arg)
	}
	v.marks[c.arg] = v.Cursor
}

func (e *Editor) forgetMark(name string) {
	for _, f := range e.files {
		delete(f.marks, name)
	}
	delete(e.memory.Marks, name)
}

// noteMarks remembers the capital marks in a file, for when it isn't open.
func (e *Editor) noteMarks(f *File) {
	if f.Path == "" || f.IsNew() {
		return
	}
	for name, p := range f.marks {
		place := state.Place{Path: f.realPath(), Line: p.Line, Col: p.Col}
		if isCapital(name) && e.memory.Marks[name] != place { // or else there is nothing new about it
			e.memory.Mark(name, place)
			e.learned.Mark(name, place)
		}
	}
}

// findMarks gives a file that has been opened the marks that were left in it.
func (e *Editor) findMarks(f *File) {
	for name, p := range e.memory.Marks {
		if f.Path != "" && p.Path == f.realPath() {
			f.marks[name] = f.Clamp(buffer.Pos{Line: p.Line, Col: p.Col})
		}
	}
}

// markElsewhere finds a mark in another file. That is nil if it isn't open, and
// then there is only a path.
func (e *Editor) markElsewhere(v *View, name string) (f *File, path string, p buffer.Pos, ok bool) {
	if _, here := v.marks[name]; here || !isCapital(name) {
		return nil, "", p, false
	}
	for _, f := range e.files {
		if p, ok := f.marks[name]; ok {
			return f, f.Path, p, true
		}
	}
	place, ok := e.memory.Marks[name]
	return nil, short(place.Path), buffer.Pos{Line: place.Line, Col: place.Col}, ok
}

// goToMark goes to a mark in another file. It reports false if c is about
// anything else.
func (e *Editor) goToMark(v *View, c command) bool {
	name, quietly := strings.CutPrefix(c.name, "g") // which isn't remembered as a jump
	if name != "`" && name != "'" || c.op != "" || e.selecting() {
		return false
	}
	f, path, p, ok := e.markElsewhere(v, c.arg)
	switch {
	case !ok:
		return false
	case f == nil:
		if _, err := os.Stat(path); err != nil {
			e.fail("Mark " + c.arg + " is in a file that isn't there any more: " + path)
			return true
		}
		if !quietly {
			v.addJump()
		}
		if !e.goInto(path, p) {
			return true
		}
	default:
		if !quietly {
			v.addJump()
		}
		e.showFile(f)
		e.View().arriveAt(p)
	}
	if v = e.View(); name == "'" {
		v.moveTo(v.firstNonBlank(v.Cursor.Line))
	}
	return true
}

func toMark(e *Editor, v *View, c command) (buffer.Pos, bool) {
	if p, ok := v.mark(c.arg); ok {
		return p, true
	}
	if f, path, _, ok := e.markElsewhere(v, c.arg); ok {
		if f != nil {
			path = f.Name()
		}
		e.fail("Mark " + c.arg + " is in " + path)
	} else {
		e.fail("Mark not set: " + c.arg)
	}
	return v.Cursor, false
}

// nextMark goes to the next small letter's mark, or back to the one before. The
// motions that take whole lines leave out the others in this one.
func nextMark(e *Editor, v *View, c command) (buffer.Pos, bool) {
	var all []buffer.Pos
	lines := motions[c.name].shape == linewise
	for name, p := range v.marks {
		if p = v.Clamp(p); !isSmall(name) {
			continue
		}
		if lines {
			p = v.firstNonBlank(p.Line)
		}
		all = append(all, p)
	}
	slices.SortFunc(all, func(a, b buffer.Pos) int { return cmp.Or(a.Line-b.Line, a.Col-b.Col) })
	to := v.Cursor
	past := func(p buffer.Pos) bool { return to.Before(p) && !(lines && p.Line == to.Line) }
	if c.name[0] == '[' {
		slices.Reverse(all)
		past = func(p buffer.Pos) bool { return p.Before(to) && !(lines && p.Line == to.Line) }
	}
	for range c.times() {
		i := slices.IndexFunc(all, past)
		if i < 0 {
			break
		}
		to = all[i]
	}
	if to == v.Cursor {
		e.fail("No more marks that way")
		return to, false
	}
	return to, true
}

// listMarks is ":marks", which lists the marks in this file and the capital
// ones in any other.
func listMarks(e *Editor, v *View, _ exCommand) {
	var all []choice
	for _, f := range e.files {
		for name, p := range f.marks {
			if isCapital(name) || isSmall(name) && f == v.File {
				all = append(all, e.markIn(f, name, p))
			}
		}
	}
	for name, p := range e.memory.Marks {
		if f, path, at, ok := e.markElsewhere(v, name); ok && f == nil {
			all = append(all, choice{text: fmt.Sprintf("%s  %s:%d", name, path, p.Line+1), path: path, placed: true, from: at, to: at})
		}
	}
	if len(all) == 0 {
		e.info("No marks are set")
		return
	}
	slices.SortFunc(all, func(a, b choice) int { return cmp.Compare(a.text, b.text) })
	e.pickPlace("Marks", all).ordered = true
}

func (e *Editor) markIn(f *File, name string, p buffer.Pos) choice {
	c := found(name+"  "+f.Name(), p.Line, f.Line(p.Line), span{from: p, to: p})
	if c.path = f.Path; c.path == "" {
		c.show = f
		c.run = func() {
			if slices.Contains(e.files, f) { // not if it was closed since
				e.View().addJump()
				e.showFile(f)
				e.View().arriveAt(p)
			}
		}
	}
	return c
}

// deleteMarks is ":delm ab", or ":delm!" for all the small letters.
func deleteMarks(e *Editor, v *View, x exCommand) {
	names := strings.Join(strings.Fields(x.arg), "")
	if (names == "") != x.bang {
		e.fail("Usage: :delm ab, or :delm! for all the small letters")
		return
	}
	if x.bang {
		maps.DeleteFunc(v.marks, func(name string, _ buffer.Pos) bool { return isSmall(name) })
	}
	for i := 0; i < len(names); i = text.Next(names, i) {
		name := names[i:text.Next(names, i)]
		if delete(v.marks, name); isCapital(name) {
			e.forgetMark(name)
			e.learned.Mark(name, state.Place{})
		}
	}
}
