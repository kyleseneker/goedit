package editor

import (
	"strings"

	"github.com/kyleseneker/goedit/internal/buffer"
	"github.com/kyleseneker/goedit/internal/regex"
)

// confirmation is a ":s" that asks about each match. The text changes as the
// answers come in, and everything is undone together afterwards.
type confirmation struct {
	v      *View
	re     *regex.Regex
	repl   string
	every  bool        // ask about every match in a line, not just the first
	steady func() bool // whether the text is as the last answer left it

	left  int     // lines still to come after this one
	line  string  // this line as it was
	found [][]int // the matches in it that are still to come
	past  int     // how much of it is behind us

	at           buffer.Pos // where that is in the text by now
	count, lines int        // how much was replaced
	counted      bool       // this line is in lines already
}

// confirm asks about each match in the lines from first to last. It reports
// whether there are any.
func (e *Editor) confirm(v *View, first, last int, re *regex.Regex, repl string, every bool) bool {
	c := &confirmation{v: v, re: re, repl: repl, every: every, left: last - first + 1, at: buffer.Pos{Line: first - 1}}
	if !c.next() {
		return false
	}
	v.addJump()
	v.Begin(v.Cursor)
	e.askAbout(c)
	return true
}

func (e *Editor) askAbout(c *confirmation) {
	from, to := c.match()
	at := span{from: buffer.Pos{Line: c.at.Line, Col: from}, to: buffer.Pos{Line: c.at.Line, Col: to}}
	c.v.moveTo(at.from)
	c.steady = c.v.steady()
	e.prompt = &prompt{
		label: "Replace with " + expand(c.repl, c.line, c.found[0]) + "? (y)es (n)o (a)ll (l)ast (q)uit ",
		about: &at, answer: func(k Key) { e.answered(c, k) },
	}
}

func (e *Editor) answered(c *confirmation, k Key) {
	steady, stop := c.steady(), false
	switch key := k.String(); {
	case !steady || key == "q" || key == "<Esc>":
		stop = true
	case key == "y":
		c.replace()
	case key == "n":
		c.skip()
	case key == "a":
		for more := true; more; more = c.next() {
			c.replace()
		}
	case key == "l":
		c.replace()
		stop = true
	default:
		return
	}
	if !stop && c.next() {
		e.askAbout(c)
		return
	}
	e.prompt = nil
	c.v.Commit()
	switch {
	case !steady:
		e.fail("Stopped, because the text was changed by something else")
	case c.count == 0:
		e.info("Nothing replaced")
	default:
		e.info(replaced(c.count, c.lines))
	}
}

func replaced(count, lines int) string {
	return plural(count, "replacement") + " on " + plural(lines, "line")
}

// next goes to the next match, and reports whether there is one.
func (c *confirmation) next() bool {
	for len(c.found) == 0 {
		if c.left == 0 {
			return false
		}
		c.left--
		c.at, c.past, c.counted = buffer.Pos{Line: c.at.Line + 1}, 0, false
		c.line = c.v.Line(c.at.Line)
		c.found = c.re.FindAllStringSubmatchIndex(c.line, -1)
		if !c.every {
			c.found = c.found[:min(1, len(c.found))]
		}
	}
	return true
}

// match returns where the next match is in the text by now.
func (c *confirmation) match() (from, to int) {
	by := c.at.Col - c.past
	return c.found[0][0] + by, c.found[0][1] + by
}

func (c *confirmation) skip() {
	_, c.at.Col = c.match()
	c.past, c.found = c.found[0][1], c.found[1:]
}

func (c *confirmation) replace() {
	from, to := c.match()
	n, line, s := c.at.Line, c.v.Line(c.at.Line), expand(c.repl, c.line, c.found[0])
	c.skip()
	// The whole line, because a match may start or end inside a character.
	c.v.Replace(buffer.Pos{Line: n}, c.v.lineEnd(n), line[:from]+s+line[to:])
	c.v.moveTo(buffer.Pos{Line: n, Col: from})
	c.at.Col = from + len(s)
	if i := strings.LastIndexByte(s, '\n'); i >= 0 {
		c.at = buffer.Pos{Line: n + strings.Count(s, "\n"), Col: len(s) - i - 1}
	}
	c.count++
	if !c.counted {
		c.counted = true
		c.lines++
	}
}
