package editor

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/kyleseneker/goedit/internal/buffer"
	"github.com/kyleseneker/goedit/internal/state"
)

// remembering returns an editor that was in these places before, written as
// "name:line:column", counting from 1. The file called long has 100 lines.
func remembering(t *testing.T, places ...string) *Editor {
	t.Helper()
	e := workspace(t)
	write(t, "long", strings.Repeat("some text\n", 100))
	var m state.Memory
	for _, s := range places {
		parts := strings.Split(s, ":") // of which Windows has one in the path
		n := len(parts) - 2
		line, err := strconv.Atoi(parts[n])
		col, err2 := strconv.Atoi(parts[n+1])
		if err != nil || err2 != nil {
			t.Fatal(err, err2)
		}
		m.Visit(state.Place{Path: realPath(strings.Join(parts[:n], ":")), Line: line - 1, Col: col - 1})
	}
	e.Recall(m)
	return e
}

func TestResume(t *testing.T) {
	tests := []struct {
		name, place, keys string
		want              string // the file, the line, the column, and the first line on screen
	}{
		{"where it was", "long:50:6", ":e long<Enter>", "long:50:6 47"},
		{"near the start", "long:3:1", ":e long<Enter>", "long:3:1 1"},
		{"near the end", "long:100:2", ":e long<Enter>", "long:100:2 92"},
		{"another file", "b:1:2", ":e long<Enter>", "long:1:1 1"},
		{"shorter now", "long:500:3", ":e long<Enter>", "long:100:9 92"},
		{"a shorter line now", "long:50:60", ":e long<Enter>", "long:50:9 47"},
		{"nonsense", "long:-7:-7", ":e long<Enter>", "long:1:1 1"},
		{"gone", "nowhere:50:1", ":e nowhere<Enter>", "nowhere:1:1 1"},
		{"not wanted", "long:50:6", ":set noremember<Enter>:e long<Enter>", "long:1:1 1"},
		{"closed in the meantime", "long:50:6", ":e long<Enter>20G:bd<Enter>:e long<Enter>", "long:20:1 17"},
		{"moved in another window", "b:1:1", ":e long<Enter>30G:sp<Enter>40G:q<Enter>:bd<Enter>:e long<Enter>", "long:30:1 27"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := remembering(t, tt.place)
			typeKeys(e, tt.keys)
			v := e.View()
			if got := fmt.Sprintf("%s:%d:%d %d", v.Path, v.Cursor.Line+1, v.Cursor.Col+1, v.Top+1); got != tt.want {
				t.Errorf("got %s, want %s", got, tt.want)
			}
		})
	}
}

// A place asked for by name comes before the one remembered.
func TestResumeElsewhere(t *testing.T) {
	e := remembering(t, "long:50:6")
	if !e.goTo("long", buffer.Pos{Line: 80}) || e.View().Cursor.Line != 80 || e.View().Top != 77 {
		t.Errorf("at %v, from line %d", e.View().Cursor, e.View().Top)
	}
}

func TestLearned(t *testing.T) {
	tests := []struct {
		name, keys string
		want       string // files, the last one used at the end, and then commands and searches
	}{
		{"nothing", "", ""},
		{"no file", "ihi<Esc>", ""},
		{"a file", ":e a<Enter>l", "a:1:2 :e a"},
		{"two", ":e a<Enter>:e b<Enter>l", "a:1:1 b:1:2 :e a :e b"},
		{"back in the first", ":e a<Enter>:e b<Enter>:bp<Enter>", "b:1:1 a:1:1 :e a :e b :bp"},
		{"closed", ":e a<Enter>ll:bd<Enter>", "a:1:3 :e a :bd"},
		{"in two windows", ":e b<Enter>:sp<Enter>:e a<Enter>", "b:1:1 a:1:1 :e b :sp :e a"},
		{"never saved", ":e new<Enter>ix<Esc>", ":e new"},
		{"saved", ":e new<Enter>ix<Esc>:w<Enter>", "new:1:1 :e new :w"},
		{"written by Git", ":e .git/COMMIT_EDITMSG<Enter>l", ":e .git/COMMIT_EDITMSG"},
		{"searches", ":e a<Enter>/a<Enter>?aa<Enter>", "a:1:1 :e a /a /aa"},
		{"typed twice", ":e a<Enter>:nu<Enter>:e a<Enter>", "a:1:1 :nu :e a"},
		{"another question", ":w<Enter>new<Enter>", "new:1:1 :w"},
		{"not wanted", ":e a<Enter>:set noremember<Enter>", ""},
		{"from before", ":e a<Enter>", "a:1:1 :e a"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := remembering(t, "crlf:1:1")
			write(t, ".git/COMMIT_EDITMSG", "message\n")
			typeKeys(e, tt.keys)
			m := e.Learned()
			var got []string
			for _, p := range m.Files {
				name, _ := inside(realPath("."), p.Path)
				got = append(got, fmt.Sprintf("%s:%d:%d", name, p.Line+1, p.Col+1))
			}
			for _, name := range []string{":", "/"} {
				for _, line := range m.History[name] {
					got = append(got, name+line)
				}
			}
			if s := strings.Join(got, " "); s != tt.want || len(m.History) > 2 {
				t.Errorf("got %q from %v, want %q", s, m, tt.want)
			}
		})
	}
}

func TestHistoryRecalled(t *testing.T) {
	before := state.Memory{History: map[string][]string{":": {"w", "set nu"}, "/": {"aaa", "bbb"}}}
	tests := []struct{ keys, want string }{
		{":<Up>", "set nu"},
		{":<Up><Up>", "w"},
		{":<Up><Up><Up>", "w"},
		{"/<Up>", "bbb"},
		{"?<Up><Up>", "aaa"},
		{":nu<Enter>:<Up><Up>", "set nu"},
		{":w<Enter><Esc>:<Up><Up>", "set nu"},
	}
	for _, tt := range tests {
		e := workspace(t)
		e.Recall(before)
		typeKeys(e, tt.keys)
		if _, got, _, _ := e.Prompt(); got != tt.want {
			t.Errorf("%s gives %q, want %q", tt.keys, got, tt.want)
		}
	}
	e := workspace(t)
	e.Remember = false
	e.Recall(before)
	if typeKeys(e, ":<Up>"); e.memory.History != nil {
		t.Errorf("recalled %v against the user's wish", e.memory)
	}
}

func TestPickRecent(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home) // the same on Windows
	notes, other := filepath.Join(home, "sub", "notes"), filepath.Join(t.TempDir(), "other")
	for _, path := range []string{notes, other, filepath.Join(home, "folder", "f")} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	e := remembering(t, "nowhere:1:1", "a:1:2", other+":1:1", filepath.Join(home, "folder")+":1:1", notes+":1:1", "long:50:1")
	realHome, realOther := realPath(home), tidy(realPath(other))
	t.Setenv("HOME", realHome) // which on macOS has two names
	t.Setenv("USERPROFILE", realHome)
	tests := []struct {
		keys, rows string
		opened     string
	}{
		{" o", "long ~/sub/notes " + realOther + " a", ""},
		{"<Esc>:e b<Enter> o", "long ~/sub/notes " + realOther + " a", ""},
		{"<Enter>", "", "long"},
		{" o", "b ~/sub/notes " + realOther + " a", ""},
		{"~", "~/sub/notes", ""},
		{"<Enter>", "", tidy(filepath.Join(realHome, "sub/notes"))},
		{" o", "long b " + realOther + " a", ""},
		{"<Down><Down><Down><Enter>", "", "a"},
	}
	for _, tt := range tests {
		typeSlowly(e, tt.keys)
		var rows []string
		if p := e.Picker(); p != nil {
			for _, r := range p.Rows(10) {
				rows = append(rows, r.Text)
			}
		}
		if got := strings.Join(rows, " "); got != tt.rows {
			t.Errorf("after %q the list has %q, want %q", tt.keys, got, tt.rows)
		}
		if got := e.View().Path; tt.opened != "" && got != tt.opened {
			t.Errorf("%q opens %q, want %q", tt.keys, got, tt.opened)
		}
	}
	if v := e.View(); v.Cursor.Col != 1 {
		t.Errorf("a opens at %v", v.Cursor)
	}
}
