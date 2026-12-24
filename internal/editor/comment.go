package editor

import (
	"fmt"
	"strings"

	"github.com/kyleseneker/goedit/internal/buffer"
	"github.com/kyleseneker/goedit/internal/text"
)

// toggleComments turns lines into comments or, if they all are already, back
// into what they were.
func toggleComments(e *Editor, v *View, s span, c command) {
	var open, end string
	if v.language != nil {
		open, end = v.language.Comment()
	}
	if open == "" {
		e.fail("This kind of file has no comments")
		return
	}
	var lines []int
	var indent string // what all of them have
	all := true
	for n := s.from.Line; n <= s.to.Line; n++ {
		line := v.Line(n)
		if text.Blank(line) {
			continue
		}
		in := text.Indent(line)
		if len(lines) == 0 {
			indent = in
		}
		for !strings.HasPrefix(in, indent) {
			indent = indent[:len(indent)-1]
		}
		lines = append(lines, n)
		all = all && isComment(line, open, end)
	}
	if end != "" && !all {
		for _, n := range lines {
			if strings.Contains(v.Line(n), end) { // it would end the new one early
				e.fail(fmt.Sprintf("Line %d has a comment in it already", n+1))
				return
			}
		}
	}

	cursor := v.Cursor
	replace := func(n, from, to int, s string) {
		c := buffer.Change{From: buffer.Pos{Line: n, Col: from}, To: buffer.Pos{Line: n, Col: to}}
		c.End = v.Replace(c.From, c.To, s)
		cursor = c.Adjust(cursor)
	}
	for _, n := range lines {
		line := v.Line(n)
		size := len(strings.TrimRight(line, " \t"))
		if !all {
			if end != "" {
				replace(n, size, size, " "+end)
			}
			replace(n, len(indent), len(indent), open+" ")
			continue
		}
		if end != "" {
			inside := strings.TrimSuffix(line[:size-len(end)], " ")
			replace(n, len(inside), size, "")
		}
		from := len(text.Indent(line))
		to := from + len(open)
		if strings.HasPrefix(v.Line(n)[to:], " ") {
			to++
		}
		replace(n, from, to, "")
	}
	if c.name != wholeLines {
		cursor = v.firstNonBlank(s.from.Line)
	}
	v.moveTo(cursor)
}

func isComment(line, open, end string) bool {
	line = strings.TrimSpace(line)
	return len(line) >= len(open)+len(end) && strings.HasPrefix(line, open) && strings.HasSuffix(line, end)
}
