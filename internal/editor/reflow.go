package editor

import (
	"math"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/kyleseneker/goedit/internal/buffer"
	"github.com/kyleseneker/goedit/internal/text"
)

// reflow is "gq", which fills the lines of each paragraph up to 'textwidth', and
// "gw", which also leaves the cursor at the same place in the text.
func reflow(e *Editor, v *View, s span, c command) {
	all, ok := v.paragraphs(s.from.Line, s.to.Line)
	if !ok {
		e.fail(c.op + " fills text and comments, not code")
		return
	}
	at, cursor := v.Cursor, v.Cursor
	width := e.TextWidth
	if v.is("commit") {
		width = min(width, 72) // as is usual there
	}
	last := s.to.Line
	for _, p := range slices.Backward(all) {
		from, to := buffer.Pos{Line: p.from}, v.lineEnd(p.to)
		lines := p.fill(width, v.TabWidth)
		if was, now := v.Slice(from, to), strings.Join(lines, "\n"); now != was {
			if at.Line >= p.from && at.Line <= p.to {
				i := p.sameWord(was, now, len(v.Slice(from, at)))
				above := strings.Count(now[:i], "\n")
				cursor = buffer.Pos{Line: p.from + above, Col: i - strings.LastIndexByte(now[:i], '\n') - 1}
			}
			v.Replace(from, to, now)
		}
		added := len(lines) - (p.to - p.from + 1)
		if last += added; at.Line > p.to {
			cursor.Line += added
		}
	}
	if c.op == "gw" {
		v.moveTo(cursor)
		return
	}
	v.moveTo(v.firstNonBlank(last))
}

// sameWord returns where a place in the paragraph's text is once that is filled.
func (p *paragraph) sameWord(was, now string, at int) int {
	from, to := 0, 0 // the word before this one ends here
	for _, w := range p.words {
		i := from + strings.Index(was[from:], w.text)
		j := to + strings.Index(now[to:], w.text)
		if at < i && from == 0 {
			return at // what comes before the first one stays as it is
		} else if at < i {
			break
		}
		if from, to = i+len(w.text), j+len(w.text); at < from {
			return j + at - i
		}
	}
	return min(to, len(now))
}

// paragraph is some lines whose words can move from one to the next.
type paragraph struct {
	from, to int
	passage  // the first line
	kind     passageKind
	in       int    // how far in the first line starts
	first    string // what goes in front of the words in that
	rest     string // and in the other lines
	words    []word
	end      string // what comes after the last one
}

// word is what stays together in a line, and the space in front of it.
type word struct {
	space, text string
	stays       bool // with the word before it
}

// paragraphs finds the ones between two lines. It reports false if there is
// anything else there.
func (v *View) paragraphs(from, to int) (all []*paragraph, ok bool) {
	var p *paragraph // the one that may go on
	l, n := v.outlineBefore(from)
	for ; n <= to; n++ {
		if n == from {
			p = nil
		}
		line, in, kind := l.next(v.File, n)
		ok = ok || n >= from && (l.started || kind == noText)
		if kind == ordinaryText && p.takes(l.mark, in, v.codeIn(line), v.is("markdown")) {
			p.add(line, n, in)
		} else {
			p = nil
			if in < l.list && kind != noText && l.fence == "" {
				l.list = 0
			}
			isCode := in >= l.codeAt(v.File, line) && (kind == ordinaryText || v.is("markdown"))
			if kind == noText || kind == ownText || isCode {
				continue
			}
			p = newParagraph(line, n, in)
			if kind == listText {
				l.list = in + p.hang()
			}
			if n >= from {
				all = append(all, p)
			}
		}
		if v.is("markdown") {
			if p.end = line.body[len(strings.TrimRight(line.body, " ")):]; len(p.end) > 1 || strings.HasSuffix(line.body, `\`) {
				p = nil // the line has to end there
			}
		}
	}
	return all, ok
}

func newParagraph(line passage, n, in int) *paragraph {
	p := &paragraph{passage: line, kind: line.kind(), from: n, to: n, in: in}
	indent, s := text.Indent(line.body), trim(line.body)
	p.first = line.mark + indent
	p.rest = p.first + strings.Repeat(" ", p.hang())
	if m := listMark.FindString(s); p.kind == listText && len(m) < len(s) {
		p.first, s = p.first+m, s[len(m):]
	} else if p.kind == listText {
		p.in = math.MaxInt // nothing goes on with an empty one
	}
	p.words = wordsOf(s)
	return p
}

// hang returns how much further in the lines after the first one go.
func (p *paragraph) hang() int {
	if p.kind != listText {
		return 0
	}
	if m := listMark.FindString(trim(p.body)); m != "" {
		return utf8.RuneCountInString(m)
	}
	return 4
}

// takes reports whether a line with that mark goes on with the text. It
// is code if it is much further in.
func (p *paragraph) takes(mark string, in, code int, markdown bool) bool {
	switch {
	case p == nil || strings.TrimSpace(p.mark) != mark:
		return false
	case markdown: // only a blank line ends it
		return p.in < math.MaxInt
	case p.kind == listText:
		return in > p.in && in < p.in+p.hang()+code
	case p.kind == tagText:
		return in >= p.in
	}
	return in == p.in
}

func (p *paragraph) add(line passage, n, in int) {
	if p.from == p.to && (p.kind != listText || in > p.in) {
		p.rest = line.mark + text.Indent(line.body)
	}
	words := wordsOf(trim(line.body))
	if last, first := around(p.words[len(p.words)-1].text, words[0].text); !ideographic(last) || !ideographic(first) {
		words[0].space = " "
	}
	p.words, p.to = append(p.words, words...), n
}

// fill returns the paragraph's lines, each with as many words as fit.
func (p *paragraph) fill(width, tab int) (lines []string) {
	starts := []int{0} // the word that each line starts with
	for {
		i := starts[len(lines)]
		line, next := p.line(i, width, tab)
		switch misread := p.misread(i, line); {
		case misread && i > 0: // the line before has to be done again
			p.words[i].stays = true
			lines, starts = lines[:len(lines)-1], starts[:len(starts)-1]
			continue
		case misread && next < len(p.words):
			for n := 1; n <= next; n++ {
				p.words[n].stays = true
			}
			continue
		}
		if lines = append(lines, line); next == len(p.words) {
			lines[len(lines)-1] += p.end
			return lines
		}
		starts = append(starts, next)
	}
}

// line returns the line that starts with a word, and the first word after it.
func (p *paragraph) line(i, width, tab int) (string, int) {
	line := p.rest
	if i == 0 {
		line = p.first
	}
	fits := func(s string) bool { return text.Column(s, len(s), tab) <= width }
	for first := i; i < len(p.words); {
		s, next := p.together(i)
		longer := line + p.words[i].space + s
		if i == first {
			longer = line + s
		} else if p.words[i].space != "" && !fits(longer) { // as it will be once the words are on lines of their own
			longer = line + " " + s
		}
		if i > first && !fits(longer) {
			break
		}
		line, i = longer, next
	}
	return line, i
}

// together returns a word and the ones that have to stay with it, and the first
// one after those.
func (p *paragraph) together(i int) (string, int) {
	var s strings.Builder
	s.WriteString(p.words[i].text)
	for i++; i < len(p.words) && p.words[i].stays; i++ {
		if p.words[i].space != "" {
			s.WriteString(" ")
		}
		s.WriteString(p.words[i].text)
	}
	return s.String(), i
}

// misread reports whether a line that starts with some word would turn into
// something else, such as an item in a list.
func (p *paragraph) misread(i int, line string) bool {
	now := p.read(line)
	kind, s := now.kind(), trim(now.body)
	if i > 0 {
		isHTML := !p.comment && !p.doc && (htmlBlock.MatchString(s) || blockTag.MatchString(s))
		return kind != ordinaryText || now.mark+text.Indent(now.body) != p.rest || isHTML
	}
	isField := p.doc && p.kind == listText && strings.HasSuffix(s, ":") // that has its text below it
	return kind != p.kind && !isField
}

// wordsOf divides text where a line may end: at a space, or anywhere between two
// characters in Chinese and Japanese. A space there has to stay in the line, as
// joining two lines doesn't bring it back.
func wordsOf(s string) []word {
	var all []word
	space, start := 0, 0              // where the word and the space before it start
	code := strings.HasPrefix(s, "`") // between backquotes, where a new line is a space
	for i := text.Next(s, 0); i < len(s); i = text.Next(s, i) {
		next := i + len(text.Indent(s[i:]))
		last, first := around(s[:i], s[next:])
		wide := ideographic(last) && ideographic(first)
		stays := wide == (next > i) || wide && (code || !mayPart(last, first))
		if code = code != (first == '`'); stays {
			i = next
			continue
		}
		all = append(all, word{space: s[space:start], text: s[start:i]})
		space, start, i = i, next, next
	}
	return append(all, word{space: s[space:start], text: s[start:]})
}

// mayPart reports whether a line may end between two characters.
func mayPart(last, first rune) bool {
	const never = "。、，．・：；？！ー々〜…ぁぃぅぇぉっゃゅょァィゥェォッャュョ" // at the start of one
	return !unicode.In(last, unicode.Ps, unicode.Pi) && !unicode.In(first, unicode.Pe, unicode.Pf) && !strings.ContainsRune(never, first)
}

// around returns the last character of one text and the first of another.
func around(before, after string) (last, first rune) {
	last, _ = utf8.DecodeRuneInString(before[text.Last(before):])
	first, _ = utf8.DecodeRuneInString(after)
	return last, first
}

func ideographic(r rune) bool {
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana) ||
		'\u3000' <= r && r <= '\u303f' || '\uff00' <= r && r <= '\uff60' // punctuation
}
