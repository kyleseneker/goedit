package editor

import (
	"errors"
	"strings"
	"testing"
)

// compared returns an editor with a file that Git has another copy of.
func compared(t *testing.T, before, marked string) *Editor {
	t.Helper()
	e := open(t, marked)
	e.GitCopy = func(path string) ([]byte, bool) { return []byte(before), path == "f" }
	e.View().Path = "f"
	e.Do(func() {})
	settle(e)
	return e
}

// signs returns a character for each line of the current file.
func signs(e *Editor) string {
	s := ""
	for n := range e.View().Len() {
		s += string(".+~_^"[e.Sign(e.View().File, n)])
	}
	return s
}

func TestSigns(t *testing.T) {
	tests := []struct{ name, before, text, keys, want string }{
		{"no change", "a\nb\nc\n", "a\nb\nc\n", "", "..."},
		{"added", "a\nc\n", "a\nb\nc\n", "", ".+."},
		{"changed", "a\nb\nc\n", "a\nx\nc\n", "", ".~."},
		{"changed to more", "a\nb\nc\n", "a\nx\ny\nc\n", "", ".~~."},
		{"removed", "a\nb\nc\n", "a\nc\n", "", "_."},
		{"removed at the start", "a\nb\nc\n", "b\nc\n", "", "^."},
		{"removed at the end", "a\nb\nc\n", "a\nb\n", "", "._"},
		{"from an empty file", "", "a\nb\n", "", "++"},
		{"to an empty file", "a\nb\n", "", "", "^"},
		{"both empty", "", "", "", "."},
		{"other line breaks", "a\r\nb\r\n", "a\nb\n", "", ".."},
		{"while typing", "a\nb\n", "a\nb\n", "onew<Esc>", ".+."},
		{"undone", "a\nb\n", "a\nb\n", "ddu", ".."},
		{"turned off", "a\n", "b\n", ":set nogit<Enter>", "."},
		{"turned on again", "a\n", "b\n", ":set nogit<Enter>:set git<Enter>", "~"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := compared(t, tt.before, tt.text)
			typeKeys(e, tt.keys)
			if got := signs(e); got != tt.want {
				t.Errorf("got %s, want %s", got, tt.want)
			}
		})
	}
}

// A file that goes on under another name isn't compared with the old one.
func TestSignsUnderAnotherName(t *testing.T) {
	t.Chdir(t.TempDir())
	e := compared(t, "a\nb\n", "|a\nx\n")
	for _, s := range []struct{ keys, want string }{{"", ".~"}, {":sav c<Enter>", ".."}, {":sav f<Enter>", ".~"}} {
		if typeSlowly(e, s.keys); signs(e) != s.want {
			t.Errorf("after %q got %s, want %s", s.keys, signs(e), s.want)
		}
	}
}

func TestNextHunk(t *testing.T) {
	const before, text = "a\nb\nc\nd\ne\nf\ng\n", "a\n\tx\nc\ne\nf\ng\nh\ni"
	tests := []struct {
		line int
		keys string
		want int
	}{
		{0, "]c", 1}, {0, "]c]c", 2}, {0, "]c]c]c", 6}, {0, "]c]c]c]c", 1},
		{7, "[c", 6}, {7, "[c[c", 2}, {7, "[c[c[c", 1}, {0, "[c", 6},
		{0, "]c<C-o>", 0},
	}
	for _, tt := range tests {
		e := compared(t, before, "|"+text)
		typeKeys(e, strings.Repeat("j", tt.line)+tt.keys)
		if got := e.View().Cursor.Line; got != tt.want {
			t.Errorf("%s from line %d went to %d, want %d", tt.keys, tt.line, got, tt.want)
		}
	}
	e := compared(t, before, text)
	if typeKeys(e, "]c"); e.View().Cursor.Col != 1 {
		t.Error("the cursor isn't on the first character of the line")
	}
}

func TestHunk(t *testing.T) {
	tests := []struct{ name, before, text, shown, back string }{
		{"changed", "a\nb\nc\n", "a\n|x\ny\nc", "-b +x +y", "a\n|b\nc"},
		{"changed, from its last line", "a\nb\nc\n", "a\nx\n|y\nc", "-b +x +y", "a\n|b\nc"},
		{"added", "a\nc\n", "a\n|b\nc", "+b", "a\n|c"},
		{"added at the end", "a\n", "a\n|b", "+b", "|a"},
		{"removed", "a\n\tb\nc\n", "|a\nc", "-\tb", "a\n\t|b\nc"},
		{"removed at the start", "a\nb\n", "|b", "-a", "|a\nb"},
		{"removed at the end", "a\nb\nc\n", "|a", "-b -c", "a\n|b\nc"},
		{"everything removed", "a\nb\n", "|", "-a -b", "|a\nb"},
		{"everything added", "", "|a\nb", "+a +b", "|"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := compared(t, tt.before, tt.text)
			typeKeys(e, " c")
			var shown []string
			for _, l := range e.Popup() {
				shown = append(shown, l.Text)
				if len(l.Spans) != 1 {
					t.Errorf("%q has no color", l.Text)
				}
			}
			if got := strings.Join(shown, " "); got != tt.shown {
				t.Errorf("shows %q, want %q", got, tt.shown)
			}
			typeKeys(e, " z")
			if got := marked(e); got != tt.back {
				t.Errorf("became %q, want %q", got, tt.back)
			}
			if got := signs(e); strings.Trim(got, ".") != "" {
				t.Errorf("there are still signs: %s", got)
			}
			if typeKeys(e, "u"); string(e.View().Bytes()) != strings.Replace(tt.text, "|", "", 1) {
				t.Errorf("undo gave %q", e.View().Bytes())
			}
		})
	}
}

func TestHunkMessages(t *testing.T) {
	tests := []struct{ name, path, before, keys, want string }{
		{"no change", "f", "a\nb\n", "]c", "No changes since Git's copy"},
		{"none to show", "f", "a\nb\n", " c", "No changes since Git's copy"},
		{"unknown to Git", "g", "", "]c", "Git doesn't have this file"},
		{"unknown to Git", "g", "", " z", "Git doesn't have this file"},
		{"turned off", "f", "", ":set nogit<Enter>]c", "Git doesn't have this file"},
		{"not here", "f", "a\nx\n", " c", "No change here (]c goes to the next)"},
		{"taken back", "f", "a\nx\n", "j z", "Took back a change to 1 line"},
	}
	for _, tt := range tests {
		e := compared(t, tt.before, "|a\nb")
		if tt.path != "f" {
			e.View().Path = tt.path
			e.Refresh()
			settle(e)
		}
		typeKeys(e, tt.keys)
		if msg, _ := e.Message(); msg != tt.want {
			t.Errorf("%s: got message %q, want %q", tt.name, msg, tt.want)
		}
	}
}

// Git's copy is fetched again whenever it may have changed, but no more often.
func TestGitCopy(t *testing.T) {
	e := workspace(t)
	asked := ""
	copies := "aaa\n"
	e.GitCopy = func(path string) ([]byte, bool) { asked += path + " "; return []byte(copies), true }
	tests := []struct {
		name, keys string
		then       func()
		asked      string
	}{
		{"opened", ":e a<Enter>", nil, "a "},
		{"changed", "xjk", nil, ""},
		{"saved", ":w<Enter>", nil, "a "},
		{"another", ":e b<Enter>", nil, "b "},
		{"back to the first", ":b a<Enter>", nil, ""},
		{"read again", ":e!<Enter>", nil, "a "},
		{"back from elsewhere", "", e.Refresh, "a "},
		{"all saved", "x:wa<Enter>", nil, "a "},
		{"no name", ":enew<Enter>", nil, ""},
		{"named", ":w c<Enter>", nil, "c "},
	}
	for _, tt := range tests {
		asked = ""
		typeSlowly(e, tt.keys)
		if tt.then != nil {
			e.Do(tt.then)
			settle(e)
		}
		if asked != tt.asked {
			t.Errorf("%s: asked for %q, want %q", tt.name, asked, tt.asked)
		}
	}

	// An answer for a name that the file no longer has is no use.
	typeSlowly(e, ":e a<Enter>")
	e.Refresh()
	e.View().Path = "elsewhere"
	e.View().git.has = false
	settle(e)
	if e.View().git.has {
		t.Error("the answer was used all the same")
	}
}

// The copy that was asked for last is the one that counts, even if an earlier
// one takes longer to arrive.
func TestGitCopyOrder(t *testing.T) {
	for _, order := range [][]int{{0, 1, 2}, {2, 1, 0}, {1, 2, 0}, {2, 0, 1}} {
		e := open(t, "new\n")
		calls := make(chan chan string)
		e.GitCopy = func(string) ([]byte, bool) {
			answer := make(chan string)
			calls <- answer
			return []byte(<-answer), true
		}
		e.View().Path = "f"
		var waiting []chan string
		for range order {
			e.Refresh()
			waiting = append(waiting, <-calls)
		}
		copies := []string{"old\n", "older\n", "new\n"}
		for _, n := range order {
			waiting[n] <- copies[n]
			e.Do(<-e.Tasks())
		}
		if got := signs(e); got != "." {
			t.Errorf("answered in the order %v: got %s", order, got)
		}
	}
}

// index stands in for Git's, with a single file in it.
type index struct{ holds string }

func (g *index) stage(_ string, was, now []byte) error {
	if string(was) != g.holds {
		return errors.New("something else was staged in the meantime")
	}
	g.holds = string(now)
	return nil
}

func TestStageHunk(t *testing.T) {
	const nothing = "No changes since Git's copy"
	tests := []struct {
		name, before, text, keys string
		staged, signs, message   string
	}{
		{"changed", "a\nb\nc\n", "a\n|x\nc\n", " g", "a\nx\nc\n", "...", "Staged 1 line"},
		{"one of two", "a\nb\nc\n", "|x\nb\ny\n", " g", "x\nb\nc\n", "..~", "Staged 1 line"},
		{"one after the other", "a\nb\nc\n", "|x\nb\ny\n", " g]c g", "x\nb\ny\n", "...", "Staged 1 line"},
		{"added", "a\nd\n", "a\n|b\nc\nd\n", " g", "a\nb\nc\nd\n", "....", "Staged 2 lines"},
		{"removed", "a\nb\nc\nd\n", "|a\nd\n", " g", "a\nd\n", "..", "Staged 2 lines"},
		{"everything removed", "a\nb\n", "|", " g", "", ".", "Staged 2 lines"},
		{"into an empty file", "", "|a\nb\n", " g", "a\nb\n", "..", "Staged 2 lines"},
		{"Git's line breaks stay", "a\r\nb\r\n", "a\n|x\n", " g", "a\r\nx\r\n", "..", "Staged 1 line"},
		{"no line break at the end any more", "a\nb\n", "a\n|x", " g", "a\nx", "..", "Staged 1 line"},
		{"one at the end now", "a\nb", "a\n|x\n", " g", "a\nx\n", "..", "Staged 1 line"},
		{"the end isn't part of it", "a\nb\nc", "|x\nb\ny\n", " g", "x\nb\nc", "..~", "Staged 1 line"},
		{"not saved", "a\nb\n", "a\n|b\n", "x g", "a\n\n", "..", "Staged 1 line, but the file isn't saved"},
		{"not a change", "a\nb\nc\n", "|a\nb\nx\n", " g", "a\nb\nc\n", "..~", "No change here (]c goes to the next)"},
		{"no changes", "a\n", "|a\n", " g", "a\n", ".", nothing},
		{"staged already", "a\n", "|x\n", " g g", "x\n", ".", nothing},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, git := compared(t, tt.before, tt.text), &index{tt.before}
			e.Stage = git.stage
			typeKeys(e, tt.keys)
			if git.holds != tt.staged {
				t.Errorf("Git has %q, want %q", git.holds, tt.staged)
			}
			if got := signs(e); got != tt.signs {
				t.Errorf("the margin is %s, want %s", got, tt.signs)
			}
			if msg, _ := e.Message(); msg != tt.message {
				t.Errorf("it says %q, want %q", msg, tt.message)
			}
		})
	}
}

func TestCantStage(t *testing.T) {
	const notThere = "Git doesn't have this file"
	tests := []struct{ name, keys, want string }{
		{"no name", ":enew<Enter> g", notThere},
		{"not in Git", ":e b<Enter> g", notThere + " (:!git add % adds it)"},
		{"no Git", ":set nogit<Enter> g", notThere},
		{"another comparison", "x:diff b<Enter> g", "These are differences from b, not from Git (:diffoff goes back)"},
		{"Git's copy changed", "x g", "Can't stage this: something else was staged in the meantime"},
		{"and is looked at again", "x g g", "Staged 2 lines, but the file isn't saved"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, git := workspace(t), &index{"b\naaa\n"}
			copies := []string{"aaa\n", git.holds}
			e.GitCopy = func(path string) ([]byte, bool) {
				if path != "a" {
					return nil, false
				}
				now := copies[0]
				copies = copies[len(copies)-1:]
				return []byte(now), true
			}
			e.Stage = git.stage
			typeSlowly(e, ":e a<Enter>"+tt.keys)
			if msg, _ := e.Message(); msg != tt.want {
				t.Errorf("it says %q, want %q", msg, tt.want)
			}
		})
	}
}

// What Git had before staging may only arrive afterwards.
func TestStageBeforeAnswer(t *testing.T) {
	e, git := compared(t, "a\n", "|x\n"), &index{"a\n"}
	e.Stage = git.stage
	e.Do(e.Refresh)
	typeKeys(e, " g")
	settle(e)
	if got := signs(e); got != "." {
		t.Errorf("the margin is %s", got)
	}
}

func TestBlame(t *testing.T) {
	tests := []struct {
		name, keys, then string
		says             string
		err              error
		want             string
	}{
		{"committed", " w", "", "12ab by Ada\n\nWhy\n\n", nil, "12ab by Ada||Why"},
		{"not committed", " w", "", "", nil, "This line isn't committed yet"},
		{"failed", " w", "", "", errors.New("no such path"), "no such path"},
		{"gone somewhere else", " w", "j", "12ab by Ada", nil, ""},
		{"no name", ":enew<Enter> w", "", "12ab by Ada", nil, "Git doesn't have this file"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, asked := workspace(t), ""
			write(t, "a", "one\ntwo\nthree\n")
			e.Blame = func(path string, text []byte, line int) (string, error) {
				asked = path + ":" + itoa(line) + " " + string(text)
				return tt.says, tt.err
			}
			typeSlowly(e, ":e a<Enter>jx")
			typeKeys(e, tt.keys+tt.then)
			settle(e)
			got, _ := e.Message()
			var lines []string
			for _, l := range e.Popup() {
				lines = append(lines, l.Text)
			}
			if got += strings.Join(lines, "|"); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
			if asked != "" && asked != "a:1 one\nwo\nthree\n" {
				t.Errorf("it asked about %q", asked)
			}
		})
	}
}

// Taking back every change, one at a time, has to give what Git has.
func FuzzHunks(f *testing.F) {
	f.Add("abc", "axc", uint8(0))
	f.Add("", "ab", uint8(1))
	f.Add("aab", "", uint8(2))
	f.Fuzz(func(t *testing.T, before, after string, down uint8) {
		if len(before) > 20 || len(after) > 20 {
			return
		}
		lines := func(s string) string { // a line for each letter
			return strings.Join(strings.Split(strings.Map(func(r rune) rune { return 'a' + r%4 }, s), ""), "\n")
		}
		before, after = lines(before), lines(after)
		e := compared(t, before, after)
		typeKeys(e, strings.Repeat("j", int(down%20)))
		for range 50 {
			if len(e.hunks(e.View().File)) == 0 {
				break
			}
			typeKeys(e, "]c z")
		}
		text := func() string { return strings.Join(e.View().Lines(), "\n") }

		// Staging them all has to give what the text has.
		other, git := compared(t, before, after), &index{before}
		other.Stage = git.stage
		typeKeys(other, strings.Repeat("j", int(down%20)))
		for range 50 {
			if len(other.hunks(other.View().File)) == 0 {
				break
			}
			typeKeys(other, "]c g")
		}
		if want := string(other.View().Bytes()); git.holds != want {
			t.Fatalf("%q against %q: staged %q, want %q", after, before, git.holds, want)
		}

		if got := text(); got != before {
			t.Fatalf("%q against %q: ended up with %q", after, before, got)
		}
		if typeKeys(e, "999u"); text() != after {
			t.Fatalf("undo gave %q, want %q", text(), after)
		}
	})
}
