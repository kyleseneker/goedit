package editor

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/kyleseneker/goedit/internal/buffer"
)

func TestMoveLines(t *testing.T) {
	runKeys(t, []keyTest{
		{"down", "|a\nb\nc\nd", ":m3<Enter>", "b\nc\n|a\nd"},
		{"up", "a\nb\nc\n|d", ":m1<Enter>", "a\n|d\nb\nc"},
		{"to the top", "a\nb\n  |c", ":m0<Enter>", "  |c\na\nb"},
		{"to the end", "|a\nb\nc", ":m$<Enter>", "b\nc\n|a"},
		{"beyond the end", "|a\nb\nc", ":m99<Enter>", "b\nc\n|a"},
		{"by one", "a\n|b\nc", ":m+1<Enter>", "a\nc\n|b"},
		{"back by one", "a\nb\n|c", ":m-2<Enter>", "a\n|c\nb"},
		{"several", "a\nb\nc\nd\n|e", ":2,3m$<Enter>", "a\nd\ne\nb\n|c"},
		{"several up", "a\nb\nc\nd\n|e", ":3,4move0<Enter>", "c\n|d\na\nb\ne"},
		{"to where it is", "|a\nb\nc", ":2m2<Enter>", "a\n|b\nc"},
		{"to where it is, said otherwise", "|a\nb\nc", ":2,3m1<Enter>", "a\nb\n|c"},
		{"to a mark", "|a\nb\nc", "majj:m'a<Enter>", "a\n|c\nb"},
		{"a selection", "|a\nb\nc", "Vj:m$<Enter>", "c\na\n|b"},
	})
	runMessages(t, "a\nb\nc\nd", []messageTest{
		{":1,3m2<Enter>", "Can't move lines to between themselves", true},
		{":m<Enter>", "Say which line they go below", true},
		{":m2 x<Enter>", "Say which line they go below", true},
		{":m'q<Enter>", "Mark not set: q", true},
	})
}

// A mark in a line that moves goes with it.
func TestMovedMarks(t *testing.T) {
	e := open(t, "|a\nbcd\ne")
	typeKeys(e, "majlmbjmc:2m0<Enter>")
	want := map[string]buffer.Pos{"a": {Line: 1}, "b": {Line: 0, Col: 1}, "c": {Line: 2}}
	for name, p := range want {
		if got := e.View().marks[name]; got != p {
			t.Errorf("mark %s is at %v, want %v", name, got, p)
		}
	}
}

func TestCopyLines(t *testing.T) {
	runKeys(t, []keyTest{
		{"here", "a\n|b\nc", ":t.<Enter>", "a\nb\n|b\nc"},
		{"at the end", "|a\nb", ":co$<Enter>", "a\nb\n|a"},
		{"at the top", "a\n|b", ":copy 0<Enter>", "|b\na\nb"},
		{"several", "|a\nb\nc", ":1,2t2<Enter>", "a\nb\na\n|b\nc"},
	})
	runMessages(t, "a", []messageTest{{":t<Enter>", "Say which line they go below", true}})
}

func TestJoinCommand(t *testing.T) {
	runKeys(t, []keyTest{
		{"several", "  a\nb|b\nc\nd", ":1,3j<Enter>", "  |a bb c\nd"},
		{"one, with the next", "a\nb\n|c", ":1j<Enter>", "|a b\nc"},
		{"everything", "a\nb\n|c", ":%join<Enter>", "|a b c"},
		{"as they are", "|a\n  b\nc", ":j!<Enter>", "|a  b\nc"},
		{"every match", "|x1\nx2\nx3\nz", ":g/x/j<Enter>", "x1 x2\n|x3 z"},
		{"a selection", "a\n|b\nc\nd", "Vj:j<Enter>", "a\n|b c\nd"},
	})
	runMessages(t, "a\nb", []messageTest{
		{":2j<Enter>", "Say which lines, such as :2,5j", true},
		{":j 3<Enter>", "Say which lines, such as :2,5j", true},
	})
}

func TestPutLines(t *testing.T) {
	runKeys(t, []keyTest{
		{"lines", "  a|b\ncd\nef", "yyj:pu<Enter>", "  ab\ncd\n  |ab\nef"},
		{"several", "a\n|  b\n  c\nd", "yjgg:put<Enter>", "a\n  b\n  |c\n  b\n  c\nd"},
		{"part of a line", "|ab\ncd", "ylj:pu<Enter>", "ab\ncd\n|a"},
		{"at the top", "a\n|b", "yy:0pu<Enter>", "|b\na\nb"},
		{"above", "|a\nb", "yy:2pu!<Enter>", "a\n|a\nb"},
		{"another register", "|a\nb", "\"xyyjyy:pu x<Enter>", "a\nb\n|a"},
		{"after every match", "|x\ny\nx", "jyyk:g/x/pu<Enter>", "x\ny\ny\nx\n|y"},
	})
	runMessages(t, "a", []messageTest{{":pu x<Enter>", "Nothing in register x", true}})
}

func TestSortLines(t *testing.T) {
	runKeys(t, []keyTest{
		{"everything", "c\na\n|b", ":sort<Enter>", "|a\nb\nc"},
		{"some", "c\nb\na\n|z", ":1,2sor<Enter>", "|b\nc\na\nz"},
		{"a selection", "|c\nb\na", "Vj:sort<Enter>", "|b\nc\na"},
		{"downwards", "|a\nc\nb", ":sort!<Enter>", "|c\nb\na"},
		{"capitals first", "|b\nB\na\nA", ":sort<Enter>", "|A\nB\na\nb"},
		{"whatever the case", "|b\nB\na\nA", ":sort i<Enter>", "|a\nA\nb\nB"},
		{"by number", "|x10\nx9\nnone\nx-2\n-3\n1.5\n1.25", ":sort n<Enter>", "|none\n-3\n1.25\n1.5\nx-2\nx9\nx10"},
		{"by number, downwards", "|1\n3\nx\n2", ":sort! n<Enter>", "|3\n2\n1\nx"},
		{"no duplicates", "|b\na\nb\nA\na", ":sort u<Enter>", "|A\na\nb"},
		{"no duplicates, whatever the case", "|b\na\nb\nA", ":sort iu<Enter>", "|a\nb"},
		{"no duplicates, by number", "|2 b\n1\n2 a\n2 b", ":sort n u<Enter>", "|1\n2 b\n2 a"},
		{"after a pattern", "|a,3\nb,1\nc,2\n0", ":sort /.*,/<Enter>", "|0\nb,1\nc,2\na,3"},
		{"by what matches", "|a3x\nb1y\nc\nd2", ":sort /\\d/ r<Enter>", "|c\nb1y\nd2\na3x"},
		{"with other marks around the pattern", "|b/2\na/3", ":sort r #/.#<Enter>", "|b/2\na/3"},
		{"after the last search", "|xb\nya", "/[xy]<Enter>:sort //<Enter>", "|ya\nxb"},
	})
	runMessages(t, "b\na\nb", []messageTest{
		{":sort<Enter>", "3 lines sorted", false},
		{":sort u<Enter>", "3 lines sorted, 1 duplicate removed", false},
		{":sort x<Enter>", "Unknown flag: x (there are only i, n, r and u)", true},
		{":sort /(/<Enter>", "Invalid pattern: (", true},
		{":sort //<Enter>", "Nothing to search for yet", true},
	})
}

func TestGlobal(t *testing.T) {
	runKeys(t, []keyTest{
		{"delete", "a1\nb\n|a2\na3\nc", ":g/a/d<Enter>", "b\n|c"},
		{"delete the others", "a1\nb\n|a2\na3\nc", ":v/a/d<Enter>", "a1\na2\n|a3"},
		{"delete the others with !", "a1\n|b\na2", ":g!/a/d<Enter>", "a1\n|a2"},
		{"delete everything", "a\na\n|a", ":g/a/d<Enter>", "|"},
		{"some lines only", "a\na\na\n|a", ":2,3g/a/d<Enter>", "a\n|a"},
		{"replace", "|a b\na c\nb", ":g/a/s/b/X/<Enter>", "a X\n|a c\nb"},
		{"replace what was searched for", "|one\ntwo\none", ":g/one/s//1/<Enter>", "1\ntwo\n|1"},
		{"replace with more lines", "|a,b\nx\nc,d", ":g/,/s/,/\\n/<Enter>", "a\nb\nx\nc\n|d"},
		{"turn upside down", "|a\nb\nc", ":g/^/m0<Enter>", "|c\nb\na"},
		{"twice", "|a\nb", ":g/^/t.<Enter>", "a\na\nb\n|b"},
		{"move away from each other", "|x1\na\nx2\nb", ":g/x/m$<Enter>", "a\nb\nx1\n|x2"},
		{"join, which takes the next with it", "|a\na\na\nb", ":g/a/norm J<Enter>", "a a\na| b"},
		{"type keys", "|a\nb\na", ":g/a/norm A;<Enter>", "a;\nb\na|;"},
		{"type keys for more lines", "|a\nb\na", ":g/a/norm Ox<Enter>", "x\na\nb\n|x\na"},
		{"indent", "|a\nb", ":g/a/><Enter>", "\t|a\nb"},
		{"the lines around each", "|x\na\ny\nz\na\ny", ":g/a/.,+1d<Enter>", "x\n|z"},
		{"collect", "|a1\nb\na2", ":g/a/y A<Enter>G\"ap", "a1\nb\na2\n|a1\na2"},
		{"other marks around the pattern", "|a/b\nc", ":g#a/#d<Enter>", "|c"},
		{"a mark within the pattern", "|a/b\nc", ":g/a\\//d<Enter>", "|c"},
		{"start a line", "x\n|a", ":g/x/norm yyP<Enter>", "|x\nx\na"},
	})
	runMessages(t, "a1\nb\na2\na3", []messageTest{
		{":g/a/d<Enter>", "Done on 3 lines", false},
		{":g/b/d<Enter>", "Done on 1 line", false},
		{":g/a/s/2/X/<Enter>", "Done on 1 of 3 lines", false},
		{":g/a/s/9/X/<Enter>", "Not found: 9", true},
		{":g/a/zap<Enter>", "Unknown command: zap", true},
		{":g/a/g/b/d<Enter>", "Can't use :g inside another one", true},
		{":g/a/.,$norm x<Enter>", "Can't use :norm with a range inside :g", true},
		{":g/a/s/a/b/c<Enter>", "Stopped, because s/a/b/c asks for something or leaves the file", true},
		{":g/a/enew<Enter>", "Stopped, because enew asks for something or leaves the file", true},
		{":g/a/norm :<Enter>", "Done on 3 lines", false},
		{":g/z/d<Enter>", "No such lines", true},
		{":g<Enter>", "Usage: :g/pattern/command", true},
		{":g/(/d<Enter>", "Invalid pattern: (", true},
		{":g//d<Enter>", "Nothing to search for yet", true},
	})
}

// Stopping halfway leaves nothing open that would keep undo from working.
func TestGlobalStopped(t *testing.T) {
	e := open(t, "|a\na\nb")
	typeKeys(e, ":g/a/s/a/X/c<Enter>")
	if !e.idle() {
		t.Error("something is still going on")
	}
	typeKeys(e, "Gx")
	if typeKeys(e, "u"); marked(e) != "a\na\n|b" {
		t.Errorf("undo gave %q", marked(e))
	}
}

func TestListLines(t *testing.T) {
	tests := []struct{ name, path, keys, list, want string }{
		{"in a file", "f", ":g/two/<Enter>", "f:2: two|f:4: \ttwo again", "one\n|two\nthree\n\ttwo again\n"},
		{"the second", "f", ":g/two<Enter><Down>", "f:2: two|f:4: \ttwo again", "one\ntwo\nthree\n\t|two again\n"},
		{"without a name", "", ":g/two/<Enter><Down>", "[No Name]:2: two|[No Name]:4: \ttwo again", "one\ntwo\nthree\n\t|two again"},
		{"the others", "", ":v/two/<Enter><Down>", "[No Name]:1: one|[No Name]:3: three", "one\ntwo\n|three\n\ttwo again"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			const text = "one\ntwo\nthree\n\ttwo again"
			e := open(t, text)
			if tt.path != "" {
				e = workspace(t)
				write(t, tt.path, text+"\n")
				if err := e.Open(tt.path); err != nil {
					t.Fatal(err)
				}
			}
			typeKeys(e, tt.keys)
			var all []string
			for _, c := range e.picker.all {
				all = append(all, c.text)
			}
			want := strings.ReplaceAll(tt.list, "\t", "")
			if got := strings.Join(all, "|"); got != want {
				t.Errorf("listed %q, want %q", got, want)
			}
			if typeKeys(e, "<Enter>"); marked(e) != strings.TrimSuffix(tt.want, "\n") {
				t.Errorf("went to %q, want %q", marked(e), tt.want)
			}
			if typeKeys(e, "<C-o>"); e.View().Cursor.Line != 0 {
				t.Errorf("Ctrl-O came back to %v", e.View().Cursor)
			}
		})
	}
}

func TestNormal(t *testing.T) {
	runKeys(t, []keyTest{
		{"here", "a|b\nc", ":norm x<Enter>", "|a\nc"},
		{"typing", "|ab\nc", ":norm A;<Enter>", "ab|;\nc"},
		{"on several lines", "|a\nb\nc", ":1,2norm A;<Enter>", "a;\nb|;\nc"},
		{"on a selection", "|a\nb\nc", "Vj:norm Iz<Enter>", "za\n|zb\nc"},
		{"half a command", "a|b\nc", ":norm xd<Enter>", "|a\nc"},
		{"what comes after a failure", "|ab", ":norm fzx<Enter>", "|ab"},
	})
	runMessages(t, "ab", []messageTest{
		{":norm<Enter>", "Usage: :norm keys", true},
		{":norm <F5><Enter>", "Can't type <F5>", true},
	})
	e := open(t, "|ab\nc")
	if e.Execute("norm ix<Esc>j0iy"); marked(e) != "xab\n|yc" {
		t.Errorf("with special keys, got %q", marked(e))
	}
	e.registers["a"] = Register{Text: ":norm @a<Enter>"}
	typeKeys(e, "@a")
	if msg, _ := e.Message(); !strings.Contains(msg, "without end") {
		t.Errorf("a macro that types itself says %q", msg)
	}
}

// harmless reports whether a command keeps to the text of the current file, and
// can't make it grow without end.
func harmless(s string) bool {
	m := regexp.MustCompile(`^[ :0-9,.$%+-]*(m|move|t|co|copy|j|pu|sort|s|d|>|<|norm|g|v)(\W.*)?$`).FindStringSubmatch(s)
	if m == nil || len(s) > 40 {
		return false
	}
	switch arg := strings.TrimSpace(strings.TrimPrefix(m[2], "!")); m[1] {
	case "norm":
		return regexp.MustCompile(`^[a-pr-yA-PR-Y0-9 ;.,$^{}>-]*$`).MatchString(arg)
	case "g", "v":
		if arg != "" {
			_, do := cutUnescaped(arg[1:], arg[0])
			return strings.TrimSpace(do) == "" || harmless(do)
		}
	}
	return true
}

func FuzzCommands(f *testing.F) {
	for _, s := range []string{
		"2,3m0", "1t$", "sort! iu", "g/o/m0", "v/o/d", "g/^/t.", "%s/o/\\n/g", "g/e/s//x/|d", "g/./norm J", "g/t/.,+2d", "2,4>", "g/o/norm yyP", "sort /e/ r", "g/o/j", "2,4j!", "g/t/d|pu", "1,3d", "0pu",
	} {
		f.Add(s, s)
	}
	f.Fuzz(func(t *testing.T, a, b string) {
		const text = "one\n\n\ttwo\nthree é\n  four\nfour\nlast one"
		e := open(t, text)
		for _, s := range []string{a, b} {
			if !harmless(s) || manyTimes.MatchString(s) {
				return
			}
			e.Execute(s)
			if e.picker != nil {
				typeKeys(e, "<Esc>")
			}
			e.abandon()
			if v := e.View(); v.Clamp(v.Cursor) != v.Cursor {
				t.Fatalf("after %q the cursor is at %v", s, v.Cursor)
			}
		}
		typeKeys(e, "999u")
		if got := string(e.View().Bytes()); got != text {
			t.Errorf("undoing %q and %q gave %q", a, b, got)
		}
	})
}

func TestFollow(t *testing.T) {
	at := func(line, col int) buffer.Pos { return buffer.Pos{Line: line, Col: col} }
	tests := []struct {
		name  string
		lines []int
		c     buffer.Change
		want  []int
	}{
		{"above", []int{5, 7}, buffer.Change{From: at(1, 0), To: at(2, 0), End: at(1, 0)}, []int{4, 6}},
		{"below", []int{5, 7}, buffer.Change{From: at(8, 0), To: at(8, 0), End: at(9, 0)}, []int{5, 7}},
		{"between", []int{5, 7}, buffer.Change{From: at(6, 0), To: at(6, 0), End: at(8, 0)}, []int{5, 9}},
		{"within one", []int{5, 7}, buffer.Change{From: at(5, 1), To: at(5, 2), End: at(5, 1)}, []int{5, 7}},
		{"all of one", []int{5, 7}, buffer.Change{From: at(5, 0), To: at(5, 2), End: at(5, 1)}, []int{5, 7}},
		{"one deleted", []int{5, 7}, buffer.Change{From: at(5, 0), To: at(6, 0), End: at(5, 0)}, []int{6}},
		{"the last deleted", []int{5, 7}, buffer.Change{From: at(6, 3), To: at(7, 3), End: at(6, 3)}, []int{5}},
		{"all deleted", []int{5, 7}, buffer.Change{From: at(4, 0), To: at(9, 0), End: at(4, 0)}, nil},
		{"joined to the one above", []int{5, 7}, buffer.Change{From: at(4, 3), To: at(5, 0), End: at(4, 4)}, []int{6}},
		{"a line put above", []int{5, 7}, buffer.Change{From: at(5, 0), To: at(5, 0), End: at(6, 0)}, []int{6, 8}},
		{"none left", nil, buffer.Change{From: at(5, 0), To: at(5, 0), End: at(6, 0)}, nil},
	}
	for _, tt := range tests {
		w := &follow{lines: tt.lines}
		w.changed(tt.c)
		var got []int
		for n, ok := w.next(); ok; n, ok = w.next() {
			got = append(got, n)
		}
		if !slices.Equal(got, tt.want) {
			t.Errorf("%s: got %v, want %v", tt.name, got, tt.want)
		}
	}
}
