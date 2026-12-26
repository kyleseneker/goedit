// Package syntax works out how to color source code.
//
// It reads a line at a time, carrying forward only what the next line needs to
// know, such as being inside a comment. That makes it cheap to keep up with
// edits: work stops as soon as a line ends the same way it did before.
package syntax

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Kind says what a piece of text is.
type Kind uint8

const (
	Plain Kind = iota
	Comment
	String
	Number
	Keyword
	Type
	Constant
	Function
	Key     // the name in a "name: value" pair, an attribute, or a tag
	Heading // also stands for the other structure of prose
	Added
	Removed
)

// Span is a range of bytes in a line that has a color. Text outside every span
// is Plain.
type Span struct {
	Start, End int
	Kind       Kind
}

// State is what one line leaves behind for the next. The zero value is the
// start of a file.
type State struct {
	in    context
	which uint8 // which of the language's strings or comments
	depth uint8 // for comments that nest
}

type context uint8

const (
	code context = iota
	inComment
	inString
	inTag
)

type pair struct{ open, close string }

// quote is a kind of string literal.
type quote struct {
	pair
	raw   bool // a backslash means nothing special
	multi bool // can continue on the next line
	short bool // holds one character; otherwise the mark means something else
	holes bool // can hold code in "${" and "}", with strings of its own
}

// Language describes how to read one language.
type Language struct {
	Name string

	comments []string // each runs to the end of the line
	blocks   []pair
	nest     bool // block comments can contain each other
	quotes   []quote

	keywords, types, constants map[string]bool

	letters    string // characters allowed in names besides letters, digits and "_"
	sigil      byte   // starts a special name, such as a shell variable, or 0
	separator  byte   // what follows a name to make it a key, or 0
	directive  byte   // starts a line that is an instruction to a preprocessor
	regexes    bool   // has /regular expressions/
	spaced     bool   // comments only start after a space
	ignoreCase bool
	calls      bool // a name followed by "(" is a function
	colons     bool // a line that ends in ":" starts a block

	// custom reads a line of a language that doesn't fit this description.
	custom func(l *Language, line string, st State) ([]Span, State)
}

// Comment returns what goes around text to make it a comment. The second part
// is empty if comments end with the line, and both are if there are none.
func (l *Language) Comment() (open, end string) {
	switch {
	case len(l.comments) > 0:
		return l.comments[0], ""
	case len(l.blocks) > 0:
		return l.blocks[0].open, l.blocks[0].close
	}
	return "", ""
}

// Blocks says what makes the lines that follow go further in: brackets, and in
// some languages a colon at the end of a line.
func (l *Language) Blocks() (brackets, colons bool) { return l.custom == nil, l.colons }

// maxLine is the longest line worth coloring. Beyond this it is almost always
// data or generated code, and reading it for every key press would be slow.
const maxLine = 20_000

// Line colors one line, given the state the line before it left.
func (l *Language) Line(line string, st State) ([]Span, State) {
	if len(line) > maxLine {
		return nil, st
	}
	if l.custom != nil {
		return l.custom(l, line, st)
	}
	s := scanner{l: l, line: line, st: st}
	s.run()
	return s.spans, s.st
}

type scanner struct {
	l     *Language
	line  string
	i     int
	st    State
	spans []Span
	prev  byte // the last character that wasn't a space, or 0

	misses int // how often the rest of the line was searched for an end that isn't there
}

func (s *scanner) add(start, end int, k Kind) {
	if start < end && k != Plain {
		s.spans = append(s.spans, Span{start, end, k})
	}
}

func (s *scanner) at(prefix string) bool {
	return prefix != "" && strings.HasPrefix(s.line[s.i:], prefix)
}

func (s *scanner) run() {
	switch s.st.in {
	case inComment:
		s.comment(0)
	case inString:
		s.str(0)
	default:
		if d := s.l.directive; d != 0 {
			s.directive(d)
		}
	}
	for s.i < len(s.line) {
		s.token()
	}
}

func (s *scanner) directive(mark byte) {
	in := len(s.line) - len(strings.TrimLeft(s.line, " \t"))
	if in == len(s.line) || s.line[in] != mark {
		return
	}
	end := in + 1
	for end < len(s.line) && s.line[end] == ' ' {
		end++
	}
	for end < len(s.line) && isAlnum(s.line[end]) {
		end++
	}
	s.add(in, end, Keyword)
	s.i = end
}

// token reads whatever comes next. It always moves forward.
func (s *scanner) token() {
	c := s.line[s.i]
	if c == ' ' || c == '\t' {
		s.i++
		return
	}
	// Blocks come first because Lua's start the same way as its comments.
	for n, b := range s.l.blocks {
		if s.at(b.open) {
			start := s.i
			s.i += len(b.open)
			s.st = State{in: inComment, which: uint8(n), depth: 1}
			s.comment(start)
			return
		}
	}
	for _, mark := range s.l.comments {
		if s.at(mark) && (!s.l.spaced || s.i == 0 || strings.IndexByte(" \t;", s.line[s.i-1]) >= 0) {
			s.add(s.i, len(s.line), Comment)
			s.i = len(s.line)
			return
		}
	}
	for n, q := range s.l.quotes {
		if s.at(q.open) && (!q.short || s.isChar(q)) {
			start := s.i
			s.i += len(q.open)
			s.st = State{in: inString, which: uint8(n)}
			s.str(start)
			return
		}
	}
	defer func() { s.prev = s.line[s.i-1] }()
	switch r, n := utf8.DecodeRuneInString(s.line[s.i:]); {
	case c >= '0' && c <= '9':
		s.number()
	case isLetter(r) || c == s.l.sigil && c != 0 || strings.ContainsRune(s.l.letters, r):
		s.name()
	case c == '/' && s.l.regexes && s.regex():
	default:
		s.i += n
	}
}

// comment reads a block comment, including its opening if start is before the
// current position.
func (s *scanner) comment(start int) {
	b := s.l.blocks[s.st.which]
	for s.i < len(s.line) {
		switch {
		case s.at(b.close):
			s.i += len(b.close)
			if s.st.depth--; s.st.depth == 0 {
				s.st = State{}
				s.add(start, s.i, Comment)
				return
			}
		case s.l.nest && s.at(b.open) && s.st.depth < 255:
			s.i += len(b.open)
			s.st.depth++
		default:
			s.i++
		}
	}
	s.add(start, len(s.line), Comment)
}

func (s *scanner) str(start int) {
	q := s.l.quotes[s.st.which]
	for s.i < len(s.line) {
		switch {
		case !q.raw && s.line[s.i] == '\\':
			s.i = min(s.i+2, len(s.line))
		case s.at(q.close):
			s.i += len(q.close)
			s.st = State{}
			s.add(start, s.i, s.stringKind())
			s.prev = '"'
			return
		case q.holes && s.misses < maxMisses && s.at("${"):
			n := hole(s.line[s.i:])
			if n == 0 {
				s.misses++
			}
			s.i += max(2, n)
		default:
			s.i++
		}
	}
	s.add(start, len(s.line), String)
	if !q.multi && !strings.HasSuffix(s.line, `\`) {
		s.st = State{} // it was never closed; don't let that color the whole file
	}
}

// hole returns the length of the "${...}" that text starts with, or 0 if that
// goes on in the next line.
func hole(text string) int {
	depth := 0
	for i := 0; i < len(text); i++ {
		switch c := text[i]; c {
		case '\\':
			i++
		case '{':
			depth++
		case '}':
			if depth--; depth == 0 {
				return i + 1
			}
		case '"', '\'', '`':
			for i++; i < len(text) && text[i] != c; i++ {
				if text[i] == '\\' {
					i++
				} else if c == '`' && strings.HasPrefix(text[i:], "${") {
					n := hole(text[i:])
					if n == 0 {
						return 0
					}
					i += n - 1
				}
			}
		}
	}
	return 0
}

func (s *scanner) stringKind() Kind {
	if s.isKey() {
		return Key
	}
	return String
}

// isKey reports whether the text just read is followed by the mark that makes
// it a key. "http://" is not a key.
func (s *scanner) isKey() bool {
	if s.l.separator == 0 {
		return false
	}
	rest := strings.TrimLeft(s.line[s.i:], " \t")
	return rest != "" && rest[0] == s.l.separator && !strings.HasPrefix(rest[1:], "/")
}

// isChar reports whether a quote holds exactly one character. In Rust, one
// that doesn't is a lifetime.
func (s *scanner) isChar(q quote) bool {
	rest := s.line[s.i+len(q.open):]
	if strings.HasPrefix(rest, `\`) {
		return true
	}
	_, n := utf8.DecodeRuneInString(rest)
	return strings.HasPrefix(rest[n:], q.close)
}

func (s *scanner) number() {
	start := s.i
	for s.i < len(s.line) {
		c := s.line[s.i]
		sign := (c == '+' || c == '-') && strings.IndexByte("eEpP", s.line[s.i-1]) >= 0 && !strings.HasPrefix(s.line[start:], "0x")
		if c != '.' && c != '_' && !sign && !isAlnum(c) {
			break
		}
		s.i++
	}
	s.add(start, s.i, Number)
}

func isAlnum(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

func isLetter(r rune) bool { return r == '_' || unicode.IsLetter(r) }

func (s *scanner) name() {
	start := s.i
	for s.i < len(s.line) {
		r, n := utf8.DecodeRuneInString(s.line[s.i:])
		if s.i > start && !isLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune(s.l.letters, r) {
			break
		}
		s.i += n
	}
	word := s.line[start:s.i]
	if s.l.ignoreCase {
		word = strings.ToLower(word)
	}
	kind := Plain
	member := start > 0 && s.line[start-1] == '.' // x.type isn't a keyword
	switch {
	case s.isKey():
		kind = Key
	case s.line[start] == s.l.sigil:
		kind = Constant
	case member && s.l.calls:
		if s.at("(") {
			kind = Function
		}
	case s.l.keywords[word]:
		kind = Keyword
	case s.l.constants[word]:
		kind = Constant
	case s.l.types[word]:
		kind = Type
	case s.l.calls && s.at("("):
		kind = Function
	}
	s.add(start, s.i, kind)
}

// regex reads a regular expression literal, if that is what a slash here can
// be. After a value it would be a division.
func (s *scanner) regex() bool {
	if s.prev != 0 && strings.IndexByte("(,=:[!&|?{};+", s.prev) < 0 {
		return false
	}
	if s.prev == '}' && s.at("/>") { // the end of a tag in JSX
		return false
	}
	if s.misses == maxMisses {
		return false
	}
	set := false // inside [ ], where a slash is ordinary
	for i := s.i + 1; i < len(s.line); i++ {
		switch c := s.line[i]; {
		case c == '\\':
			i++
		case c == '[':
			set = true
		case c == ']':
			set = false
		case c == '/' && !set:
			for i++; i < len(s.line) && isAlnum(s.line[i]); i++ {
			}
			s.add(s.i, i, String)
			s.i = i
			return true
		}
	}
	s.misses++
	return false
}

// maxMisses is how often the rest of a line may be searched for the end of
// something without finding it. One full of beginnings would take forever.
const maxMisses = 20
