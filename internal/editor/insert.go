package editor

import (
	"strings"

	"github.com/kyleseneker/goedit/internal/buffer"
	"github.com/kyleseneker/goedit/internal/text"
)

// insertion is one stay in Insert mode.
type insertion struct {
	count  int    // how many times to insert the text, as in "3ix<Esc>"
	again  func() // prepares each repeat after the first; may be nil
	keys   []Key
	indent bool // the line so far is only automatic indentation

	// For typing on every line of a block: where it goes, and enough about the
	// first line to tell afterwards what was typed there.
	across        []place
	before, after string
	lines         int
}

// maxRepeat limits how many times a count repeats an insertion.
const maxRepeat = 10_000

// startInsert enters Insert mode. Everything up to the next Esc is one change.
func (e *Editor) startInsert(count int, again func()) {
	v := e.View()
	v.Begin(v.Cursor)
	e.insert = insertion{count: min(count, maxRepeat), again: again}
	e.mode = Insert
}

func (e *Editor) stopInsert() {
	v := e.View()
	count := e.insert.count
	if s, ok := plainText(e.insert.keys); ok && e.insert.again == nil && count > 1 {
		v.moveTo(v.Insert(v.Cursor, strings.Repeat(s, count-1)))
		count = 1
	}
	for range count - 1 {
		if e.insert.again != nil {
			e.insert.again()
		}
		for _, k := range e.insert.keys {
			e.typeKey(k)
		}
	}
	e.dropAutoIndent()
	across := e.insert.across != nil && e.finishAcross(v)
	v.Commit()
	e.mode = Normal
	if v.Cursor.Col > 0 && !across {
		v.moveTo(buffer.Pos{Line: v.Cursor.Line, Col: text.Prev(v.line(), v.Cursor.Col)})
	}
}

// plainText returns what the keys type, if they do nothing but type.
func plainText(keys []Key) (string, bool) {
	var sb strings.Builder
	for _, k := range keys {
		if !k.isChar() {
			return "", false
		}
		sb.WriteString(k.Text)
	}
	return sb.String(), true
}

func (e *Editor) insertKey(k Key) {
	if k.Code == Esc {
		e.suggest = nil
		e.stopInsert()
		return
	}
	if e.suggestKey(k) {
		return
	}
	e.insert.keys = append(e.insert.keys, k)
	e.typeKey(k)
	e.suggestAfter(k)
}

// typeKey carries out one key press in Insert mode.
func (e *Editor) typeKey(k Key) {
	v := e.View()
	indent := e.insert.indent
	e.insert.indent = false
	switch k.Code {
	case Char:
		if k.Ctrl {
			e.insertCtrl(v, k.Text)
		} else {
			v.moveTo(v.Insert(v.Cursor, k.Text))
			e.alignBracket(v, k.Text)
		}
	case Paste:
		v.moveTo(v.Insert(v.Cursor, normalizeBreaks(k.Text)))
	case Enter:
		in := e.indentAfter(v, v.Cursor)
		e.insert.indent = indent
		e.dropAutoIndent()
		v.moveTo(v.Insert(v.Cursor, "\n"+in))
		e.insert.indent = in != ""
	case Tab:
		v.moveTo(v.Insert(v.Cursor, v.tab()))
	case Backspace:
		v.eraseTo(v.backspaceFrom(v.Cursor))
	case Delete:
		if next, ok := v.forward(v.Cursor); ok {
			v.Replace(v.Cursor, next, "")
		}
	case Left: // unlike "h", the arrows carry on into the next line
		p, _ := v.backward(v.Cursor)
		v.moveTo(p)
	case Right:
		p, _ := v.forward(v.Cursor)
		v.moveTo(p)
	case PageUp, PageDown:
		e.page(v, k.Code == PageDown, 1)
	case Up, Down, Home, End:
		e.moveBy(command{name: k.String()})
	}
}

func (e *Editor) insertCtrl(v *View, key string) {
	switch key {
	case "h":
		v.eraseTo(v.backspaceFrom(v.Cursor))
	case "w":
		v.eraseTo(v.wordBefore(v.Cursor))
	case "u":
		p := v.Cursor
		if p.Col = len(text.Indent(v.line()[:p.Col])); p == v.Cursor {
			p.Col = 0
		}
		v.eraseTo(p)
	}
}

// dropAutoIndent removes indentation that was added automatically and then
// left with nothing after it.
func (e *Editor) dropAutoIndent() {
	v := e.View()
	if e.insert.indent && text.Blank(v.line()) {
		start := buffer.Pos{Line: v.Cursor.Line}
		v.Replace(start, v.lineEnd(start.Line), "")
		v.moveTo(start)
	}
	e.insert.indent = false
}

// tab returns what the Tab key inserts at the cursor.
func (v *View) tab() string {
	if !v.ExpandTab {
		return "\t"
	}
	col := text.Column(v.line(), v.Cursor.Col, v.TabWidth)
	return strings.Repeat(" ", v.ShiftWidth-col%v.ShiftWidth)
}

// backspaceFrom returns where Backspace at p deletes back to: a whole step of
// indentation when it is made of spaces, otherwise one character.
func (v *View) backspaceFrom(p buffer.Pos) buffer.Pos {
	before := v.Line(p.Line)[:p.Col]
	if v.ExpandTab && p.Col > 0 && strings.Trim(before, " ") == "" {
		return buffer.Pos{Line: p.Line, Col: (p.Col - 1) / v.ShiftWidth * v.ShiftWidth}
	}
	p, _ = v.backward(p)
	return p
}

// wordBefore returns where Ctrl-W at p deletes back to, which is never beyond
// the line break before the current line.
func (v *View) wordBefore(p buffer.Pos) buffer.Pos {
	if p.Col == 0 {
		p, _ = v.backward(p)
		return p
	}
	if q := v.prevWord(p, false); q.Line == p.Line {
		return q
	}
	return buffer.Pos{Line: p.Line}
}

func (v *View) eraseTo(p buffer.Pos) {
	v.Replace(p, v.Cursor, "")
	v.moveTo(p)
}
