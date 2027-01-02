package editor

import (
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/kyleseneker/goedit/internal/buffer"
	"github.com/kyleseneker/goedit/internal/regex"
	"github.com/kyleseneker/goedit/internal/text"
)

type search struct {
	re       *regex.Regex // nil until something has been searched for
	backward bool
	hidden   bool // ":noh" was used since the last search
}

// compile builds a pattern. It ignores case unless the pattern has a capital
// letter in it, not counting escapes such as \S.
func compile(pattern string) (*regex.Regex, error) {
	escaped, capital := false, false
	for _, r := range pattern {
		if !escaped && unicode.IsUpper(r) {
			capital = true
		}
		escaped = !escaped && r == '\\'
	}
	if !capital {
		pattern = "(?i)" + pattern
	}
	return regex.Compile(pattern)
}

// matches returns the byte ranges of a pattern's matches in a line, starting
// on character boundaries.
func matches(re *regex.Regex, line string) [][]int {
	found := re.FindAllStringIndex(line, -1)
	for _, m := range found {
		m[0] = text.Snap(line, m[0])
	}
	return found
}

// MatchesIn returns the byte ranges in a line to highlight as found text.
func (e *Editor) MatchesIn(line string) [][]int {
	re := e.search.re
	if e.prompt != nil && e.prompt.preview != nil {
		re = e.prompt.preview
	} else if e.search.hidden || !e.HighlightFound {
		return nil
	}
	if re == nil {
		return nil
	}
	return matches(re, line)
}

// findFrom returns the nearest match after p, or before it if backward is
// set, going round the end of the file if need be.
func (v *View) findFrom(p buffer.Pos, re *regex.Regex, backward bool) (hit buffer.Pos, wrapped, ok bool) {
	n := v.Len()
	for i := range n + 1 { // the first line is looked at twice: each side of p
		if !backward {
			at := (p.Line + i) % n
			for _, m := range matches(re, v.Line(at)) {
				if i > 0 || m[0] > p.Col {
					return buffer.Pos{Line: at, Col: m[0]}, p.Line+i >= n, true
				}
			}
			continue
		}
		at := (p.Line - i + n) % n
		found := matches(re, v.Line(at))
		for j := len(found) - 1; j >= 0; j-- {
			if i > 0 || found[j][0] < p.Col {
				return buffer.Pos{Line: at, Col: found[j][0]}, p.Line-i < 0, true
			}
		}
	}
	return p, false, false
}

// searchAgain moves to the count-th match of the current pattern.
func (e *Editor) searchAgain(v *View, count int, backward bool) (buffer.Pos, bool) {
	if e.search.re == nil {
		e.fail("Nothing to search for yet")
		return v.Cursor, false
	}
	e.search.hidden = false
	p := v.Cursor
	var first buffer.Pos
	for i := 0; i < count; i++ {
		hit, wrapped, ok := v.findFrom(p, e.search.re, backward)
		if !ok {
			e.fail("Not found: " + strings.TrimPrefix(e.search.re.String(), "(?i)"))
			return v.Cursor, false
		}
		if wrapped {
			e.info("Search continued from the other end of the file")
		}
		p = hit
		if i == 0 {
			first = hit
		} else if p == first {
			// Been through every match, so skip the remaining full rounds.
			count = i + 1 + (count-i-1)%i
		}
	}
	return p, true
}

// searchWord looks for the word under the cursor, or the next one along. If
// whole isn't set, it may be a part of another word.
func (e *Editor) searchWord(v *View, count int, backward, whole bool) (buffer.Pos, bool) {
	pattern, from := v.wordPattern()
	if pattern == "" {
		e.fail(noWord)
		return v.Cursor, false
	}
	if !whole {
		word, _ := v.wordHere()
		pattern = regexp.QuoteMeta(word)
	}
	e.search = search{re: regex.MustCompile(pattern), backward: backward}
	v.Cursor = from // so that searching backward skips this occurrence
	return e.searchAgain(v, count, backward)
}

// matchHere finds the match that p is in, or else the next one, or the one
// before if backward is set. It goes round the end of the file if need be.
func (e *Editor) matchHere(v *View, p buffer.Pos, backward bool) (span, bool) {
	if e.search.re == nil {
		e.fail("Nothing to search for yet")
		return span{}, false
	}
	e.search.hidden = false
	n := v.Len()
	for i := range n + 1 { // the first line is looked at twice: each side of p
		at := (p.Line + i) % n
		if backward {
			at = (p.Line - i + n) % n
		}
		found := matches(e.search.re, v.Line(at))
		if backward {
			slices.Reverse(found)
		}
		for _, m := range found {
			if m[0] < m[1] && (i > 0 || backward && m[0] <= p.Col || !backward && m[1] > p.Col) {
				return span{from: buffer.Pos{Line: at, Col: m[0]}, to: buffer.Pos{Line: at, Col: m[1]}}, true
			}
		}
	}
	e.fail("Not found: " + strings.TrimPrefix(e.search.re.String(), "(?i)"))
	return span{}, false
}

// selectMatch is "gn", which selects a match, or makes the selection go on to
// the end of the next one.
func selectMatch(e *Editor, v *View, c command) {
	p, backward := v.Cursor, c.name == "gN"
	if e.selecting() {
		if next, ok := v.forward(p); ok && !backward {
			p = next
		} else if before, ok := v.backward(p); ok && backward {
			p = before
		}
	}
	s, ok := e.matchHere(v, p, backward)
	if !ok {
		return
	}
	s.to.Col = text.Prev(v.Line(s.to.Line), s.to.Col)
	if !e.selecting() {
		v.Cursor = s.from
		if backward {
			v.Cursor = s.to
		}
		e.startVisual(Visual)
	}
	if v.moveTo(s.to); backward {
		v.moveTo(s.from)
	}
}

const noWord = "No word under the cursor"

// wordPattern returns a pattern for the word under the cursor or after it, and
// where that starts. The pattern is empty if there is none in the line.
func (v *View) wordPattern() (string, buffer.Pos) {
	word, from := v.wordHere()
	if word == "" {
		return "", from
	}
	pattern := regexp.QuoteMeta(word)
	// \b only knows ASCII letters, so leave it off next to any others.
	if isASCIIWord(word[0]) {
		pattern = `\b` + pattern
	}
	if isASCIIWord(word[len(word)-1]) {
		pattern += `\b`
	}
	return pattern, from
}

// wordHere returns the word under the cursor or after it, and where that
// starts. It is empty if there is none in the line.
func (v *View) wordHere() (string, buffer.Pos) {
	line, p := v.line(), v.Cursor
	for p.Col < len(line) && v.classAt(p, false) != text.Word {
		p.Col = text.Next(line, p.Col)
	}
	if p.Col == len(line) {
		return "", p
	}
	from := v.runStart(p, false)
	return line[from.Col:v.runEnd(p, false).Col], from
}

func isASCIIWord(b byte) bool {
	return b == '_' || b >= '0' && b <= '9' || b >= 'A' && b <= 'Z' || b >= 'a' && b <= 'z'
}

// askSearch opens the "/" or "?" prompt. The view follows along as the pattern
// is typed. If c has an operator, it applies up to the match.
func (e *Editor) askSearch(c command) {
	v := e.View()
	backward := c.name == "?"
	origin, top, left := v.Cursor, v.top(), v.Left
	restore := func() {
		v.Cursor, v.Left = origin, left
		v.setTop(top)
	}
	p := &prompt{label: c.name, cancel: restore}
	p.change = func(s string) {
		restore()
		p.preview = nil
		if re, err := compile(s); err == nil && s != "" {
			p.preview = re
			if hit, _, ok := v.findFrom(origin, re, backward); ok {
				v.Cursor = hit
			}
		}
	}
	p.submit = func(s string) {
		restore()
		if s != "" {
			re, err := compile(s)
			if err != nil {
				e.fail("Invalid pattern: " + s)
				return
			}
			e.search.re = re
		}
		e.search.backward = backward
		c.name = "n" // same direction as the search just made
		e.run(c)
	}
	e.prompt = p
}
