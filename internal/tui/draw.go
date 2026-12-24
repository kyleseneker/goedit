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

// draw puts the editor's state on the screen. The bottom row is for messages
// and commands, and the windows share the rest.
func draw(s tcell.Screen, e *editor.Editor) {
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

	shape := tcell.CursorStyleSteadyBlock
	if e.Mode() == editor.Insert {
		shape = tcell.CursorStyleSteadyBar
	}
	s.SetCursorStyle(shape)
}

func drawWindow(s tcell.Screen, e *editor.Editor, win editor.Window) {
	v, right := win.View, win.X+win.W
	for row := range win.H - 1 {
		n, y := v.Top+row, win.Y+row
		if n >= v.Len() {
			put(s, win.X, y, right, "~", faint)
			continue
		}
		drawNumber(s, e, v, win.X, y, n)
		drawLine(s, e, v, win.X+v.Gutter, y, right, n)
	}
	drawStatus(s, e, win)
	if win.Focused {
		s.ShowCursor(win.X+v.Gutter+v.CursorColumn()-v.Left, win.Y+v.Cursor.Line-v.Top)
	}
}

func drawNumber(s tcell.Screen, e *editor.Editor, v *editor.View, x, y, n int) {
	if v.Gutter == 0 {
		return
	}
	at := v.Cursor.Line
	num, style := n+1, faint
	if n == at {
		style = plain
	}
	if e.RelativeNumber && (n != at || !e.Number) {
		num = max(n-at, at-n)
	}
	put(s, x, y, x+v.Gutter, fmt.Sprintf("%*d", v.Gutter-1, num), style)
}

// drawLine draws line n of a file in the columns from left up to right.
func drawLine(s tcell.Screen, e *editor.Editor, v *editor.View, left, y, right, n int) {
	line := v.Line(n)
	from, to, hasSel := e.SelectedIn(v, n)
	matches, spans := e.MatchesIn(line), e.Colors(v.File, n)

	x := left - v.Left
	for c := range text.Cells(line, v.TabWidth) {
		x = left + c.Col - v.Left
		if x >= right {
			return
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
		if hasSel && c.Start >= from && c.Start < to {
			style = selected
		}
		drawCell(s, c, x, y, left, right, style)
		x += c.Width
	}
	// Show that the line break is part of the selection.
	if hasSel && to > len(line) && x >= left && x < right {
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

// drawStatus draws the bar at the bottom of a window. Only the current window
// has the mode and other passing details, which also marks it out.
func drawStatus(s tcell.Screen, e *editor.Editor, win editor.Window) {
	v, y, end := win.View, win.Y+win.H-1, win.X+win.W
	style, left := idleBar, " "
	right := fmt.Sprintf(" %d/%d:%d ", v.Cursor.Line+1, v.Len(), v.CursorColumn()+1)
	if f := v.Format(); f != "" {
		right = " " + f + " " + right
	}
	after := ""
	if v.Modified() {
		after = " +"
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

	// If there isn't room for everything, the start of the path goes first.
	room := win.W - width(left) - width(after) - width(right)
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
