package editor

import (
	"strings"
	"testing"
)

// screen returns the rows a window shows, with "|" where the cursor is, and
// whether the cursor is among them.
func screen(v *View) (rows string, hasCursor bool) {
	var out []string
	for _, r := range v.Rows() {
		line := v.Line(r.Line)
		s, at := line[r.Start:r.End], v.Cursor.Col-r.Start
		if r.Line == v.Cursor.Line && at >= 0 && (at < len(s) || r.End == len(line)) {
			s, hasCursor = s[:at]+"|"+s[at:], true
		}
		out = append(out, s)
	}
	return strings.Join(out, "\n"), hasCursor
}

func TestWrapping(t *testing.T) {
	// In a window with room for five rows of ten columns, the first text takes
	// three rows and one, and each line of the second takes three.
	const words = "one two three four five\nsix"
	const lines = "1aaa bbbb cccc dddd eeee\n2aaa bbbb cccc dddd eeee\n3aaa bbbb cccc dddd eeee"
	const onSecond = "cccc dddd \neeee\n|2aaa bbbb \ncccc dddd \neeee"
	const atEnd = "cccc dddd \neeee\n|3aaa bbbb \ncccc dddd \neeee"
	tests := []struct{ name, text, keys, want string }{
		{"rows", words, "", "|one two \nthree four \nfive\nsix"},
		{"down a line", words, "j", "one two \nthree four \nfive\n|six"},
		{"end of the line", words, "$", "one two \nthree four \nfiv|e\nsix"},

		{"down a row", words, "wgj", "one two \nthre|e four \nfive\nsix"},
		{"down to the next line", words, "3gj", "one two \nthree four \nfive\n|six"},
		{"past a short row and back", words, "3wgjgk", "one two \nthree |four \nfive\nsix"},
		{"up along the ends of rows", words, "$gk", "one two \nthree four| \nfive\nsix"},
		{"no row above", words, "wgkx", "one |wo \nthree four \nfive\nsix"},
		{"start of the row", words, "3wg0", "one two \n|three four \nfive\nsix"},
		{"end of the row", words, "wg$", "one two| \nthree four \nfive\nsix"},
		{"delete to the next row", words, "dgj", "|three four \nfive\nsix"},
		{"delete the rest of the row", words, "gjwdg$", "one two \nthree |five\nsix"},

		{"top of the file", lines, "", "|1aaa bbbb \ncccc dddd \neeee\n2aaa bbbb \ncccc dddd "},
		{"rows below stay visible", lines, "j", onSecond},
		{"end of the file", lines, "G", atEnd},
		{"scroll down a row", lines, "<C-e>", onSecond},
		{"scroll up a row", lines, "G<C-y>", "2aaa bbbb \ncccc dddd \n|eeee\n3aaa bbbb \ncccc dddd "},
		{"half a page", lines, "<C-d>", "1aaa bbbb \ncccc dddd \n|eeee\n2aaa bbbb \ncccc dddd "},
		{"page down", lines, "<C-f>", onSecond},
		{"page up", lines, "G<C-b>", onSecond},
		{"put the line at the top", lines, "Gkzt", onSecond},
		{"the line below to the top", lines, "z+", "cccc dddd \neeee\n|2aaa bbbb \ncccc dddd \neeee"},
		{"put the row in the middle", lines, "j$zz", "2aaa bbbb \ncccc dddd \neee|e\n3aaa bbbb \ncccc dddd "},
		{"put the row at the bottom", lines, "j$zb", "2aaa bbbb \ncccc dddd \neee|e\n3aaa bbbb \ncccc dddd "},
		{"top line shown", lines, "GH", onSecond},
		{"middle line shown", lines, "GkM", onSecond},
		{"last line shown", lines, "GL", atEnd},
		{"search preview undone", lines, "G/1aaa<Esc>", atEnd},
		{"turned off", lines, "G:set nowrap<Enter>", strings.Replace(lines, "3", "|3", 1)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := open(t, "|"+tt.text)
			e.Resize(11, 6)
			typeKeys(e, tt.keys)
			if got, _ := screen(e.View()); got != tt.want {
				t.Errorf("%q shows\n%s\nwant\n%s", tt.keys, got, tt.want)
			}
		})
	}
}

func TestCursorAt(t *testing.T) {
	const words = "one two three four five"
	tests := []struct {
		name, text, keys string
		w, h             int // of the window, with its status bar
		x, y             int
	}{
		{"start", words, "", 11, 6, 0, 0},
		{"another row", words, "$", 11, 6, 3, 2},
		{"typing at the end", words, "A", 11, 6, 4, 2},
		{"after a full row", "0123456789", "A", 11, 6, 10, 0},
		{"tiny window", "ab", "A", 1, 3, 0, 1},
		{"scrolled down", words, "$", 11, 2, 3, 0},
		{"not wrapped", words, ":set nowrap<Enter>$", 11, 6, 5, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := open(t, "|"+tt.text)
			e.Resize(tt.w, tt.h)
			typeKeys(e, tt.keys)
			if x, y := e.View().CursorAt(); x != tt.x || y != tt.y {
				t.Errorf("cursor at %d, %d; want %d, %d", x, y, tt.x, tt.y)
			}
		})
	}
}

func TestScrollingSideways(t *testing.T) {
	const text = "0123456789012345678901234567890123456789"
	tests := []struct {
		name, text, keys string
		left, col        int
	}{
		{"right", text, "zl", 1, 1},
		{"the cursor stays if it can", text, "5lzl", 1, 5},
		{"further", text, "5l3zl", 3, 5},
		{"and back", text, "5l8zl2zh", 6, 8},
		{"with the arrows", text, "5l4z<Right>z<Left>", 3, 5},
		{"as far back as it goes", text, "zl9zh", 0, 1},
		{"the cursor comes along", text, "20lzs9zh", 11, 20},
		{"and no further than it has to", text, "20lzs15zh", 5, 15},
		{"half a window", text, "zL", 5, 5},
		{"two halves, and one back", text, "2zLzH", 5, 10},
		{"the cursor at the left", text, "20lzs", 20, 20},
		{"the cursor at the right", text, "20lze", 10, 20},
		{"at the right, where there is enough room", text, "5lze", 0, 5},
		{"not past the end of the line", "0123456789\n" + text, "9l20zl", 0, 9},
		{"wide characters", "世世世世世世世世", "3zl", 3, 6},
		{"with a selection", text, "v2zl", 2, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := open(t, tt.text)
			e.Resize(11, 6)
			typeKeys(e, ":set nowrap<Enter>"+tt.keys)
			if v := e.View(); v.Left != tt.left || v.Cursor.Col != tt.col {
				t.Errorf("Left is %d and the cursor at %d, want %d and %d", v.Left, v.Cursor.Col, tt.left, tt.col)
			}
		})
	}
	runMessages(t, text, []messageTest{{"zl", "There's nothing to the side", true}})
}

func TestSidewaysScrolling(t *testing.T) {
	long := strings.Repeat("0123456789", 10)
	tests := []struct {
		name, text, keys string
		left             int
	}{
		{"fits", "short", "$", 0},
		{"last visible column", long, "39l", 0},
		{"first hidden column", long, "40l", 20},
		{"far right", long, "$", 79},
		{"back a little", long, "$h", 79},
		{"back to the start", long, "$0", 0},
		{"wide character at the edge", strings.Repeat("a", 39) + "世", "$", 19},
		{"wrapping again", long, "$:set wrap<Enter>", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := open(t, tt.text)
			typeKeys(e, ":set nowrap<Enter>"+tt.keys)
			if got := e.View().Left; got != tt.left {
				t.Errorf("Left = %d, want %d", got, tt.left)
			}
		})
	}
}

// These go by what is on screen. The window is 11 columns wide, one of which is
// for the cursor if lines wrap, so the rows are "one two", "three four", and "five".
func TestWithinRow(t *testing.T) {
	const long = "\t01234567890123456789"
	tests := []struct {
		name, text, keys, want string
	}{
		{"", "one two three fo|ur five", "g0", "one two |three four five"},
		{"", "one two three fo|ur five", "g<Home>", "one two |three four five"},
		{"", "one two |three four five", "g$", "one two three four| five"},
		{"", "one two |three four five", "g<End>", "one two three four| five"},
		{"", "one two three fo|ur five", "g^", "one two |three four five"},
		{"past the indentation", "  on|e", "g^", "  |one"},
		{"nothing but spaces", "|   ", "g^", "  | "},
		{"no text at all", "|", "g^gmg$g0", "|"},
		{"", "one two three fo|ur five", "gm", "one two three| four five"},
		{"a short row", "one two three four |five", "gm", "one two three four fiv|e"},
		{"up to the middle", "one two |three four five", "dgm", "one two | four five"},
		{"", "|one two three four five", "g<Down>", "one two |three four five"},
		{"", "one two three four |five", "2g<Up>", "|one two three four five"},
		{"up to the start", "one two three |four five", "dg0", "one two |four five"},

		{"to the edge of the window", "|" + long, ":set nowrap<Enter>$g0", "\t01234567890123|456789"},
		{"the middle of it", "|" + long, ":set nowrap<Enter>14lgm", "\t0123456789012|3456789"},
		{"the other edge", "|" + long, ":set nowrap<Enter>g$", "\t012345|67890123456789"},
		{"a character that is cut off", "|0123456世789012345", ":set nowrap<Enter>12lg0", "0123456世|789012345"},
	}
	for _, tt := range tests {
		t.Run(tt.keys+" "+tt.name, func(t *testing.T) {
			e := open(t, tt.text)
			e.Resize(11, 6)
			typeKeys(e, tt.keys)
			if got := marked(e); got != tt.want {
				t.Errorf("%q on %q\n got %q\nwant %q (Left is %d)", tt.keys, tt.text, got, tt.want, e.View().Left)
			}
		})
	}
}
