package editor

import (
	"maps"
	"strings"
	"unicode"
	"unicode/utf8"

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
	// as is for shorthands: "x" is "dl", or "d" on a selection.
	as := func(op, name, visualOp string, lines bool) action {
		return action{
			run: func(e *Editor, _ *View, c command) {
				c.op, c.name = op, name
				e.operate(c)
			},
			visual: func(e *Editor, _ *View, c command) {
				if lines {
					e.mode = VisualLine
				}
				c.op, c.name = visualOp, ""
				e.operate(c)
			},
		}
	}

	// onSelection runs an operator on the selection.
	onSelection := func(op string) func(*Editor, *View, command) { return as("", "", op, false).visual }

	actions = map[string]action{
		"i": {run: func(e *Editor, _ *View, c command) { e.startInsert(c.times(), nil) }},
		"a": {run: func(e *Editor, v *View, c command) {
			v.Cursor.Col = text.Next(v.line(), v.Cursor.Col)
			e.startInsert(c.times(), nil)
		}},
		"I": {run: func(e *Editor, v *View, c command) {
			v.Cursor.Col = len(text.Indent(v.line()))
			e.startInsert(c.times(), nil)
		}},
		"A": {run: func(e *Editor, v *View, c command) {
			v.Cursor.Col = len(v.line())
			e.startInsert(c.times(), nil)
		}},
		"o": {run: openLine, visual: func(_ *Editor, v *View, _ command) {
			other := v.anchor
			v.anchor = v.Cursor
			v.moveTo(other)
		}},
		"O": {run: openLine},

		"x":     as("d", "l", "d", false),
		"<Del>": as("d", "l", "d", false),
		"X":     as("d", "h", "d", true),
		"D":     as("d", "$", "d", true),
		"C":     as("c", "$", "c", true),
		"s":     as("c", "l", "c", false),
		"S":     as("c", wholeLines, "c", true),
		"Y":     as("y", wholeLines, "y", true),
		"u":     {run: undo, visual: onSelection("gu")},
		"U":     {visual: onSelection("gU")},
		"~":     {run: toggleCase, visual: onSelection("g~")},
		"<C-r>": {run: redo},

		"p":  {run: put, visual: putOver},
		"P":  {run: put, visual: putOver},
		"r":  {run: replaceChars, visual: replaceSelected},
		"J":  both(joinLines),
		"gJ": both(joinLines),
		".":  {run: repeatLast},

		"v":  both(func(e *Editor, _ *View, _ command) { e.toggleVisual(Visual) }),
		"V":  both(func(e *Editor, _ *View, _ command) { e.toggleVisual(VisualLine) }),
		"gv": {run: reselect},

		":": both(func(e *Editor, _ *View, c command) { e.askCommand(c) }),
		"m": both(setMark),
		"q": {run: startMacro},
		"@": {run: runMacro},

		"<C-e>":      both(func(_ *Editor, v *View, c command) { scrollLines(v, c.times()) }),
		"<C-y>":      both(func(_ *Editor, v *View, c command) { scrollLines(v, -c.times()) }),
		"<C-d>":      both(func(e *Editor, v *View, c command) { e.halfPage(v, 1) }),
		"<C-u>":      both(func(e *Editor, v *View, c command) { e.halfPage(v, -1) }),
		"<C-f>":      both(func(e *Editor, v *View, c command) { e.page(v, true, c.times()) }),
		"<C-b>":      both(func(e *Editor, v *View, c command) { e.page(v, false, c.times()) }),
		"<PageDown>": both(func(e *Editor, v *View, c command) { e.page(v, true, c.times()) }),
		"<PageUp>":   both(func(e *Editor, v *View, c command) { e.page(v, false, c.times()) }),
		"zt":         both(func(_ *Editor, v *View, _ command) { v.Top = v.Cursor.Line }),
		"zz":         both(func(_ *Editor, v *View, _ command) { v.Top = max(0, v.Cursor.Line-v.height/2) }),
		"zb":         both(func(_ *Editor, v *View, _ command) { v.Top = max(0, v.Cursor.Line-v.height+1) }),

		"<C-o>": {run: func(e *Editor, v *View, c command) { e.jumpBy(v, -c.times()) }},
		"<Tab>": {run: func(e *Editor, v *View, c command) { e.jumpBy(v, c.times()) }}, // Ctrl-I
		"<C-g>": {run: func(e *Editor, v *View, _ command) { e.info(v.describe()) }},
		"ZZ":    {run: func(e *Editor, _ *View, _ command) { e.execute("x") }},
		"ZQ":    {run: func(e *Editor, _ *View, _ command) { e.execute("q!") }},
	}
	maps.Copy(actions, windowActions())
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
		e.moveBy(c)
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
	c, ok := e.resolveFind(c)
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
		in, n := text.Indent(v.line()), v.Cursor.Line
		if c.name == "o" {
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

func undo(e *Editor, v *View, c command) { e.timeTravel(v, c, v.Undo, "Already at the oldest change") }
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

// maxPut limits how much text a count can make "p" insert at once.
const maxPut = 256 << 20

func put(e *Editor, v *View, c command) {
	r, ok := e.recall(c.reg)
	if !ok {
		return
	}
	if len(r.Text) > maxPut/c.times() {
		e.fail("That would insert too much text")
		return
	}
	v.Begin(v.Cursor)
	defer v.Commit()
	if r.Lines {
		n := v.Cursor.Line
		if c.name == "p" {
			n++
		}
		v.InsertLines(n, strings.TrimSuffix(strings.Repeat(r.Text+"\n", c.times()), "\n"))
		v.moveTo(v.firstNonBlank(n))
		return
	}
	at := v.Cursor
	if c.name == "p" {
		at.Col = text.Next(v.line(), at.Col)
	}
	end := v.Insert(at, strings.Repeat(r.Text, c.times()))
	if end.Line == at.Line && end.Col > 0 {
		at.Col = text.Prev(v.Line(at.Line), end.Col) // end on the last character
	}
	v.moveTo(at)
}

// putOver replaces the selection with a register, which then receives the
// text that was replaced.
func putOver(e *Editor, v *View, c command) {
	r, ok := e.recall(c.reg)
	if !ok {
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
	}
	v.Replace(from, to, put)
	v.moveTo(from)
	e.registers[unnamed] = old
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
	s := e.selected()
	e.stopVisual()
	v.Begin(s.from)
	defer v.Commit()
	mapSpan(v, s, func(old string) string {
		var sb strings.Builder
		for i := 0; i < len(old); i = text.Next(old, i) {
			if old[i] == '\n' {
				sb.WriteByte('\n')
			} else {
				sb.WriteString(c.arg)
			}
		}
		return sb.String()
	})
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
	v.Begin(v.Cursor)
	defer v.Commit()
	for range min(n, v.Len()-1-first) {
		line, next := v.Line(first), v.Line(first+1)
		skip, sep := 0, ""
		if c.name == "J" {
			skip = len(text.Indent(next))
			rest := next[skip:]
			if line != "" && rest != "" && rest[0] != ')' && !strings.HasSuffix(line, " ") && !strings.HasSuffix(line, "\t") {
				sep = " "
			}
		}
		at := v.lineEnd(first)
		v.Replace(at, buffer.Pos{Line: first + 1, Col: skip}, sep)
		v.moveTo(at)
	}
}

// repeatLast replays the keys of the last change. A count replaces the one
// used originally.
func repeatLast(e *Editor, v *View, c command) {
	e.unrepeatable = true
	if e.lastChange == nil {
		e.fail("Nothing to repeat yet")
		return
	}
	keys := e.lastChange
	if c.count > 0 {
		keys = withCount(keys, c.count)
	}
	v.Begin(v.Cursor)
	defer v.Commit()
	was := e.replaying
	e.replaying = true
	e.feed(keys)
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
}

// selectObject extends the selection to a text object.
func (e *Editor) selectObject(v *View, c command) {
	s, ok := v.textObject(c.name == "a", c.arg, c.times())
	if !ok || !s.lines && s.from == s.to {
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

func setMark(e *Editor, v *View, c command) {
	if r, _ := utf8.DecodeRuneInString(c.arg); !unicode.IsLetter(r) {
		e.fail("Marks are named with a letter")
		return
	}
	v.marks[c.arg] = v.Cursor
}

func startMacro(e *Editor, _ *View, c command) {
	if r, _ := utf8.DecodeRuneInString(c.arg); !unicode.IsLetter(r) && !unicode.IsDigit(r) {
		e.fail("Macros are named with a letter or digit")
		return
	}
	e.recording, e.recorded = c.arg, nil
}

func (e *Editor) stopMacro() {
	// The "q" that got us here has been recorded too.
	e.macros[e.recording] = e.recorded[:max(0, len(e.recorded)-1)]
	e.recording, e.recorded = "", nil
}

const maxMacroDepth = 200

func runMacro(e *Editor, _ *View, c command) {
	name := c.arg
	if name == "@" {
		name = e.lastMacro
	}
	keys, ok := e.macros[name]
	if !ok {
		e.fail("No macro recorded in " + c.arg)
		return
	}
	if e.macroDepth >= maxMacroDepth {
		e.fail("Macro runs itself without end")
		return
	}
	e.lastMacro = name
	e.macroDepth++
	for i := 0; i < c.times() && !e.failed; i++ {
		e.feed(keys)
	}
	e.macroDepth--
	e.unrepeatable = true
}

// scrollLines moves the window, taking the cursor along only at the edges.
func scrollLines(v *View, n int) {
	v.Top = max(0, min(v.Top+n, v.Len()-1))
	context := min(3, (v.height-1)/2)
	low, high := v.Top+context, v.Top+v.height-1-context
	if v.Top == 0 {
		low = 0
	}
	v.Cursor = v.inLine(max(0, min(max(low, min(v.Cursor.Line, high)), v.Len()-1)))
}

func (e *Editor) halfPage(v *View, dir int) { e.scrollBy(v, dir*max(1, v.height/2)) }

func (e *Editor) page(v *View, down bool, count int) {
	n := count * max(1, v.height-2)
	if !down {
		n = -n
	}
	e.scrollBy(v, n)
}

func (e *Editor) scrollBy(v *View, n int) {
	to := max(0, min(v.Cursor.Line+n, v.Len()-1))
	if to == v.Cursor.Line {
		e.fail("")
		return
	}
	v.Top = max(0, min(v.Top+n, v.Len()-1))
	v.Cursor = v.inLine(to)
}

// jumpBy moves through the positions that long moves started from.
func (e *Editor) jumpBy(v *View, n int) {
	if n < 0 && v.jump == len(v.jumps) {
		v.addJump() // so that there is a way back here
		v.jump--
	}
	to := v.jump + n
	if to < 0 || to >= len(v.jumps) {
		e.fail("")
		return
	}
	v.jump = to
	v.moveTo(v.jumps[to])
}

// paste inserts text pasted into the terminal while not in Insert mode.
func (e *Editor) paste(s string) {
	v := e.View()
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
