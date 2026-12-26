package text

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestBoundaries(t *testing.T) {
	tests := map[string][]string{
		"ascii":     {"a", "b", "c"},
		"accent":    {"x", "é", "y"},
		"combining": {"x", "e\u0301", "y"},
		"cjk":       {"世", "界"},
		"emoji zwj": {"a", "👩‍🚀", "b"},
		"flag":      {"🇺🇸", "🇫🇷"},
		"invalid":   {"a", "\xff", "\xc3", "b"},
	}
	for name, parts := range tests {
		t.Run(name, func(t *testing.T) {
			s := strings.Join(parts, "")
			i := 0
			for _, p := range parts {
				n := Next(s, i)
				if s[i:n] != p {
					t.Fatalf("Next at %d gave %q, want %q", i, s[i:n], p)
				}
				if back := Prev(s, n); back != i {
					t.Errorf("Prev(%d) = %d, want %d", n, back, i)
				}
				for mid := i; mid < n; mid++ {
					if got := Snap(s, mid); got != i {
						t.Errorf("Snap(%d) = %d, want %d", mid, got, i)
					}
				}
				i = n
			}
			if i != len(s) {
				t.Errorf("stopped at %d of %d", i, len(s))
			}
		})
	}
}

func TestColumns(t *testing.T) {
	tests := []struct {
		s         string
		i, column int
	}{
		{"abc", 2, 2},
		{"\tx", 1, 4},
		{"ab\tx", 3, 4},
		{"世界x", 6, 4},
		{"e\u0301x", 3, 1},
		{"\x01x", 1, 2},
		{"\xffx", 1, 4},
		{"abc", 3, 3},
	}
	for _, tt := range tests {
		if got := Column(tt.s, tt.i, 4); got != tt.column {
			t.Errorf("Column(%q, %d) = %d, want %d", tt.s, tt.i, got, tt.column)
		}
		if got := AtColumn(tt.s, tt.column, 4); got != tt.i {
			t.Errorf("AtColumn(%q, %d) = %d, want %d", tt.s, tt.column, got, tt.i)
		}
	}
	if got := AtColumn("a\tb", 2, 4); got != 1 {
		t.Errorf("a column inside a tab should land on the tab, got %d", got)
	}
}

func TestEdges(t *testing.T) {
	tests := []struct {
		name      string
		got, want int
	}{
		{"Next past the end", Next("ab", 5), 2},
		{"Prev at the start", Prev("ab", 0), 0},
		{"Prev past the end", Prev("ab", 9), 1},
		{"Snap before the start", Snap("ab", -1), 0},
		{"Snap past the end", Snap("ab", 9), 2},
		{"Last", Last("aé"), 1},
		{"Last of nothing", Last(""), 0},
	}
	for _, tt := range tests {
		if tt.got != tt.want {
			t.Errorf("%s = %d, want %d", tt.name, tt.got, tt.want)
		}
	}
}

func TestWhitespace(t *testing.T) {
	tests := []struct {
		s, indent string
		blank     bool
	}{
		{"", "", true},
		{"a b", "", false},
		{"\t  a ", "\t  ", false},
		{" \t", " \t", true},
		{"  é", "  ", false},
		{"  \u0301a", " ", false}, // an accent on the second space
	}
	for _, tt := range tests {
		if got := Indent(tt.s); got != tt.indent {
			t.Errorf("Indent(%q) = %q, want %q", tt.s, got, tt.indent)
		}
		if got := Blank(tt.s); got != tt.blank {
			t.Errorf("Blank(%q) = %v", tt.s, got)
		}
	}
}

func TestClassOf(t *testing.T) {
	tests := []struct {
		s    string
		i    int
		big  bool
		want Class
	}{
		{"a", 0, false, Word},
		{"_", 0, false, Word},
		{"7", 0, false, Word},
		{"é", 0, false, Word},
		{".", 0, false, Punct},
		{".", 0, true, Word},
		{" ", 0, false, Space},
		{"\t", 0, true, Space},
		{"a", 1, false, Space},
	}
	for _, tt := range tests {
		if got := ClassOf(tt.s, tt.i, tt.big); got != tt.want {
			t.Errorf("ClassOf(%q, %d, %v) = %v, want %v", tt.s, tt.i, tt.big, got, tt.want)
		}
	}
}

// Whatever a file contains, what reaches the terminal must be inert.
func FuzzCells(f *testing.F) {
	for _, s := range []string{"a\tb", "\x1b[31m", "\u202eevil", "\u009b31m", "\xff\xfe", "👩‍🚀é", "\u0600\u0601", "世界か\u3099\xe4世", "가각\u1100가\u11a8", "éы\u0301λ1\ufe0f\u20e3\u06001"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		if len(s) > 256 {
			return // the checks below are quadratic; long inputs only slow the search
		}
		pos, col := 0, 0
		for c := range Cells(s, 4) {
			if c.Start != pos || c.End <= c.Start || c.Col != col || c.Width < 1 {
				t.Fatalf("bad cell %+v at pos %d col %d in %q", c, pos, col, s)
			}
			if !utf8.ValidString(c.Show) {
				t.Fatalf("cell shows invalid UTF-8 %q", c.Show)
			}
			for _, r := range c.Show {
				if r < ' ' || r >= 0x7f && r < 0xa0 || r >= 0x202a && r <= 0x202e || r >= 0x2066 && r <= 0x2069 {
					t.Fatalf("cell shows control character %q from %q", r, s)
				}
			}
			if Prev(s, c.End) != c.Start {
				t.Fatalf("Prev(%q, %d) = %d, want %d", s, c.End, Prev(s, c.End), c.Start)
			}
			pos, col = c.End, c.Col+c.Width
		}
		if pos != len(s) {
			t.Fatalf("cells cover %d of %d bytes", pos, len(s))
		}
	})
}
