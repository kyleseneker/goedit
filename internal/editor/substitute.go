package editor

import (
	"strings"

	"github.com/kyleseneker/goedit/internal/buffer"
	"github.com/kyleseneker/goedit/internal/regex"
	"github.com/kyleseneker/goedit/internal/text"
)

// substitution is what a ":s" does.
type substitution struct {
	re    *regex.Regex
	repl  string
	flags string
}

func substitute(e *Editor, v *View, x exCommand) {
	if x.arg == "" {
		if e.lastSubst.re == nil {
			e.fail("Usage: :s/old/new/g")
			return
		}
		e.substituteIn(v, x.from, x.to, e.lastSubst, "")
		return
	}
	parts := splitUnescaped(x.arg[1:], x.arg[0])
	for len(parts) < 3 { // the last ones are optional
		parts = append(parts, "")
	}
	pattern, repl, flags := parts[0], parts[1], strings.Join(parts[2:], x.arg[:1])
	if rest := strings.TrimLeft(flags, "cgi "); rest != "" { // better than doing something else than was meant
		e.fail("Unknown flag: " + rest[:text.Next(rest, 0)] + " (there are only c, g and i)")
		return
	}
	re := e.search.re
	if pattern != "" {
		if strings.Contains(flags, "i") {
			pattern = "(?i)" + pattern
		}
		var err error
		if re, err = compile(pattern); err != nil {
			e.fail("Invalid pattern: " + pattern)
			return
		}
	}
	if re == nil {
		e.fail("Nothing to search for yet")
		return
	}
	e.lastSubst = substitution{re, repl, flags}
	e.substituteIn(v, x.from, x.to, e.lastSubst, flags)
}

// substituteAgain is "&", which repeats the last ":s" on this line without its
// flags, and "g&", which does so on every line and keeps them.
func substituteAgain(e *Editor, v *View, c command) {
	switch last := e.lastSubst; {
	case last.re == nil:
		e.fail("Nothing has been replaced with :s yet")
	case c.name == "g&":
		e.substituteIn(v, 0, v.Len()-1, last, last.flags)
	default:
		n := v.Cursor.Line
		e.substituteIn(v, n, min(n+c.times()-1, v.Len()-1), last, "")
	}
}

func (e *Editor) substituteIn(v *View, first, end int, s substitution, flags string) {
	re, repl := s.re, s.repl
	notFound := "Not found: " + strings.TrimPrefix(re.String(), "(?i)")
	if strings.Contains(flags, "c") {
		if !e.confirm(v, first, end, re, repl, strings.Contains(flags, "g")) {
			e.fail(notFound)
			return
		}
		e.search.re, e.search.hidden = re, false
		return
	}
	count, lines, last := 0, 0, 0
	v.Begin(v.Cursor)
	defer v.Commit()
	// Work upwards, so that line breaks in the replacement don't move the
	// lines still to be done.
	for n := end; n >= first; n-- {
		line := v.Line(n)
		found := re.FindAllStringSubmatchIndex(line, -1)
		if len(found) == 0 {
			continue
		}
		if !strings.Contains(flags, "g") {
			found = found[:1]
		}
		var sb strings.Builder
		at := 0
		for _, m := range found {
			sb.WriteString(line[at:m[0]])
			sb.WriteString(expand(repl, line, m))
			at = m[1]
		}
		sb.WriteString(line[at:])
		end := v.Replace(buffer.Pos{Line: n}, v.lineEnd(n), sb.String())
		if lines == 0 {
			last = end.Line
		} else {
			last += end.Line - n
		}
		count += len(found)
		lines++
	}
	if count == 0 {
		e.fail(notFound)
		return
	}
	e.search.re, e.search.hidden = re, false
	v.moveTo(v.firstNonBlank(min(last, v.Len()-1)))
	e.info(replaced(count, lines))
}

// splitUnescaped splits s at each sep that has no backslash before it.
func splitUnescaped(s string, sep byte) []string {
	var parts []string
	var cur strings.Builder
	for i := 0; i < len(s); i++ {
		switch {
		case s[i] == '\\' && i+1 < len(s):
			if s[i+1] != sep {
				cur.WriteByte('\\')
			}
			i++
			cur.WriteByte(s[i])
		case s[i] == sep:
			parts = append(parts, cur.String())
			cur.Reset()
		default:
			cur.WriteByte(s[i])
		}
	}
	return append(parts, cur.String())
}

// expand fills in a replacement: "&" and "\0" are the whole match, "\1" and up
// are groups, "\n" is a line break and "\t" a tab.
func expand(repl, line string, m []int) string {
	group := func(n int) string {
		if 2*n+1 >= len(m) || m[2*n] < 0 {
			return ""
		}
		return line[m[2*n]:m[2*n+1]]
	}
	var sb strings.Builder
	for i := 0; i < len(repl); i++ {
		c := repl[i]
		if c == '&' {
			sb.WriteString(group(0))
			continue
		}
		if c != '\\' || i+1 == len(repl) {
			sb.WriteByte(c)
			continue
		}
		i++
		switch c = repl[i]; {
		case c >= '0' && c <= '9':
			sb.WriteString(group(int(c - '0')))
		case c == 'n':
			sb.WriteByte('\n')
		case c == 't':
			sb.WriteByte('\t')
		default:
			sb.WriteByte(c)
		}
	}
	return sb.String()
}
