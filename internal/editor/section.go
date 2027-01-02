package editor

import (
	"regexp"
	"strings"

	"github.com/kyleseneker/goedit/internal/buffer"
	"github.com/kyleseneker/goedit/internal/text"
)

// A section is what "]]" goes to the start of: something at the left edge with more
// inside, such as a function or a class. Vim only looks for a "{" there, which in
// most languages never is. "]m" goes to what is one step further in as well, such
// as the methods of a class.

// headings start the sections of files where what belongs to one isn't further in.
var headings = map[string]*regexp.Regexp{
	"markdown": regexp.MustCompile(`^ {0,3}#{1,6}\s`),
	"toml":     regexp.MustCompile(`^\[`),
	"diff":     regexp.MustCompile(`^(diff |@@)`),
}

var (
	closer = regexp.MustCompile(`^([)\]}]|</|(end|fi|done|esac)\b)`)
	// continues starts a further part of what is above it.
	continues = regexp.MustCompile(`^(else|elif|elsif|elseif|except|catch|finally|rescue|ensure|then|where)\b`)
	// control starts a part of the code in a function.
	control = regexp.MustCompile(`^(if|unless|for|foreach|while|until|do|loop|switch|select|match|case|default|when|try|with|` +
		`return|go|defer|begin)\b`)
	// label is for goto, or comes before what is private. These languages put it
	// further out than what it belongs to.
	label     = regexp.MustCompile(`^[\w ]+:$`)
	hasLabels = regexp.MustCompile(`^(c|go|java|javascript)$`)
)

// toSection makes the motion to where a section starts or ends.
func toSection(by int, end, deep bool) motion {
	return motion{jump: true, move: func(_ *Editor, v *View, c command) (buffer.Pos, bool) {
		n, here, last := v.Cursor.Line, v.Cursor.Line, v.Len()-1
		if by < 0 && !end && v.firstNonBlank(n).Before(v.Cursor) {
			n++ // it may be this line that has the start
		}
		stops := func() bool {
			switch {
			case end:
				return v.closes(n, deep)
			case c.op != "" && by > 0 && n > here+1 && v.closes(n-1, deep):
				return true // an operator leaves alone what is between two of them
			}
			return v.opens(n, deep)
		}
		for range c.times() {
			for n += by; n >= 0 && n <= last && !stops(); n += by {
			}
			if n < 0 || n > last {
				break
			}
		}
		p := v.End()
		if n <= last {
			p = v.firstNonBlank(max(0, n))
		}
		return p, p != v.Cursor
	}}
}

// opens reports whether a section starts on line n.
func (v *View) opens(n int, deep bool) bool {
	in := v.textAt(n)
	if in < 0 || in > v.deepest(deep) {
		return false
	}
	if h := v.headings(); h != nil {
		return h.MatchString(v.Line(n)) && v.statement(n) != ""
	}
	more := v.textAt(v.nextText(n)) > in
	if !more && !strings.Contains(v.Line(n), "{") {
		return false
	}
	s := v.statement(n)
	if s == "" || v.isAside(s) || in > 0 && v.isControl(n, s) {
		return false
	}
	return more || strings.HasSuffix(s, "{") || strings.HasSuffix(s, "}") && strings.Contains(s, "{")
}

// closes reports whether a section ends with line n.
func (v *View) closes(n int, deep bool) bool {
	in := v.textAt(n)
	if in < 0 {
		return false
	}
	next := v.nextText(n)
	if v.headings() != nil {
		return v.opens(next, deep)
	}
	comment, _ := v.inside(n)
	_, inString := v.inside(next)
	after := max(0, v.textAt(next))
	if closer.MatchString(strings.TrimLeft(v.Line(n), " \t")) {
		s := v.statement(n)
		if s == "" || in > v.deepest(deep) || after > in || strings.HasSuffix(s, "{") {
			return false
		}
		return in == 0 || v.opens(v.startOf(n, in), deep)
	}
	// With nothing to close it, it goes on for as long as the text is further in.
	if comment || inString || after >= in || after > v.deepest(deep) || v.isAside(v.statement(next)) {
		return false
	}
	return after == 0 || v.opens(v.startOf(n, after), deep)
}

// startOf returns the line above n that starts what line n belongs to, if that has
// its text in the given column. Otherwise it returns -1.
func (v *View) startOf(n, in int) int {
	last := max(0, n-maxLook)
	for n--; n >= last; n-- {
		at := v.textAt(n)
		if at < 0 || at > in {
			continue
		}
		switch s := v.statement(n); {
		case closer.MatchString(s) && v.textAt(v.nextText(n)) <= at:
			return -1 // that ends something else
		case s == "" || v.isAside(s):
		case at < in:
			return -1
		default:
			return n
		}
	}
	return -1
}

func (v *View) headings() *regexp.Regexp {
	if v.language == nil {
		return nil
	}
	return headings[v.language.Name]
}

// deepest returns how far in a section may start.
func (v *View) deepest(deep bool) int {
	if deep {
		return v.ShiftWidth
	}
	return 0
}

// isAside reports whether code neither starts a section nor belongs at the left
// edge, although it may be there in the middle of one.
func (v *View) isAside(code string) bool {
	return closer.MatchString(code) || continues.MatchString(code) ||
		v.is("c") && strings.HasPrefix(code, "#") ||
		v.language != nil && hasLabels.MatchString(v.language.Name) && label.MatchString(code)
}

// isControl reports whether line n is an "if", a loop, or the like.
func (v *View) isControl(n int, code string) bool {
	if code == "{" && n > 0 {
		code = v.statement(n - 1)
	}
	return control.MatchString(code) || continues.MatchString(code)
}

// statement returns the code in a line, without the space around it, and with what
// is in strings covered up. It is empty if there is only a comment, or a part of a
// string that started earlier.
func (v *View) statement(n int) string {
	comment, str := v.inside(n)
	switch {
	case n >= v.Len() || comment || str:
		return ""
	case v.colors == nil:
		return strings.TrimSpace(v.Line(n))
	}
	return strings.TrimSpace(v.code(n))
}

// inside reports whether line n starts in a comment or a string.
func (v *View) inside(n int) (comment, str bool) {
	if v.colors == nil || n >= v.Len() {
		return false, false
	}
	return v.colors.Inside(n)
}

// textAt returns how far in the text of line n is, or -1 if it has none.
func (v *View) textAt(n int) int {
	if n < 0 || n >= v.Len() {
		return -1
	}
	line := v.Line(n)
	in := len(text.Indent(line))
	if in == len(line) {
		return -1
	}
	return text.Column(line, in, v.TabWidth)
}

// nextText returns the next line after n that isn't blank, or v.Len().
func (v *View) nextText(n int) int {
	for n++; n < v.Len() && v.textAt(n) < 0; n++ {
	}
	return n
}
