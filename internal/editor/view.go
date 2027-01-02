package editor

import (
	"math"
	"slices"

	"github.com/kyleseneker/goedit/internal/buffer"
	"github.com/kyleseneker/goedit/internal/text"
)

// View is a window's place in a file: where the cursor is, and which part of
// the text is on screen.
type View struct {
	*File
	Cursor buffer.Pos
	Top    int // first visible line
	Skip   int // rows of that line above the window, if it wraps
	Left   int // first visible display column, if lines don't wrap
	Gutter int // columns taken by line numbers

	width, height int  // size of the area showing text
	wrap          bool // whether long lines continue on the next row
	wrapped       wrapped

	want   int        // display column that vertical movement aims for, or one of those below
	anchor buffer.Pos // the fixed end of the visual selection
	last   selection  // for gv

	trail
}

type selection struct {
	anchor, cursor buffer.Pos
	want           int
	mode           Mode
}

func (s *selection) changed(c buffer.Change) {
	s.anchor, s.cursor = c.Adjust(s.anchor), c.Adjust(s.cursor)
}

// changed keeps a view that isn't being used at the same text.
func (v *View) changed(c buffer.Change) {
	v.Cursor = c.Adjust(v.Cursor)
	v.Top = c.Adjust(buffer.Pos{Line: v.Top}).Line
}

// Columns to want that aren't a number.
const (
	endOfLine  = math.MaxInt // the end of the line, however long it is
	cursorsOwn = -1          // the one the cursor is in
)

// copy returns a separate view of the same place.
func (v *View) copy() *View {
	c := *v
	c.jumps, c.followed = slices.Clone(v.jumps), slices.Clone(v.followed)
	return &c
}

func (v *View) line() string { return v.Line(v.Cursor.Line) }

// CursorColumn returns the display column of the cursor within its line.
func (v *View) CursorColumn() int {
	return text.Column(v.line(), v.Cursor.Col, v.TabWidth)
}

// moveTo puts the cursor at p and makes its column the one to aim for.
func (v *View) moveTo(p buffer.Pos) {
	v.Cursor = v.Clamp(p)
	v.want = cursorsOwn // finding out which that is takes a while in a long line
}

// aim returns the column that vertical movement aims for, or endOfLine.
func (v *View) aim() int {
	if v.want == cursorsOwn {
		v.want = v.CursorColumn()
	}
	return v.want
}

// inLine returns the position in line n nearest the wanted column.
func (v *View) inLine(n int) buffer.Pos {
	line := v.Line(n)
	if v.aim() == endOfLine {
		return buffer.Pos{Line: n, Col: len(line)}
	}
	return buffer.Pos{Line: n, Col: text.AtColumn(line, v.want, v.TabWidth)}
}

// firstNonBlank returns the position of the first visible character of line n.
func (v *View) firstNonBlank(n int) buffer.Pos {
	line := v.Line(n)
	in := len(text.Indent(line))
	if in == len(line) {
		in = text.Last(line)
	}
	return buffer.Pos{Line: n, Col: in}
}

// clampCursor keeps the cursor on a character. Only when inserting or
// selecting may it sit past the last one.
func (v *View) clampCursor(pastEnd bool) {
	v.Cursor = v.Clamp(v.Cursor)
	if line := v.line(); !pastEnd && v.Cursor.Col >= len(line) {
		v.Cursor.Col = text.Last(line)
	}
}

// forward returns the position one character on, crossing line breaks.
func (v *View) forward(p buffer.Pos) (buffer.Pos, bool) {
	if line := v.Line(p.Line); p.Col < len(line) {
		return buffer.Pos{Line: p.Line, Col: text.Next(line, p.Col)}, true
	}
	if p.Line+1 < v.Len() {
		return buffer.Pos{Line: p.Line + 1}, true
	}
	return p, false
}

// backward returns the position one character back, crossing line breaks.
func (v *View) backward(p buffer.Pos) (buffer.Pos, bool) {
	if p.Col > 0 {
		return buffer.Pos{Line: p.Line, Col: text.Prev(v.Line(p.Line), p.Col)}, true
	}
	if p.Line > 0 {
		return buffer.Pos{Line: p.Line - 1, Col: len(v.Line(p.Line - 1))}, true
	}
	return p, false
}

// jump is somewhere that a long move started from.
type jump struct {
	file *File
	buffer.Pos
}

// trail is a window's list of jumps. It moves along when the window shows
// another file.
type trail struct {
	jumps []jump
	at    int // where Ctrl-O has got to; len(jumps) when not going back

	followed []jump // only those to somewhere that a name or a list led to, for Ctrl-T

	before *File // the one shown before this, for Ctrl-^; may be nil
}

// addJump records the cursor before a long move, for Ctrl-O and "“".
func (v *View) addJump() {
	v.marks["`"] = v.Cursor
	v.jumps = slices.DeleteFunc(v.jumps, func(j jump) bool { return j.file == v.File && j.Line == v.Cursor.Line })
	v.jumps = append(v.jumps, jump{v.File, v.Cursor})
	if len(v.jumps) > maxJumps {
		v.jumps = v.jumps[1:]
	}
	v.at = len(v.jumps)
}

// maxJumps is how many places to remember.
const maxJumps = 100
