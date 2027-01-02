package editor

import (
	"cmp"
	"strings"

	"github.com/kyleseneker/goedit/internal/buffer"
	"github.com/kyleseneker/goedit/internal/text"
)

type shape int

const (
	exclusive shape = iota // an operator stops short of the target
	inclusive              // an operator includes the character at the target
	linewise               // an operator takes whole lines
)

// motion is a command that moves the cursor and can follow an operator.
type motion struct {
	shape shape
	// move returns where the motion ends up, or false if it can't move.
	move func(e *Editor, v *View, c command) (buffer.Pos, bool)
	jump bool // far enough to be worth remembering for Ctrl-O
	keep bool // vertical: keep aiming for the same column
	// lazy motions can report a target past the end of a line, which an
	// operator needs but which leaves a bare cursor where it was.
	lazy bool
}

var motions map[string]motion

func init() {
	left := motion{move: charLeft}
	right := motion{move: charRight, lazy: true}
	up := motion{shape: linewise, move: lineUp, keep: true}
	down := motion{shape: linewise, move: lineDown, keep: true}
	toMarksLine := func(e *Editor, v *View, c command) (buffer.Pos, bool) {
		p, ok := toMark(e, v, c)
		return v.firstNonBlank(p.Line), ok
	}
	lineStart := motion{move: func(_ *Editor, v *View, _ command) (buffer.Pos, bool) {
		return buffer.Pos{Line: v.Cursor.Line}, true
	}}
	lineEnd := motion{shape: inclusive, move: toLineEnd}
	nextLine := motion{shape: linewise, move: func(e *Editor, v *View, c command) (buffer.Pos, bool) {
		p, ok := lineDown(e, v, c)
		return v.firstNonBlank(p.Line), ok
	}}

	rowStart := onRow(exclusive, func(_ *View, row text.Row) int { return row.Start })
	rowEnd := onRow(inclusive, func(v *View, row text.Row) int { return v.lastIn(row) })

	motions = map[string]motion{
		"h": left, "<Left>": left, "<BS>": left, "<C-h>": left,
		"l": right, "<Right>": right,
		"k": up, "<Up>": up,
		"j": down, "<Down>": down, "<C-j>": down, "<C-n>": down,
		"gj": byRow(1), "g<Down>": byRow(1),
		"gk": byRow(-1), "g<Up>": byRow(-1),
		"0": lineStart, "<Home>": lineStart,
		"$": lineEnd, "<End>": lineEnd,
		"+": nextLine, "<Enter>": nextLine,
		"-": {shape: linewise, move: func(e *Editor, v *View, c command) (buffer.Pos, bool) {
			p, ok := lineUp(e, v, c)
			return v.firstNonBlank(p.Line), ok
		}},
		"_": {shape: linewise, move: func(_ *Editor, v *View, c command) (buffer.Pos, bool) {
			return v.firstNonBlank(min(v.Cursor.Line+c.times()-1, v.Len()-1)), true
		}},
		"^": {move: func(_ *Editor, v *View, _ command) (buffer.Pos, bool) {
			return v.firstNonBlank(v.Cursor.Line), true
		}},
		"g0": rowStart, "g<Home>": rowStart,
		"g$": rowEnd, "g<End>": rowEnd,
		"g^": onRow(exclusive, func(v *View, row text.Row) int {
			in := len(text.Indent(v.line()[row.Start:row.End]))
			return min(row.Start+in, v.lastIn(row))
		}),
		"gm": onRow(exclusive, func(v *View, row text.Row) int {
			return min(text.AtColumn(v.line(), row.Col+v.width/2, v.TabWidth), v.lastIn(row))
		}),
		"gM": {move: func(_ *Editor, v *View, c command) (buffer.Pos, bool) {
			line, percent := v.line(), 50
			if c.count > 0 {
				percent = min(c.count, 100)
			}
			col := text.AtColumn(line, text.Column(line, len(line), v.TabWidth)*percent/100, v.TabWidth)
			return buffer.Pos{Line: v.Cursor.Line, Col: min(col, text.Last(line))}, true
		}},
		"g_": {shape: inclusive, move: func(_ *Editor, v *View, _ command) (buffer.Pos, bool) {
			return buffer.Pos{Line: v.Cursor.Line, Col: text.Last(strings.TrimRight(v.line(), " \t"))}, true
		}},
		"|": {move: func(_ *Editor, v *View, c command) (buffer.Pos, bool) {
			return buffer.Pos{Line: v.Cursor.Line, Col: text.AtColumn(v.line(), c.times()-1, v.TabWidth)}, true
		}},

		"w":  {move: repeat((*View).nextWord, false), lazy: true},
		"W":  {move: repeat((*View).nextWord, true), lazy: true},
		"b":  {move: repeat((*View).prevWord, false)},
		"B":  {move: repeat((*View).prevWord, true)},
		"e":  {shape: inclusive, move: repeat((*View).wordEnd, false)},
		"E":  {shape: inclusive, move: repeat((*View).wordEnd, true)},
		"ge": {shape: inclusive, move: repeat((*View).prevWordEnd, false)},
		"gE": {shape: inclusive, move: repeat((*View).prevWordEnd, true)},
		"}":  {move: repeat((*View).paragraphDown, false), jump: true, lazy: true},
		"{":  {move: repeat((*View).paragraphUp, false), jump: true},
		")":  {move: repeat((*View).nextSentence, false), jump: true, lazy: true},
		"(":  {move: repeat((*View).prevSentence, false), jump: true},

		"gg": {shape: linewise, jump: true, move: func(_ *Editor, v *View, c command) (buffer.Pos, bool) {
			return v.firstNonBlank(min(c.times(), v.Len()) - 1), true
		}},
		"G": {shape: linewise, jump: true, move: func(_ *Editor, v *View, c command) (buffer.Pos, bool) {
			if c.count == 0 {
				c.count = v.Len()
			}
			return v.firstNonBlank(min(c.count, v.Len()) - 1), true
		}},
		"<C-End>": {shape: inclusive, jump: true, move: func(_ *Editor, v *View, c command) (buffer.Pos, bool) {
			return v.lineEnd(min(cmp.Or(c.count, v.Len()), v.Len()) - 1), true
		}},
		"go": {jump: true, move: func(_ *Editor, v *View, c command) (buffer.Pos, bool) {
			return v.AtByte(c.times() - 1), true
		}},
		"H": onScreen(func(v *View, count int) int { return min(v.Top+count-1, v.Len()-1) }),
		"M": onScreen(func(v *View, _ int) int {
			rows := v.Rows()
			return rows[(len(rows)-1)/2].Line
		}),
		"L": onScreen(func(v *View, count int) int {
			rows := v.Rows()
			return max(v.Top, rows[len(rows)-1].Line-count+1)
		}),
		"%": {shape: inclusive, jump: true, move: func(_ *Editor, v *View, _ command) (buffer.Pos, bool) {
			return v.matchingBracket(v.Cursor)
		}},
		"[(": toBracket('(', ')', false),
		"[{": toBracket('{', '}', false),
		"])": toBracket('(', ')', true),
		"]}": toBracket('{', '}', true),

		"]]": toSection(1, false, false), "[[": toSection(-1, false, false),
		"][": toSection(1, true, false), "[]": toSection(-1, true, false),
		"]m": toSection(1, false, true), "[m": toSection(-1, false, true),
		"]M": toSection(1, true, true), "[M": toSection(-1, true, true),

		"f": {shape: inclusive, move: findChar},
		"t": {shape: inclusive, move: findChar},
		"F": {move: findChar},
		"T": {move: findChar},

		"`": {jump: true, move: toMark}, "'": {shape: linewise, jump: true, move: toMarksLine},
		"g`": {move: toMark}, "g'": {shape: linewise, move: toMarksLine},
		"]`": {jump: true, move: nextMark}, "]'": {shape: linewise, jump: true, move: nextMark},
		"[`": {jump: true, move: nextMark}, "['": {shape: linewise, jump: true, move: nextMark},

		"n": {jump: true, move: func(e *Editor, v *View, c command) (buffer.Pos, bool) {
			return e.searchAgain(v, c.times(), e.search.backward)
		}},
		"N": {jump: true, move: func(e *Editor, v *View, c command) (buffer.Pos, bool) {
			return e.searchAgain(v, c.times(), !e.search.backward)
		}},
		"*": {jump: true, move: func(e *Editor, v *View, c command) (buffer.Pos, bool) {
			return e.searchWord(v, c.times(), false, true)
		}},
		"#": {jump: true, move: func(e *Editor, v *View, c command) (buffer.Pos, bool) {
			return e.searchWord(v, c.times(), true, true)
		}},
		"g*": {jump: true, move: func(e *Editor, v *View, c command) (buffer.Pos, bool) {
			return e.searchWord(v, c.times(), false, false)
		}},
		"g#": {jump: true, move: func(e *Editor, v *View, c command) (buffer.Pos, bool) {
			return e.searchWord(v, c.times(), true, false)
		}},
	}
	// These depend on which of f, F, t and T was last used, so the entries
	// only mark them as motions; resolveMotion picks the real one.
	motions[";"], motions[","] = motions["f"], motions["f"]
}

// onScreen makes a motion to a line that depends on which ones are in view.
func onScreen(line func(v *View, count int) int) motion {
	return motion{shape: linewise, jump: true, move: func(e *Editor, v *View, c command) (buffer.Pos, bool) {
		e.arrange() // in case a macro has moved on
		return v.firstNonBlank(line(v, c.times())), true
	}}
}

// onRow makes a motion within the part of a line that is on the cursor's row.
func onRow(sh shape, col func(v *View, row text.Row) int) motion {
	return motion{shape: sh, move: func(e *Editor, v *View, _ command) (buffer.Pos, bool) {
		e.arrange() // in case a macro has moved on
		return buffer.Pos{Line: v.Cursor.Line, Col: col(v, v.shownRow())}, true
	}}
}

// resolveMotion turns ";" and "," into the search they repeat, and "50%" into a line.
func (e *Editor) resolveMotion(c command) (command, bool) {
	if c.name == "%" && c.count > 0 {
		c.name, c.count = "G", (c.count*e.View().Len()+99)/100
		return c, true
	}
	if c.name != ";" && c.name != "," {
		if strings.Contains("fFtT", c.name) {
			e.find = command{name: c.name, arg: c.arg}
		}
		return c, true
	}
	if e.find.name == "" {
		return c, false
	}
	name := e.find.name
	if c.name == "," {
		name = map[string]string{"f": "F", "F": "f", "t": "T", "T": "t"}[name]
	}
	// Without this, ";" after "t" would find the same character forever.
	repeated := name == "t" || name == "T"
	c.name, c.arg = name, e.find.arg
	if repeated && c.count == 0 {
		c.count = -1
	}
	return c, true
}

func findChar(_ *Editor, v *View, c command) (buffer.Pos, bool) {
	line, col := v.line(), v.Cursor.Col
	n, again := c.times(), c.count == -1
	back := c.name == "F" || c.name == "T"
	short := c.name == "t" || c.name == "T"
	for i := col; ; {
		if back {
			if i == 0 {
				return v.Cursor, false
			}
			i = text.Prev(line, i)
		} else if i = text.Next(line, i); i >= len(line) {
			return v.Cursor, false
		}
		if line[i:text.Next(line, i)] != c.arg {
			continue
		}
		hit := i
		if back && short {
			hit = text.Next(line, i)
		} else if short {
			hit = text.Prev(line, i)
		}
		if again && hit == col {
			continue
		}
		if n--; n == 0 {
			return buffer.Pos{Line: v.Cursor.Line, Col: hit}, true
		}
	}
}

func charLeft(_ *Editor, v *View, c command) (buffer.Pos, bool) {
	p := v.Cursor
	for range min(c.times(), p.Col) {
		p.Col = text.Prev(v.line(), p.Col)
	}
	return p, p != v.Cursor
}

func charRight(_ *Editor, v *View, c command) (buffer.Pos, bool) {
	p := v.Cursor
	for range min(c.times(), len(v.line())-p.Col) {
		p.Col = text.Next(v.line(), p.Col)
	}
	return p, p != v.Cursor
}

func lineUp(_ *Editor, v *View, c command) (buffer.Pos, bool) {
	n := max(0, v.Cursor.Line-c.times())
	return v.inLine(n), n != v.Cursor.Line
}

func lineDown(_ *Editor, v *View, c command) (buffer.Pos, bool) {
	n := min(v.Len()-1, v.Cursor.Line+c.times())
	return v.inLine(n), n != v.Cursor.Line
}

func toLineEnd(_ *Editor, v *View, c command) (buffer.Pos, bool) {
	n := min(v.Len()-1, v.Cursor.Line+c.times()-1)
	return buffer.Pos{Line: n, Col: len(v.Line(n))}, true
}

// repeat adapts a single step into a motion that honours counts.
func repeat(step func(*View, buffer.Pos, bool) buffer.Pos, big bool) func(*Editor, *View, command) (buffer.Pos, bool) {
	return func(_ *Editor, v *View, c command) (buffer.Pos, bool) {
		p := v.Cursor
		for range c.times() {
			q := step(v, p, big)
			if q == p {
				break
			}
			p = q
		}
		return p, p != v.Cursor
	}
}

func (v *View) classAt(p buffer.Pos, big bool) text.Class {
	return text.ClassOf(v.Line(p.Line), p.Col, big)
}

// runEnd returns the end of the run of same-class characters containing p.
func (v *View) runEnd(p buffer.Pos, big bool) buffer.Pos {
	line, class := v.Line(p.Line), v.classAt(p, big)
	for p.Col < len(line) && text.ClassOf(line, p.Col, big) == class {
		p.Col = text.Next(line, p.Col)
	}
	return p
}

// runStart returns the start of the run of same-class characters containing p.
func (v *View) runStart(p buffer.Pos, big bool) buffer.Pos {
	line, class := v.Line(p.Line), v.classAt(p, big)
	for p.Col > 0 {
		q := text.Prev(line, p.Col)
		if text.ClassOf(line, q, big) != class {
			break
		}
		p.Col = q
	}
	return p
}

func (v *View) nextWord(p buffer.Pos, big bool) buffer.Pos {
	if v.classAt(p, big) != text.Space {
		p = v.runEnd(p, big)
	}
	for {
		if p.Col < len(v.Line(p.Line)) {
			if v.classAt(p, big) != text.Space {
				return p
			}
			p = v.runEnd(p, big)
			continue
		}
		if p.Line+1 >= v.Len() {
			return p
		}
		p = buffer.Pos{Line: p.Line + 1}
		if v.Line(p.Line) == "" {
			return p // an empty line counts as a word
		}
	}
}

func (v *View) prevWord(p buffer.Pos, big bool) buffer.Pos {
	for {
		q, ok := v.backward(p)
		if !ok {
			return p
		}
		p = q
		if v.Line(p.Line) == "" {
			return p
		}
		if v.classAt(p, big) != text.Space {
			return v.runStart(p, big)
		}
	}
}

func (v *View) wordEnd(p buffer.Pos, big bool) buffer.Pos {
	for q := p; ; {
		var ok bool
		if q, ok = v.forward(q); !ok {
			return v.lastChar(p)
		}
		if v.classAt(q, big) != text.Space {
			end := v.runEnd(q, big)
			return buffer.Pos{Line: end.Line, Col: text.Prev(v.Line(end.Line), end.Col)}
		}
	}
}

// lastChar returns the last character of the text, or p if that is earlier.
func (v *View) lastChar(p buffer.Pos) buffer.Pos {
	end := v.End()
	end.Col = text.Last(v.Line(end.Line))
	if end.Before(p) {
		return p
	}
	return end
}

func (v *View) prevWordEnd(p buffer.Pos, big bool) buffer.Pos {
	if v.classAt(p, big) != text.Space {
		p = v.runStart(p, big)
	}
	for {
		q, ok := v.backward(p)
		if !ok {
			return p
		}
		p = q
		if v.Line(p.Line) == "" || v.classAt(p, big) != text.Space {
			return p
		}
	}
}

func (v *View) paragraphDown(p buffer.Pos, _ bool) buffer.Pos {
	n := p.Line
	for n < v.Len() && v.Line(n) == "" {
		n++
	}
	for n < v.Len() && v.Line(n) != "" {
		n++
	}
	if n >= v.Len() {
		return v.End()
	}
	return buffer.Pos{Line: n}
}

func (v *View) paragraphUp(p buffer.Pos, _ bool) buffer.Pos {
	n := p.Line
	for n > 0 && v.Line(n) == "" {
		n--
	}
	for n > 0 && v.Line(n) != "" {
		n--
	}
	return buffer.Pos{Line: n}
}

const brackets = "()[]{}"

// matchingBracket finds the partner of the first bracket at or after p on its
// line.
func (v *View) matchingBracket(p buffer.Pos) (buffer.Pos, bool) {
	line := v.Line(p.Line)
	off := strings.IndexAny(line[p.Col:], brackets)
	if off < 0 {
		return p, false
	}
	p.Col += off
	i := strings.IndexByte(brackets, line[p.Col])
	open, closing := brackets[i&^1], brackets[i|1]
	if i%2 == 0 {
		return v.closeAfter(p, open, closing)
	}
	return v.openBefore(p, open, closing, 1)
}

// toBracket makes the motion to a bracket that the cursor is between.
func toBracket(open, closing byte, forward bool) motion {
	return motion{jump: true, move: func(_ *Editor, v *View, c command) (buffer.Pos, bool) {
		at := v.Cursor
		if line := v.line(); forward && at.Col < len(line) && line[at.Col] == closing {
			at.Col++ // so that it goes to the next one out
		}
		p, ok := v.openBefore(at, open, closing, c.times())
		if ok && forward {
			p, ok = v.closeAfter(p, open, closing)
		}
		return p, ok
	}}
}

// closeAfter finds the bracket closing the one at p.
func (v *View) closeAfter(p buffer.Pos, open, closing byte) (buffer.Pos, bool) {
	depth, col := 0, p.Col
	for n := p.Line; n < v.Len(); n++ {
		line := v.Line(n)
		for ; col < len(line); col++ {
			switch line[col] {
			case open:
				depth++
			case closing:
				if depth--; depth == 0 {
					return buffer.Pos{Line: n, Col: col}, true
				}
			}
		}
		col = 0
	}
	return p, false
}

// openBefore finds the level-th unclosed bracket before p.
func (v *View) openBefore(p buffer.Pos, open, closing byte, level int) (buffer.Pos, bool) {
	depth, col := 0, p.Col-1
	for n := p.Line; ; {
		line := v.Line(n)
		for ; col >= 0; col-- {
			switch line[col] {
			case closing:
				depth++
			case open:
				if depth--; depth == -level {
					return buffer.Pos{Line: n, Col: col}, true
				}
			}
		}
		if n--; n < 0 {
			return p, false
		}
		col = len(v.Line(n)) - 1
	}
}
