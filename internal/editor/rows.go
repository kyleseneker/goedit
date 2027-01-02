package editor

import (
	"github.com/kyleseneker/goedit/internal/buffer"
	"github.com/kyleseneker/goedit/internal/text"
)

// Row is one row of a window's text: all of a line, or part of one that wraps.
type Row struct {
	Line int
	text.Row
}

// spot identifies a row: a line, and which of its rows if it wraps. Scrolling
// and paging go by rows, which without wrapping are the same as lines.
type spot struct{ line, row int }

func (s spot) before(o spot) bool {
	return s.line < o.line || s.line == o.line && s.row < o.row
}

// wrapped is a line and the rows it was divided into. Handling one key can ask
// for the same line many times, which adds up if it is enormous.
type wrapped struct {
	text       string
	width, tab int
	rows       []text.Row
}

func (v *View) rows(line int) []text.Row {
	w := wrapped{text: v.Line(line), tab: v.TabWidth}
	if v.wrap {
		w.width = max(1, v.width-1) // the cursor needs a column after the text
	}
	if old := v.wrapped; old.rows == nil || w.text != old.text || w.width != old.width || w.tab != old.tab {
		w.rows = text.Rows(w.text, w.width, w.tab)
		v.wrapped = w
	}
	return v.wrapped.rows
}

// cursorRow returns the row the cursor is on.
func (v *View) cursorRow() (spot, text.Row) {
	rows := v.rows(v.Cursor.Line)
	i := len(rows) - 1
	for i > 0 && rows[i].Start > v.Cursor.Col {
		i--
	}
	return spot{v.Cursor.Line, i}, rows[i]
}

// shownRow returns the row the cursor is on. If long lines don't wrap, it has only
// what is on screen.
func (v *View) shownRow() text.Row {
	_, row := v.cursorRow()
	if v.wrap {
		return row
	}
	line := v.line()
	if row.Start = text.AtColumn(line, v.Left, v.TabWidth); text.Column(line, row.Start, v.TabWidth) < v.Left {
		row.Start = text.Next(line, row.Start) // that one is cut off
	}
	return text.Row{Start: row.Start, End: text.AtColumn(line, v.Left+v.width, v.TabWidth), Col: v.Left}
}

// lastIn returns the last character of the cursor's row.
func (v *View) lastIn(row text.Row) int { return max(row.Start, text.Prev(v.line(), row.End)) }

func (v *View) top() spot {
	line := max(0, min(v.Top, v.Len()-1))
	return spot{line, min(v.Skip, len(v.rows(line))-1)}
}

func (v *View) setTop(s spot) { v.Top, v.Skip = s.line, s.row }

// step returns the row n further down, or up if n is negative, stopping at the
// ends of the file.
func (v *View) step(s spot, n int) spot {
	rows := len(v.rows(s.line))
	for ; n > 0; n-- {
		if s.row+1 < rows {
			s.row++
		} else if s.line+1 < v.Len() {
			s = spot{line: s.line + 1}
			rows = len(v.rows(s.line))
		} else {
			break
		}
	}
	for ; n < 0; n++ {
		if s.row > 0 {
			s.row--
		} else if s.line > 0 {
			s.line--
			s.row = len(v.rows(s.line)) - 1
		} else {
			break
		}
	}
	return s
}

// inRow returns where the cursor goes when moved up or down to a row: as far
// along it as the cursor was aiming for in its own.
func (v *View) inRow(s spot) buffer.Pos {
	_, from := v.cursorRow()
	line, to := v.Line(s.line), v.rows(s.line)[s.row]
	col := len(line)
	if v.aim() != endOfLine {
		v.want += to.Col - from.Col
		col = text.AtColumn(line, v.want, v.TabWidth)
	}
	if to.End < len(line) {
		col = min(col, text.Prev(line, to.End))
	}
	return buffer.Pos{Line: s.line, Col: col}
}

// Rows returns the rows on screen, from the top. There are fewer than would
// fit if the file ends first.
func (v *View) Rows() []Row {
	var all []Row
	top := v.top()
	for n := top.line; n < v.Len(); n++ {
		for i, r := range v.rows(n) {
			if n == top.line && i < top.row {
				continue
			}
			if len(all) == v.height {
				return all
			}
			all = append(all, Row{Line: n, Row: r})
		}
	}
	return all
}

// below returns the first line that doesn't end on screen, or the last one of all.
func (v *View) below() int {
	rows := v.Rows()
	last := rows[len(rows)-1]
	if last.End == len(v.Line(last.Line)) {
		return min(last.Line+1, v.Len()-1)
	}
	return last.Line
}

// CursorAt returns where the cursor is in the part of the window that shows
// text.
func (v *View) CursorAt() (x, y int) {
	at, row := v.cursorRow()
	for s := v.top(); s.before(at) && y < v.height-1; y++ {
		s = v.step(s, 1)
	}
	return max(0, min(v.CursorColumn()-row.Col-v.Left, v.width-1)), y
}

// scroll brings the cursor into view, keeping some rows of context around it.
// This is the only place that decides scrolling for cursor movement, so no
// command can leave the cursor off screen.
func (v *View) scroll(context int) {
	context = max(0, min(context, (v.height-1)/2))
	at, _ := v.cursorRow()
	top := v.top()
	if highest := v.step(at, -context); highest.before(top) {
		top = highest
	}
	if lowest := v.step(v.step(at, context), 1-v.height); top.before(lowest) {
		top = lowest
	}
	v.setTop(top)
	v.scrollSideways()
}

func (v *View) scrollSideways() {
	if v.wrap {
		v.Left = 0
		return
	}
	start, end := v.columns(v.Cursor)
	if start < v.Left || end > v.Left+v.width {
		// Jump by half a window so that long lines don't scroll on every key.
		v.Left = max(0, start-v.width/2)
		if end <= v.width {
			v.Left = 0
		}
	}
}

// cursorAtRow scrolls to put the cursor n rows down the window.
func (v *View) cursorAtRow(n int) {
	at, _ := v.cursorRow()
	v.setTop(v.step(at, -n))
}

// arriveAt goes to a position from elsewhere, with a good part of what comes
// before it in view, and most of what comes after.
func (v *View) arriveAt(p buffer.Pos) {
	v.moveTo(p)
	v.cursorAtRow(v.height / 3)
	last := v.step(v.top(), v.height-1)
	v.setTop(v.step(last, 1-v.height)) // further up if the file ends before the window
}

// scrollBy moves the window and the cursor by the same number of rows.
func (e *Editor) scrollBy(v *View, n int) {
	at, _ := v.cursorRow()
	to := v.step(at, n)
	if to == at {
		e.fail("")
		return
	}
	v.setTop(v.step(v.top(), n))
	v.Cursor = v.inRow(to)
}

func (e *Editor) halfPage(v *View, dir int) {
	e.arrange() // in case a macro has moved on
	e.scrollBy(v, dir*max(1, v.height/2))
}

func (e *Editor) page(v *View, down bool, count int) {
	e.arrange()
	n := count * max(1, v.height-2)
	if !down {
		n = -n
	}
	e.scrollBy(v, n)
}

// scrollRows moves the window, taking the cursor along only at the edges.
func (e *Editor) scrollRows(v *View, n int) {
	e.arrange()
	top := v.step(v.top(), n)
	v.setTop(top)
	context := min(3, (v.height-1)/2)
	low, high := v.step(top, context), v.step(top, v.height-1-context)
	if top == (spot{}) {
		low = top
	}
	at, _ := v.cursorRow()
	if at.before(low) {
		v.Cursor = v.inRow(low)
	} else if high.before(at) {
		v.Cursor = v.inRow(high)
	}
}

// byRow makes the motion for "gj" or "gk".
func byRow(dir int) motion {
	return motion{keep: true, move: func(_ *Editor, v *View, c command) (buffer.Pos, bool) {
		at, _ := v.cursorRow()
		to := v.step(at, dir*c.times())
		if to == at {
			return v.Cursor, false
		}
		return v.inRow(to), true
	}}
}
