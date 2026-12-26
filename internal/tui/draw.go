package tui

import (
	"fmt"

	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/color"

	"github.com/kyleseneker/goedit/internal/editor"
	"github.com/kyleseneker/goedit/internal/syntax"
	"github.com/kyleseneker/goedit/internal/text"
)

// Colors come from the terminal's own palette, so the editor follows whatever
// theme is in use, light or dark.
var (
	plain     = tcell.StyleDefault
	faint     = plain.Dim(true)
	escaped   = colored(1)
	failure   = colored(1)
	warning   = colored(3)
	selected  = plain.Reverse(true)
	found     = plain.Foreground(color.PaletteColor(0)).Background(color.PaletteColor(3))
	statusBar = plain.Reverse(true).Bold(true)
	idleBar   = plain.Reverse(true).Dim(true)
)

// colors says how each kind of text looks.
var colors = map[syntax.Kind]tcell.Style{
	syntax.Comment:  faint,
	syntax.String:   colored(2),
	syntax.Number:   colored(3),
	syntax.Constant: colored(3),
	syntax.Keyword:  colored(5),
	syntax.Type:     colored(6),
	syntax.Function: colored(4),
	syntax.Key:      colored(4),
	syntax.Heading:  colored(5).Bold(true),
	syntax.Added:    colored(2),
	syntax.Removed:  colored(1),
}

// colored returns text in one of the terminal's first eight colors, which run
// black, red, green, yellow, blue, magenta, cyan, white.
func colored(n int) tcell.Style { return plain.Foreground(color.PaletteColor(n)) }

// colorless is a screen without colors. If it were left to tcell, text in the
// darker ones would be reversed, and look as if it were selected.
type colorless struct{ tcell.Screen }

func (c colorless) Put(x, y int, s string, style tcell.Style) (string, int) {
	if style.GetBackground() != plain.GetBackground() {
		style = style.Reverse(true)
	}
	return c.Screen.Put(x, y, s, style.Foreground(plain.GetForeground()).Background(plain.GetBackground()))
}

// draw puts the editor's state on the screen. The bottom row is for messages
// and commands, and the windows share the rest.
func draw(s tcell.Screen, e *editor.Editor) {
	if s.Colors() == 0 {
		s = colorless{s}
	}
	w, h := s.Size()
	e.Resize(w, h-1)
	s.Clear()
	for _, win := range e.Windows() {
		drawWindow(s, e, win)
		if x := win.X + win.W; x < w {
			for y := win.Y; y < win.Y+win.H; y++ {
				s.Put(x, y, "│", faint)
			}
		}
	}

	drawHints(s, e.Hints(), w, h-1)
	if p := e.Picker(); p != nil {
		drawPicker(s, e, p, w, h-1)
		return
	}
	if label, input, cursor, ok := e.Prompt(); ok {
		drawInput(s, 0, h-1, w, label+input, len(label)+cursor)
		return
	}
	drawMessage(s, e, w, h-1)
	drawPopup(s, e, w, h-1)
	drawSignature(s, e, w, h-1, drawSuggestions(s, e, w, h-1))

	shape := tcell.CursorStyleSteadyBlock
	switch e.Mode() {
	case editor.Insert:
		shape = tcell.CursorStyleSteadyBar
	case editor.Replace:
		shape = tcell.CursorStyleSteadyUnderline
	}
	s.SetCursorStyle(shape)
}

// drawMessage fills the bottom row with what the last command had to say or,
// if that is nothing, with what is wrong where the cursor is.
func drawMessage(s tcell.Screen, e *editor.Editor, w, y int) {
	msg, isError := e.Message()
	style := plain
	if isError {
		style = failure
	}
	if msg == "" {
		if p, ok := e.View().Problem(); ok {
			msg, style = p.Message, severity(p)
		}
	}
	put(s, 0, y, w, msg, style)
}

func severity(p editor.Problem) tcell.Style {
	if p.Error {
		return failure
	}
	return warning
}

func drawWindow(s tcell.Screen, e *editor.Editor, win editor.Window) {
	v, right := win.View, win.X+win.W
	rows, l := v.Rows(), line{n: -1}
	for i := range win.H - 1 {
		y := win.Y + i
		if i >= len(rows) {
			put(s, win.X, y, right, "~", faint)
			continue
		}
		if rows[i].Line != l.n {
			l = lookUp(e, v, rows[i].Line)
		}
		if rows[i].Start == 0 {
			l.drawNumber(s, e, v, win.X, y)
		}
		if v.Gutter > 0 {
			drawSign(s, e.Sign(v.File, l.n), rows[i].Start == 0, rows[i].End == len(l.text), win.X+v.Gutter-1, y)
		}
		left := win.X + v.Gutter
		end := l.draw(s, rows[i].Row, left, y, right)
		// While typing in a line, what it looks like halfway is of no interest.
		if typing := (e.Mode() == editor.Insert || e.Mode() == editor.Replace) && win.Focused && l.n == v.Cursor.Line; rows[i].End == len(l.text) && !typing {
			l.drawProblem(s, max(left, end+2), y, right)
		}
	}
	drawStatus(s, e, win)
	if win.Focused {
		s.ShowCursor(cursorAt(win))
	}
}

// cursorAt returns where on the screen a window's cursor is.
func cursorAt(win editor.Window) (x, y int) {
	x, y = win.View.CursorAt()
	return win.X + win.View.Gutter + x, win.Y + y
}

// drawSign marks a row of a line that differs from what the file is compared
// with, which is usually Git's copy. What was removed
// shows as an edge between two lines, so only on the first or last row.
func drawSign(s tcell.Screen, sign editor.Sign, first, last bool, x, y int) {
	switch {
	case sign == editor.Added:
		s.Put(x, y, "▎", colored(2))
	case sign == editor.Changed:
		s.Put(x, y, "▎", colored(4))
	case sign == editor.RemovedBelow && last:
		s.Put(x, y, "▁", colored(1))
	case sign == editor.RemovedAbove && first:
		s.Put(x, y, "▔", colored(1))
	}
}

func (l line) drawNumber(s tcell.Screen, e *editor.Editor, v *editor.View, x, y int) {
	if v.Gutter == 0 {
		return
	}
	n, at := l.n, v.Cursor.Line
	num, style := n+1, faint
	if n == at {
		style = plain
	}
	if len(l.problems) > 0 {
		style = severity(l.problems[0])
	}
	if e.RelativeNumber && (n != at || !e.Number) {
		num = max(n-at, at-n)
	}
	put(s, x, y, x+v.Gutter, fmt.Sprintf("%*d", v.Gutter-1, num), style)
}

// line is a line of a file and how its parts should look.
type line struct {
	n, tab   int
	text     string
	skip     int // columns scrolled off to the left
	selected bool
	from, to int // what is selected
	matches  [][]int
	spans    []syntax.Span
	problems []editor.Problem
}

func lookUp(e *editor.Editor, v *editor.View, n int) line {
	l := line{n: n, tab: v.TabWidth, text: v.Line(n), skip: v.Left, spans: e.Colors(v.File, n)}
	l.from, l.to, l.selected = e.SelectedIn(v, n)
	l.matches = e.MatchesIn(l.text)
	l.problems = v.ProblemsAt(n)
	return l
}

// wrong reports whether there is a problem with the character at an offset.
func (l line) wrong(offset int) bool {
	for _, p := range l.problems {
		from, to := 0, len(l.text)
		if p.From.Line == l.n {
			from = p.From.Col
		}
		if p.To.Line == l.n {
			to = p.To.Col
		}
		if from <= offset && offset < max(to, from+1) {
			return true
		}
	}
	return false
}

// drawProblem says what is wrong with the line, from column x up to right.
func (l line) drawProblem(s tcell.Screen, x, y, right int) {
	if len(l.problems) > 0 && l.problems[0].From.Line == l.n {
		put(s, x, y, right, l.problems[0].Message, severity(l.problems[0]).Dim(true))
	}
}

// draw draws one row of the line in the columns from left up to right. It
// returns the column where the row ends.
func (l line) draw(s tcell.Screen, row text.Row, left, y, right int) int {
	matches, spans := l.matches, l.spans
	x := left - l.skip
	for c := range row.Cells(l.text, l.tab) {
		x = left + c.Col - row.Col - l.skip
		if x >= right {
			return x
		}
		style := plain
		for len(spans) > 0 && c.Start >= spans[0].End {
			spans = spans[1:]
		}
		if len(spans) > 0 && c.Start >= spans[0].Start {
			style = colors[spans[0].Kind]
		}
		if c.Escaped {
			style = escaped
		}
		for len(matches) > 0 && c.Start >= matches[0][1] {
			matches = matches[1:]
		}
		if len(matches) > 0 && c.Start >= matches[0][0] {
			style = found
		}
		if l.selected && c.Start >= l.from && c.Start < l.to {
			style = selected
		}
		if l.wrong(c.Start) {
			style = style.Underline(true)
		}
		drawCell(s, c, x, y, left, right, style)
		x += c.Width
	}
	// Show that the line break is part of the selection.
	if l.selected && l.to > len(l.text) && row.End == len(l.text) && x >= left && x < right {
		s.Put(x, y, " ", selected)
	}
	return x
}

// drawCell draws a character that may be partly outside the columns from left
// to right. One that can't be drawn whole is left blank.
func drawCell(s tcell.Screen, c text.Cell, x, y, left, right int, style tcell.Style) {
	if c.Show != "" && !c.Escaped && x >= left && x+c.Width <= right {
		s.Put(x, y, c.Show, style)
		return
	}
	for i := range c.Width {
		if x+i < left || x+i >= right {
			continue
		}
		ch := " "
		if c.Escaped {
			ch = c.Show[i : i+1] // stand-ins are ASCII, so they can be cut
		}
		s.Put(x+i, y, ch, style)
	}
}

// put draws text that may come from anywhere, such as a file name, in the
// columns from x up to right. It returns the column after the last one used.
func put(s tcell.Screen, x, y, right int, str string, style tcell.Style) int {
	end := x
	for c := range text.Cells(str, 1) {
		if x+c.Col+c.Width > right {
			break
		}
		drawCell(s, c, x+c.Col, y, x, right, style)
		end = x + c.Col + c.Width
	}
	return end
}

func width(s string) int { return text.Column(s, len(s), 1) }

// drawStatus draws the bar at the bottom of a window. Only the current window
// has the mode and other passing details, which also marks it out.
func drawStatus(s tcell.Screen, e *editor.Editor, win editor.Window) {
	v, y, end := win.View, win.Y+win.H-1, win.X+win.W
	style, left := idleBar, " "
	right := fmt.Sprintf(" %d/%d:%d ", v.Cursor.Line+1, v.Len(), v.CursorColumn()+1)
	if f := v.Format(); f != "" {
		right = " " + f + " " + right
	}
	switch errors, others := v.Problems(); {
	case errors > 0 && others > 0:
		right = fmt.Sprintf(" E%d W%d ", errors, others) + right
	case errors > 0:
		right = fmt.Sprintf(" E%d ", errors) + right
	case others > 0:
		right = fmt.Sprintf(" W%d ", others) + right
	}
	after := ""
	if v.Modified() {
		after = " +"
	}
	if note := v.Note(); note != "" {
		after += "  [" + note + "]"
	}
	if win.Focused {
		style, left = statusBar, " "+e.Mode().String()+"  "
		if p := e.Pending(); p != "" {
			right = " " + p + " " + right
		}
		if r := e.Recording(); r != "" {
			right = " recording @" + r + right
		}
		if cur, total := e.Files(); total > 1 {
			after += fmt.Sprintf("  [%d/%d]", cur, total)
		}
	}
	for x := win.X; x < end; x++ {
		s.Put(x, y, " ", style)
	}

	// If there isn't room for everything, what the language server is doing
	// goes first, and then the start of the path.
	room := win.W - width(left) - width(after) - width(right)
	if busy := e.Busy(v.File); win.Focused && busy != "" && width(v.Name())+width(busy)+2 <= room {
		right = " " + busy + " " + right
	}
	x := put(s, win.X, y, end, left+shorten(v.Name(), room)+after, style)
	if at := end - width(right); at >= x {
		put(s, at, y, end, right, style)
	}
}

// shorten cuts the start of s so that it fits, keeping at least a little.
func shorten(s string, room int) string {
	room = max(room, 8)
	if width(s) <= room {
		return s
	}
	for width(s) > room-1 {
		s = s[text.Next(s, 0):]
	}
	return "…" + s
}

// drawInput draws text being typed in the columns from left up to right,
// scrolled so that the cursor is visible.
func drawInput(s tcell.Screen, left, y, right int, line string, cursor int) {
	at := text.Column(line, cursor, 1)
	skip := max(0, at-(right-left)+1)
	for c := range text.Cells(line, 1) {
		drawCell(s, c, left+c.Col-skip, y, left, right, plain)
	}
	s.ShowCursor(left+at-skip, y)
	s.SetCursorStyle(tcell.CursorStyleSteadyBar)
}
