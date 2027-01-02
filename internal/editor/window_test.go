package editor

import (
	"cmp"
	"fmt"
	"math/rand"
	"strings"
	"testing"
)

// layout draws the windows as a map, one letter each, with the focused one in
// capitals. Side-by-side windows are kept apart by "|".
func layout(e *Editor) string {
	rows := make([][]byte, e.height)
	for y := range rows {
		rows[y] = []byte(strings.Repeat("|", e.width))
	}
	for i, w := range e.Windows() {
		c := byte('a' + i)
		if w.Focused {
			c = byte('A' + i)
		}
		for y := w.Y; y < w.Y+w.H; y++ {
			for x := w.X; x < w.X+w.W; x++ {
				rows[y][x] = c
			}
		}
	}
	var out []string
	for _, r := range rows {
		out = append(out, string(r))
	}
	return strings.Join(out, " ")
}

func TestWindows(t *testing.T) {
	tests := []struct{ keys, want string }{
		{"", "AAAAAAAAAAAAA AAAAAAAAAAAAA AAAAAAAAAAAAA AAAAAAAAAAAAA"},
		{"<C-w>s", "AAAAAAAAAAAAA AAAAAAAAAAAAA bbbbbbbbbbbbb bbbbbbbbbbbbb"},
		{"<C-w>v", "AAAAAA|bbbbbb AAAAAA|bbbbbb AAAAAA|bbbbbb AAAAAA|bbbbbb"},
		{"<C-w><C-v>", "AAAAAA|bbbbbb AAAAAA|bbbbbb AAAAAA|bbbbbb AAAAAA|bbbbbb"},
		{":sp<Enter>", "AAAAAAAAAAAAA AAAAAAAAAAAAA bbbbbbbbbbbbb bbbbbbbbbbbbb"},
		{":vs<Enter>", "AAAAAA|bbbbbb AAAAAA|bbbbbb AAAAAA|bbbbbb AAAAAA|bbbbbb"},
		{"<C-w>v<C-w>s", "AAAAAA|cccccc AAAAAA|cccccc bbbbbb|cccccc bbbbbb|cccccc"},
		{"<C-w>s<C-w>v", "AAAAAA|bbbbbb AAAAAA|bbbbbb ccccccccccccc ccccccccccccc"},
		{"no room", "AAAAAAAAAAAAA AAAAAAAAAAAAA AAAAAAAAAAAAA AAAAAAAAAAAAA"},
		{"<C-w>s<C-w>s", "AAAAAAAAAAAAA AAAAAAAAAAAAA bbbbbbbbbbbbb bbbbbbbbbbbbb"},
		{"<C-w>v<C-w>v", "AAAAAA|bbbbbb AAAAAA|bbbbbb AAAAAA|bbbbbb AAAAAA|bbbbbb"},

		{"<C-w>s<C-w>w", "aaaaaaaaaaaaa aaaaaaaaaaaaa BBBBBBBBBBBBB BBBBBBBBBBBBB"},
		{"<C-w>s<C-w>w<C-w>w", "AAAAAAAAAAAAA AAAAAAAAAAAAA bbbbbbbbbbbbb bbbbbbbbbbbbb"},
		{"<C-w>s<C-w>p", "aaaaaaaaaaaaa aaaaaaaaaaaaa BBBBBBBBBBBBB BBBBBBBBBBBBB"},
		{"<C-w>s<C-w>j", "aaaaaaaaaaaaa aaaaaaaaaaaaa BBBBBBBBBBBBB BBBBBBBBBBBBB"},
		{"<C-w>s<C-w>j<C-w>k", "AAAAAAAAAAAAA AAAAAAAAAAAAA bbbbbbbbbbbbb bbbbbbbbbbbbb"},
		{"<C-w>s<C-w>k", "AAAAAAAAAAAAA AAAAAAAAAAAAA bbbbbbbbbbbbb bbbbbbbbbbbbb"},
		{"<C-w>v<C-w>l", "aaaaaa|BBBBBB aaaaaa|BBBBBB aaaaaa|BBBBBB aaaaaa|BBBBBB"},
		{"<C-w>v<C-w><Right><C-w><Left>", "AAAAAA|bbbbbb AAAAAA|bbbbbb AAAAAA|bbbbbb AAAAAA|bbbbbb"},
		{"<C-w>v<C-w>l<C-w><BS>", "AAAAAA|bbbbbb AAAAAA|bbbbbb AAAAAA|bbbbbb AAAAAA|bbbbbb"},

		{"<C-w>v<C-w>t", "AAAAAA|bbbbbb AAAAAA|bbbbbb AAAAAA|bbbbbb AAAAAA|bbbbbb"},
		{"<C-w>v<C-w>b", "aaaaaa|BBBBBB aaaaaa|BBBBBB aaaaaa|BBBBBB aaaaaa|BBBBBB"},
		{"<C-w>v<C-w>s<C-w>W", "aaaaaa|CCCCCC aaaaaa|CCCCCC bbbbbb|CCCCCC bbbbbb|CCCCCC"},
		{"<C-w>v<C-w>s2<C-w>w", "aaaaaa|cccccc aaaaaa|cccccc BBBBBB|cccccc BBBBBB|cccccc"},
		{"<C-w>v<C-w>s9<C-w>W", "aaaaaa|CCCCCC aaaaaa|CCCCCC bbbbbb|CCCCCC bbbbbb|CCCCCC"},

		{"<C-w>s<C-w>c", "AAAAAAAAAAAAA AAAAAAAAAAAAA AAAAAAAAAAAAA AAAAAAAAAAAAA"},
		{"<C-w>s:q<Enter>", "AAAAAAAAAAAAA AAAAAAAAAAAAA AAAAAAAAAAAAA AAAAAAAAAAAAA"},
		{"<C-w>v<C-w>s<C-w>c", "AAAAAA|bbbbbb AAAAAA|bbbbbb AAAAAA|bbbbbb AAAAAA|bbbbbb"},
		{"<C-w>v<C-w>s<C-w>l<C-w>q", "AAAAAAAAAAAAA AAAAAAAAAAAAA bbbbbbbbbbbbb bbbbbbbbbbbbb"},
		{"<C-w>v<C-w>s<C-w>o", "AAAAAAAAAAAAA AAAAAAAAAAAAA AAAAAAAAAAAAA AAAAAAAAAAAAA"},
	}
	for _, tt := range tests {
		t.Run(tt.keys, func(t *testing.T) {
			e := open(t, "one")
			e.Resize(13, 4)
			if tt.keys != "no room" {
				typeKeys(e, tt.keys)
			}
			if got := layout(e); got != tt.want {
				t.Errorf("got\n%s\nwant\n%s", got, tt.want)
			}
		})
	}
}

// sizes returns the size of each window, with the focused one in brackets.
func sizes(e *Editor) string {
	var all []string
	for _, w := range e.Windows() {
		s := fmt.Sprintf("%dx%d", w.W, w.H)
		if w.Focused {
			s = "[" + s + "]"
		}
		all = append(all, s)
	}
	return strings.Join(all, " ")
}

func TestWindowSizes(t *testing.T) {
	tests := []struct{ keys, want string }{
		{"<C-w>s<C-w>+", "[41x11] 41x9"},
		{"<C-w>s3<C-w>+", "[41x13] 41x7"},
		{"<C-w>s3<C-w>-", "[41x7] 41x13"},
		{"<C-w>s99<C-w>+", "[41x18] 41x2"},
		{"<C-w>s99<C-w>-", "[41x2] 41x18"},
		{"<C-w>s<C-w>j3<C-w>+", "41x7 [41x13]"},
		{"<C-w>s<C-w>j3<C-w>-", "41x13 [41x7]"},
		{"<C-w>s<C-w>_", "[41x18] 41x2"},
		{"<C-w>s5<C-w>_", "[41x6] 41x14"},
		{"<C-w>s5<C-w>_<C-w>=", "[41x10] 41x10"},
		{"<C-w>v<C-w>>", "[21x20] 19x20"},
		{"<C-w>v4<C-w><lt>", "[16x20] 24x20"},
		{"<C-w>v<C-w>|", "[35x20] 5x20"},
		{"<C-w>v10<C-w>|", "[10x20] 30x20"},
		{"<C-w>s<C-w>s<C-w>_", "[41x16] 41x2 41x2"},
		{"<C-w>s<C-w>s<C-w>j<C-w>_", "41x2 [41x16] 41x2"},
		{"<C-w>s<C-w>s<C-w>j9<C-w>+", "41x2 [41x16] 41x2"},
		{"<C-w>s<C-w>s4<C-w>+", "[41x10] 41x3 41x7"},
		{"a column in a row", "[20x13] 20x13 41x7"},
		{"room for the windows in it", "20x2 [20x2] 20x4 41x16"},
		{"<C-w>v<C-w>v<C-w>L", "13x20 13x20 [13x20]"},
		{"<C-w>v<C-w>s<C-w>H", "[13x20] 13x20 13x20"},
		{"<C-w>s<C-w>s2<C-w>_<C-w>v<C-w>s", "[20x2] 20x2 20x4 41x9 41x7"},
		{"splitting evens them out", "[41x6] 41x7 41x7"},
		{"and so does closing", "[41x10] 41x10"},
		{"5<C-w>s", "[41x6] 41x14"},
		{"5<C-w>v", "[5x20] 35x20"},
		{"5<C-w>n", "[41x6] 41x14"},
		{"9<C-w>s", "[41x10] 41x10"},
		{"only one", "[41x20]"},
		{"only the other way", "[20x20] 20x20"},
	}
	keys := map[string]string{
		"a column in a row":          "<C-w>s<C-w>v3<C-w>+",
		"room for the windows in it": "<C-w>s<C-w>v<C-w>s<C-w>l<C-w>j<C-w>_<C-w>k99<C-w>-",
		"splitting evens them out":   "<C-w>s5<C-w>+<C-w>s",
		"and so does closing":        "<C-w>s<C-w>s5<C-w>+<C-w>c",
		"only one":                   "<C-w>+<C-w>=",
		"only the other way":         "<C-w>v<C-w>+",
	}
	for _, tt := range tests {
		t.Run(tt.keys, func(t *testing.T) {
			e := open(t, "one")
			e.Resize(41, 20)
			typeKeys(e, cmp.Or(keys[tt.keys], tt.keys))
			if got := sizes(e); got != tt.want {
				t.Errorf("got %s, want %s", got, tt.want)
			}
		})
	}

	e := open(t, "one")
	e.Resize(41, 20)
	typeKeys(e, "<C-w>s5<C-w>+")
	if e.Resize(41, 40); sizes(e) != "[41x30] 41x10" {
		t.Errorf("in a larger terminal: %s", sizes(e))
	}
}

// Each window shows its own file, a to d, the last of them in the top window.
func TestMovingAmongWindows(t *testing.T) {
	const (
		column = ":e a<Enter>:sp b<Enter>:sp c<Enter>"    // [c] b a
		mixed  = ":e a<Enter>:sp b<Enter>:vs c<Enter>"    // [c] and b in a row above a
		three  = column + "<C-w>b<C-w>t"                  // the same, coming from a
		nested = mixed + "<C-w>j:vs d<Enter><C-w>t<C-w>l" // c [b] above d a
	)
	tests := []struct{ name, keys, want string }{
		{"swap with the next", column + "<C-w>x", "[b] c a"},
		{"swap the last with the one before", column + "<C-w>b<C-w>x", "c a [b]"},
		{"swap with one by number", column + "3<C-w>x", "[a] b c"},
		{"swap with itself", column + "1<C-w>x", "[c] b a"},
		{"swap with one that isn't there", column + "9<C-w>x", "[c] b a"},
		{"swap only in the row", mixed + "<C-w>x", "[b] c a"},
		{"swap with a row", mixed + "<C-w>j<C-w>x", "a [c] b"},
		{"there and back", column + "<C-w>x<C-w>x", "[c] b a"},
		{"ends a selection", column + "v<C-w>xx", "[b] c a"},
		{"rotate", column + "<C-w>r", "a [c] b"},
		{"rotate twice", column + "2<C-w>r", "b a [c]"},
		{"rotate all the way", column + "3<C-w>r", "[c] b a"},
		{"rotate back", column + "<C-w>R", "b a [c]"},
		{"rotate back further", column + "5<C-w>R", "a [c] b"},
		{"rotate a row", nested + "<C-w>r", "[b] c d a"},
		{"rotate what's in rows", mixed + "<C-w>j<C-w>r", "[a] c b"},
		{"further down", column + "2<C-w>j", "c b [a]"},
		{"as far down as there are", column + "9<C-w>j", "c b [a]"},
		{"alone", ":e a<Enter><C-w>x<C-w>r<C-w>R<C-w>p", "[a]"},

		{"the last one used", three + "<C-w>p", "c b [a]"},
		{"and back", three + "<C-w>p<C-w>p", "[c] b a"},
		{"the one it was split from", column + "<C-w>p", "c [b] a"},
		{"after splitting", three + ":sp d<Enter><C-w>p", "d [c] b a"},
		{"after rotating", three + "<C-w>r<C-w>p", "[a] c b"},
		{"after swapping", three + "<C-w>x<C-w>p", "b [c] a"},
		{"after moving it to the edge", three + "<C-w>J<C-w>p", "b [a] c"},
		{"after there was no room", three + "<C-w>s<C-w>s<C-w>s<C-w>s<C-w>c<C-w>c<C-w>c<C-w>p", "c b [a]"},
		{"after one between them is gone", three + ":sp d<Enter><C-w>p:q<Enter><C-w>p", "[d] b a"},
		{"after closing", three + "<C-w>j<C-w>c<C-w>p", "[c] a"},
		{"by way of a command", three + "<C-w>j:q<Enter><C-w>p<C-w>p", "c [a]"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := workspace(t)
			e.Resize(40, 12)
			typeKeys(e, tt.keys)
			var got []string
			for _, w := range e.Windows() {
				name := w.View.Name()
				if w.Focused {
					name = "[" + name + "]"
				}
				got = append(got, name)
			}
			if s := strings.Join(got, " "); s != tt.want {
				t.Errorf("got %s, want %s", s, tt.want)
			}
		})
	}
}

// A window takes its size along to where it goes.
func TestSizesMoveAlong(t *testing.T) {
	e := open(t, "one")
	e.Resize(41, 20)
	typeKeys(e, "<C-w>s5<C-w>_<C-w>x")
	if got, want := sizes(e), "[41x14] 41x6"; got != want {
		t.Errorf("swapped: got %s, want %s", got, want)
	}
	typeKeys(e, "<C-w>r")
	if got, want := sizes(e), "41x6 [41x14]"; got != want {
		t.Errorf("rotated: got %s, want %s", got, want)
	}
}

func TestMoveToEdge(t *testing.T) {
	tests := []struct{ keys, want string }{
		{"<C-w>s<C-w>H", "AAAAAA|bbbbbb AAAAAA|bbbbbb AAAAAA|bbbbbb AAAAAA|bbbbbb"},
		{"<C-w>s<C-w>L", "aaaaaa|BBBBBB aaaaaa|BBBBBB aaaaaa|BBBBBB aaaaaa|BBBBBB"},
		{"<C-w>v<C-w>K", "AAAAAAAAAAAAA AAAAAAAAAAAAA bbbbbbbbbbbbb bbbbbbbbbbbbb"},
		{"<C-w>v<C-w>J", "aaaaaaaaaaaaa aaaaaaaaaaaaa BBBBBBBBBBBBB BBBBBBBBBBBBB"},
		{"<C-w>s<C-w>J", "aaaaaaaaaaaaa aaaaaaaaaaaaa BBBBBBBBBBBBB BBBBBBBBBBBBB"},
		{"<C-w>s<C-w>v<C-w>H", "AAAAAA|bbbbbb AAAAAA|bbbbbb AAAAAA|cccccc AAAAAA|cccccc"},
		{"<C-w>v<C-w>s<C-w>l<C-w>J", "aaaaaa|CCCCCC aaaaaa|CCCCCC bbbbbb|CCCCCC bbbbbb|CCCCCC"}, // no room
		{"<C-w>H", "AAAAAAAAAAAAA AAAAAAAAAAAAA AAAAAAAAAAAAA AAAAAAAAAAAAA"},
	}
	for _, tt := range tests {
		t.Run(tt.keys, func(t *testing.T) {
			e := open(t, "one")
			e.Resize(13, 4)
			if typeKeys(e, tt.keys); layout(e) != tt.want {
				t.Errorf("got\n%s\nwant\n%s", layout(e), tt.want)
			}
		})
	}
}

// Whatever happens to them, the windows cover the screen but for the columns
// between them, and none gets too small.
func TestWindowsFillTheScreen(t *testing.T) {
	keys := strings.Fields("s v s v c h j k l w + - 9+ 9- > < 9> 9< _ | 4_ 9| = H J K L o n")
	r := rand.New(rand.NewSource(1))
	for range 200 {
		e := open(t, "one")
		e.Resize(60, 30)
		typed := ""
		for range 25 {
			k := keys[r.Intn(len(keys))]
			count := strings.TrimRight(k, "+-<>_|")
			if k != "" && k[0] >= '0' && k[0] <= '9' {
				k = count + "<C-w>" + strings.TrimPrefix(k, count)
			} else {
				k = "<C-w>" + k
			}
			typed += k
			typeKeys(e, k)
		}
		area, apart := 0, strings.Count(layout(e), "|")
		for _, w := range e.Windows() {
			area += w.W * w.H
			if w.W < minWidth || w.H < minHeight {
				t.Errorf("%s: a window of %dx%d", typed, w.W, w.H)
			}
		}
		if area+apart != 60*30 {
			t.Errorf("%s: the windows cover %d, and %d are between them", typed, area, apart)
		}
	}
}

func TestWindowMessages(t *testing.T) {
	runMessages(t, "a", []messageTest{
		{":close<Enter>", "This is the only window", true},
		{strings.Repeat("<C-w>s", 20), "Not enough room", true},
		{strings.Repeat("<C-w>v", 20), "Not enough room", true},
	})
}

// Panes that end up divided the same way as the one around them share its
// space equally.
func TestClosingEvensOutWindows(t *testing.T) {
	e := open(t, "a")
	e.Resize(20, 30)
	// Three rows, the first of them two columns, and then a further split of
	// the first column. Closing the second column leaves four equal rows.
	typeKeys(e, "<C-w>s<C-w>s<C-w>v<C-w>s<C-w>l<C-w>c")
	got := ""
	for _, w := range e.Windows() {
		got += fmt.Sprintf("%dx%d ", w.W, w.H)
	}
	if want := "20x7 20x8 20x7 20x8 "; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
	typeKeys(e, "<C-w>c<C-w>c<C-w>c")
	if n := len(e.Windows()); n != 1 {
		t.Errorf("%d windows left", n)
	}
}

func TestTwoWindowsOnOneFile(t *testing.T) {
	e := open(t, numbered(100))
	typeKeys(e, "50G<C-w>s<C-w>jggOnew<Esc>")
	top, bottom := e.Windows()[0].View, e.Windows()[1].View
	if top.Cursor.Line != 50 || top.Line(50) != "50" {
		t.Errorf("the other window's cursor moved to %q", top.Line(top.Cursor.Line))
	}
	if bottom.Cursor.Line != 0 {
		t.Errorf("this window's cursor is on line %d", bottom.Cursor.Line+1)
	}
	typeKeys(e, ":%d<Enter>")
	if top.Cursor.Line != 0 || top.Top != 0 {
		t.Errorf("with no text left, the other window is on line %d", top.Cursor.Line+1)
	}
}

func TestWindowsAndFiles(t *testing.T) {
	tests := []struct {
		name, keys string
		showing    string // the file in each window, with the focused one in brackets
		total      int
		quit       bool
	}{
		{"a new file", ":e a<Enter><C-w>n", "[[No Name]] a", 2, false},
		{"with a command", ":e a<Enter>:vnew<Enter>", "[[No Name]] a", 2, false},
		{"with a name", ":e a<Enter>:new b<Enter>", "[b] a", 2, false},
		{"split onto another file", ":e a<Enter>:sp b<Enter>", "[b] a", 2, false},
		{"vertical", ":e a<Enter>:vs b<Enter>", "[b] a", 2, false},
		{"file already in a window", ":e a<Enter>:sp b<Enter>:e a<Enter>", "[a] a", 2, false},
		{"quit closes one window", ":e a<Enter>:sp b<Enter>:q<Enter>", "[a]", 2, false},
		{"wq closes one window", ":e a<Enter>:sp b<Enter>x:wq<Enter>", "[a]", 2, false},
		{"x closes one window", ":e a<Enter>:sp b<Enter>:x<Enter>", "[a]", 2, false},
		{"unsaved text survives its window", ":e a<Enter>:sp b<Enter>x:q<Enter>:q<Enter>", "[b]", 2, false},
		{"quit all", ":e a<Enter>:sp b<Enter>:qa<Enter>", "[b] a", 2, true},
		{"quit all goes to unsaved text", ":e a<Enter>x:sp b<Enter>:qa<Enter>", "b [a]", 2, false},
		{"closing a file shown twice", ":e a<Enter>:e b<Enter><C-w>s:bd<Enter>", "[a] a", 1, false},
		{"an unused file still on screen", "<C-w>s:e a<Enter>", "[a] [No Name]", 2, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := workspace(t)
			typeKeys(e, tt.keys)
			var got []string
			for _, w := range e.Windows() {
				name := w.View.Name()
				if w.Focused {
					name = "[" + name + "]"
				}
				got = append(got, name)
			}
			if s := strings.Join(got, " "); s != tt.showing {
				t.Errorf("showing %s, want %s", s, tt.showing)
			}
			if _, total := e.Files(); total != tt.total || e.Quitting() != tt.quit {
				t.Errorf("%d files open, quitting %v; want %d, %v", total, e.Quitting(), tt.total, tt.quit)
			}
		})
	}
}

func TestWindowKeysWithASelection(t *testing.T) {
	tests := []struct {
		keys string
		mode Mode
		want string // the sizes of the windows
	}{
		{"<C-w>svl<C-w>j", Normal, "41x10 [41x10]"},
		{"<C-w>svl<C-w>p", Normal, "41x10 [41x10]"},
		{"<C-w>svl<C-w>c", Normal, "[41x20]"},
		{"vl<C-w>s", Normal, "[41x10] 41x10"},
		{"<C-w>svl3<C-w>+", Visual, "[41x13] 41x7"},
		{"<C-w>svl<C-w>H", Visual, "[20x20] 20x20"},
	}
	for _, tt := range tests {
		e := open(t, "|abc")
		e.Resize(41, 20)
		typeKeys(e, tt.keys)
		if got := sizes(e); got != tt.want || e.Mode() != tt.mode {
			t.Errorf("%s gives %s in %v mode, want %s in %v mode", tt.keys, got, e.Mode(), tt.want, tt.mode)
		}
		if typeKeys(e, "<Esc>gvd"); tt.mode == Visual && marked(e) != "|c" {
			t.Errorf("after %s, the selection has become something else: %q", tt.keys, marked(e))
		}
	}
}

func TestLeavingAWindowEndsSelection(t *testing.T) {
	e := open(t, "|abc")
	typeKeys(e, "<C-w>svl")
	e.reveal(e.files[0])
	if e.Mode() != Normal {
		t.Errorf("still in %v mode", e.Mode())
	}
}

func TestGutter(t *testing.T) {
	tests := []struct {
		set    string
		lines  int
		width  int
		gutter int
	}{
		{"nonu", 5, 40, 0},
		{"nu", 5, 40, 4},
		{"rnu nonu", 5, 40, 4},
		{"nu", 12345, 40, 6},
		{"nu", 5, 13, 0}, // too narrow
	}
	for _, tt := range tests {
		e := open(t, strings.Repeat("\n", tt.lines))
		e.Execute("set " + tt.set)
		e.Resize(tt.width, 10)
		if got := e.View().Gutter; got != tt.gutter {
			t.Errorf(":set %s with %d lines in %d columns gave a gutter of %d, want %d", tt.set, tt.lines, tt.width, got, tt.gutter)
		}
	}
}
