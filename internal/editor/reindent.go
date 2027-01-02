package editor

import (
	"regexp"
	"slices"
	"strings"

	"github.com/kyleseneker/goedit/internal/buffer"
	"github.com/kyleseneker/goedit/internal/syntax"
	"github.com/kyleseneker/goedit/internal/text"
)

// style is how "=" indents a language. It has to have brackets around whatever
// goes further in.
type style struct {
	// strict languages have one way to lay out code, which formatters see to.
	// In the others, how far in the rest of a statement goes is a matter of
	// taste, so it stays as it is if that makes sense.
	strict bool
	// bodies may follow "if (x)" and the like without brackets around them.
	bare bool
	// A line that starts with one of these carries on with the statement before.
	carriesOn *regexp.Regexp
}

const (
	carriesOn     = `^(\.[^.\d]|\?|:[^:]|&&|\|\||\+[^+]|-[^->]|==?|<<|\|[^|]|%)`
	carriesOnRust = `^(\.[^.]|\?|&&|\|\||[|&*<>]\s|[-+=%^/]|[!<>]=|<<|>>|as\s|if\s.*=>)`
)

var (
	styles = map[string]style{
		"go":         {strict: true},
		"rust":       {strict: true, carriesOn: regexp.MustCompile(carriesOnRust)},
		"json":       {strict: true},
		"c":          {bare: true, carriesOn: regexp.MustCompile(carriesOn)},
		"java":       {bare: true, carriesOn: regexp.MustCompile(carriesOn + `|^(extends|implements|throws)\s`)},
		"javascript": {bare: true, carriesOn: regexp.MustCompile(carriesOn + `|^(,|(extends|implements)\s)`)},
		"css":        {},
	}
	aCase   = regexp.MustCompile(`^(case\b|default\s*(:|->|$))`)
	aLabel  = regexp.MustCompile(`^[A-Za-z_]\w*(\s+slots|\s+Q_SLOTS)?\s*:$`)
	anElse  = regexp.MustCompile(`^else\b`)
	aBranch = regexp.MustCompile(`^[|&?:] `) // of a type or a condition
)

// indenter follows the brackets and statements in some lines, to tell how far
// in the next one goes.
type indenter struct {
	v      *View
	style  style
	lang   string
	widths map[int]int // the new ones
	reading
}

// reading is what there is to know from the lines read so far.
type reading struct {
	levels []level
	kept   [][]level // the levels at each "#if" in C
	macro  bool      // the line before was in a macro in C, and ended in "\"
	moved  int       // how far the last line did, for the comment in it
	aside  bool      // the last line was a comment that goes with one beside some code
	seen   int       // the last line that any of this depends on
}

func (r reading) clone() reading {
	r.levels, r.kept = slices.Clone(r.levels), slices.Clone(r.kept)
	return r
}

// readings has what "=" knew at some of the lines that it read, so as not to start
// over for the next line when it is used on many, one by one. That makes no difference
// to what it does, as whatever depends on a line is forgotten once that changes.
type readings struct {
	basis
	all []readUpTo // in the order of the lines
}

// basis is what readings depend on apart from the text.
type basis struct {
	start      int // the first line that was read
	colors     *syntax.Highlighter
	tab, shift int
}

type readUpTo struct {
	line int // the next one to read
	reading
}

func (r *readings) changed(c buffer.Change) {
	for n := len(r.all) - 1; n >= 0 && r.all[n].seen >= c.From.Line; n-- {
		r.all = r.all[:n]
	}
}

// reindent is "=", which indents lines by the brackets around them.
func reindent(e *Editor, v *View, s span, _ command) {
	in := indenter{v: v, widths: map[int]int{}}
	if v.language != nil {
		in.lang = v.language.Name
	}
	var known bool
	if in.style, known = styles[in.lang]; !known {
		e.fail("= only knows languages that put brackets around blocks (Space = has the language server format the file)")
		return
	}
	in.readUpTo(s.from.Line)
	for n := s.from.Line; n <= s.to.Line; n++ {
		in.line(n, true)
	}
	for n := s.from.Line; n <= s.to.Line; n++ {
		line := v.Line(n)
		old, now := text.Indent(line), ""
		if w, ok := in.widths[n]; ok {
			now = v.indentOf(w)
		} else if !text.Blank(line) {
			continue
		}
		if old != now {
			v.Replace(buffer.Pos{Line: n}, buffer.Pos{Line: n, Col: len(old)}, now)
		}
	}
	v.moveTo(v.firstNonBlank(s.from.Line))
	if n := s.to.Line - s.from.Line + 1; n > 2 {
		e.info(plural(n, "line") + " indented")
	}
}

// readUpTo reads what comes before a line, or enough of it. Lines near each other have
// this begin at the same place, so that it can go on from what is known there.
func (in *indenter) readUpTo(line int) {
	known, by := &in.v.known, basis{max(0, line-line%(maxLook/2)-maxLook), in.v.colors, in.v.TabWidth, in.v.ShiftWidth}
	if known.basis != by {
		*known = readings{basis: by}
	}
	file := in.newLevel(0, margin{})
	file.body = 0
	n := by.start
	in.reading = reading{levels: []level{file}}
	for _, r := range slices.Backward(known.all) {
		if r.line <= line {
			n, in.reading = r.line, r.clone()
			break
		}
	}
	for ; n < line; n++ {
		if last := len(known.all) - 1; n%10 == 0 && (last < 0 || known.all[last].line < n) {
			known.all = append(known.all, readUpTo{n, in.clone()})
		}
		in.line(n, false)
	}
}

// is reports whether this is one of some languages.
func (in *indenter) is(langs ...string) bool { return slices.Contains(langs, in.lang) }

func (in *indenter) top() *level { return &in.levels[len(in.levels)-1] }

func (in *indenter) widthOf(n int) int {
	line := in.v.Line(n)
	return text.Column(line, len(text.Indent(line)), in.v.TabWidth)
}

// code returns what is in a line, without its indentation and its comments.
func (in *indenter) code(n int) string {
	in.seen = max(in.seen, n)
	return strings.TrimSpace(in.v.code(n))
}

// next returns the next line that has code in it, or the last line.
func (in *indenter) next(n int) int {
	for n++; n < in.v.Len(); n++ {
		if code := in.code(n); code != "" && (code[0] != '#' || !in.is("c")) {
			return n
		}
	}
	return in.v.Len() - 1
}

// line takes a line into account, and decides how far in it goes if it is to
// be changed.
func (in *indenter) line(n int, change bool) {
	in.seen = max(in.seen, n)
	if text.Blank(in.v.Line(n)) {
		return
	}
	r := row{n: n, code: in.code(n), at: margin{in.widthOf(n), in.widthOf(n)}, settled: !change}
	comment, str := in.v.colors.Inside(n)
	switch {
	case str: // the space in front is part of the string
		r.inString = true
		in.read(r)
		return
	case comment:
		r.at.now = max(0, r.at.was+in.moved)
	case in.is("c") && (in.macro || strings.HasPrefix(r.code, "#")):
		in.directive(r.code)
		return
	case r.code == "": // nothing but a comment
		in.aside = in.beside(n, r.at.was)
		if !in.aside {
			r.at.now = in.comment(n, r.at.was)
		}
	default:
		r.at.now = max(0, in.width(r.code, r.at.was))
	}
	if change {
		in.widths[n] = r.at.now
	} else {
		r.at.now = r.at.was
	}
	if !comment {
		in.moved = r.at.now - r.at.was
	}
	if r.code != "" {
		in.read(r)
	}
}

// beside reports whether a comment goes on from one that has code before it, so
// that it isn't a matter of indentation.
func (in *indenter) beside(n, was int) bool {
	if n == 0 {
		return false
	}
	line, code := in.v.Line(n-1), strings.TrimRight(in.v.code(n-1), " \t")
	if code == "" {
		return in.aside && in.widthOf(n-1) == was
	}
	at := len(code) + len(text.Indent(line[len(code):]))
	return at < len(line) && text.Column(line, at, in.v.TabWidth) == was
}

// comment returns how far in a comment goes, which depends on what is below it.
func (in *indenter) comment(n, was int) int {
	b, next := in.top(), in.code(in.next(n))
	switch {
	case b.frozen:
		return was + b.by
	case b.cases >= 0 && aCase.MatchString(next):
		if was > b.line.was+b.cases-b.line.now { // it says something about the case above
			return b.body
		}
		return b.cases
	case next == "" || closes(next) || aLabel.MatchString(next):
		return b.body
	}
	return in.width(next, was)
}

// width returns how far in a line goes that has some code in it.
func (in *indenter) width(code string, was int) int {
	b, step := in.top(), in.v.ShiftWidth
	switch {
	case closes(code):
		return in.closer(was)
	case b.frozen:
		return was + b.by
	case b.open == '<' && code[0] == '>':
		return b.line.now
	case b.cases >= 0 && aCase.MatchString(code):
		return b.cases
	case aLabel.MatchString(code) && !b.carries && b.open == '{' && in.is("go"):
		return b.body - step
	case aLabel.MatchString(code) && !b.carries && b.open != '(' && in.is("c", "java"):
		return b.line.along(was)
	case anElse.MatchString(code) && len(b.ifs) > 0:
		return b.ifs[len(b.ifs)-1]
	case code[0] == '{' && b.bare > 0 && in.is("c") && was > b.at.was: // as GNU has them
		return b.at.along(was)
	case code[0] == '{' && b.bare > 0:
		return b.body + (b.bare-1)*step
	case in.carries(code, was):
		return in.further(code, was)
	case !in.style.strict && !b.last && b.open != 0 && b.open != '{' && was > b.line.was: // below the first one
		return b.line.along(was)
	}
	return b.body + b.bare*step
}

// closer returns how far in a line goes that starts with a closing bracket.
func (in *indenter) closer(was int) int {
	i := len(in.levels) - 1
	for in.levels[i].open == '<' {
		i--
	}
	b := in.levels[i]
	switch {
	case b.open == 0: // it closes something from before the lines that were read
		return b.body - in.v.ShiftWidth
	case !in.style.strict && !b.last && was > b.line.was: // it is below the opening one
		return b.line.along(was)
	}
	return b.line.now
}

// carries reports whether a line belongs to the statement before it.
func (in *indenter) carries(code string, was int) bool {
	b := in.top()
	if b.carries {
		return code[0] != '{' || !in.style.strict && was > b.at.was
	}
	return b.loose && was > b.at.was || b.begun && in.follows(code)
}

// follows reports whether code can only be the rest of a statement.
func (in *indenter) follows(code string) bool {
	return in.style.carriesOn != nil && in.style.carriesOn.MatchString(code) ||
		in.top().impl && strings.HasPrefix(code, "for ")
}

// further returns how far in the rest of a statement goes.
func (in *indenter) further(code string, was int) int {
	b, base, step := in.top(), in.top().at.now, in.v.ShiftWidth
	if b.inline {
		base = b.body - step
	}
	switch {
	case in.is("rust") && !b.carries && code[0] == '.' && b.chain >= 0:
		return b.chain
	case in.is("rust") && !b.carries && b.closed >= 0:
		return b.closed
	case in.is("rust") && !b.carries && code[0] == '|' && was <= b.at.was: // one of several patterns
		return b.body
	case !in.style.strict && (was > b.at.was || code[0] == ',' || b.meant && was == b.at.was):
		return b.at.along(was)
	case in.is("javascript") && code[0] == ':' && len(b.asks) > 0:
		return b.asks[len(b.asks)-1]
	case in.is("javascript") && code[0] == '?' && b.branch:
		return b.prior + step
	case !b.inline && b.flat, !b.inline && b.first == code[0] && aBranch.MatchString(code):
		return base
	}
	return base + step
}

// directive reads an instruction to a C preprocessor, which stays where it is.
// Of the parts between "#if" and "#endif", only one counts.
func (in *indenter) directive(code string) {
	in.macro = strings.HasSuffix(code, `\`)
	name := strings.TrimLeft(code, "# \t")
	switch {
	case !strings.HasPrefix(code, "#"):
	case strings.HasPrefix(name, "if"):
		in.kept = append(in.kept, slices.Clone(in.levels))
	case len(in.kept) == 0:
	case strings.HasPrefix(name, "el"):
		in.levels = slices.Clone(in.kept[len(in.kept)-1])
	case strings.HasPrefix(name, "endif"):
		in.kept = in.kept[:len(in.kept)-1]
	}
}
