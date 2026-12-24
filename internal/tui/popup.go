package tui

import (
	"fmt"
	"slices"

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

// drawHints lists the keys that could come next, in the bottom right corner.
func drawHints(s tcell.Screen, hints []editor.Hint, w, h int) {
	if len(hints) == 0 {
		return
	}
	widest := 0
	for _, hint := range hints {
		widest = max(widest, width(hint.Key+"  "+hint.Text))
	}
	a := area{w: min(w, widest+4), h: min(h-1, len(hints)+2)}
	if a.h < 3 || a.w < 10 {
		return
	}
	a.x, a.y = w-a.w, h-1-a.h
	in := drawBox(s, a, "")
	for i := range min(in.h, len(hints)) {
		x := put(s, in.x+1, in.y+i, in.x+in.w, hints[i].Key, colored(5).Bold(true))
		put(s, x+2, in.y+i, in.x+in.w, hints[i].Text, plain)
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
	found, all, busy := p.Count()
	count := fmt.Sprintf(" %d/%d", found, all)
	if busy {
		count += "…"
	}
	x := put(s, in.x, in.y, right, "> ", colored(5).Bold(true))
	put(s, right-width(count), in.y, right, count, faint)
	query, cursor := p.Input()
	drawInput(s, x, in.y, right-width(count), query, cursor)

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
