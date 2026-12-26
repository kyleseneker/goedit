package editor

import (
	"github.com/kyleseneker/goedit/internal/buffer"
	"github.com/kyleseneker/goedit/internal/text"
)

// changes knows where a file has been changed. The last command's change also
// has the marks "[", "]", and ".".
type changes struct {
	places  []buffer.Pos // the oldest first
	at      int          // which of them "g;" has got to
	touched bool         // the command that is being carried out has set "[" and "]"
}

// maxChanges limits how many places a file remembers.
const maxChanges = 100

// touch makes "[" and "]" cover some text as well as whatever else the same
// command has changed or copied. to is just after it.
func (f *File) touch(from, to buffer.Pos) {
	if to.Line > from.Line && from.Col > 0 && from.Col == len(f.Line(from.Line)) { // it starts with a line break
		from = buffer.Pos{Line: from.Line + 1}
	}
	switch {
	case !from.Before(to):
		to = from
	case to.Col == 0:
		to = buffer.Pos{Line: to.Line - 1, Col: text.Last(f.Line(to.Line - 1))}
	default:
		to.Col = text.Prev(f.Line(to.Line), to.Col)
	}
	if !f.changes.touched || from.Before(f.marks["["]) {
		f.marks["["] = from
	}
	if !f.changes.touched || f.marks["]"].Before(to) {
		f.marks["]"] = to
	}
	f.changes.touched = true
}

// noteChange remembers where the last command changed something. There is one
// place for changes in a row to the same line.
func (f *File) noteChange() {
	c, p := &f.changes, f.marks["]"]
	f.marks["."] = p
	if n := len(c.places); n > 0 && c.places[n-1].Line == p.Line {
		c.places = c.places[:n-1]
	}
	c.places = append(c.places, p)
	c.places = c.places[max(0, len(c.places)-maxChanges):]
	c.at = len(c.places)
}

// toChange makes the command that goes to an older or a newer change.
func toChange(by int, none string) action {
	do := func(e *Editor, v *View, c command) {
		all := &v.changes
		to := max(0, min(all.at+by*c.times(), len(all.places)-1))
		if len(all.places) == 0 || to == all.at {
			e.fail(none)
			return
		}
		all.at = to
		v.moveTo(all.places[to])
	}
	return action{do, do}
}

// insertAgain is "gi", which goes on typing where that last stopped.
func insertAgain(e *Editor, v *View, c command) {
	if p, ok := v.marks["^"]; ok {
		v.moveTo(p)
	}
	e.startInsert(c.times(), nil)
}
