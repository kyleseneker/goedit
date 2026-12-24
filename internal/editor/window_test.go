package editor

import (
	"fmt"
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

func TestWindowMessages(t *testing.T) {
	runMessages(t, "a", []messageTest{
		{":close<Enter>", "This is the only window", true},
		{"<C-w>s<C-w>s<C-w>s<C-w>s", "Not enough room", true},
		{"<C-w>v<C-w>v<C-w>v<C-w>v", "Not enough room", true},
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
