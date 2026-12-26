package editor

import (
	"regexp"
	"strings"

	"github.com/kyleseneker/goedit/internal/buffer"
	"github.com/kyleseneker/goedit/internal/text"
)

// aTag matches a comment, or a tag as HTML, XML and JSX have them: "<", a "/" if
// it closes something, the name, attributes, and a "/" if there is nothing to
// close. Values may contain a ">", and those in curly brackets others in turn.
// In JSX there may be no name.
var aTag = regexp.MustCompile(`(?s)<!--.*?-->|<(/?)([A-Za-z][\w.:-]*|)((?:"[^"]*"|'[^']*'|\{(?:[^{}]|\{[^{}]*\})*\}|[^<>"'{}])*?)(/?)>`)

// tagObject finds what is between a tag and the one that closes it, or with "at"
// that and the tags too.
func (v *View) tagObject(around bool, level int) (span, bool) {
	top := buffer.Pos{Line: max(0, v.Cursor.Line-maxLook)}
	cursor := v.Cursor
	cursor.Col = max(cursor.Col, len(text.Indent(v.line())))
	at := len(v.Slice(top, cursor))
	s := v.Slice(top, v.lineEnd(min(v.Len()-1, v.Cursor.Line+maxLook)))

	type tag struct {
		name       string
		start, end int
	}
	var open []tag
	for _, m := range aTag.FindAllStringSubmatchIndex(s, -1) {
		if m[2] < 0 || m[8] < m[9] || m[4] == m[5] && m[6] < m[7] { // a comment, "<br/>", or "< b >"
			continue
		}
		t := tag{strings.ToLower(s[m[4]:m[5]]), m[0], m[1]}
		if m[2] == m[3] {
			open = append(open, t)
			continue
		}
		i := len(open) - 1
		for i >= 0 && open[i].name != t.name {
			i-- // these are never closed, such as "<br>"
		}
		if i < 0 {
			continue
		}
		first := open[i]
		open = open[:i]
		if first.start > at || at >= t.end {
			continue
		}
		if level--; level == 0 {
			from, to := first.end, t.start
			if around {
				from, to = first.start, t.end
			}
			return span{from: after(top, s[:from]), to: after(top, s[:to])}, true
		}
	}
	return span{}, false
}

// after returns where text ends that starts at p.
func after(p buffer.Pos, s string) buffer.Pos {
	if i := strings.LastIndexByte(s, '\n'); i >= 0 {
		return buffer.Pos{Line: p.Line + strings.Count(s, "\n"), Col: len(s) - i - 1}
	}
	return buffer.Pos{Line: p.Line, Col: p.Col + len(s)}
}
