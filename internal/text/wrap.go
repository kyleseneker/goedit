package text

import "iter"

// Row is the part of a line that goes on one row of the screen.
type Row struct {
	Start, End int // byte range in the line
	Col        int // display column of Start, counted from the start of the line
}

// Rows divides a line into rows of the given width, or doesn't if that is 0.
// Rows end after a space where possible. A space that follows a full row stays
// with it, one column over, rather than starting the next.
func Rows(s string, width, tab int) []Row {
	row := Row{End: len(s)}
	if width <= 0 {
		return []Row{row}
	}
	var rows []Row
	var next Row // the row that would follow if this one ended at a space
	indent := len(Indent(s))
	for c := range Cells(s, tab) {
		for c.Col+c.Width > row.Col+width && c.Start > row.Start {
			if c.Show == " " && c.Col == row.Col+width && c.End < len(s) {
				break
			}
			if next.Start <= row.Start {
				next = Row{Start: c.Start, Col: c.Col}
			}
			row.End = next.Start
			rows = append(rows, row)
			row = next
		}
		// Ending a row inside the indentation would leave it looking empty.
		if c.Start >= indent && (s[c.Start] == ' ' || s[c.Start] == '\t') {
			next = Row{Start: c.End, Col: c.Col + c.Width}
		}
	}
	row.End = len(s)
	return append(rows, row)
}

// Cells lays out the characters of a row. Their columns count from the start
// of the line.
func (r Row) Cells(s string, tab int) iter.Seq[Cell] {
	return func(yield func(Cell) bool) {
		for i, col := r.Start, r.Col; i < r.End; {
			c := cell(s, i, col, tab)
			if !yield(c) {
				return
			}
			i, col = c.End, c.Col+c.Width
		}
	}
}
