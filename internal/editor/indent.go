package editor

import (
	"strings"

	"github.com/kyleseneker/goedit/internal/buffer"
	"github.com/kyleseneker/goedit/internal/syntax"
	"github.com/kyleseneker/goedit/internal/text"
)

// habit is how code in some language is usually indented.
type habit struct {
	width int  // in spaces, or 0 for tabs
	firm  bool // it isn't a matter of taste, so settings don't change it
}

var habits = map[string]habit{
	"go":         {0, true},
	"make":       {0, true},
	"yaml":       {2, true}, // which doesn't allow tabs, but does any width
	"python":     {4, false},
	"rust":       {4, false},
	"java":       {4, false},
	"javascript": {2, false},
	"json":       {2, false},
	"html":       {2, false},
	"css":        {2, false},
	"ruby":       {2, false},
	"lua":        {2, false},
	"toml":       {2, false},
	"markdown":   {2, false},
}

// chooseIndent decides how to indent a file. What it already does comes first,
// then what the user has asked for, and then what is usual for the language.
func (e *Editor) chooseIndent(f *File) {
	f.TabWidth, f.ShiftWidth, f.ExpandTab = e.TabWidth, e.ShiftWidth, e.ExpandTab
	if f.language != nil {
		h, known := habits[f.language.Name]
		if known && (h.firm || !e.choseTabs) {
			f.ExpandTab = h.width > 0
		}
		if known && h.width > 0 && !e.choseWidth {
			f.ShiftWidth = h.width
		}
		if known && !f.ExpandTab && h.width == 0 {
			f.ShiftWidth = f.TabWidth
		}
	}
	f.detectIndent()
}

// detectIndent adopts the indentation style a file already uses.
func (f *File) detectIndent() {
	tabs, spaces, smallest := 0, 0, 0
	for i := range min(f.Len(), 2000) {
		line := f.Line(i)
		in := text.Indent(line)
		if in == "" || len(in) == len(line) {
			continue
		}
		if f.colors != nil { // text in a string or a comment goes by rules of its own
			if comment, str := f.colors.Inside(i); comment || str {
				continue
			}
		}
		switch {
		case in[0] == '\t':
			tabs++
		case len(in) >= 2: // a single space is usually comment alignment
			spaces++
			if smallest == 0 || len(in) < smallest {
				smallest = len(in)
			}
		}
	}
	if tabs > spaces {
		f.ExpandTab = false
		f.ShiftWidth = f.TabWidth
	} else if spaces > tabs {
		f.ExpandTab = true
		if smallest <= 8 {
			f.ShiftWidth = smallest
		}
	}
}

const (
	openers = "([{"
	closers = ")]}"
)

// bracketsCount reports whether to go by the brackets in a file.
func (e *Editor) bracketsCount(v *View) bool {
	if !e.SmartIndent || v.language == nil {
		return false
	}
	brackets, _ := v.language.Blocks()
	return brackets
}

// indentAfter returns how to indent a line that is about to start at p. That is
// like the line that p is in, or a step further if it leaves something open.
func (e *Editor) indentAfter(v *View, p buffer.Pos) string {
	in := text.Indent(v.Line(p.Line)[:p.Col])
	if !e.bracketsCount(v) || len(in) == p.Col {
		return in
	}
	code := v.code(p.Line)
	if p.Col < len(code) && strings.IndexByte(closers, code[p.Col]) >= 0 {
		if open, ok := v.openAt(p, code[p.Col]); ok {
			return text.Indent(v.Line(open.Line))
		}
	}
	depth, leading, line := 0, true, p.Line // line is the one that in comes from
	for i, c := range []byte(code[:p.Col]) {
		switch {
		case strings.IndexByte(openers, c) >= 0:
			depth++
			leading = false
		case strings.IndexByte(closers, c) < 0:
			leading = leading && (c == ' ' || c == '\t')
		case depth > 0:
			depth--
		case !leading: // or else the line is where it should be already
			if open, ok := v.openAt(buffer.Pos{Line: p.Line, Col: i}, c); ok {
				in, line = text.Indent(v.Line(open.Line)), open.Line
			}
		}
	}
	width := text.Column(in, len(in), v.TabWidth)
	if _, colons := v.language.Blocks(); depth == 0 {
		if !colons || !strings.HasSuffix(strings.TrimRight(code[:p.Col], " \t"), ":") {
			return in
		}
		for rest := v.Line(line)[len(in):]; strings.HasPrefix(rest, "- "); rest = rest[2:] {
			width += 2 // what belongs to an item of a list goes further in than its dash
		}
	}
	return v.indentOf(width + v.ShiftWidth)
}

// indentBefore returns how to indent a line that goes above line n.
func (e *Editor) indentBefore(v *View, n int) string {
	in := text.Indent(v.Line(n))
	if !e.bracketsCount(v) || len(in) == len(v.Line(n)) || strings.IndexByte(closers, v.code(n)[len(in)]) < 0 {
		return in
	}
	return v.indentOf(text.Column(in, len(in), v.TabWidth) + v.ShiftWidth)
}

// alignBracket follows up on something having been typed. If that is a closing
// bracket at the start of a line, it goes below the line with the opening one.
func (e *Editor) alignBracket(v *View, typed string) {
	at := buffer.Pos{Line: v.Cursor.Line, Col: v.Cursor.Col - len(typed)}
	if at.Col < 0 { // it became one with an accent after it, which the cursor is still in front of
		return
	}
	if !strings.Contains(closers, typed) || !text.Blank(v.line()[:at.Col]) || e.insert.across != nil || !e.bracketsCount(v) {
		return
	}
	if open, ok := v.openAt(at, v.code(at.Line)[at.Col]); ok {
		v.moveTo(v.Replace(buffer.Pos{Line: at.Line}, at, text.Indent(v.Line(open.Line))))
		v.moveTo(buffer.Pos{Line: at.Line, Col: v.Cursor.Col + len(typed)})
	}
}

// maxLook is how many lines to go back for the start of a block.
const maxLook = 2000

// openAt finds the bracket that is closed by one at p.
func (v *View) openAt(p buffer.Pos, closing byte) (buffer.Pos, bool) {
	kind := strings.IndexByte(closers, closing)
	if kind < 0 {
		return p, false
	}
	code, depth := v.code(p.Line)[:p.Col], 0
	for n := p.Line; ; code = v.code(n) {
		for i := len(code) - 1; i >= 0; i-- {
			if strings.IndexByte(closers, code[i]) >= 0 {
				depth++
			} else if strings.IndexByte(openers, code[i]) >= 0 {
				if depth--; depth < 0 {
					return buffer.Pos{Line: n, Col: i}, code[i] == openers[kind]
				}
			}
		}
		if n--; n < 0 || n < p.Line-maxLook {
			return p, false
		}
	}
}

// code returns a line with its comments and strings covered up, so that what is
// in there isn't taken for code.
func (f *File) code(n int) string {
	line := []byte(f.Line(n))
	for _, s := range f.colors.Line(n) {
		cover := byte('x')
		switch s.Kind {
		case syntax.Comment:
			cover = ' '
		case syntax.String, syntax.Key:
		default:
			continue
		}
		for i := s.Start; i < s.End; i++ {
			line[i] = cover
		}
	}
	return string(line)
}
