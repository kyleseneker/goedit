package editor

import (
	"strings"

	"github.com/kyleseneker/goedit/internal/buffer"
	"github.com/kyleseneker/goedit/internal/text"
)

// block is a rectangle of text. Its sides are display columns, so it is
// straight on screen whatever the lines hold.
type block struct {
	top, bottom int // lines
	left, right int // right isn't included; endOfLine takes in all of each line
}

// columns returns the display columns that the character at p takes up.
func (v *View) columns(p buffer.Pos) (start, end int) {
	for c := range text.Cells(v.Line(p.Line), v.TabWidth) {
		if c.Start == p.Col {
			return c.Col, c.Col + c.Width
		}
		start = c.Col + c.Width
	}
	return start, start + 1
}

func (e *Editor) selectedBlock() block {
	v := e.View()
	b := v.blockBetween(v.Clamp(v.anchor), v.Cursor)
	if v.want == endOfLine {
		b.left, _ = v.columns(v.Clamp(v.anchor))
		b.right = endOfLine
	}
	return b
}

// blockBetween returns the block with these two corners.
func (v *View) blockBetween(p, q buffer.Pos) block {
	b := block{top: min(p.Line, q.Line), bottom: max(p.Line, q.Line)}
	b.left, b.right = v.columns(p)
	start, end := v.columns(q)
	b.left, b.right = min(b.left, start), max(b.right, end)
	return b
}

// atOrAfter returns the first character of a line that starts at a column or
// beyond, and how many columns short of it the line is.
func (v *View) atOrAfter(line, col int) (p buffer.Pos, short int) {
	end := 0
	for c := range text.Cells(v.Line(line), v.TabWidth) {
		if c.Col >= col {
			return buffer.Pos{Line: line, Col: c.Start}, 0
		}
		end = c.Col + c.Width
	}
	return v.lineEnd(line), max(0, col-end)
}

// in returns the part of a line inside the block. Characters belong to the
// column they start in.
func (b block) in(v *View, line int) (from, to buffer.Pos) {
	from, _ = v.atOrAfter(line, b.left)
	to, _ = v.atOrAfter(line, b.right)
	return from, to
}

func (b block) contents(v *View) Register {
	rows := make([]string, 0, b.bottom-b.top+1)
	for n := b.top; n <= b.bottom; n++ {
		rows = append(rows, v.Slice(b.in(v, n)))
	}
	return Register{Text: strings.Join(rows, "\n"), Block: true}
}

// edit replaces what each line has inside the block. It leaves the cursor at
// the top left.
func (b block) edit(v *View, f func(string) string) {
	for n := b.bottom; n >= b.top; n-- { // upwards, in case f adds lines
		if from, to := b.in(v, n); from != to {
			v.Replace(from, to, f(v.Slice(from, to)))
		}
	}
	from, _ := b.in(v, b.top)
	v.moveTo(from)
}

func (b block) clear(v *View) { b.edit(v, func(string) string { return "" }) }

func (e *Editor) operateOnBlock(v *View, b block, c command) {
	from, _ := b.in(v, b.top)
	v.Begin(from)
	defer v.Commit()
	switch c.op {
	case "y", "d", "c":
		if !e.store(c.reg, b.contents(v), c.op == "y") {
			return
		}
		places := b.places(v, false)
		if c.op != "y" {
			b.clear(v)
		}
		v.moveTo(from)
		if c.op == "c" {
			e.typeAcross(v, places)
		}
	default:
		if f, ok := cases[c.op]; ok {
			b.edit(v, f)
			return
		}
		// The rest are for whole lines.
		operators[c.op](e, v, span{buffer.Pos{Line: b.top}, buffer.Pos{Line: b.bottom}, true}, c)
	}
}

// place is where to add text to a line, after some spaces if the line is short.
type place struct {
	buffer.Pos
	pad int
}

// places returns where typing goes in each line: at the block's left side, or
// after its right. Lines that don't reach the left side are passed over, but
// those that don't reach the right are made longer.
func (b block) places(v *View, after bool) []place {
	var all []place
	for n := b.top; n <= b.bottom; n++ {
		switch p, short := v.atOrAfter(n, b.right); {
		case after && b.right == endOfLine:
			all = append(all, place{Pos: p})
		case after:
			all = append(all, place{p, short})
		default:
			if p, _ = b.in(v, n); n == b.top || p.Col < len(v.Line(n)) {
				all = append(all, place{Pos: p})
			}
		}
	}
	return all
}

// typeAcross enters Insert mode at the first of several places. When it ends,
// what was typed there goes in at the others too.
func (e *Editor) typeAcross(v *View, places []place) {
	first := places[0]
	v.moveTo(v.Insert(first.Pos, strings.Repeat(" ", first.pad)))
	e.startInsert(1, nil)
	e.insert.across, e.insert.before, e.insert.after = places, v.line()[:v.Cursor.Col], v.line()[v.Cursor.Col:]
	e.insert.lines = v.Len()
}

// finishAcross copies what was typed to the other places. If it can't be told
// apart from the text around it, or has line breaks, it stays where it is and
// the result is false.
func (e *Editor) finishAcross(v *View) bool {
	in := e.insert
	if v.Len() != in.lines {
		return false
	}
	first := in.across[0]
	typed, ok := strings.CutPrefix(v.Line(first.Line), in.before)
	if ok {
		typed, ok = strings.CutSuffix(typed, in.after)
	}
	if !ok {
		return false
	}
	start := buffer.Pos{Line: first.Line, Col: first.Col + first.pad}
	if typed == "" {
		start = v.Replace(first.Pos, start, "")
	} else {
		for _, p := range in.across[1:] {
			v.Insert(p.Pos, strings.Repeat(" ", p.pad)+typed)
		}
	}
	v.moveTo(start)
	return true
}

// insertAtBlock and appendToBlock are "I" and "A".
func insertAtBlock(e *Editor, v *View, _ command) { e.typeAtBlock(v, false) }
func appendToBlock(e *Editor, v *View, _ command) { e.typeAtBlock(v, true) }

func (e *Editor) typeAtBlock(v *View, after bool) {
	if e.mode != VisualBlock {
		e.fail("")
		return
	}
	places := e.selectedBlock().places(v, after)
	e.stopVisual()
	v.Begin(places[0].Pos)
	defer v.Commit()
	e.typeAcross(v, places)
}

// otherCorner moves the cursor to the other side of the block, staying on the
// same line.
func otherCorner(e *Editor, v *View, c command) {
	if e.mode != VisualBlock {
		otherEnd(e, v, c)
		return
	}
	v.anchor = v.Clamp(v.anchor)
	anchor, _ := v.columns(v.anchor)
	cursor, _ := v.columns(v.Cursor)
	v.anchor.Col = text.AtColumn(v.Line(v.anchor.Line), cursor, v.TabWidth)
	v.moveTo(buffer.Pos{Line: v.Cursor.Line, Col: text.AtColumn(v.line(), anchor, v.TabWidth)})
}

// putBlock inserts rows of text one below the other, starting at a column of
// the given line. The cursor goes to the first one, or beyond the last.
func (e *Editor) putBlock(v *View, line, col int, s string, count int, beyond bool) {
	rows, width := strings.Split(s, "\n"), 0
	widths := make([]int, len(rows))
	for i, row := range rows {
		widths[i] = text.Column(row, len(row), v.TabWidth)
		width = max(width, widths[i])
	}
	if (width+col+1)*len(rows) > maxPut/count {
		e.fail(tooMuch)
		return
	}
	for i, row := range rows {
		n := line + i
		if n == v.Len() {
			v.InsertLines(n, "")
		}
		at, short := v.atOrAfter(n, col)
		fill := strings.Repeat(" ", width-widths[i])
		all := strings.Repeat(row+fill, count)
		if at == v.lineEnd(n) { // don't leave spaces at the end of the line
			all = strings.TrimSuffix(all, fill)
			if row == "" {
				continue
			}
		}
		v.Insert(at, strings.Repeat(" ", short)+all)
	}
	if beyond {
		line, col = line+len(rows)-1, col+width*count
	}
	at, _ := v.atOrAfter(line, col)
	v.moveTo(at)
}

// putOverBlock replaces what is in a block. One line of text goes into every
// line of it.
func (e *Editor) putOverBlock(v *View, b block, s string, count int, beyond bool) {
	places := b.places(v, false)
	from := places[0]
	v.Begin(from.Pos)
	defer v.Commit()
	b.clear(v)
	if strings.Contains(s, "\n") {
		e.putBlock(v, b.top, b.left, s, count, beyond)
		return
	}
	s = strings.Repeat(s, count)
	for _, p := range places {
		v.Insert(p.Pos, s)
	}
	end := buffer.Pos{Line: from.Line, Col: from.Col + len(s)}
	v.afterPut(from.Pos, end, beyond)
}
