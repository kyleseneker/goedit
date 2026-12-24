package syntax

import "strings"

type prefix struct {
	text string
	kind Kind
}

// byPrefix colors whole lines by how they start.
func byPrefix(prefixes []prefix) func(*Language, string, State) ([]Span, State) {
	return func(_ *Language, line string, _ State) ([]Span, State) {
		for _, p := range prefixes {
			if strings.HasPrefix(line, p.text) {
				return []Span{{0, len(line), p.kind}}, State{}
			}
		}
		return nil, State{}
	}
}

var fences = []string{"```", "~~~"}

// markdown colors the structure of a Markdown document.
func markdown(l *Language, line string, st State) ([]Span, State) {
	s := scanner{l: l, line: line, st: st}
	body := strings.TrimLeft(line, " \t")
	in := len(line) - len(body)
	if st.in == inString {
		s.add(0, len(line), String)
		if strings.HasPrefix(body, fences[st.which]) {
			s.st = State{}
		}
		return s.spans, s.st
	}
	for n, f := range fences {
		if strings.HasPrefix(body, f) {
			s.add(0, len(line), String)
			return s.spans, State{in: inString, which: uint8(n)}
		}
	}
	level := len(body) - len(strings.TrimLeft(body, "#"))
	if level >= 1 && level <= 6 && strings.HasPrefix(body[level:], " ") {
		s.add(0, len(line), Heading)
		return s.spans, s.st
	}
	s.i = in
	if n := bullet(body); n > 0 {
		s.add(in, in+n, Keyword)
		s.i += n
	}
	for s.i < len(line) {
		switch c := line[s.i]; {
		case c == '\\':
			s.i = min(s.i+2, len(line))
		case c == '`' && s.enclosed("`", "`", String):
		case s.at("**") && s.enclosed("**", "**", Constant):
		case c == '[' && s.enclosed("[", "]", Function):
			if s.at("(") {
				s.enclosed("(", ")", String)
			}
		default:
			s.i++
		}
	}
	return s.spans, s.st
}

// bullet returns the length of the list marker or quote mark at the start of
// s.
func bullet(s string) int {
	digits := len(s) - len(strings.TrimLeft(s, "0123456789"))
	switch {
	case digits > 0 && (strings.HasPrefix(s[digits:], ". ") || strings.HasPrefix(s[digits:], ") ")):
		return digits + 1
	case len(s) > 1 && s[1] == ' ' && strings.IndexByte("-*+>", s[0]) >= 0, s == ">":
		return 1
	}
	return 0
}

// enclosed colors text up to its closing mark and moves past it. It reports
// false, without moving, if there is none on this line.
func (s *scanner) enclosed(open, closing string, k Kind) bool {
	n := strings.Index(s.line[s.i+len(open):], closing)
	if n < 0 {
		return false
	}
	end := s.i + len(open) + n + len(closing)
	s.add(s.i, end, k)
	s.i = end
	return true
}

// markup colors HTML and XML. Quotes only matter inside tags: elsewhere they
// are punctuation.
func markup(l *Language, line string, st State) ([]Span, State) {
	s := scanner{l: l, line: line, st: st}
	for s.i < len(line) {
		start := s.i
		switch s.st.in {
		case inComment:
			s.i = len(line)
			if n := strings.Index(line[start:], "-->"); n >= 0 {
				s.i, s.st = start+n+3, State{}
			}
			s.add(start, s.i, Comment)
		case inString:
			mark := `"'`[s.st.which]
			s.i = len(line)
			if n := strings.IndexByte(line[start:], mark); n >= 0 {
				s.i, s.st = start+n+1, State{in: inTag}
			}
			s.add(start, s.i, String)
		case inTag:
			s.tag()
		default:
			s.prose()
		}
	}
	return s.spans, s.st
}

// tag reads one piece of the inside of a tag.
func (s *scanner) tag() {
	start := s.i
	switch c := s.line[s.i]; {
	case c == '>':
		s.i++
		s.st = State{}
		s.add(start, s.i, Keyword)
	case c == '"' || c == '\'':
		s.i++
		s.st = State{in: inString, which: uint8(strings.IndexByte(`"'`, c))}
		s.add(start, s.i, String)
	case tagName(s.line[s.i:]) > 0:
		s.i += tagName(s.line[s.i:])
		s.add(start, s.i, Key)
	default:
		s.i++
	}
}

// prose reads text up to and including the start of the next tag.
func (s *scanner) prose() {
	n := strings.IndexAny(s.line[s.i:], "<&")
	if n < 0 {
		s.i = len(s.line)
		return
	}
	s.i += n
	start := s.i
	if s.at("<!--") {
		s.i += 4
		s.st = State{in: inComment}
		s.add(start, s.i, Comment)
		return
	}
	if s.at("&") {
		if end := strings.IndexByte(s.line[s.i:], ';'); end > 1 && tagName(s.line[s.i+1:]) == end-1 {
			s.i += end + 1
			s.add(start, s.i, Constant)
			return
		}
		s.i++
		return
	}
	s.i++
	if s.i < len(s.line) && strings.IndexByte("/!?", s.line[s.i]) >= 0 {
		s.i++
	}
	name := tagName(s.line[s.i:])
	if name == 0 {
		return // just a "<"
	}
	s.i += name
	s.st = State{in: inTag}
	s.add(start, s.i, Keyword)
}

// tagName returns the length of the name at the start of s.
func tagName(s string) int {
	n := 0
	for n < len(s) && (isAlnum(s[n]) || strings.IndexByte("-_:#.@", s[n]) >= 0) {
		n++
	}
	return n
}
