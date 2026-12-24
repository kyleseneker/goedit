package editor

import (
	"math"

	"github.com/kyleseneker/goedit/internal/buffer"
	"github.com/kyleseneker/goedit/internal/text"
)

// View is an open file: its text, where the cursor is, and which part of it
// is on screen.
type View struct {
	*buffer.Buffer
	Cursor buffer.Pos
	Top    int // first visible line
	Left   int // first visible display column

	// Indentation, detected from the file or taken from the settings.
	TabWidth   int
	ShiftWidth int
	ExpandTab  bool

	want   int        // display column that vertical movement aims for
	anchor buffer.Pos // the fixed end of the visual selection
	last   selection  // for gv
	marks  map[string]buffer.Pos

	jumps []buffer.Pos
	jump  int // index into jumps; len(jumps) when not navigating
}

type selection struct {
	anchor, cursor buffer.Pos
	mode           Mode
}

const endOfLine = math.MaxInt // a want column meaning "stay at the line's end"

func newView(b *buffer.Buffer, s Settings) *View {
	v := &View{
		Buffer: b, TabWidth: s.TabWidth, ShiftWidth: s.ShiftWidth,
		ExpandTab: s.ExpandTab, marks: map[string]buffer.Pos{},
	}
	v.detectIndent()
	return v
}

// detectIndent adopts the indentation style a file already uses.
func (v *View) detectIndent() {
	tabs, spaces, smallest := 0, 0, 0
	for i := range min(v.Len(), 2000) {
		line := v.Line(i)
		in := text.Indent(line)
		switch {
		case in == "" || len(in) == len(line):
		case in[0] == '\t':
			tabs++
		case len(in) >= 2: // a single space is usually comment alignment
			spaces++
			if smallest == 0 || len(in) < smallest {
				smallest = len(in)
			}
		}
	}
	if tabs > spaces {
		v.ExpandTab = false
		v.ShiftWidth = v.TabWidth
	} else if spaces > tabs {
		v.ExpandTab = true
		if smallest <= 8 {
			v.ShiftWidth = smallest
		}
	}
}

func (v *View) line() string { return v.Line(v.Cursor.Line) }

// moveTo puts the cursor at p and makes its column the one to aim for.
func (v *View) moveTo(p buffer.Pos) {
	v.Cursor = v.Clamp(p)
	v.want = text.Column(v.line(), v.Cursor.Col, v.TabWidth)
}

// inLine returns the position in line n nearest the wanted column.
func (v *View) inLine(n int) buffer.Pos {
	line := v.Line(n)
	if v.want == endOfLine {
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

// scroll brings the cursor into a window of the given size, keeping some
// context around it. This is the only place that decides scrolling for cursor
// movement, so no command can leave the cursor off screen.
func (v *View) scroll(width, height, context int) {
	context = max(0, min(context, (height-1)/2))
	v.Top = min(v.Top, v.Cursor.Line-context)
	below := min(context, v.Len()-1-v.Cursor.Line) // don't scroll past the end
	v.Top = max(v.Top, v.Cursor.Line+below-height+1)
	v.Top = max(0, min(v.Top, v.Len()-1))

	start := text.Column(v.line(), v.Cursor.Col, v.TabWidth)
	end := start + 1
	for c := range text.Cells(v.line(), v.TabWidth) {
		if c.Start == v.Cursor.Col {
			end = c.Col + c.Width
			break
		}
	}
	if start < v.Left || end > v.Left+width {
		// Jump by half a window so that long lines don't scroll on every key.
		v.Left = max(0, start-width/2)
		if end <= width {
			v.Left = 0
		}
	}
}

// addJump records the cursor before a long move, for Ctrl-O and "“".
func (v *View) addJump() {
	p := v.Cursor
	v.marks["`"] = p
	kept := v.jumps[:0]
	for _, j := range v.jumps {
		if j.Line != p.Line {
			kept = append(kept, j)
		}
	}
	v.jumps = append(kept, p)
	if len(v.jumps) > 100 {
		v.jumps = v.jumps[1:]
	}
	v.jump = len(v.jumps)
}
