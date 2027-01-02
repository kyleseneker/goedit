package editor

import (
	"maps"
	"strings"

	"github.com/kyleseneker/goedit/internal/buffer"
	"github.com/kyleseneker/goedit/internal/text"
)

// action is a command that isn't a motion or an operator.
type action struct {
	run    func(e *Editor, v *View, c command)
	visual func(e *Editor, v *View, c command) // nil if it needs Normal mode
}

var actions map[string]action

func init() {
	// both is for commands that work alike in Normal and Visual mode.
	both := func(f func(*Editor, *View, command)) action { return action{f, f} }
	// as is for shorthands: "x" is "dl", or "d" on a selection. widen, if there
	// is one, first makes the selection cover more.
	as := func(op, name, visualOp string, widen func(*Editor, *View)) action {
		return action{
			run: func(e *Editor, _ *View, c command) {
				c.op, c.name = op, name
				e.operate(c)
			},
			visual: func(e *Editor, v *View, c command) {
				if widen != nil {
					widen(e, v)
				}
				c.op, c.name = visualOp, ""
				e.operate(c)
			},
		}
	}
	toLines := func(e *Editor, _ *View) { e.mode = VisualLine }
	// Commands that take whole lines treat a block more finely.
	toLineEnds := func(e *Editor, v *View) {
		if e.mode == VisualBlock {
			v.want = endOfLine
		} else {
			e.mode = VisualLine
		}
	}
	unlessBlock := func(e *Editor, _ *View) {
		if e.mode != VisualBlock {
			e.mode = VisualLine
		}
	}

	// onLine scrolls to the cursor's line, or with a count, to that one.
	onLine := func(scroll func(v *View)) action {
		return both(func(_ *Editor, v *View, c command) {
			if n := min(c.count, v.Len()) - 1; n >= 0 && n != v.Cursor.Line {
				v.addJump()
				v.Cursor = v.Clamp(v.inLine(n))
			}
			scroll(v)
		})
	}
	toTop := onLine(func(v *View) { v.setTop(spot{line: v.Cursor.Line}) })
	toMiddle := onLine(func(v *View) { v.cursorAtRow(v.height / 2) })
	toBottom := onLine(func(v *View) { v.cursorAtRow(v.height - 1) })
	// thenToText also moves to the first character that isn't a space.
	thenToText := func(a action) action {
		return both(func(e *Editor, v *View, c command) {
			a.run(e, v, c)
			v.moveTo(v.firstNonBlank(v.Cursor.Line))
		})
	}

	// onSelection runs an operator on the selection.
	onSelection := func(op string) func(*Editor, *View, command) { return as("", "", op, nil).visual }

	actions = map[string]action{
		"i": {run: func(e *Editor, _ *View, c command) { e.startInsert(c.times(), nil) }},
		"a": {run: func(e *Editor, v *View, c command) {
			v.Cursor.Col = text.Next(v.line(), v.Cursor.Col)
			e.startInsert(c.times(), nil)
		}},
		"I": {run: func(e *Editor, v *View, c command) {
			v.Cursor.Col = len(text.Indent(v.line()))
			e.startInsert(c.times(), nil)
		}, visual: insertAtBlock},
		"A": {run: func(e *Editor, v *View, c command) {
			v.Cursor.Col = len(v.line())
			e.startInsert(c.times(), nil)
		}, visual: appendToBlock},
		"R": {run: func(e *Editor, _ *View, c command) {
			e.startInsert(c.times(), nil)
			e.insert.over = true
		}, visual: as("c", wholeLines, "c", toLines).visual},
		"o": {run: openLine, visual: otherEnd},
		"O": {run: openLine, visual: otherCorner},

		"x":     as("d", "l", "d", nil),
		"<Del>": as("d", "l", "d", nil),
		"X":     as("d", "h", "d", toLines),
		"D":     as("d", "$", "d", toLineEnds),
		"C":     as("c", "$", "c", toLineEnds),
		"s":     as("c", "l", "c", nil),
		"S":     as("c", wholeLines, "c", toLines),
		"Y":     as("y", wholeLines, "y", unlessBlock),
		"u":     {run: undo, visual: onSelection("gu")},
		"U":     {visual: onSelection("gU")},
		"~":     {run: toggleCase, visual: onSelection("g~")},
		"<C-r>": {run: redo},

		"p":  {run: put, visual: putOver},
		"P":  {run: put, visual: putOver},
		"gp": {run: put, visual: putOver},
		"gP": {run: put, visual: putOver},
		"]p": {run: put},
		"[p": {run: put},
		"]P": {run: put},
		"[P": {run: put},
		"r":  {run: replaceChars, visual: replaceSelected},
		"J":  both(joinLines),
		"gJ": both(joinLines),
		".":  {run: repeatLast},

		"v":     both(func(e *Editor, _ *View, _ command) { e.toggleVisual(Visual) }),
		"V":     both(func(e *Editor, _ *View, _ command) { e.toggleVisual(VisualLine) }),
		"<C-v>": both(func(e *Editor, _ *View, _ command) { e.toggleVisual(VisualBlock) }),
		"<C-q>": both(func(e *Editor, _ *View, _ command) { e.toggleVisual(VisualBlock) }), // for terminals that paste with Ctrl-V
		"gv":    {run: reselect},
		"gi":    {run: insertAgain},
		"g;":    toChange(-1, "There's no older change to go to"),
		"g,":    toChange(1, "There's no newer change to go to"),
		"gn":    both(selectMatch),
		"gN":    both(selectMatch),
		"&":     {run: substituteAgain},
		"g&":    {run: substituteAgain},

		":": both(func(e *Editor, _ *View, c command) { e.askCommand(c) }),
		"m": both(setMark),
		"q": {run: startMacro},
		"@": {run: runMacro},

		"<C-e>":      both(func(e *Editor, v *View, c command) { e.scrollRows(v, c.times()) }),
		"<C-y>":      both(func(e *Editor, v *View, c command) { e.scrollRows(v, -c.times()) }),
		"<C-d>":      both(func(e *Editor, v *View, c command) { e.halfPage(v, 1) }),
		"<C-u>":      both(func(e *Editor, v *View, c command) { e.halfPage(v, -1) }),
		"<C-f>":      both(func(e *Editor, v *View, c command) { e.page(v, true, c.times()) }),
		"<C-b>":      both(func(e *Editor, v *View, c command) { e.page(v, false, c.times()) }),
		"<PageDown>": both(func(e *Editor, v *View, c command) { e.page(v, true, c.times()) }),
		"<PageUp>":   both(func(e *Editor, v *View, c command) { e.page(v, false, c.times()) }),
		"zt":         toTop,
		"zz":         toMiddle,
		"zb":         toBottom,
		"z<Enter>":   thenToText(toTop),
		"z.":         thenToText(toMiddle),
		"z-":         thenToText(toBottom),
		"z+": both(func(e *Editor, v *View, c command) {
			if c.count == 0 {
				e.arrange()
				v.moveTo(buffer.Pos{Line: v.below()})
			}
			thenToText(toTop).run(e, v, c)
		}),
		"z^": both(func(e *Editor, v *View, c command) {
			by := -1
			if c.count > 0 {
				toBottom.run(e, v, c)
				by = 0 // the line at the top now is to be at the bottom
			}
			e.arrange()
			v.moveTo(buffer.Pos{Line: max(0, v.top().line+by)})
			thenToText(toBottom).run(e, v, command{})
		}),
		"zl": sideways(func(v *View, n int) int { return v.Left + n }),
		"zh": sideways(func(v *View, n int) int { return v.Left - n }),
		"zL": sideways(func(v *View, n int) int { return v.Left + n*max(1, v.width/2) }),
		"zH": sideways(func(v *View, n int) int { return v.Left - n*max(1, v.width/2) }),
		"zs": sideways(func(v *View, _ int) int { start, _ := v.columns(v.Cursor); return start }),
		"ze": sideways(func(v *View, _ int) int { _, end := v.columns(v.Cursor); return end - v.width }),

		"<C-o>": {run: func(e *Editor, v *View, c command) { e.jumpBy(v, -c.times()) }},
		"<Tab>": {run: func(e *Editor, v *View, c command) { e.jumpBy(v, c.times()) }}, // Ctrl-I
		"<C-t>": {run: goBack},
		"]q":    {run: nextResult(1)},
		"[q":    {run: nextResult(-1)},
		"<C-^>": {run: switchBack},
		"<C-6>": {run: switchBack}, // the same key without Shift
		"gf":    both(goToFile),
		"gF":    both(goToFile),
		"<C-l>": both(func(e *Editor, _ *View, _ command) {
			if e.Redraw != nil {
				e.Redraw()
			}
		}),
		"<C-g>":  {run: func(e *Editor, v *View, _ command) { e.info(v.describe()) }},
		"g<C-g>": both(countWords),
		"ga":     character(inUnicode),
		"g8":     character(inBytes),
		"<C-p>":  {run: func(e *Editor, _ *View, _ command) { e.pickFile(root()) }},
		"ZZ":     {run: func(e *Editor, _ *View, _ command) { e.execute("x") }},
		"ZQ":     {run: func(e *Editor, _ *View, _ command) { e.execute("q!") }},
	}
	actions["z<Right>"], actions["z<Left>"] = actions["zl"], actions["zh"]
	maps.Copy(actions, windowActions())
	maps.Copy(actions, menuActions())
	maps.Copy(actions, codeActions())
	maps.Copy(actions, gitActions())
	maps.Copy(actions, numberActions())
}

// sideways makes a command that scrolls so that some column is at the left edge. The
// cursor comes along only if it has to.
func sideways(left func(v *View, count int) int) action {
	do := func(e *Editor, v *View, c command) {
		if e.arrange(); v.wrap {
			e.fail("There's nothing to the side, as long lines wrap; :set nowrap changes that")
			return
		}
		v.Left = max(0, left(v, c.times()))
		row := v.shownRow()
		if p := v.Cursor; p.Col < row.Start {
			v.moveTo(buffer.Pos{Line: p.Line, Col: row.Start})
		} else if last := v.lastIn(row); p.Col > last {
			v.moveTo(buffer.Pos{Line: p.Line, Col: last})
		}
	}
	return action{do, do}
}

// commandKey handles a key in Normal and Visual mode.
func (e *Editor) commandKey(k Key) {
	switch {
	case k.Code == Esc:
		if len(e.pending) == 0 && e.selecting() {
			e.stopVisual()
		}
		e.pending = nil
		return
	case k.Code == Paste:
		e.pending = nil
		e.paste(k.Text)
		return
	case e.recording != "" && len(e.pending) == 0 && k.String() == "q":
		e.stopMacro()
		return
	}
	e.pending = append(e.pending, k)
	c, st := parse(e.pending, e.selecting())
	if st == incomplete {
		return
	}
	e.pending = nil
	if st == invalid {
		e.fail("")
		return
	}
	e.run(c)
}

func (e *Editor) run(c command) {
	v := e.View()
	switch {
	case c.name == "/" || c.name == "?":
		e.askSearch(c)
		return
	case c.op != "":
		e.operate(c)
		return
	case e.selecting() && (c.name == "i" || c.name == "a"):
		e.selectObject(v, c)
		return
	}
	if _, ok := motions[c.name]; ok {
		if !e.goToMark(v, c) {
			e.moveBy(c)
		}
		return
	}
	do := actions[c.name].run
	if e.selecting() {
		do = actions[c.name].visual
	}
	if do == nil {
		e.fail("")
		return
	}
	do(e, v, c)
}

// moveBy moves the cursor by a motion.
func (e *Editor) moveBy(c command) {
	v := e.View()
	c, ok := e.resolveMotion(c)
	if !ok {
		e.fail("")
		return
	}
	m, was := motions[c.name], v.Cursor
	p, ok := m.move(e, v, c)
	if !ok {
		e.fail("")
		return
	}
	if m.jump {
		v.Cursor = was
		v.addJump()
	}
	toEnd := c.name == "$" || c.name == "<End>"
	if m.keep {
		v.Cursor = v.Clamp(p)
	} else {
		v.moveTo(p)
	}
	if toEnd {
		v.want = endOfLine
	}
	// Only Insert mode, and "$" in Visual mode, may go past the last character.
	v.clampCursor(e.mode == Insert || e.selecting() && v.want == endOfLine)
	if m.lazy && v.Cursor == was {
		e.fail("")
	}
}

func openLine(e *Editor, v *View, c command) {
	open := func() {
		n := v.Cursor.Line
		in := e.indentBefore(v, n)
		if c.name == "o" {
			in = e.indentAfter(v, v.lineEnd(n))
			n++
		}
		v.InsertLines(n, in)
		v.moveTo(buffer.Pos{Line: n, Col: len(in)})
		e.insert.indent = in != ""
	}
	v.Begin(v.Cursor)
	e.startInsert(c.times(), open)
	open()
	v.Commit()
}

func undo(e *Editor, v *View, c command) {
	e.timeTravel(v, c, v.Undo, "Already at the oldest change")
	e.mentionWide(v.File)
}

func redo(e *Editor, v *View, c command) { e.timeTravel(v, c, v.Redo, "Already at the newest change") }

func (e *Editor) timeTravel(v *View, c command, step func() (buffer.Pos, bool), none string) {
	e.unrepeatable = true
	for range c.times() {
		p, ok := step()
		if !ok {
			e.fail(none)
			return
		}
		v.moveTo(p)
	}
}

func toggleCase(_ *Editor, v *View, c command) {
	p, _ := charRight(nil, v, c)
	v.Replace(v.Cursor, p, swapCase(v.Slice(v.Cursor, p)))
	v.moveTo(p)
}

// otherEnd moves the cursor to the other end of the selection.
func otherEnd(_ *Editor, v *View, _ command) {
	other := v.anchor
	v.anchor = v.Cursor
	v.moveTo(other)
}

// maxPut limits how much text a count can make "p" insert at once.
const maxPut = 256 << 20

const tooMuch = "That would insert too much text"

// put is "p" and its relatives. Those with a "g" leave the cursor after the text,
// and those with a bracket indent lines like the one the cursor is in.
func put(e *Editor, v *View, c command) {
	after := c.name == "p" || c.name == "gp" || c.name == "]p"
	beyond, fit := c.name[0] == 'g', c.name[0] == ']' || c.name[0] == '['
	r, ok := e.recall(c.reg)
	if !ok {
		return
	}
	if len(r.Text) > maxPut/c.times() {
		e.fail(tooMuch)
		return
	}
	v.Begin(v.Cursor)
	defer v.Commit()
	if r.Lines {
		n := v.Cursor.Line
		if fit {
			r.Text = v.indentLike(v.line(), r.Text)
		}
		if after {
			n++
		}
		put := strings.Repeat(r.Text+"\n", c.times())
		v.InsertLines(n, strings.TrimSuffix(put, "\n"))
		if v.moveTo(v.firstNonBlank(n)); beyond {
			v.moveTo(buffer.Pos{Line: min(n+strings.Count(put, "\n"), v.Len()-1)})
		}
		return
	}
	at := v.Cursor
	if after {
		at.Col = text.Next(v.line(), at.Col)
	}
	if r.Block {
		col, _ := v.columns(at)
		e.putBlock(v, at.Line, col, r.Text, c.times(), beyond)
		return
	}
	end := v.Insert(at, strings.Repeat(r.Text, c.times()))
	v.afterPut(at, end, beyond)
}

// afterPut moves the cursor to the last character of text that has been put in, to
// the first one if it is more than a line, or beyond all of it.
func (v *View) afterPut(from, end buffer.Pos, beyond bool) {
	switch {
	case beyond:
		from = end
	case end.Line == from.Line && end != from:
		from.Col = text.Prev(v.Line(from.Line), end.Col)
	}
	v.moveTo(from)
}

// indentLike moves lines as far in or out as it takes for the first to be indented
// like another one.
func (v *View) indentLike(line, s string) string {
	width := func(line string) int { return text.Column(line, len(text.Indent(line)), v.TabWidth) }
	lines := strings.Split(s, "\n")
	by := width(line) - width(lines[0])
	for i, line := range lines {
		if in := text.Indent(line); len(in) < len(line) {
			lines[i] = v.indentOf(width(line)+by) + line[len(in):]
		}
	}
	return strings.Join(lines, "\n")
}

// putOver replaces the selection with a register, which then receives the text that
// was replaced. Only "P" leaves it as it is, to put the same again.
func putOver(e *Editor, v *View, c command) {
	beyond := c.name[0] == 'g'
	r, ok := e.recall(c.reg)
	if !ok {
		return
	}
	swap := func(old Register) {
		if c.name != "P" {
			e.registers[unnamed] = old
		}
	}
	if e.mode == VisualBlock {
		b := e.selectedBlock()
		e.stopVisual()
		old := b.contents(v)
		e.putOverBlock(v, b, r.Text, c.times(), beyond)
		swap(old)
		return
	}
	s := e.selected()
	e.stopVisual()
	old := v.contents(s)
	v.Begin(s.from)
	defer v.Commit()
	from, to, put := s.from, s.to, strings.Repeat(r.Text, c.times())
	switch {
	case s.lines:
		from, to = buffer.Pos{Line: s.from.Line}, v.lineEnd(s.to.Line)
	case r.Lines:
		put = "\n" + put + "\n"
	case r.Block:
		col, _ := v.columns(from)
		v.Replace(from, to, "")
		e.putBlock(v, from.Line, col, r.Text, c.times(), beyond)
		swap(old)
		return
	}
	end := v.Replace(from, to, put)
	switch {
	case beyond && s.lines:
		v.moveTo(buffer.Pos{Line: min(end.Line+1, v.Len()-1)})
	case s.lines:
		v.moveTo(from)
	case r.Lines && !beyond:
		v.moveTo(v.firstNonBlank(from.Line + 1))
	default:
		v.afterPut(from, end, beyond)
	}
	swap(old)
}

func replaceChars(e *Editor, v *View, c command) {
	p := v.Cursor
	for range c.times() {
		if p.Col >= len(v.line()) {
			e.fail("") // fewer characters left than asked for
			return
		}
		p.Col = text.Next(v.line(), p.Col)
	}
	if c.arg == "\n" {
		v.moveTo(v.Replace(v.Cursor, p, "\n"+text.Indent(v.line())))
		return
	}
	end := v.Replace(v.Cursor, p, strings.Repeat(c.arg, c.times()))
	v.moveTo(buffer.Pos{Line: end.Line, Col: text.Prev(v.Line(end.Line), end.Col)})
}

func replaceSelected(e *Editor, v *View, c command) {
	fill := func(old string) string {
		var sb strings.Builder
		for i := 0; i < len(old); i = text.Next(old, i) {
			if old[i] == '\n' {
				sb.WriteByte('\n')
			} else {
				sb.WriteString(c.arg)
			}
		}
		return sb.String()
	}
	if e.mode == VisualBlock {
		b := e.selectedBlock()
		e.stopVisual()
		from, _ := b.in(v, b.top)
		v.Begin(from)
		defer v.Commit()
		b.edit(v, fill)
		return
	}
	s := e.selected()
	e.stopVisual()
	v.Begin(s.from)
	defer v.Commit()
	mapSpan(v, s, fill)
}

func joinLines(e *Editor, v *View, c command) {
	first, n := v.Cursor.Line, max(1, c.count-1)
	if e.selecting() {
		from, to := buffer.Order(v.anchor, v.Cursor)
		e.stopVisual()
		first, n = from.Line, max(1, to.Line-from.Line)
	}
	if first+1 >= v.Len() {
		e.fail("")
		return
	}
	v.join(first, min(first+n, v.Len()-1), c.name == "J")
}

// join makes one line of several. Unless they are to stay as they are, there is
// a space between them in place of their indentation.
func (v *View) join(first, last int, spaced bool) {
	var joined strings.Builder
	end, at := v.lineEnd(first), 0
	before := v.Line(first) // what the next line goes after, or the last part of it
	for i := first + 1; i <= last; i++ {
		line := v.Line(i)
		if spaced {
			line = line[len(text.Indent(line)):]
			if before != "" && line != "" && line[0] != ')' && !strings.HasSuffix(before, " ") && !strings.HasSuffix(before, "\t") {
				line = " " + line
			}
		}
		at = joined.Len()
		joined.WriteString(line)
		if line != "" {
			before = line
		}
	}
	v.Begin(v.Cursor)
	defer v.Commit()
	v.Replace(end, v.lineEnd(last), joined.String())
	v.moveTo(buffer.Pos{Line: first, Col: end.Col + at})
}

// repeatLast replays the keys of the last change. A count replaces the one
// used originally.
func repeatLast(e *Editor, v *View, c command) {
	e.unrepeatable = true
	if e.lastChange == nil {
		e.fail("Nothing to repeat yet")
		return
	}
	if e.repeatsLast { // it was typed where it does nothing, such as while selecting
		e.fail("")
		return
	}
	e.repeatsLast = true
	defer func() { e.repeatsLast = false }()
	keys := e.lastChange
	if c.count > 0 {
		keys = withCount(keys, c.count)
	}
	v.Begin(v.Cursor)
	defer v.Commit()
	was := e.replaying
	e.replaying = true
	e.asOne(func() { e.feed(keys) })
	e.replaying = was
}

func withCount(keys []Key, n int) []Key {
	i := 0
	for i+1 < len(keys) && keys[i].String() == `"` {
		i += 2 // a register name comes first
	}
	out := clone(keys[:i])
	for i < len(keys) && keys[i].isDigit() {
		i++
	}
	for _, d := range itoa(n) {
		out = append(out, Key{Text: string(d)})
	}
	return append(out, keys[i:]...)
}

func (e *Editor) toggleVisual(m Mode) {
	if e.mode == m {
		e.stopVisual()
		return
	}
	e.startVisual(m)
}

func reselect(e *Editor, v *View, _ command) {
	if v.last.mode == Normal {
		e.fail("Nothing has been selected yet")
		return
	}
	e.mode = v.last.mode
	v.anchor = v.Clamp(v.last.anchor)
	v.moveTo(v.last.cursor)
	if v.last.want == endOfLine {
		v.want = endOfLine
	}
}

// selectObject extends the selection to a text object.
func (e *Editor) selectObject(v *View, c command) {
	s, ok := v.textObject(c.name == "a", c.arg, c.times())
	if v.anchor != v.Cursor && strings.Contains("()b[]{}B<>t", c.arg) { // these go further out each time
		selected := e.selected()
		for level := c.times() + 1; ok && !v.wider(s, selected); level++ {
			s, ok = v.textObject(c.name == "a", c.arg, level)
		}
	}
	if !ok || s.empty() {
		e.fail("")
		return
	}
	v.anchor = s.from
	e.mode = Visual
	if s.lines {
		e.mode = VisualLine
		v.moveTo(s.to)
		return
	}
	last, _ := v.backward(s.to)
	v.moveTo(last)
}

// jumpBy moves through the positions that long moves started from.
func (e *Editor) jumpBy(v *View, n int) {
	if n < 0 && v.at == len(v.jumps) {
		v.addJump() // so that there is a way back here
		v.at--
	}
	to := v.at + n
	if to < 0 || to >= len(v.jumps) {
		e.fail("")
		return
	}
	v.at = to
	e.showFile(v.jumps[to].file)
	e.View().moveTo(e.View().jumps[to].Pos)
}

// paste inserts text pasted into the terminal while not in Insert mode.
func (e *Editor) paste(s string) {
	v := e.View()
	if e.mode == VisualBlock {
		b := e.selectedBlock()
		e.stopVisual()
		old := b.contents(v)
		e.putOverBlock(v, b, strings.TrimSuffix(normalizeBreaks(s), "\n"), 1, false)
		e.registers[unnamed] = old
		return
	}
	if e.selecting() {
		s := e.selected()
		e.stopVisual()
		v.Begin(s.from)
		defer v.Commit()
		e.registers[unnamed] = v.contents(s)
		if s.lines {
			s.from.Col, s.to = 0, v.lineEnd(s.to.Line)
		}
		v.Replace(s.from, s.to, "")
		v.Cursor = s.from
	}
	v.moveTo(v.Insert(v.Cursor, normalizeBreaks(s)))
}
