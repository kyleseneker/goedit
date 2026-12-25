package tui

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v3/vt"

	"github.com/kyleseneker/goedit/internal/editor"
)

func show(t *testing.T, w, h int, content, keys string) *terminal {
	t.Helper()
	term := newTerminal(t, w, h, content)
	draw(term.screen, term.ed) // sets the size before any keys arrive
	for _, k := range editor.ParseKeys(keys) {
		term.ed.HandleKey(k)
	}
	draw(term.screen, term.ed)
	term.screen.Show()
	return term
}

func TestScreen(t *testing.T) {
	const message = `"f" 1 line`
	tests := []struct {
		name, content, keys string
		w, h                int
		want                []string
		x, y                int // cursor
	}{
		{"text and tildes", "one\n", "l", 30, 5, []string{
			"  1 one", "~", "~", " NORMAL  f            1/1:2", "",
		}, 5, 0},
		{"opening message", "one\n", "", 30, 3, []string{
			"  1 one", " NORMAL  f            1/1:1", message,
		}, 4, 0},
		{"tabs", "\tx\n", "l", 30, 3, []string{
			"  1     x", " NORMAL  f            1/1:5", "",
		}, 8, 0},
		{"wide characters", "世界x\n", "ll", 30, 3, []string{
			"  1 世界x", " NORMAL  f            1/1:5", "",
		}, 8, 0},
		{"control characters are made visible", "\x1b[31m\x9b\u202e\n", "l", 30, 3, []string{
			"  1 ^[[31m<9b><202e>", " NORMAL  f            1/1:3", "",
		}, 6, 0},
		{"insert mode", "one\n", "ix", 30, 3, []string{
			"  1 xone", " INSERT  f +          1/1:2", "",
		}, 5, 0},
		{"half-typed command", "one\n", "2d", 30, 3, []string{
			"  1 one", " NORMAL  f        2d  1/1:1", "",
		}, 4, 0},
		{"recording", "one\n", "qa", 40, 3, []string{
			"  1 one", " NORMAL  f        recording @a  1/1:1", "",
		}, 4, 0},
		{"unusual format", "one\r\n", "l", 30, 3, []string{
			"  1 one", " NORMAL  f      crlf  1/1:2", "",
		}, 5, 0},
		{"command line", "one\n", ":ab<Left>", 30, 3, []string{
			"  1 one", " NORMAL  f            1/1:1", ":ab",
		}, 2, 2},
		{"long command line", "one\n", ":abcdefghijklmno", 14, 3, []string{
			"  1 one", " NORMAL  f", "cdefghijklmno",
		}, 13, 2},
		{"error", "one\n", "p", 34, 3, []string{
			"  1 one", " NORMAL  f                1/1:1", `Nothing in register "`,
		}, 4, 0},
		{"no line numbers", "one\n", ":set nonu<Enter>", 30, 3, []string{
			"one", " NORMAL  f            1/1:1", "",
		}, 0, 0},
		{"relative numbers", "a\nb\nc\n", ":set rnu<Enter>j", 30, 5, []string{
			"  1 a", "  2 b", "  1 c", " NORMAL  f            2/3:1", "",
		}, 4, 1},
		{"only relative numbers", "a\nb\n", ":set rnu nonu<Enter>j", 30, 4, []string{
			"  1 a", "  0 b", " NORMAL  f            2/2:1", "",
		}, 4, 1},
		{"narrow window drops numbers", "one\n", "l", 12, 3, []string{
			"one", " NORMAL  f", "",
		}, 1, 0},
		{"scrolled sideways", "0123456789abcdefghijklmnop\n", ":set nowrap<Enter>$", 24, 3, []string{
			"  1 fghijklmnop", " NORMAL  f     1/1:26", "",
		}, 14, 0},
		{"cut off at the right", "0123456789abcdefghijklmnop\n", ":set nowrap<Enter>", 24, 3, []string{
			"  1 0123456789abcdefghij", " NORMAL  f      1/1:1", "",
		}, 4, 0},
		{"wrapped", "one two three four five\nsix\n", "$", 18, 6, []string{
			"  1 one two three", "    four five", "  2 six", "~", " NORMAL  f 1/2:23", "",
		}, 12, 1},
		{"wide character cut by the edge", "世世世世世世世世世世世\n", ":set nonu nowrap<Enter>8l", 15, 3, []string{
			" 世世世世世世", " NORMAL  f", "",
		}, 7, 0},
		{"unnamed", "one\n", ":enew<Enter>", 40, 3, []string{
			"  1", " NORMAL  [No Name]  [2/2]        1/1:1", "",
		}, 4, 0},
		{"two files", "one\n", ":enew<Enter>:bp<Enter>", 40, 3, []string{
			"  1 one", " NORMAL  f  [1/2]               1/1:1", message,
		}, 4, 0},
		{"side by side", "one\ntwo\n", ":set nonu<Enter><C-w>vj", 41, 5, []string{
			"one                 │one", "two                 │two", "~                   │~",
			" NORMAL  f 2/2:1 │ f 1/2:1", "",
		}, 0, 1},
		{"one above the other", "one\ntwo\n", "<C-w>s<C-w>jl", 30, 6, []string{
			"  1 one", " f" + strings.Repeat(" ", 22) + "1/2:1", "  1 one", "  2 two", " NORMAL  f            1/2:2", "",
		}, 5, 2},
		{"question", "aXbX\n", ":s/X/Y/gc<Enter>", 70, 4, []string{
			"  1 aXbX", "~", " NORMAL  f 1/1:2", "Replace with Y? (y)es (n)o (a)ll (l)ast (q)uit",
		}, 47, 3},
		{"typing over", "one\n", "Ra", 30, 3, []string{
			"  1 ane", " REPLACE  f +          1/1:2", "",
		}, 5, 0},
		{"compared", "one\n", ":diff tui.go<Enter>", 45, 3, []string{
			"  1▎one", " NORMAL  f  [compared with tui.go]      1/1:1", "1 difference from tui.go (]c goes to the next",
		}, 4, 0},
		{"tiny", "one\n", "", 1, 1, []string{`"`}, 0, 0},
		{"very short", "one\n", "", 20, 2, []string{" NORMAL  f  1/1:1", message}, 4, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			term := show(t, tt.w, tt.h, tt.content, tt.keys)
			// Compare the status bar with its padding squeezed out, since only
			// the order of its parts matters.
			squeeze := func(rows []string) []string {
				rows = slices.Clone(rows)
				if i := len(rows) - 2; i >= 0 {
					rows[i] = strings.Join(strings.Fields(rows[i]), " ")
				}
				return rows
			}
			want := squeeze(tt.want)
			var got []string
			ok := func() bool { got = squeeze(term.rows()); return slices.Equal(got, want) }
			eventually(t, "the screen", ok)
			if !ok() {
				t.Errorf("screen shows\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
			}
			if tt.h < 3 {
				return // there is nowhere for the cursor to go
			}
			at := vt.Coord{X: vt.Col(tt.x), Y: vt.Row(tt.y)}
			eventually(t, "the cursor", func() bool { return term.Pos() == at })
			if got := term.Pos(); got != at {
				t.Errorf("cursor at %v, want %v", got, at)
			}
		})
	}
}

func TestHighlighting(t *testing.T) {
	// Each character of the styles describes one column: "." is plain, "s"
	// selected, "f" found, "e" a stand-in for something unprintable.
	tests := []struct{ name, content, keys, want string }{
		{"nothing", "one\n", "", "....."},
		{"characters", "one two\n", "wve", "....sss.."},
		{"line break", "ab\ncd\n", "v$", "sss.."},
		{"block", "abcd\nefgh\n", "l<C-v>jl", ".ss.."},
		{"lines", "ab\ncd\n", "V", "sss.."},
		{"found", "aXbX\n", "/X<Enter>", ".f.f."},
		{"selection wins", "aXbX\n", "/X<Enter>v", ".s.f."},
		{"stand-in", "a\x01b\n", "", ".ee.."},
		{"tab", "a\tb\n", "lv", ".sss."},
		{"wrapped", "aaaa bbbb cccc dddd eeee\n", "V", "ssssssssssssssssssss"},
		{"empty matches", "ab\n", "/x*<Enter>", "....."},
		{"what a question is about", "aXbX\n", ":s/X/Y/gc<Enter>", ".s.f."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			term := show(t, 20, 4, tt.content, ":set nonu<Enter>"+tt.keys)
			look := func() string {
				s := ""
				for x := range len(tt.want) {
					st := term.GetCell(vt.Coord{X: vt.Col(x)}).S
					switch {
					case st.Attr()&vt.Reverse != 0:
						s += "s"
					case st.Bg() == found.GetBackground():
						s += "f"
					case st.Fg() == escaped.GetForeground():
						s += "e"
					default:
						s += "."
					}
				}
				return s
			}
			eventually(t, "the styles", func() bool { return look() == tt.want })
			if got := look(); got != tt.want {
				t.Errorf("got %s, want %s", got, tt.want)
			}
		})
	}
}

func TestSyntaxColors(t *testing.T) {
	// Each digit is the terminal color of a column; "d" is dim and "B" bold.
	tests := []struct{ name, content, keys, want string }{
		{"off by default for plain text", "if 1\n", "", "...."},
		{"code", "if x(1, \"a\") // b\n", ":set ft=go<Enter>", "55.4.3..222..dddd"},
		{"turned off", "if 1\n", ":set ft=go nosyn<Enter>", "...."},
		{"heading", "# a\n", ":set ft=markdown<Enter>", "BBB"},
		{"stand-ins stay visible", "\"\x01\"\n", ":set ft=go<Enter>", "2112"},
		{"scrolled sideways", "if 123456789012345678 \"a\"\n", ":set ft=go nowrap<Enter>$", "3333333.222"},
		{"wrapped", `x "aaa bbb ccc ddd eee fff ggg hhh iii jjj" 1`, ":set ft=go<Enter>$", "22222222222222222222"},
		{"updated while typing", "if a\n", ":set ft=go<Enter>i\"<Esc>", "22222"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			term := show(t, 20, 4, tt.content, ":set nonu<Enter>"+tt.keys)
			look := func() string {
				s := ""
				for x := range len(tt.want) {
					st := term.GetCell(vt.Coord{X: vt.Col(x)}).S
					ch := "."
					if st.Attr()&vt.Bold != 0 {
						ch = "B"
					} else if st.Attr()&vt.Dim != 0 {
						ch = "d"
					} else {
						for n := range 7 { // 7 is the default
							if st.Fg() == colored(n).GetForeground() {
								ch = strconv.Itoa(n)
							}
						}
					}
					s += ch
				}
				return s
			}
			eventually(t, "the colors", func() bool { return look() == tt.want })
			if got := look(); got != tt.want {
				t.Errorf("got %s, want %s", got, tt.want)
			}
		})
	}
}

// Without colors, whatever matters still has to stand out.
func TestNoColor(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	// "r" is reversed, "u" underlined, and "B" and "d" are bold and dim.
	tests := []struct {
		name string
		term *terminal
		y    int
		want string
	}{
		{"found", show(t, 20, 4, "aXbX\n", ":set nonu<Enter>/X<Enter>"), 0, ".r.r."},
		{"selected", show(t, 20, 4, "abcd\n", ":set nonu<Enter>lvl"), 0, ".rr.."},
		{"stand-in", show(t, 20, 4, "a\x01b\n", ":set nonu<Enter>"), 0, "....."},
		{"code", show(t, 20, 4, "if 1 // a\n", ":set nonu ft=go<Enter>"), 0, ".....dddd."},
		{"problem", showCode(t, 40, 6, "one\ntwo\nthree\n", undefined, "", map[string]string{}), 0, "....uuu"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got string
			look := func() string {
				got = ""
				blank := tt.term.GetCell(vt.Coord{X: 19}).S
				for x := range len(tt.want) {
					st := tt.term.GetCell(vt.Coord{X: vt.Col(x), Y: vt.Row(tt.y)}).S
					if st.Fg() != blank.Fg() || st.Bg() != blank.Bg() {
						got += "?" // a color
						continue
					}
					switch a := st.Attr(); {
					case a&vt.Reverse != 0:
						got += "r"
					case a&vt.Underline != 0:
						got += "u"
					case a&vt.Bold != 0:
						got += "B"
					case a&vt.Dim != 0:
						got += "d"
					default:
						got += "."
					}
				}
				return got
			}
			if eventually(t, "the styles", func() bool { return look() == tt.want }); got != tt.want {
				t.Errorf("got %s, want %s", got, tt.want)
			}
		})
	}
}

func TestShorten(t *testing.T) {
	tests := []struct {
		s    string
		room int
		want string
	}{
		{"short", 10, "short"},
		{"internal/editor/view.go", 10, "…r/view.go"},
		{"internal/editor/view.go", 0, "…view.go"},
		{"世界世界世界", 8, "…界世界"},
	}
	for _, tt := range tests {
		if got := shorten(tt.s, tt.room); got != tt.want {
			t.Errorf("shorten(%q, %d) = %q, want %q", tt.s, tt.room, got, tt.want)
		}
	}
}

func TestSigns(t *testing.T) {
	tests := []struct {
		name, before, content string
		w                     int
		want                  []string
		color                 int
	}{
		{"added", "one\n", "one\ntwo\n", 30, []string{"  1 one", "  2▎two"}, 2},
		{"changed, on every row", "one\nx\n", "one\ntwo two two\n", 14, []string{"  1 one", "  2▎two two", "   ▎two"}, 4},
		{"removed, on the last row", "two two two\nx\nend\n", "two two two\nend\n", 14, []string{"  1 two two", "   ▁two", "  2 end"}, 1},
		{"removed at the start", "x\ntwo two two\n", "two two two\n", 14, []string{"  1▔two two", "    two"}, 1},
		{"no line numbers", "x\n", "one\n", 12, []string{"one"}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			term := newTerminal(t, tt.w, 6, tt.content)
			term.ed.GitCopy = func(string) ([]byte, bool) { return []byte(tt.before), true }
			term.ed.Refresh()
			for range 2 { // what Git has, and what is on disk
				term.ed.Do(<-term.ed.Tasks())
			}
			draw(term.screen, term.ed)
			term.screen.Show()
			var got []string
			ok := func() bool { got = term.rows()[:len(tt.want)]; return slices.Equal(got, tt.want) }
			if eventually(t, "the screen", ok); !ok() {
				t.Errorf("screen shows\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(tt.want, "\n"))
			}
			for y, row := range tt.want {
				if tt.color == 0 || !strings.ContainsAny(row, "▎▁▔") {
					continue
				}
				if st := term.GetCell(vt.Coord{X: 3, Y: vt.Row(y)}).S; st.Fg() != colored(tt.color).GetForeground() {
					t.Errorf("the sign on row %d is in %v", y, st.Fg())
				}
			}
		})
	}
}
