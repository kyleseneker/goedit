package editor

import (
	"math"
	"regexp"
	"slices"
	"strings"

	"github.com/kyleseneker/goedit/internal/text"
)

// These start things that go on for some lines.
const (
	example = "@example" // code, up to the next tag
	session = ">>>"      // what someone typed into Python, up to a blank line
)

var (
	// sentenceEnd is a number that looks like the mark of an item in a list,
	// but not like that of the first one.
	sentenceEnd = regexp.MustCompile(`^([2-9]|\d{2,})[.)](\s|$)`)
	// The quotes that start a docstring have nothing in front of them, and the
	// line before doesn't go on.
	docStart  = regexp.MustCompile(`^\s*[rRuU]?("""|''')`)
	goesOn    = regexp.MustCompile(`[-+%=(\[{,\\]\s*$`)
	fence     = regexp.MustCompile("`{3,}|~{3,}")
	htmlBlock = regexp.MustCompile(`^<(!--|pre\b|script\b|style\b)`)
	// These tags start a block of HTML wherever they are, and any other does if
	// it's on a line of its own and not in a paragraph.
	blockTag = regexp.MustCompile(`(?i)^</?(address|article|aside|blockquote|body|caption|center|col|colgroup|dd|details|div|dl|dt|figcaption|` +
		`figure|footer|form|h\d|head|header|hr|html|iframe|li|link|main|menu|nav|ol|option|p|section|summary|table|tbody|td|tfoot|th|thead|title|tr|ul)([\s/>]|$)`)
	loneTag   = regexp.MustCompile(`^</?[A-Za-z][\w.-]*(\s[^>]*)?>?$`)
	columns   = regexp.MustCompile(`^=+( +=+)+$`)       // around a table in a docstring
	codeAfter = regexp.MustCompile(`(^Examples?:|::)$`) // in a docstring
	tableRule = regexp.MustCompile(`^\|?\s*` + cell + `(\s*\|\s*` + cell + `)+\s*\|?$`)
)

const cell = `:?-+:?`

// outline is what the lines so far say about the next one.
type outline struct {
	started bool   // there has been a line with this mark
	data    bool   // this is in a string that isn't there to explain anything
	mark    string // what is in front of each line
	base    int    // how far in the text starts
	list    int    // and in the last item of a list, if this may be in one
	inside  bool   // the last line was text
	items   bool   // one since the last blank line starts an item in a list
	head    bool   // these are the settings at the top of a Markdown file
	fence   string // this is code that ends with that
	table   bool   // this is a table or the like, which ends at a blank line
	block   int    // this is code if it's further in than that, unless it's -1
}

// outlineBefore returns what the lines before one say, and that line's number or
// that of an earlier one it takes to know.
func (f *File) outlineBefore(n int) (*outline, int) {
	l := &outline{block: -1, head: f.is("markdown") && f.Line(0) == "---"}
	if f.isProse() {
		return l, 0
	}
	for ; n > 0; n-- {
		if _, ok := f.passageAt(n - 1); !ok {
			break
		}
	}
	return l, n
}

// next returns the text in a line, how far in it is, and what kind it is, which
// is ownText for anything that has to stay as it is.
func (l *outline) next(f *File, n int) (line passage, in int, kind passageKind) {
	line, ok := f.passageAt(n)
	mark := strings.TrimSpace(line.mark)
	switch {
	case text.Blank(f.Line(n)):
		l.table, l.inside, l.items = false, false, false
		return line, 0, noText
	case !ok:
		*l = outline{block: -1}
		return line, 0, ownText
	case l.data || line.doc && !l.started && !f.explains(n):
		l.data = true
		return line, 0, ownText
	case l.started && l.belongs(f, line, mark):
		line.marks, mark = noMark, l.mark
		line = line.read(f.Line(n))
	}
	in = text.Column(line.body, len(text.Indent(line.body)), f.TabWidth)
	if !l.started || mark != l.mark {
		*l = outline{started: true, mark: mark, base: in, head: l.head, block: -1}
	}
	if l.base = min(l.base, in); f.isProse() || line.mark != "" {
		l.base = 0
	}
	kind = line.kind()
	if kind == listText && l.inside && !l.items && l.list == 0 && sentenceEnd.MatchString(trim(line.body)) {
		kind = ordinaryText
	}
	l.items = l.items || kind == listText
	if l.keeps(f, n, line, in, kind) {
		kind = ownText
	}
	l.inside = kind != ownText && kind != noText
	return line, in, kind
}

// explains reports whether the string that a line is in is a docstring.
func (f *File) explains(n int) bool {
	for str := true; str && n > 0; {
		n--
		_, str = f.colors.Inside(n)
	}
	if !docStart.MatchString(f.Line(n)) {
		return false
	}
	for n--; n > 0 && text.Blank(f.Line(n)); n-- {
	}
	return n < 0 || !goesOn.MatchString(f.Line(n))
}

// belongs reports whether what looks like the mark of a line is part of its
// text, as the lines before don't have it.
func (l *outline) belongs(f *File, line passage, mark string) bool {
	switch {
	case mark == l.mark || !strings.HasPrefix(mark, l.mark):
		return false
	case l.fence != "" || line.marks == starMark:
		return true
	}
	return f.is("markdown") && len(text.Indent(line.mark)) >= l.list+4
}

// keeps reports whether a line has to stay as it is because of the ones before
// it, or says so about the ones after it.
func (l *outline) keeps(f *File, n int, line passage, in int, kind passageKind) bool {
	s := trim(line.body)
	if in <= l.block {
		l.block = -1
	}
	if l.fence == example && kind == tagText {
		l.fence = ""
	}
	switch {
	case l.head:
		l.head = n == 0 || s != "---"
	case l.fence != "":
		if l.ends(s) {
			l.fence = ""
		}
	case kind == noText:
		l.table, l.inside, l.items = false, false, false
		return false
	case l.table || l.block >= 0:
	case kind == fenceText:
		l.fence = fence.FindString(s)
	case f.is("markdown") && htmlBlock.MatchString(s):
		if l.fence = "-->"; s[1] != '!' {
			l.fence = "</" + htmlBlock.FindStringSubmatch(s)[1]
		}
		if l.ends(s) {
			l.fence = ""
		}
	case kind == tagText && strings.HasPrefix(s, example):
		l.fence = example
	case line.doc && strings.HasPrefix(s, session), f.is("markdown") && (blockTag.MatchString(s) || !l.inside && loneTag.MatchString(s)),
		columns.MatchString(s), f.tableAt(n, line):
		l.table = true
	default:
		if line.doc && (kind == ownText || codeAfter.MatchString(s)) {
			l.block = in
		}
		return false
	}
	return true
}

// ends reports whether a line ends the code it is in.
func (l *outline) ends(s string) bool {
	if fence.MatchString(l.fence) {
		return strings.HasPrefix(s, l.fence) && strings.Trim(s, l.fence[:1]) == ""
	}
	return strings.Contains(s, l.fence)
}

// tableAt reports whether a line is at the top of a table: the next one is a
// rule with as many bars.
func (f *File) tableAt(n int, line passage) bool {
	if n+1 == f.Len() || !strings.Contains(line.body, "|") {
		return false
	}
	next, ok := f.passageAt(n + 1)
	return ok && tableRule.MatchString(trim(next.body))
}

// codeAt returns how far in a line has to be to be code.
func (l *outline) codeAt(f *File, line passage) int { return max(l.base, l.list) + f.codeIn(line) }

// codeIn returns how much further in than the text around it code is.
func (f *File) codeIn(line passage) int {
	switch {
	case f.is("markdown"):
		return 4
	case line.comment:
		return 2
	}
	return math.MaxInt / 2
}

// isProse reports whether all of the file is text, not only the comments in it.
func (f *File) isProse() bool {
	return f.language == nil || slices.Contains([]string{"text", "markdown", "commit"}, f.language.Name)
}
