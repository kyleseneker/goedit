package editor

import (
	"strings"
	"testing"
)

func TestCompareWith(t *testing.T) {
	const next = " (]c goes to the next, :diffoff ends this)"
	tests := []struct {
		name, keys string // in a file f with the lines one, two and three
		disk       string // what is there by then, or "" for the same
		signs      string
		message    string
		note       string
	}{
		{"no changes", ":diff<Enter>", "", "...", "Nothing differs from the file on disk", ""},
		{"our changes", "xjonew<Esc>:diff<Enter>", "", "~.+.", "2 differences from the file on disk" + next, "compared with disk"},
		{"their changes", ":diff<Enter>", "one\n2\nthree\nfour\n", ".~_", "2 differences from the file on disk" + next, "compared with disk"},
		{"both", "x:diff<Enter>", "one\ntwo\n", "~.+", "2 differences from the file on disk" + next, "compared with disk"},
		{"by its own name", "x:diff ./f<Enter>", "", "~..", "1 difference from the file on disk" + next, "compared with disk"},
		{"another file", ":diff a<Enter>", "", "~~~", "1 difference from a" + next, "compared with a"},
		{"another file that is open", ":e a<Enter>otwo<Esc>:b1<Enter>:diff a<Enter>", "", "~.+", "2 differences from a" + next, "compared with a"},
		{"in another directory", ":diff sub/deep.txt<Enter>", "", "~~~", "1 difference from sub/deep.txt" + next, "compared with deep.txt"},
		{"ended", "x:diff<Enter>:diffoff<Enter>", "", "...", "", ""},
		{"ended by saving", "x:diff<Enter>:w<Enter>", "", "...", `"f" saved, 3 lines`, ""},
		{"another file, saved", ":diff a<Enter>:w<Enter>", "", "~~~", `"f" saved, 3 lines`, "compared with a"},
		{"ended by reading it again", "x:diff<Enter>:e!<Enter>", "", "...", `"f" 3 lines`, ""},
		{"nothing differs any more", "x:diff<Enter>:diff f<Enter>u]c", "", "...", "Nothing differs from the file on disk", "compared with disk"},
		{"no name", ":enew<Enter>:diff<Enter>", "", ".", "No file name", ""},
		{"not there", ":diff nowhere<Enter>", "", "...", "Can't compare with nowhere: it doesn't exist", ""},
		{"a directory", ":diff sub<Enter>", "", "...", "Can't compare with sub: sub is a directory", ""},
		{"not on disk yet", ":e new<Enter>:diff<Enter>", "", ".", "Can't compare with new: it doesn't exist", ""},
		{"without Git", ":set nogit<Enter>x:diff<Enter>", "", "~..", "1 difference from the file on disk" + next, "compared with disk"},
		{"showing it", "x:diff<Enter><C-g>", "", "~..", `"f" 3 lines [compared with disk]`, "compared with disk"},
		{"taking theirs", "x:diff<Enter> z", "", "...", "This is as in the file on disk now", "compared with disk"},
		{"taking an addition of theirs", ":diff<Enter>G z", "one\ntwo\nthree\nfour\n", "....", "This is as in the file on disk now", "compared with disk"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := library(t)
			write(t, "f", "one\ntwo\nthree\n")
			e.Execute("e f")
			if tt.disk != "" {
				write(t, "f", tt.disk)
			}
			typeKeys(e, tt.keys)
			if got := signs(e); got != tt.signs {
				t.Errorf("got signs %s, want %s", got, tt.signs)
			}
			if msg, _ := e.Message(); msg != tt.message {
				t.Errorf("got message %q, want %q", msg, tt.message)
			}
			if got := e.View().Note(); got != tt.note {
				t.Errorf("noted %q, want %q", got, tt.note)
			}
		})
	}
}

// Putting together what two programs did to a file, from the first sign of
// trouble to saving the result.
func TestMerge(t *testing.T) {
	e := workspace(t)
	write(t, "f", "one\ntwo\nthree\nfour\nfive\n")
	e.Execute("e f")
	typeSlowly(e, "ccours<Esc>")
	write(t, "f", "one\ntwo\nthree\nfour\ntheirs\n")
	e.Refresh()
	settle(e)
	typeSlowly(e, ":diff<Enter>")
	if got := signs(e); got != "~...~" {
		t.Errorf("got signs %s", got)
	}

	// It changes once more, and the comparison keeps up.
	write(t, "f", "one\ntwo\n3\nfour\ntheirs\n")
	e.Refresh()
	settle(e)
	if got := signs(e); got != "~.~.~" {
		t.Errorf("got signs %s after another change", got)
	}
	typeSlowly(e, "]c c")
	var shown []string
	for _, l := range e.Popup() {
		shown = append(shown, l.Text)
	}
	if got := strings.Join(shown, " "); got != "-3 +three" {
		t.Errorf("shows %q", got)
	}
	typeSlowly(e, " z]c z:w!<Enter>")
	if got, want := contents(t, "f"), "ours\ntwo\n3\nfour\ntheirs\n"; got != want || e.View().Modified() || e.View().Note() != "" {
		t.Errorf("the file holds %q, want %q; note %q", got, want, e.View().Note())
	}
}
