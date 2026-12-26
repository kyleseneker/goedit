package editor

import "github.com/kyleseneker/goedit/internal/text"

// detour is a single Normal mode command in the middle of typing, after Ctrl-O.
type detour struct {
	over bool // it was Replace mode
	past bool // the cursor was past the last character of its line
}

// takeDetour leaves Insert mode for one command.
func (e *Editor) takeDetour() {
	v := e.View()
	p, over := v.Cursor, e.insert.over
	e.suggest = nil
	e.insert.count = 1
	e.stopInsert()
	v.moveTo(p)
	e.detour = &detour{over: over, past: p.Col > 0 && p.Col == len(v.Line(p.Line))}
}

// asOne runs something that presses many keys, which count as one command when
// it comes to going back to typing.
func (e *Editor) asOne(f func()) {
	d := e.detour
	e.detour = nil
	f()
	e.detour = d
}

// endDetour goes back to typing once the command is complete, unless that has
// started to do so itself.
func (e *Editor) endDetour() {
	d, v := e.detour, e.View()
	if e.mode == Insert {
		e.detour = nil
		return
	}
	if e.mode != Normal || e.prompt != nil || e.picker != nil || len(e.pending) > 0 {
		return
	}
	e.detour = nil
	e.startInsert(1, nil)
	e.insert.over = d.over
	if v.want == endOfLine || d.past && v.Cursor.Col == text.Last(v.line()) {
		v.moveTo(v.lineEnd(v.Cursor.Line))
	}
}
