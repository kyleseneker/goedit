package editor

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/kyleseneker/goedit/internal/state"
)

func TestMarks(t *testing.T) {
	runKeys(t, []keyTest{
		{"", "a |b\nc", "majgg`a", "a |b\nc"},
		{"", "a |b\nc", "maj'a", "|a b\nc"},
		{"", "|a\nb\nc", "G``", "|a\nb\nc"},
		{"", "|a\nb\nc", "G''", "|a\nb\nc"},
		{"unset", "a|b", "`z", "a|b"},
		{"a capital in the same file", "a |b\nc", "mAjgg`A", "a |b\nc"},
		{"with an operator", "a |b c", "mA$d`A", "a |c"},
		{"deleted", "a|b c", "mamb0:delm a b<Enter>`a", "|ab c"},
		{"all of them deleted, but for capitals", "a|b c", "mamA0:delm!<Enter>`a`A", "a|b c"},
		{"a capital deleted", "a|b c", "mA0:delmarks A<Enter>`A", "|ab c"},
		{"clamped after deletion", "a\nb|", "maggdG`a", "|"},

		{"a paragraph's start", "a\n\nb\n|c", "`{", "a\n|\nb\nc"},
		{"its end", "|a\nb\n\nc", "`}", "a\nb\n|\nc"},
		{"a sentence's start", "One. Tw|o. Three.", "`(", "One. |Two. Three."},
		{"its end", "One. Tw|o. Three.", "`)", "One. Two. |Three."},
		{"a paragraph as a range", "a\n\nb\n|c\n\nd", ":'{,'}s/^/x<Enter>", "a\nx\nxb\nxc\n|x\nd"},
		{"to the last jump as a range", "|a\nb\nc\nd", "3G:'',.d<Enter>", "|d"},

		{"the next mark", "|a\nbcd\ne", "jlmaGmbgg]`", "a\nb|cd\ne"},
		{"the one after that", "|a\nbcd\ne", "jlmaGmbgg2]`", "a\nbcd\n|e"},
		{"as many as there are", "|a\nbcd\ne", "jlmaGmbgg9]`", "a\nbcd\n|e"},
		{"the one before", "|a\nbcd\ne", "jlmaG$[`", "a\nb|cd\ne"},
		{"in the same line", "a|bcd", "ma$mb0]`", "a|bcd"},
		{"but not for lines", "a|bcd\n e", "majmbgg0]'", "abcd\n |e"},
		{"back to a line", " a|b\nc\nd", "majmbG['['", " |ab\nc\nd"},
		{"not to capitals", "|a\nb\nc", "jmAjmbgg]`", "a\nb\n|c"},
		{"and back", "|a\nb\nc", "Gmagg]'<C-o>", "|a\nb\nc"},
		{"up to one", "ab|cd", "ma0d]`", "|cd"},
		{"lines up to one", "|a\nb\nc", "jmaggd]'", "|c"},
		{"none that way", "a\n|b", "ma]`gg[`", "|a\nb"},

		{"without a jump", "|a\nb\nc\nd", "majmb2jg'bG<C-o><C-o>", "a\n|b\nc\nd"},
		{"", " a|b\nc", "majg'a", " |ab\nc"},
		{"", " a|b\nc", "majg`a", " a|b\nc"},
		{"", "a|b\nc", "majdg`a", "|a\nc"},
	})
	runMessages(t, "a", []messageTest{
		{"`z", "Mark not set: z", true},
		{"g'z", "Mark not set: z", true},
		{"ma]`", "No more marks that way", true},
		{"['", "No more marks that way", true},
		{"m1", "named with a letter", true},
		{":delm<Enter>", "Usage: :delm ab", true},
		{":delm! a<Enter>", "Usage: :delm ab", true},
		{":marks<Enter>", "No marks are set", false},
	})
}

// where returns the file being edited and the cursor in it, as "name:1:1".
func where(e *Editor) string {
	v := e.View()
	return fmt.Sprintf("%s:%d:%d", v.Name(), v.Cursor.Line+1, v.Cursor.Col+1)
}

func TestMarksBetweenFiles(t *testing.T) {
	const five = "1 x\n2 x\n  3 x\n4 x\n5 x\n"
	tests := []struct{ name, keys, want, message string }{
		{"in a file that is open", ":e five<Enter>3G$mA:e a<Enter>`A", "five:3:5", ""},
		{"to its line", ":e five<Enter>3G$mA:e a<Enter>'A", "five:3:3", ""},
		{"and back", ":e five<Enter>3GmA:e a<Enter>$'A<C-o>", "a:1:3", ""},
		{"in one that was closed", ":e five<Enter>3G$mA:bd<Enter>:e a<Enter>`A", "five:3:5", ""},
		{"to its line there", ":e five<Enter>3G$mA:bd<Enter>:e a<Enter>'A", "five:3:3", ""},
		{"after a change", ":e five<Enter>3G$mAggdd:w<Enter>:bd<Enter>`A", "five:2:5", ""},
		{"after a change once it was opened again", ":e five<Enter>3G$mA:bd<Enter>:e five<Enter>ggdd:w<Enter>:bd<Enter>`A", "five:2:5", ""},
		{"set again elsewhere", ":e five<Enter>3GmA:e a<Enter>$mA:e b<Enter>`A", "a:1:3", ""},
		{"set again after closing", ":e five<Enter>3GmA:bd<Enter>:e a<Enter>$mA:bd<Enter>`A", "a:1:3", ""},
		{"in a file with no name", ":enew<Enter>ihello<Esc>mA:e a<Enter>`A", "[No Name]:1:5", ""},
		{"without a jump", ":e five<Enter>3G$mA:e a<Enter>$g`AG<C-o><C-o>", "five:1:1", ""},
		{"to its line without a jump", ":e five<Enter>3G$mA:e a<Enter>g'A", "five:3:3", ""},
		{"without a jump, in one that was closed", ":e five<Enter>3G$mA:bd<Enter>:e a<Enter>g`A", "five:3:5", ""},
		{"a small letter", ":e five<Enter>3Gma:e a<Enter>`a", "a:1:1", "Mark not set: a"},
		{"after an operator", ":e five<Enter>3GmA:e a<Enter>d`A", "a:1:1", "Mark A is in five"},
		{"after an operator, closed", ":e five<Enter>3GmA:bd<Enter>:e a<Enter>d`A", "a:1:1", "Mark A is in five"},
		{"after an operator, with no name", ":enew<Enter>ix<Esc>mA:e a<Enter>y'A", "a:1:1", "Mark A is in [No Name]"},
		{"with a selection", ":e five<Enter>3GmA:e a<Enter>v`A", "a:1:1", "Mark A is in five"},
		{"in a range", ":e five<Enter>3GmA:e a<Enter>:'Ad<Enter>", "a:1:1", "Mark not set: A"},
		{"deleted", ":e five<Enter>3GmA:e a<Enter>:delm A<Enter>`A", "a:1:1", "Mark not set: A"},
		{"deleted after closing", ":e five<Enter>3GmA:bd<Enter>:e a<Enter>:delm A<Enter>`A", "a:1:1", "Mark not set: A"},
		{"in a file that was never saved", ":e new<Enter>mA:bd<Enter>:e a<Enter>`A", "a:1:1", "Mark not set: A"},
		{"in a folder by now", ":e five<Enter>mA:bd<Enter>:e a<Enter>", "a:1:1", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := workspace(t)
			write(t, "five", five)
			typeKeys(e, tt.keys)
			msg, isError := e.Message()
			if got := where(e); got != tt.want {
				t.Errorf("at %s, want %s (%s)", got, tt.want, msg)
			}
			if tt.message != "" && (msg != tt.message || !isError) {
				t.Errorf("got message %q, want %q", msg, tt.message)
			}
		})
	}
	for _, tt := range []struct {
		name string
		then func() error
		want string
	}{
		{"gone", func() error { return os.Remove("five") }, "Mark A is in a file that isn't there any more: five"},
		{"a folder now", func() error { _ = os.Remove("five"); return os.Mkdir("five", 0o755) }, "Can't open five"},
	} {
		e := workspace(t)
		write(t, "five", five)
		typeKeys(e, ":e five<Enter>mA:bd<Enter>:e a<Enter>")
		if err := tt.then(); err != nil {
			t.Fatal(err)
		}
		typeKeys(e, "`A")
		if msg, isError := e.Message(); !strings.HasPrefix(msg, tt.want) || !isError || where(e) != "a:1:1" {
			t.Errorf("%s: at %s with message %q, want %q", tt.name, where(e), msg, tt.want)
		}
	}
}

func TestMarksRemembered(t *testing.T) {
	tests := []struct{ name, keys, want string }{
		{"set", ":e a<Enter>lmA", "A a:1:2"},
		{"set and closed", ":e a<Enter>lmA:bd<Enter>", "A a:1:2"},
		{"in two files", ":e a<Enter>lmA:e b<Enter>mB", "A a:1:2 B b:1:1"},
		{"small letters", ":e a<Enter>lma", ""},
		{"moved elsewhere", ":e a<Enter>lmB", "B a:1:2"},
		{"nothing new", ":e long<Enter>", ""},
		{"moved by a change", ":e long<Enter>ggdd", "B long:49:3"},
		{"set where it was", ":e long<Enter>50G2lmB", "B long:50:3"},
		{"deleted", ":delm B<Enter>", "B "},
		{"not wanted", ":e a<Enter>:set noremember<Enter>mA", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := remembering(t)
			var m state.Memory
			m.Mark("B", state.Place{Path: realPath("long"), Line: 49, Col: 2})
			e.Recall(m)
			typeKeys(e, tt.keys)
			var got []string
			learned := e.Learned().Marks
			for _, name := range []string{"A", "B"} {
				p, ok := learned[name]
				if s := name + " "; ok && p.Path == "" {
					got = append(got, s)
				} else if ok {
					got = append(got, fmt.Sprintf("%s%s:%d:%d", s, short(p.Path), p.Line+1, p.Col+1))
				}
			}
			if s := strings.Join(got, " "); s != tt.want {
				t.Errorf("learned %q, want %q", s, tt.want)
			}
		})
	}
}

func TestListMarks(t *testing.T) {
	e := workspace(t)
	write(t, "five", "1\n2\n  three\n")
	typeKeys(e, ":e a<Enter>lmama:e five<Enter>3GmCmc:bd<Enter>:e b<Enter>mBmx:enew<Enter>ihi<Esc>mDmdGvy:marks<Enter>")
	var rows []string
	for _, r := range e.Picker().Rows(10) {
		rows = append(rows, r.Text)
	}
	if got, want := strings.Join(rows, "\n"), "B  b:1: bbb\nC  five:3\nD  [No Name]:1: hi\nd  [No Name]:1: hi"; got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	for _, tt := range []struct{ keys, want string }{
		{"<Down><Enter>", "five:3:3"},
		{"]q", "[No Name]:1:2"},
		{":marks<Enter>B<Enter>", "b:1:1"},
		{":marks<Enter>D<Enter>", "[No Name]:1:2"},
		{":marks<Enter><Esc>:bd!<Enter>", "b:1:1"},
		{" 'D<Enter>", "b:1:1"}, // which was closed since
	} {
		if typeKeys(e, tt.keys); where(e) != tt.want {
			t.Errorf("%s goes to %s, want %s", tt.keys, where(e), tt.want)
		}
	}
}
