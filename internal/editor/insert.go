package editor

import (
	"strconv"
	"strings"

	"github.com/kyleseneker/goedit/internal/buffer"
	"github.com/kyleseneker/goedit/internal/text"
)

// insertion is one stay in Insert mode.
type insertion struct {
	count  int    // how many times to insert the text, as in "3ix<Esc>"
	again  func() // prepares each repeat after the first; may be nil
	keys   []Key
	from   buffer.Pos // where that began, or went on after the cursor moved
	since  int        // how many keys there were then
	indent bool       // the line so far is only automatic indentation
	awaits string     // Ctrl-R or Ctrl-V, and what has been typed after that

	over    bool      // typing replaces what is there
	covered []covered // what it has replaced, up to the cursor

	// For typing on every line of a block: where it goes, and enough about the
	// first line to tell afterwards what was typed there.
	across        []place
	before, after string
	lines         int
}

// covered is something typed over other text, which Backspace brings back.
type covered struct {
	from, to buffer.Pos // where it was typed
	was      string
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
	if s, ok := plainText(e.insert.keys); ok && e.insert.again == nil && !e.insert.over && count > 1 {
		v.moveTo(v.Insert(v.Cursor, strings.Repeat(s, count-1)))
		count = 1
	}
	for range count - 1 {
		if e.insert.again != nil {
			e.insert.again()
		}
		e.insert.from = v.Cursor
		for _, k := range e.insert.keys {
			e.typeKey(k)
		}
	}
	if since := e.insert.keys[e.insert.since:]; len(since) > 0 && !e.replaying {
		e.inserted = since
	}
	e.dropAutoIndent()
	v.marks["^"] = v.Cursor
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
	if len(e.insert.keys) == 0 {
		e.insert.from = e.View().Cursor
	}
	if e.insert.awaits != "" {
		if e.takeAwaited(k) {
			e.insert.keys = append(e.insert.keys, k)
			return
		}
		end := Key{Code: Paste} // of nothing, so that no other key can go on with the number
		e.insert.keys = append(e.insert.keys, end)
		e.retype(end, k)
	}
	switch k.String() {
	case "<C-o>":
		e.takeDetour()
		return
	case "<C-j>":
		k = Key{Code: Enter}
	}
	if k.Code == Esc {
		e.suggest = nil
		e.stopInsert()
		return
	}
	if !e.insert.over && e.suggestKey(k) {
		return
	}
	switch k.String() {
	case "<C-a>":
		e.typeAgain()
		return
	case "<C-y>":
		e.typeInstead(e.View().across(-1))
		return
	case "<C-e>":
		e.typeInstead(e.View().across(1))
		return
	}
	e.insert.keys = append(e.insert.keys, k)
	if k.Code >= Up {
		e.insert.since = len(e.insert.keys)
	}
	if e.typeKey(k); !e.insert.over {
		e.suggestAfter(k)
	}
}

// typeAgain is Ctrl-A, which types what was typed the last time in Insert mode.
func (e *Editor) typeAgain() {
	switch n := len(e.inserted); {
	case n == 0:
		e.fail("Nothing typed yet")
	case n > maxRepeat: // each time could double it
		e.fail("That's too much to type again")
	default:
		e.typeInstead(e.inserted...)
	}
}

// across returns a key that types the character above the cursor or below it, if
// there is one.
func (v *View) across(by int) Key {
	n := v.Cursor.Line + by
	if n < 0 || n >= v.Len() {
		return Key{Code: Paste}
	}
	line := v.Line(n)
	i := text.AtColumn(line, text.Column(v.line(), v.Cursor.Col, v.TabWidth), v.TabWidth)
	return Key{Code: Paste, Text: line[i:text.Next(line, i)]}
}

// typeInstead carries out other keys than the one just pressed, which are what a
// count and "." repeat.
func (e *Editor) typeInstead(keys ...Key) {
	e.suggest = nil
	e.retype(keys...)
	e.insert.keys = append(e.insert.keys, keys...)
	for _, k := range keys {
		e.typeKey(k)
	}
}

// retype makes "." press other keys than the one just pressed.
func (e *Editor) retype(keys ...Key) {
	if !e.replaying {
		e.typed = append(e.typed[:len(e.typed)-1], keys...)
	}
}

// typeKey carries out one key press in Insert mode.
func (e *Editor) typeKey(k Key) {
	v := e.View()
	if e.insert.awaits != "" && e.takeAwaited(k) {
		return
	}
	switch s := k.String(); s {
	case "<C-r>", "<C-v>":
		e.insert.awaits = s
		return
	case "<C-q>": // for terminals that paste with Ctrl-V
		e.insert.awaits = "<C-v>"
		return
	}
	indent := e.insert.indent
	e.insert.indent = false
	switch k.Code {
	case Char:
		if k.Ctrl {
			e.insertCtrl(v, k.Text)
			e.insert.indent = indent && (k.Text == "t" || k.Text == "d")
		} else if e.insert.over {
			e.typeOver(v, k.Text)
		} else {
			v.moveTo(v.Insert(v.Cursor, k.Text))
			e.alignBracket(v, k.Text)
		}
	case Paste:
		e.typeText(v, normalizeBreaks(k.Text))
		e.insert.indent = indent && k.Text == ""
	case Enter:
		from := v.Cursor
		in := e.indentAfter(v, v.Cursor)
		e.insert.indent = indent
		e.dropAutoIndent()
		v.moveTo(v.Insert(v.Cursor, "\n"+in))
		e.insert.indent = in != ""
		if e.insert.over {
			e.insert.covered = append(e.insert.covered, covered{from: from, to: v.Cursor})
		}
	case Tab:
		if e.insert.over {
			e.typeOver(v, "\t")
		} else {
			v.moveTo(v.Insert(v.Cursor, v.tab()))
		}
	case Backspace:
		e.eraseTo(v, v.backspaceFrom(v.Cursor))
	case Delete:
		if next, ok := v.forward(v.Cursor); ok {
			v.Replace(v.Cursor, next, "")
		}
	case Left, Right, PageUp, PageDown, Up, Down, Home, End:
		e.insert.covered = nil
		e.moveWhileTyping(v, k)
		if from := e.insert.from; v.Cursor.Before(from) || v.Cursor.Line > from.Line {
			e.insert.from = v.Cursor
		}
	}
}

// typeText puts text at the cursor as it is, without indenting it.
func (e *Editor) typeText(v *View, s string) {
	if e.insert.over {
		e.typeOver(v, s)
	} else {
		v.moveTo(v.Insert(v.Cursor, s))
	}
}

// takeAwaited uses a key for what Ctrl-R or Ctrl-V is waiting for. It reports false
// if the key isn't a part of that, which it then completes.
func (e *Editor) takeAwaited(k Key) bool {
	so := e.insert.awaits
	e.insert.awaits = ""
	if so == "<C-r>" {
		switch k.String() {
		case "<C-r>", "<C-o>", "<C-p>": // in Vim, these put it in as it is, which goedit always does
			e.insert.awaits = so
		default:
			e.typeRegister(k)
		}
		return true
	}
	digits, isCode := strings.CutPrefix(so, "<C-v>u")
	switch {
	case isCode && k.isChar() && strings.Contains("0123456789abcdefABCDEF", k.Text):
		if digits += k.Text; len(digits) < 4 {
			e.insert.awaits = so + k.Text
			return true
		}
		e.typeCode(digits)
	case isCode:
		e.typeCode(digits)
		return false
	case k.isChar() && k.Text == "u":
		e.insert.awaits = so + "u"
	default:
		e.typeLiteral(k)
	}
	return true
}

// typeCode types the character with a number in Unicode. If there is none, it
// was only a "u".
func (e *Editor) typeCode(digits string) {
	s := "u"
	if n, err := strconv.ParseUint(digits, 16, 32); err == nil {
		s = string(rune(n))
	}
	e.typeLiteral(Key{Text: s})
}

// typeLiteral types the character that a key stands for, whatever that does.
func (e *Editor) typeLiteral(k Key) {
	s := map[Code]string{Char: k.Text, Paste: normalizeBreaks(k.Text), Tab: "\t", Esc: "\x1b"}[k.Code]
	if k.Ctrl && len(s) == 1 {
		s = string(rune(s[0] & 0x1f))
	}
	e.insert.indent = false
	e.typeText(e.View(), s)
}

// typeRegister types what is in the register that a key names. Any other key
// does nothing.
func (e *Editor) typeRegister(k Key) {
	if !k.isChar() {
		return
	}
	r, ok := e.recall(k.Text)
	if !ok {
		return
	}
	if r.Lines {
		r.Text += "\n"
	}
	e.insert.indent = false
	e.typeText(e.View(), r.Text)
}

func (e *Editor) moveWhileTyping(v *View, k Key) {
	if k.Ctrl || k.Shift {
		e.moveFurther(v, k)
		return
	}
	switch k.Code {
	case Left: // unlike "h", the arrows carry on into the next line
		p, _ := v.backward(v.Cursor)
		v.moveTo(p)
	case Right:
		p, _ := v.forward(v.Cursor)
		v.moveTo(p)
	case PageUp, PageDown:
		e.page(v, k.Code == PageDown, 1)
	default:
		e.moveBy(command{name: k.String()})
	}
}

// moveFurther is for the arrows and the like with Ctrl or Shift. Either goes by words.
func (e *Editor) moveFurther(v *View, k Key) {
	switch k.Code {
	case Left:
		v.moveTo(v.prevWord(v.Cursor, false))
	case Right:
		v.moveTo(v.nextWord(v.Cursor, false))
	case Up, Down:
		e.page(v, k.Code == Down, 1)
	case Home:
		v.moveTo(buffer.Pos{})
	case End:
		v.moveTo(v.End())
	}
}

// typeOver replaces a character for every one in s. At the end of a line, there
// are none left to replace.
func (e *Editor) typeOver(v *View, s string) {
	for i := 0; i < len(s); {
		next := text.Next(s, i)
		from, to := v.Cursor, v.Cursor
		if s[i] != '\n' {
			to.Col = text.Next(v.line(), to.Col)
		}
		was := v.Slice(from, to)
		v.moveTo(v.Replace(from, to, s[i:next]))
		e.insert.covered = append(e.insert.covered, covered{from, v.Cursor, was})
		i = next
	}
}

func (e *Editor) insertCtrl(v *View, key string) {
	switch key {
	case "h":
		e.eraseTo(v, v.backspaceFrom(v.Cursor))
	case "w":
		e.eraseTo(v, e.stopOnce(v, v.wordBefore(v.Cursor)))
	case "u":
		p := v.Cursor
		if p.Col = len(text.Indent(v.line()[:p.Col])); p == v.Cursor {
			if p.Col = 0; p == v.Cursor {
				p, _ = v.backward(p)
			}
		}
		e.eraseTo(v, e.stopOnce(v, p))
	case "t":
		e.shiftWhileTyping(v, 1)
	case "d":
		e.shiftWhileTyping(v, -1)
	}
}

// shiftWhileTyping moves the line to the next step of indentation, or back to
// the last one.
func (e *Editor) shiftWhileTyping(v *View, by int) {
	line, p := v.line(), v.Cursor
	in := len(text.Indent(line))
	width := text.Column(line, in, v.TabWidth)
	if by < 0 {
		width += v.ShiftWidth - 1 // so that part of a step goes first
	}
	indent := v.indentOf((width/v.ShiftWidth + by) * v.ShiftWidth)
	v.Replace(buffer.Pos{Line: p.Line}, buffer.Pos{Line: p.Line, Col: in}, indent)
	p.Col = max(p.Col-in, 0) + len(indent)
	v.moveTo(p)
	if from := &e.insert.from; from.Line == p.Line {
		from.Col = max(from.Col-in, 0) + len(indent)
	}
	e.insert.covered = nil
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

// stopOnce returns where to delete back to instead of p, if what was typed began in
// between. From there, the same key goes further.
func (e *Editor) stopOnce(v *View, p buffer.Pos) buffer.Pos {
	if from := e.insert.from; p.Before(from) && from.Before(v.Cursor) {
		return from
	}
	return p
}

// eraseTo deletes from the cursor back to p. While typing over text, it brings
// back what was there instead, and only moves through what was there already.
func (e *Editor) eraseTo(v *View, p buffer.Pos) {
	if p.Before(e.insert.from) {
		e.insert.from = p
	}
	if !e.insert.over {
		v.Replace(p, v.Cursor, "")
		v.moveTo(p)
		return
	}
	for p.Before(v.Cursor) {
		n := len(e.insert.covered) - 1
		if n < 0 {
			v.moveTo(p)
			return
		}
		last := e.insert.covered[n]
		v.Replace(last.from, last.to, last.was)
		v.moveTo(last.from)
		e.insert.covered = e.insert.covered[:n]
	}
}
