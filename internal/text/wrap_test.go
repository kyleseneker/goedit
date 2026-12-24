package text

import (
	"slices"
	"testing"
)

func TestRows(t *testing.T) {
	tests := []struct {
		name, s string
		width   int
		want    []string
	}{
		{"no limit", "one two three", 0, []string{"one two three"}},
		{"empty", "", 5, []string{""}},
		{"fits exactly", "abcde", 5, []string{"abcde"}},
		{"at spaces", "one two three", 8, []string{"one two ", "three"}},
		{"space after a full row", "one two three", 7, []string{"one two ", "three"}},
		{"two spaces after a full row", "one  two", 3, []string{"one ", " ", "two"}},
		{"space at the end of the line", "abc ", 3, []string{"abc", " "}},
		{"long word", "abcdefgh", 3, []string{"abc", "def", "gh"}},
		{"long word after a short one", "a bcdefgh i", 3, []string{"a ", "bcd", "efg", "h i"}},
		{"after a tab", "a\tbcd", 5, []string{"a\t", "bcd"}},
		{"not inside the indentation", "  abcd e", 5, []string{"  abc", "d e"}},
		{"nothing but spaces", "      ", 4, []string{"     ", " "}},
		{"wide characters", "世界世", 5, []string{"世界", "世"}},
		{"wide after a word", "a b世", 2, []string{"a ", "b", "世"}},
		{"wider than the row", "a\x01世", 1, []string{"a", "\x01", "世"}},
		{"accents", "e\u0301e\u0301e\u0301", 2, []string{"e\u0301e\u0301", "e\u0301"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []string
			for _, r := range Rows(tt.s, tt.width, 4) {
				got = append(got, tt.s[r.Start:r.End])
				if want := Column(tt.s, r.Start, 4); r.Col != want {
					t.Errorf("row at %d has column %d, want %d", r.Start, r.Col, want)
				}
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRowCells(t *testing.T) {
	const s = "one\ttwo\t|"
	all := slices.Collect(Cells(s, 4))
	var got []Cell
	for _, r := range Rows(s, 5, 4) {
		got = slices.AppendSeq(got, r.Cells(s, 4))
	}
	if !slices.Equal(got, all) {
		t.Errorf("rows give %v, want %v", got, all)
	}
	for c := range (Row{Start: 3, End: len(s), Col: 3}).Cells(s, 4) {
		if c != all[3] {
			t.Errorf("got %v first, want %v", c, all[3])
		}
		break
	}
}

// Whatever the text and width, rows must cover the line in order and be no
// wider than they should.
func FuzzRows(f *testing.F) {
	for _, s := range []string{"one two  three", "\t\tabc\td", "世 界世e\u0301", "a\x01\xff\u202e b", "        x"} {
		f.Add(s, uint8(5))
	}
	f.Fuzz(func(t *testing.T, s string, width uint8) {
		w, at := int(width%20)+1, 0
		for i, r := range Rows(s, w, 4) {
			if r.Start != at || r.End <= r.Start && s != "" || Snap(s, r.Start) != r.Start {
				t.Fatalf("row %d of %q in %d is %v, want it to start at %d", i, s, w, r, at)
			}
			at = r.End
			cells := slices.Collect(r.Cells(s, 4))
			if n := len(cells); n > 1 {
				last := cells[n-1]
				if used := last.Col + last.Width - r.Col; used > w+1 || used > w && last.Show != " " {
					t.Fatalf("row %d of %q takes %d columns, want %d", i, s, used, w)
				}
			}
		}
		if at != len(s) {
			t.Fatalf("rows of %q stop at %d", s, at)
		}
	})
}
