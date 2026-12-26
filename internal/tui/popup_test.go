package tui

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/vt"

	"github.com/kyleseneker/goedit/internal/editor"
)

// showSlowly types keys, letting the background finish after each.
func showSlowly(t *testing.T, w, h int, content, keys string) *terminal {
	t.Helper()
	term := show(t, w, h, content, "")
	for _, k := range editor.ParseKeys(keys) {
		term.ed.HandleKey(k)
		for p := term.ed.Picker(); p != nil; {
			if _, _, busy := p.Count(); !busy {
				break
			}
			term.ed.Do(<-term.ed.Tasks())
		}
	}
	draw(term.screen, term.ed)
	term.screen.Show()
	return term
}

// The preview points out what was found, over the colors of the code, and even
// where it goes past the end of a line.
func TestPreviewColors(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile("main.go", []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	term := showSlowly(t, 100, 14, "one\n", " /main")
	tests := []struct {
		what string
		x, y int
		want tcell.Style
	}{
		{"what was found, in the chosen row", 25, 3, selected.Foreground(colored(4).GetForeground()).Bold(true)},
		{"code in the preview", 51, 2, colored(5)},
		{"the match in the preview", 59, 2, found},
	}
	for _, tt := range tests {
		at := vt.Coord{X: vt.Col(tt.x), Y: vt.Row(tt.y)}
		same := func() bool {
			st := term.GetCell(at).S
			return tt.want.GetForeground() == st.Fg() || tt.want == found && st.Bg() == found.GetBackground()
		}
		eventually(t, tt.what, same)
	}
}

// While files are still being found there is a sign of it, and no preview.
func TestBusyPicker(t *testing.T) {
	t.Chdir(t.TempDir())
	term := show(t, 100, 14, "one\n", "<C-p>")
	eventually(t, "the list", func() bool { return strings.Contains(term.row(2), "> ") && strings.Contains(term.row(2), "0/0…") })
	term.ed.Do(<-term.ed.Tasks())
}

// A list to agree to says what Enter does where others have a place to type.
func TestAgreeing(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, name := range []string{"a", "b"} {
		if err := os.WriteFile(name, []byte("one\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	term := show(t, 100, 9, "one\n", " Rone<Enter>two<Enter>")
	for term.ed.Picker() == nil {
		term.ed.Do(<-term.ed.Tasks())
	}
	draw(term.screen, term.ed)
	term.screen.Show()
	want := []string{
		"  1 one",
		"~    ╭─ Replace one with two ────────────────────╮╭─ a ───────────────────────────────────────╮",
		"~    │Enter changes 2 places in 2 files, Esc none││two                                        │",
		"~    │a:1: two                                   ││                                           │",
		"~    │b:1: two                                   ││                                           │",
		"~    │                                           ││                                           │",
		"~    ╰───────────────────────────────────────────╯╰───────────────────────────────────────────╯",
	}
	hidden := vt.Coord{X: 99, Y: 8} // the cursor goes in the corner
	eventually(t, "the list", func() bool { return slices.Equal(term.rows()[:len(want)], want) && term.Pos() == hidden })
}

func TestPopups(t *testing.T) {
	tests := []struct {
		name, keys string
		w, h       int
		want       []string
	}{
		{"files", "<C-p>ma", 44, 12, []string{
			"  1 one",
			"~ ╭─ Files in work ─────────────────────╮",
			"~ │> ma                              1/2│",
			"~ │main.go                              │",
			"~ │                                     │",
			"~ │                                     │",
			"~ │                                     │",
			"~ │                                     │",
			"~ ╰─────────────────────────────────────╯",
			"~",
			" NORMAL  f                            1/1:1", "",
		}},
		{"preview", " /main", 100, 9, []string{
			"  1 one",
			"~    ╭─ Search in work ──────────────────────────╮╭─ main.go ─────────────────────────────────╮",
			"~    │> main                                  3/3││package main                               │",
			"~    │main.go:1: package main                    ││                                           │",
			"~    │main.go:3: func main() {}                  ││func main() {}                             │",
			"~    │notes.txt:2: main idea                     ││                                           │",
			"~    ╰───────────────────────────────────────────╯╰───────────────────────────────────────────╯",
			" NORMAL  f" + strings.Repeat(" ", 84) + "1/1:1", "",
		}},
		{"menu", " ", 60, 25, []string{
			"  1 one              ╭─────────────────────────────────────╮",
			"~                    │ f  find a file                      │",
			"~                    │ o  open a recent file               │",
			"~                    │ b  switch to an open file           │",
			"~                    │ /  search the project               │",
			"~                    │ *  search the project for this word │",
			"~                    │ R  replace in the project           │",
			"~                    │ s  go to a name in this file        │",
			"~                    │ S  go to a name in the project      │",
			"~                    │ d  list problems                    │",
			"~                    │ a  fix or improve this              │",
			"~                    │ r  rename this                      │",
			"~                    │ u  undo a change to several files   │",
			"~                    │ =  format the file                  │",
			"~                    │ m  build the project                │",
			"~                    │ t  run the tests                    │",
			"~                    │ c  show what was here before        │",
			"~                    │ z  take back the change here        │",
			"~                    │ g  stage the change here            │",
			"~                    │ w  who last changed this line       │",
			"~                    │ ?  find help                        │",
			"~                    │ '  back to the last list            │",
			"~                    ╰─────────────────────────────────────╯",
			" NORMAL  f                                            1/1:1", "",
		}},
		{"menu with less height", " ", 80, 15, []string{
			"  1╭───────────────────────────────────────────────────────────────────────────╮",
			"~  │ f  find a file                        u  undo a change to several files   │",
			"~  │ o  open a recent file                 =  format the file                  │",
			"~  │ b  switch to an open file             m  build the project                │",
			"~  │ /  search the project                 t  run the tests                    │",
			"~  │ *  search the project for this word   c  show what was here before        │",
			"~  │ R  replace in the project             z  take back the change here        │",
			"~  │ s  go to a name in this file          g  stage the change here            │",
			"~  │ S  go to a name in the project        w  who last changed this line       │",
			"~  │ d  list problems                      ?  find help                        │",
			"~  │ a  fix or improve this                '  back to the last list            │",
			"~  │ r  rename this                                                            │",
			"~  ╰───────────────────────────────────────────────────────────────────────────╯",
			" NORMAL  f" + strings.Repeat(" ", 64) + "1/1:1", "",
		}},
		{"menu without room", " ", 12, 4, []string{"one", "~", " NORMAL  f", ""}},
		{"narrow", " /main", 24, 9, []string{
			"  1 one",
			"~╭─ Search in work ──╮",
			"~│> main          3/3│",
			"~│main.go:1: package │",
			"~│main.go:3: func mai│",
			"~│notes.txt:2: main i│",
			"~╰───────────────────╯",
			" NORMAL  f        1/1:1", "",
		}},
		{"tiny", "<C-p>", 10, 5, []string{"╭─ Files ╮", "│>    2/2│", "│main.go │", "╰────────╯", ""}},
		{"no room at all", "<C-p>", 5, 3, []string{"╭─ F╮", "╰───╯", ""}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			if err := os.Mkdir("work", 0o755); err != nil { // its name shows
				t.Fatal(err)
			}
			t.Chdir("work")
			for name, s := range map[string]string{"main.go": "package main\n\nfunc main() {}\n", "notes.txt": "a\nmain idea\n"} {
				if err := os.WriteFile(name, []byte(s), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			term := showSlowly(t, tt.w, tt.h, "one\n", tt.keys)
			var got []string
			ok := func() bool { got = term.rows(); return slices.Equal(got, tt.want) }
			eventually(t, "the screen", ok)
			if !ok() {
				t.Errorf("screen shows\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(tt.want, "\n"))
			}
		})
	}
}
