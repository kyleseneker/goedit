package tui

import (
	"fmt"
	"strconv"

	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/color"

	"github.com/kyleseneker/goedit/internal/editor"
	"github.com/kyleseneker/goedit/internal/text"
)

// Colors come from the terminal's own palette, so the editor follows whatever
// theme is in use, light or dark.
var (
	plain     = tcell.StyleDefault
	faint     = plain.Foreground(color.PaletteColor(8))
	escaped   = plain.Foreground(color.PaletteColor(6))
	failure   = plain.Foreground(color.PaletteColor(1))
	selected  = plain.Reverse(true)
	found     = plain.Foreground(color.PaletteColor(0)).Background(color.PaletteColor(3))
	statusBar = plain.Reverse(true)
)

// The bottom two rows are the status bar and the message line.
const bottomRows = 2

// draw puts the editor's state on the screen.
func draw(s tcell.Screen, e *editor.Editor) {
	w, h := s.Size()
	gutter := gutterWidth(e, w)
	e.Resize(w-gutter, h-bottomRows)
	s.Clear()

	v := e.View()
	for y := range h - bottomRows {
		n := v.Top + y
		if n >= v.Len() {
			put(s, 0, y, w, "~", faint)
			continue
		}
		drawNumber(s, e, y, n, gutter)
		drawLine(s, e, y, n, gutter, w)
	}
	drawStatus(s, e, h-2, w)

	if label, input, cursor, ok := e.Prompt(); ok {
		drawPrompt(s, h-1, w, label+input, len(label)+cursor)
		return
	}
	msg, isError := e.Message()
	style := plain
	if isError {
		style = failure
	}
	put(s, 0, h-1, w, msg, style)

	s.ShowCursor(gutter+e.CursorColumn()-v.Left, v.Cursor.Line-v.Top)
	shape := tcell.CursorStyleSteadyBlock
	if e.Mode() == editor.Insert {
		shape = tcell.CursorStyleSteadyBar
	}
	s.SetCursorStyle(shape)
}

// gutterWidth returns the space for line numbers, or 0 if they are off or the
// window is too narrow to spare it.
func gutterWidth(e *editor.Editor, w int) int {
	if !e.Number && !e.RelativeNumber {
		return 0
	}
	g := max(3, len(strconv.Itoa(e.View().Len()))) + 1
	if w < g+10 {
		return 0
	}
	return g
}

func drawNumber(s tcell.Screen, e *editor.Editor, y, n, gutter int) {
	if gutter == 0 {
		return
	}
	at := e.View().Cursor.Line
	num, style := n+1, faint
	if n == at {
		style = plain
	}
	if e.RelativeNumber && (n != at || !e.Number) {
		num = max(n-at, at-n)
	}
	put(s, 0, y, gutter, fmt.Sprintf("%*d", gutter-1, num), style)
}

func drawLine(s tcell.Screen, e *editor.Editor, y, n, gutter, w int) {
	v := e.View()
	line := v.Line(n)
	from, to, hasSel := e.SelectedIn(n)
	matches := e.MatchesIn(line)

	x := gutter - v.Left
	for c := range text.Cells(line, v.TabWidth) {
		x = gutter + c.Col - v.Left
		if x >= w {
			return
		}
		style := plain
		if c.Escaped {
			style = escaped
		}
		for len(matches) > 0 && c.Start >= matches[0][1] {
			matches = matches[1:]
		}
		if len(matches) > 0 && c.Start >= matches[0][0] {
			style = found
		}
		if hasSel && c.Start >= from && c.Start < to {
			style = selected
		}
		drawCell(s, c, x, y, gutter, w, style)
		x += c.Width
	}
	// Show that the line break is part of the selection.
	if hasSel && to > len(line) && x >= gutter && x < w {
		s.Put(x, y, " ", selected)
	}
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

func drawStatus(s tcell.Screen, e *editor.Editor, y, w int) {
	v := e.View()
	for x := range w {
		s.Put(x, y, " ", statusBar)
	}

	right := fmt.Sprintf(" %d/%d:%d ", v.Cursor.Line+1, v.Len(), e.CursorColumn()+1)
	if f := v.Format(); f != "" {
		right = " " + f + " " + right
	}
	if p := e.Pending(); p != "" {
		right = " " + p + " " + right
	}
	if r := e.Recording(); r != "" {
		right = " recording @" + r + right
	}

	name := v.Path
	if name == "" {
		name = "[No Name]"
	}
	left := " " + e.Mode().String() + "  "
	after := ""
	if v.Modified() {
		after = " +"
	}
	if cur, total := e.Files(); total > 1 {
		after += fmt.Sprintf("  [%d/%d]", cur, total)
	}

	// If there isn't room for everything, the start of the path goes first.
	room := w - width(left) - width(after) - width(right)
	x := put(s, 0, y, w, left+shorten(name, room)+after, statusBar)
	if at := w - width(right); at >= x {
		put(s, at, y, w, right, statusBar)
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

// drawPrompt draws a line of input, scrolled so that the cursor is visible.
func drawPrompt(s tcell.Screen, y, w int, line string, cursor int) {
	at := text.Column(line, cursor, 1)
	skip := max(0, at-w+1)
	for c := range text.Cells(line, 1) {
		drawCell(s, c, c.Col-skip, y, 0, w, plain)
	}
	s.ShowCursor(at-skip, y)
	s.SetCursorStyle(tcell.CursorStyleSteadyBar)
}
