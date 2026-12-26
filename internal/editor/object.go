package editor

import (
	"strings"

	"github.com/kyleseneker/goedit/internal/buffer"
	"github.com/kyleseneker/goedit/internal/text"
)

// span is a stretch of text. If lines is set it covers from.Line through
// to.Line in full; otherwise it stops just before to.
type span struct {
	from, to buffer.Pos
	lines    bool
}

func (s span) empty() bool { return !s.lines && s.from == s.to }

// wider reports whether a covers everything that b does, and more.
func (v *View) wider(a, b span) bool {
	for _, s := range []*span{&a, &b} {
		if s.lines {
			s.from.Col, s.to, s.lines = 0, v.lineEnd(s.to.Line), false
		}
	}
	return a != b && !b.from.Before(a.from) && !a.to.Before(b.to)
}

// textObject finds the text that "iw", "a(" and the like refer to. around is
// true for the "a" forms.
func (v *View) textObject(around bool, what string, count int) (span, bool) {
	switch what {
	case "w", "W":
		return v.wordObject(around, what == "W", count), true
	case "p":
		return v.paragraphObject(around, count), true
	case "s":
		return v.sentenceObject(around, count), true
	case "t":
		return v.tagObject(around, count)
	case `"`, "'", "`":
		return v.quoteObject(around, what[0])
	case "(", ")", "b":
		return v.bracketObject(around, '(', ')', count)
	case "[", "]":
		return v.bracketObject(around, '[', ']', count)
	case "{", "}", "B":
		return v.bracketObject(around, '{', '}', count)
	case "<", ">":
		return v.bracketObject(around, '<', '>', count)
	}
	return span{}, false
}

func (v *View) wordObject(around, big bool, count int) span {
	from := v.runStart(v.Cursor, big)
	to := from
	leadingSpace := v.classAt(from, big) == text.Space
	runs := count
	if around {
		runs *= 2 // each word comes with a run of space
	}
	for range runs {
		to = v.runEnd(to, big)
	}
	// "aw" takes the space after the word, or failing that the space before.
	if around && !leadingSpace && from.Col > 0 {
		last := buffer.Pos{Line: to.Line, Col: text.Prev(v.Line(to.Line), to.Col)}
		before := buffer.Pos{Line: from.Line, Col: text.Prev(v.Line(from.Line), from.Col)}
		if v.classAt(last, big) != text.Space && v.classAt(before, big) == text.Space {
			from = v.runStart(before, big)
		}
	}
	return span{from: from, to: to}
}

func (v *View) paragraphObject(around bool, count int) span {
	blank := func(n int) bool { return text.Blank(v.Line(n)) }
	from := v.Cursor.Line
	for from > 0 && blank(from-1) == blank(v.Cursor.Line) {
		from--
	}
	runs := count
	if around {
		runs *= 2
	}
	to := from - 1
	for range runs {
		if to+1 >= v.Len() {
			break
		}
		kind := blank(to + 1)
		for to+1 < v.Len() && blank(to+1) == kind {
			to++
		}
	}
	// At the end of the file, "ap" takes the blank lines before instead.
	if around && !blank(to) && !blank(from) {
		for from > 0 && blank(from-1) {
			from--
		}
	}
	return span{buffer.Pos{Line: from}, buffer.Pos{Line: to}, true}
}

func (v *View) quoteObject(around bool, q byte) (span, bool) {
	line, n := v.line(), v.Cursor.Line
	open := -1
	for i := 0; i < len(line); i++ {
		switch {
		case line[i] == '\\':
			i++
		case line[i] != q:
		case open < 0:
			open = i
		case i < v.Cursor.Col:
			open = -1 // this pair closed before the cursor
		default:
			from, to := open+1, i
			if around {
				from, to = open, i+1
				if rest := len(text.Indent(line[to:])); rest > 0 {
					to += rest
				} else {
					from = len(strings.TrimRight(line[:from], " \t"))
				}
			}
			return span{from: buffer.Pos{Line: n, Col: from}, to: buffer.Pos{Line: n, Col: to}}, true
		}
	}
	return span{}, false
}

func (v *View) bracketObject(around bool, open, closing byte, level int) (span, bool) {
	at := v.Cursor
	if line := v.line(); at.Col < len(line) && line[at.Col] == open {
		at.Col++ // on the opening bracket counts as inside
	}
	from, ok := v.openBefore(at, open, closing, level)
	if !ok {
		return span{}, false
	}
	to, ok := v.closeAfter(from, open, closing)
	if !ok {
		return span{}, false
	}
	if around {
		to.Col++
		return span{from: from, to: to}, true
	}
	from.Col++
	// Between brackets that sit on lines of their own, take whole lines, so
	// that "di{" leaves the braces where they are.
	if to.Line > from.Line && text.Blank(v.Line(from.Line)[from.Col:]) && text.Blank(v.Line(to.Line)[:to.Col]) {
		if to.Line == from.Line+1 {
			return span{from: from, to: from}, true
		}
		return span{buffer.Pos{Line: from.Line + 1}, buffer.Pos{Line: to.Line - 1}, true}, true
	}
	return span{from: from, to: to}, true
}
