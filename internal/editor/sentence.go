package editor

import (
	"regexp"
	"slices"
	"strings"

	"github.com/kyleseneker/goedit/internal/buffer"
	"github.com/kyleseneker/goedit/internal/text"
)

// A sentence ends at a full stop or the like with space after it, or at the end
// of a paragraph. Quotes and brackets that close there belong to it.
var (
	endOfSentence = regexp.MustCompile("[.!?][])\"'”’*_`]*[ \\t]+")
	endsSentence  = regexp.MustCompile("[.!?][])\"'”’*_`]*[ \\t]*$")
)

// sentencesIn returns where sentences start in a line. The first of several
// blank lines counts as one.
func (v *View) sentencesIn(n int) []int {
	line := v.Line(n)
	fresh := n == 0 || text.Blank(v.Line(n-1))
	if text.Blank(line) {
		if n == 0 || !fresh {
			return []int{0}
		}
		return nil
	}
	var all []int
	if fresh || endsSentence.MatchString(v.Line(n-1)) {
		all = append(all, len(text.Indent(line)))
	}
	for _, m := range endOfSentence.FindAllStringIndex(line, -1) {
		if m[1] < len(line) {
			all = append(all, text.Snap(line, m[1]))
		}
	}
	return all
}

func (v *View) nextSentence(p buffer.Pos, _ bool) buffer.Pos {
	for n := p.Line; n < v.Len(); n++ {
		for _, col := range v.sentencesIn(n) {
			if n > p.Line || col > p.Col {
				return buffer.Pos{Line: n, Col: col}
			}
		}
	}
	return v.End()
}

func (v *View) prevSentence(p buffer.Pos, _ bool) buffer.Pos {
	for n := p.Line; n >= 0; n-- {
		for _, col := range slices.Backward(v.sentencesIn(n)) {
			if n < p.Line || col < p.Col {
				return buffer.Pos{Line: n, Col: col}
			}
		}
	}
	return buffer.Pos{}
}

// sentenceAfter returns where the text of the sentence at p ends, and where the
// next one starts.
func (v *View) sentenceAfter(p buffer.Pos) (end, next buffer.Pos) {
	next = v.nextSentence(p, false)
	for end = next; ; end = v.lineEnd(end.Line - 1) {
		if s := strings.TrimRight(v.Line(end.Line)[:end.Col], " \t"); s != "" {
			return buffer.Pos{Line: end.Line, Col: text.Snap(v.Line(end.Line), len(s))}, next
		}
	}
}

// sentenceObject finds the sentence that the cursor is in, or the space after
// it if it is there. With "is", either counts for one.
func (v *View) sentenceObject(around bool, count int) span {
	if text.Blank(v.line()) {
		return v.paragraphObject(around, count)
	}
	from := v.Cursor
	from.Col = max(from.Col, len(text.Indent(v.line())))
	if !slices.Contains(v.sentencesIn(from.Line), from.Col) {
		from = v.prevSentence(from, false)
	}
	end, next := v.sentenceAfter(from)
	inSpace := !v.Cursor.Before(end)
	if inSpace {
		from = end
	}
	startsInSpace := inSpace
	if around {
		count *= 2
	}
	to, last := end, end
	for range count {
		if to = end; inSpace {
			if to = next; next == v.End() || text.Blank(v.Line(next.Line)) { // the paragraph ends here
				to = v.lineEnd(end.Line)
				break
			}
			end, next = v.sentenceAfter(next)
		} else {
			last = end
		}
		inSpace = !inSpace
	}
	if !around || startsInSpace || to.Line == last.Line && to != last {
		return span{from: from, to: to}
	}
	// There is no space after it, as the line ends there. So take whole lines, or
	// else the space before.
	if line := v.Line(from.Line)[:from.Col]; text.Blank(line) {
		return span{from, last, true}
	} else {
		from.Col = text.Snap(v.Line(from.Line), len(strings.TrimRight(line, " \t")))
	}
	return span{from: from, to: last}
}
