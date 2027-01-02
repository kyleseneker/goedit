package editor

import (
	"strings"
	"unicode"

	"github.com/kyleseneker/goedit/internal/buffer"
	"github.com/kyleseneker/goedit/internal/text"
)

// operators act on the text covered by a motion, text object or selection.
var operators map[string]func(e *Editor, v *View, s span, c command)

// cases are the operators that change each letter to another: upper or lower case,
// or the one 13 places on.
var cases = map[string]func(string) string{"gu": strings.ToLower, "gU": strings.ToUpper, "g~": swapCase, "g?": rot13}

func init() {
	operators = map[string]func(*Editor, *View, span, command){
		"d": deleteSpan,
		"c": changeSpan,
		"y": yankSpan,
		">": func(_ *Editor, v *View, s span, c command) { shiftSpan(v, s, shiftBy(c)) },
		"<": func(_ *Editor, v *View, s span, c command) { shiftSpan(v, s, -shiftBy(c)) },
	}
	operators["gc"] = toggleComments
	operators["="] = reindent
	operators["gq"] = reflow
	operators["gw"] = reflow
	operators["!"] = askFilter
	for name, f := range cases {
		operators[name] = func(_ *Editor, v *View, s span, c command) {
			if c.name == wholeLines {
				s.from = v.firstNonBlank(s.from.Line)
			}
			mapSpan(v, s, f)
		}
	}
}

// operate runs an operator over whatever the command names.
func (e *Editor) operate(c command) {
	v := e.View()
	if e.mode == VisualBlock {
		b := e.selectedBlock()
		e.stopVisual()
		e.operateOnBlock(v, b, c)
		return
	}
	if e.selecting() {
		s := e.selected()
		e.stopVisual()
		e.apply(v, s, c, s.from)
		return
	}
	s, ok := e.target(v, c)
	switch {
	case !ok:
		e.fail("")
	case c.force == "<C-v>":
		s.to.Col = text.Prev(v.Line(s.to.Line), s.to.Col)
		b := v.blockBetween(s.from, s.to)
		if c.name == "$" || c.name == "<End>" {
			b.right = endOfLine
		}
		e.operateOnBlock(v, b, c)
	default:
		e.apply(v, s, c, v.Cursor)
	}
}

// apply runs an operator as a single change. undoTo is where undoing it puts
// the cursor.
func (e *Editor) apply(v *View, s span, c command, undoTo buffer.Pos) {
	v.Begin(undoTo)
	operators[c.op](e, v, s, c)
	v.Commit()
}

// target works out what text an operator command covers.
func (e *Editor) target(v *View, c command) (span, bool) {
	cur := v.Cursor
	if c.name == wholeLines {
		last := cur.Line + c.times() - 1
		return span{cur, buffer.Pos{Line: min(last, v.Len()-1)}, true}, true
	}
	if c.name == "i" || c.name == "a" {
		s, ok := v.textObject(c.name == "a", c.arg, c.times())
		return v.forced(s, c.force), ok
	}
	if c.name == "gn" || c.name == "gN" {
		s, ok := e.matchHere(v, cur, c.name == "gN")
		return v.forced(s, c.force), ok
	}
	if c.op == "c" {
		// Changing nothing on an empty line still starts inserting.
		if v.line() == "" && strings.Contains("wWl", c.name) {
			return span{from: cur, to: cur}, true
		}
		// "cw" leaves the space after the word alone.
		if (c.name == "w" || c.name == "W") && v.classAt(cur, c.name == "W") != text.Space {
			big := c.name == "W"
			end := v.runEnd(cur, big)
			for range c.times() - 1 {
				last := buffer.Pos{Line: end.Line, Col: text.Prev(v.Line(end.Line), end.Col)}
				end = v.wordEnd(last, big)
				end.Col = text.Next(v.Line(end.Line), end.Col)
			}
			return v.forced(span{from: cur, to: end}, c.force), true
		}
	}
	c, ok := e.resolveMotion(c)
	if !ok {
		return span{}, false
	}
	m := motions[c.name]
	to, ok := m.move(e, v, c)
	if !ok {
		return span{}, false
	}
	if c.name == "w" || c.name == "W" {
		// "dw" on the last word of a line stops at the end of that line.
		for to.Line > cur.Line && to.Col <= len(text.Indent(v.Line(to.Line))) {
			to = buffer.Pos{Line: to.Line - 1, Col: len(v.Line(to.Line - 1))}
			if !text.Blank(v.Line(to.Line)) {
				break
			}
		}
	}
	if c.force != "" && m.shape != exclusive { // or else these may end after the last character
		to.Col = min(to.Col, text.Last(v.Line(to.Line)))
	}
	return v.between(cur, to, c.shaped(m.shape)), true
}

// shaped returns what shape a motion has after "v", "V", or "<C-v>", whose corners
// are part of the block.
func (c command) shaped(sh shape) shape {
	switch {
	case c.force == "V":
		return linewise
	case c.force == "v" && sh != exclusive:
		return exclusive
	case c.force != "":
		return inclusive
	}
	return sh
}

// forced is the same for text that isn't what a motion passes over.
func (v *View) forced(s span, force string) span {
	switch {
	case force == "V":
		s.lines = true
	case force != "" && s.lines:
		sh := command{force: force}.shaped(linewise)
		return v.between(buffer.Pos{Line: s.from.Line}, buffer.Pos{Line: s.to.Line}, sh)
	case force == "v" && !s.empty():
		s.to, _ = v.backward(s.to)
	}
	return s
}

// between returns the span from one position to another for a motion of the
// given shape.
func (v *View) between(a, b buffer.Pos, sh shape) span {
	from, to := buffer.Order(a, b)
	switch sh {
	case linewise:
		return span{from, to, true}
	case inclusive:
		to.Col = text.Next(v.Line(to.Line), to.Col)
	case exclusive:
		// Ending at the start of a line means ending at the previous line
		// break. If the span also starts a line, it is made of whole lines.
		if to.Line > from.Line && to.Col == 0 {
			if from.Col <= len(text.Indent(v.Line(from.Line))) {
				return span{from, buffer.Pos{Line: to.Line - 1}, true}
			}
			to = buffer.Pos{Line: to.Line - 1, Col: len(v.Line(to.Line - 1))}
		}
	}
	return span{from: from, to: to}
}

func (v *View) contents(s span) Register {
	if s.lines {
		return Register{Text: v.Slice(buffer.Pos{Line: s.from.Line}, v.lineEnd(s.to.Line)), Lines: true}
	}
	return Register{Text: v.Slice(s.from, s.to)}
}

func deleteSpan(e *Editor, v *View, s span, c command) {
	if s.empty() || !e.store(c.reg, v.contents(s), false) {
		return
	}
	if s.lines {
		v.DeleteLines(s.from.Line, s.to.Line)
		v.moveTo(v.firstNonBlank(min(s.from.Line, v.Len()-1)))
		return
	}
	v.Replace(s.from, s.to, "")
	v.moveTo(s.from)
}

func changeSpan(e *Editor, v *View, s span, c command) {
	if !s.empty() && !e.store(c.reg, v.contents(s), false) {
		return
	}
	from, to := s.from, s.to
	if s.lines {
		from = buffer.Pos{Line: s.from.Line, Col: len(text.Indent(v.Line(s.from.Line)))}
		to = v.lineEnd(s.to.Line)
	}
	v.Replace(from, to, "")
	v.moveTo(from)
	e.startInsert(1, nil)
}

func yankSpan(e *Editor, v *View, s span, c command) {
	r := v.contents(s)
	if s.empty() || !e.store(c.reg, r, true) {
		return
	}
	if s.lines {
		v.touch(buffer.Pos{Line: s.from.Line}, v.lineEnd(s.to.Line))
	} else {
		v.touch(s.from, s.to)
	}
	if n := s.to.Line - s.from.Line + 1; s.lines && n > 2 && !e.isError {
		e.info(plural(n, "line") + " yanked")
	}
	selectedDown := c.name == "" && v.anchor.Line <= v.Cursor.Line
	if s.lines && s.from.Line == v.Cursor.Line && !selectedDown {
		return // the cursor is there already
	}
	v.moveTo(s.from)
}

// shiftBy returns how many steps to indent by. "3>>" means three lines, but
// with a selection "3>" means three steps.
func shiftBy(c command) int {
	if c.name == "" {
		return c.times()
	}
	return 1
}

func shiftSpan(v *View, s span, steps int) {
	for n := s.from.Line; n <= s.to.Line; n++ {
		if line := v.Line(n); line != "" {
			in := len(text.Indent(line))
			width := text.Column(line, in, v.TabWidth) + steps*v.ShiftWidth
			v.Replace(buffer.Pos{Line: n}, buffer.Pos{Line: n, Col: in}, v.indentOf(width))
		}
	}
	v.moveTo(v.firstNonBlank(s.from.Line))
}

// indentOf returns indentation of the given width in the file's own style.
func (v *View) indentOf(width int) string {
	width = max(0, width)
	if v.ExpandTab {
		return strings.Repeat(" ", width)
	}
	return strings.Repeat("\t", width/v.TabWidth) + strings.Repeat(" ", width%v.TabWidth)
}

func mapSpan(v *View, s span, f func(string) string) {
	from, to := s.from, s.to
	if s.lines {
		from, to = buffer.Pos{Line: s.from.Line}, v.lineEnd(s.to.Line)
	}
	v.Replace(from, to, f(v.Slice(from, to)))
	v.moveTo(s.from)
}

func rot13(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z':
			return 'a' + (r-'a'+13)%26
		case r >= 'A' && r <= 'Z':
			return 'A' + (r-'A'+13)%26
		}
		return r
	}, s)
}

func swapCase(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsUpper(r) {
			return unicode.ToLower(r)
		}
		return unicode.ToUpper(r)
	}, s)
}
