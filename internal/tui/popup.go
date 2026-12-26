package tui

import (
	"fmt"
	"slices"
	"strings"

	"github.com/gdamore/tcell/v3"

	"github.com/kyleseneker/goedit/internal/editor"
	"github.com/kyleseneker/goedit/internal/text"
)

// area is a rectangle of the screen.
type area struct{ x, y, w, h int }

// drawBox clears an area and draws a border around it, with a title in the top
// edge. It returns the area inside.
func drawBox(s tcell.Screen, a area, title string) area {
	right, bottom := a.x+a.w-1, a.y+a.h-1
	for y := a.y; y <= bottom; y++ {
		for x := a.x; x <= right; x++ {
			ch := " "
			switch {
			case y == a.y && x == a.x:
				ch = "╭"
			case y == a.y && x == right:
				ch = "╮"
			case y == bottom && x == a.x:
				ch = "╰"
			case y == bottom && x == right:
				ch = "╯"
			case y == a.y || y == bottom:
				ch = "─"
			case x == a.x || x == right:
				ch = "│"
			}
			s.Put(x, y, ch, faint)
		}
	}
	if title != "" {
		put(s, a.x+2, a.y, right, " "+title+" ", plain.Bold(true))
	}
	return area{a.x + 1, a.y + 1, a.w - 2, a.h - 2}
}

// drawHints lists the keys that could come next, in the bottom right corner. If
// there are too many for the height, they go in several columns.
func drawHints(s tcell.Screen, hints []editor.Hint, w, h int) {
	if len(hints) == 0 {
		return
	}
	widest := 0
	for _, hint := range hints {
		widest = max(widest, width(hint.Key+"  "+hint.Text))
	}
	const gap = 3
	room := h - 3
	if room < 1 || w < 10 {
		return
	}
	columns := max(1, min((len(hints)+room-1)/room, (w-4+gap)/(widest+gap)))
	rows := min(room, (len(hints)+columns-1)/columns)
	a := area{w: min(w, columns*(widest+gap)-gap+4), h: rows + 2}
	a.x, a.y = w-a.w, h-1-a.h
	in := drawBox(s, a, "")
	for i := range min(rows*columns, len(hints)) {
		x, y := in.x+1+i/rows*(widest+gap), in.y+i%rows
		x = put(s, x, y, in.x+in.w, hints[i].Key, colored(5).Bold(true))
		put(s, x+2, y, in.x+in.w, hints[i].Text, plain)
	}
}

// beside returns where to put a box of some size so that it is next to the
// cursor without covering its row: below if there is room, or else on
// whichever side has more. Column x is where it would like to start.
func beside(cursorY, x, width, height, w, h int) area {
	a := area{x: max(0, min(x, w-width)), y: cursorY + 1, w: min(width, w), h: height}
	if below := h - 1 - a.y; height > below { // the last row is the status bar
		if cursorY > below {
			a.h = min(height, cursorY)
			a.y = cursorY - a.h
		} else {
			a.h = below
		}
	}
	return a
}

func focused(e *editor.Editor) editor.Window {
	all := e.Windows()
	return all[slices.IndexFunc(all, func(w editor.Window) bool { return w.Focused })]
}

// maxPopup is how wide a note may be, to stay comfortable to read.
const maxPopup = 90

// drawPopup draws a note beside the cursor.
func drawPopup(s tcell.Screen, e *editor.Editor, w, h int) {
	note := e.Popup()
	if len(note) == 0 {
		return
	}
	type row struct {
		line
		text.Row
	}
	var rows []row
	widest := 0
	for _, l := range note {
		for _, r := range text.Rows(l.Text, max(1, min(maxPopup, w)-4), 4) {
			rows = append(rows, row{line{tab: 4, text: l.Text, spans: l.Spans}, r})
			widest = max(widest, text.Column(l.Text, r.End, 4)-r.Col)
		}
	}
	x, y := cursorAt(focused(e))
	a := beside(y, x-2, widest+4, len(rows)+2, w, h)
	if a.h < 3 || a.w < 5 {
		return
	}
	in := drawBox(s, a, "")
	for i := range min(in.h, len(rows)) {
		rows[i].draw(s, rows[i].Row, in.x+1, in.y+i, in.x+in.w)
	}
	if in.h < len(rows) {
		put(s, a.x+a.w-2, a.y+a.h-1, a.x+a.w, "…", faint)
	}
}

const maxSuggestions = 10 // at a time

// drawSuggestions lists ways to finish the word being typed, lined up with it.
// It returns the area that takes up.
func drawSuggestions(s tcell.Screen, e *editor.Editor, w, h int) area {
	x, y := cursorAt(focused(e))
	n := min(maxSuggestions, max(h-2-y, y)-2)
	all, back := e.Suggestions(max(1, n))
	if n < 1 || len(all) == 0 {
		return area{}
	}
	widest := 0
	for _, g := range all {
		widest = max(widest, width(g.Text+"  "+g.Detail))
	}
	a := beside(y, x-back-1, min(widest+2, 70), len(all)+2, w, h)
	if a.w < 5 {
		return area{}
	}
	in := drawBox(s, a, "")
	for i, g := range all {
		style, detail := plain, faint
		if g.Chosen {
			style, detail = selected, selected
			for x := range in.w {
				s.Put(in.x+x, in.y+i, " ", style)
			}
		}
		x := put(s, in.x, in.y+i, in.x+in.w, g.Text, style)
		put(s, x+2, in.y+i, in.x+in.w, g.Detail, detail)
	}
	return a
}

const maxSignature = 3 // rows

// drawSignature shows the function being called above the cursor, or below it
// if there is no room. It stays out of the way of suggestions.
func drawSignature(s tcell.Screen, e *editor.Editor, w, h int, taken area) {
	label, from, to := e.Signature()
	if label == "" || w < 12 {
		return
	}
	rows := text.Rows(label, min(maxPopup, w)-4, 1)
	if n := len(rows); n > maxSignature { // those around the argument
		first := slices.IndexFunc(rows, func(r text.Row) bool { return from < r.End })
		first = max(0, min(first-1, n-maxSignature))
		rows = rows[first : first+maxSignature]
	}
	widest := 0
	for _, r := range rows {
		widest = max(widest, width(strings.TrimRight(label[r.Start:r.End], " ")))
	}
	x, y := cursorAt(focused(e))
	a := area{max(0, min(x-2, w-widest-4)), y - len(rows) - 2, widest + 4, len(rows) + 2}
	if a.y < 0 || taken.h > 0 && taken.y < y {
		a.y = y + 1
		if a.y+a.h > h-1 || taken.h > 0 && taken.y > y {
			return
		}
	}
	in := drawBox(s, a, "")
	l := line{tab: 1, text: label, selected: from < to, from: from, to: to}
	for i, r := range rows {
		l.draw(s, r, in.x+1, in.y+i, in.x+in.w)
	}
}

// Below this width the preview would leave too little room for the list.
const minPreviewed = 90

// drawPicker draws a list to choose from over the middle of the screen, with a
// preview beside it if there is room.
func drawPicker(s tcell.Screen, e *editor.Editor, p *editor.Picker, w, h int) {
	a := area{w: max(min(w, 20), w*9/10), h: max(min(h, 5), h*8/10)}
	a.x, a.y = (w-a.w)/2, (h-a.h)/2
	if a.w >= minPreviewed {
		list := a
		list.w = a.w / 2
		drawPreview(s, e, area{a.x + list.w, a.y, a.w - list.w, a.h})
		a = list
	}
	in := drawBox(s, a, p.Title)
	if in.h < 2 || in.w < 4 {
		return
	}
	right := in.x + in.w
	if note := p.Note(); note != "" {
		put(s, in.x, in.y, right, note, plain.Bold(true))
		s.HideCursor()
	} else {
		found, all, busy := p.Count()
		count := fmt.Sprintf(" %d/%d", found, all)
		if busy {
			count += "…"
		}
		x := put(s, in.x, in.y, right, "> ", colored(5).Bold(true))
		put(s, right-width(count), in.y, right, count, faint)
		query, cursor := p.Input()
		drawInput(s, x, in.y, right-width(count), query, cursor)
	}

	for i, row := range p.Rows(in.h - 1) {
		y, style := in.y+1+i, plain
		if row.Chosen {
			style = selected
			for x := in.x; x < right; x++ {
				s.Put(x, y, " ", style)
			}
		}
		for c := range text.Cells(row.Text, 1) {
			if in.x+c.Col+c.Width > right {
				break
			}
			look := style
			if slices.Contains(row.At, c.Start) {
				look = style.Foreground(colored(4).GetForeground()).Bold(true)
			}
			drawCell(s, c, in.x+c.Col, y, in.x, right, look)
		}
	}
}

func drawPreview(s tcell.Screen, e *editor.Editor, a area) {
	in := drawBox(s, a, "")
	v, from, to := e.Preview(max(1, in.w), max(1, in.h))
	if v == nil {
		return
	}
	put(s, a.x+2, a.y, a.x+a.w-1, " "+shorten(v.Name(), in.w-4)+" ", plain)
	for i, row := range v.Rows() {
		l := line{n: row.Line, tab: v.TabWidth, text: v.Line(row.Line), spans: e.Colors(v.File, row.Line)}
		if from != to && from.Line <= l.n && l.n <= to.Line {
			start, end := 0, len(l.text)
			if l.n == from.Line {
				start = from.Col
			}
			if l.n == to.Line {
				end = to.Col
			}
			l.matches = [][]int{{start, end}}
		}
		l.draw(s, row.Row, in.x, in.y+i, in.x+in.w)
	}
}
