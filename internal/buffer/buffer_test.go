package buffer

import (
	"bytes"
	"cmp"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

func TestReplace(t *testing.T) {
	tests := []struct {
		name, text string
		from, to   Pos
		with, want string
		end        Pos
	}{
		{"insert", "ac", Pos{0, 1}, Pos{0, 1}, "b", "abc", Pos{0, 2}},
		{"insert lines", "ad", Pos{0, 1}, Pos{0, 1}, "b\nc", "ab\ncd", Pos{1, 1}},
		{"delete", "abc", Pos{0, 1}, Pos{0, 2}, "", "ac", Pos{0, 1}},
		{"join", "a\nb", Pos{0, 1}, Pos{1, 0}, "", "ab", Pos{0, 1}},
		{"across lines", "one\ntwo\nsix", Pos{0, 1}, Pos{2, 2}, "-", "o-x", Pos{0, 2}},
		{"reversed", "abc", Pos{0, 2}, Pos{0, 1}, "X", "aXc", Pos{0, 2}},
		{"out of range", "a", Pos{0, 9}, Pos{9, 9}, "b", "ab", Pos{0, 2}},
		{"inside a character", "é", Pos{0, 1}, Pos{0, 1}, "x", "xé", Pos{0, 1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := FromString(tt.text)
			end := b.Replace(tt.from, tt.to, tt.with)
			if got := b.Slice(Pos{}, b.End()); got != tt.want || end != tt.end {
				t.Errorf("got %q ending %v, want %q ending %v", got, end, tt.want, tt.end)
			}
			b.Undo()
			if got := b.Slice(Pos{}, b.End()); got != tt.text {
				t.Errorf("undo gave %q, want %q", got, tt.text)
			}
		})
	}
}

func TestAdjust(t *testing.T) {
	// "ab\ncd\nef" with "b\nc" replaced by "X", "X\nY" or nothing.
	tests := []struct {
		name string
		end  Pos
		in   Pos
		want Pos
	}{
		{"before", Pos{0, 2}, Pos{0, 0}, Pos{0, 0}},
		{"at the start", Pos{0, 2}, Pos{0, 1}, Pos{0, 1}},
		{"inside", Pos{0, 2}, Pos{1, 0}, Pos{0, 1}},
		{"just after", Pos{0, 2}, Pos{1, 1}, Pos{0, 2}},
		{"later on the line", Pos{0, 2}, Pos{1, 2}, Pos{0, 3}},
		{"next line", Pos{0, 2}, Pos{2, 1}, Pos{1, 1}},
		{"next line, same number of lines", Pos{1, 1}, Pos{2, 1}, Pos{2, 1}},
		{"later on the line after a deletion", Pos{0, 1}, Pos{1, 2}, Pos{0, 2}},
	}
	for _, tt := range tests {
		c := Change{Pos{0, 1}, Pos{1, 1}, tt.end}
		if got := c.Adjust(tt.in); got != tt.want {
			t.Errorf("%s: %v became %v, want %v", tt.name, tt.in, got, tt.want)
		}
	}
}

func TestOnChange(t *testing.T) {
	b := FromString("one two")
	var got []Change
	b.OnChange = func(c Change) { got = append(got, c) }
	b.Replace(Pos{0, 0}, Pos{0, 3}, "1\n2")
	b.Replace(Pos{0, 0}, Pos{0, 1}, "1") // no change
	b.Undo()
	b.Redo()
	do := Change{Pos{0, 0}, Pos{0, 3}, Pos{1, 1}}
	undo := Change{Pos{0, 0}, Pos{1, 1}, Pos{0, 3}}
	if want := []Change{do, undo, do}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestBeforeChange(t *testing.T) {
	b := FromString("one")
	var seen []string
	b.BeforeChange = func() {
		seen = append(seen, b.Line(0))
		b.saved() // which is what it is for
	}
	b.Replace(Pos{0, 0}, Pos{0, 3}, "two")
	b.Replace(Pos{0, 0}, Pos{0, 3}, "two") // no change
	b.Undo()
	b.Undo() // nothing left
	b.Redo()
	b.Redo()
	if want := []string{"one", "two", "one"}; !slices.Equal(seen, want) {
		t.Errorf("got %q, want %q", seen, want)
	}
	if !b.Modified() {
		t.Error("the change passed for saved")
	}
}

func TestWholeLines(t *testing.T) {
	tests := []struct {
		name string
		do   func(*Buffer)
		want string
	}{
		{"delete first", func(b *Buffer) { b.DeleteLines(0, 0) }, "b\nc"},
		{"delete last", func(b *Buffer) { b.DeleteLines(1, 2) }, "a"},
		{"delete all", func(b *Buffer) { b.DeleteLines(0, 2) }, ""},
		{"insert first", func(b *Buffer) { b.InsertLines(0, "x\ny") }, "x\ny\na\nb\nc"},
		{"insert last", func(b *Buffer) { b.InsertLines(3, "x") }, "a\nb\nc\nx"},
		{"replace one", func(b *Buffer) { b.ReplaceLines(1, 2, []string{"x", "", "y"}) }, "a\nx\n\ny\nc"},
		{"replace all", func(b *Buffer) { b.ReplaceLines(0, 3, []string{"x"}) }, "x"},
		{"replace with an empty one", func(b *Buffer) { b.ReplaceLines(1, 2, []string{""}) }, "a\n\nc"},
		{"replace with none", func(b *Buffer) { b.ReplaceLines(0, 2, nil) }, "c"},
		{"replace none", func(b *Buffer) { b.ReplaceLines(1, 1, []string{"x", ""}) }, "a\nx\n\nb\nc"},
		{"replace none at the end", func(b *Buffer) { b.ReplaceLines(3, 3, []string{"x"}) }, "a\nb\nc\nx"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := FromString("a\nb\nc")
			tt.do(b)
			if got := b.Slice(Pos{}, b.End()); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestModifiedTracksSavedState(t *testing.T) {
	b := FromString("a\n")
	check := func(when string, want bool) {
		t.Helper()
		if b.Modified() != want {
			t.Errorf("%s: Modified() = %v, want %v", when, !want, want)
		}
	}
	check("fresh", false)
	b.Insert(Pos{}, "1")
	check("edited", true)
	b.Undo()
	check("undone", false)
	b.Redo()
	b.saved()
	check("saved", false)
	b.Undo()
	check("undone past the save", true)
	b.Insert(Pos{}, "2")
	check("new edit in place of the saved one", true)
}

// Saving in the middle of a change has to leave a state that undo comes back
// to, or the rest of the change would pass for saved.
func TestSavedDuringChange(t *testing.T) {
	b := FromString("a\n")
	b.Begin(Pos{})
	b.Insert(Pos{}, "1")
	b.saved()
	if b.Modified() {
		t.Error("modified just after saving")
	}
	b.Insert(Pos{0, 1}, "2")
	b.Commit()
	for _, tt := range []struct {
		do       func() (Pos, bool)
		want     string
		at       Pos
		modified bool
	}{
		{b.Undo, "1a", Pos{0, 1}, false}, {b.Undo, "a", Pos{}, true}, {b.Redo, "1a", Pos{}, false}, {b.Redo, "12a", Pos{0, 1}, true},
	} {
		if at, ok := tt.do(); !ok || at != tt.at || b.Line(0) != tt.want || b.Modified() != tt.modified {
			t.Errorf("got %q at %v (%v), modified %v; want %+v", b.Line(0), at, ok, b.Modified(), tt)
		}
	}
}

func TestGroupedChangeUndoesTogether(t *testing.T) {
	b := FromString("abc")
	b.Begin(Pos{0, 2})
	b.Replace(Pos{0, 0}, Pos{0, 1}, "")
	b.Begin(Pos{}) // nested
	b.Insert(Pos{0, 2}, "d")
	b.Commit()
	b.Insert(Pos{0, 3}, "\ne")
	b.Commit()
	if got := string(b.Bytes()); got != "bcd\ne" {
		t.Fatalf("got %q", got)
	}
	if p, ok := b.Undo(); !ok || p != (Pos{0, 2}) {
		t.Errorf("Undo() = %v, %v; want the cursor back at {0 2}", p, ok)
	}
	if got := string(b.Bytes()); got != "abc" {
		t.Errorf("after undo got %q", got)
	}
	if _, ok := b.Undo(); ok {
		t.Error("should have been a single change")
	}
}

func TestChangesAreToldApart(t *testing.T) {
	b := FromString("abc")
	insert := func() { b.Insert(Pos{}, "x") }
	undo, redo := func() { b.Undo() }, func() { b.Redo() }
	steps := []struct {
		do                 func()
		undoable, redoable int
	}{
		{func() {}, 0, 0}, {insert, 1, 0}, {insert, 2, 0}, {undo, 1, 2}, {undo, 0, 1}, {redo, 1, 2}, {insert, 3, 0}, {undo, 1, 3},
	}
	for i, s := range steps {
		if s.do(); b.Undoable() != s.undoable || b.Redoable() != s.redoable {
			t.Errorf("step %d: %d could be undone and %d redone, want %d and %d", i, b.Undoable(), b.Redoable(), s.undoable, s.redoable)
		}
	}
}

// Every step types a letter, undoes ("<"), redoes (">"), or saves ("!").
func TestJoin(t *testing.T) {
	tests := []struct{ name, before, then, want string }{
		{"nothing", "", "", "-!"},
		{"nothing new", "ab", "", "ab a -!"},
		{"one change", "a", "b", "ab a -!"},
		{"several", "ab", "cde", "abcde ab a -!"},
		{"from the start", "", "abc", "abc -!"},
		{"undone in between", "ab", "cd<e", "abce ab a -!"},
		{"undone further", "abc", "<<de", "ade a -!"},
		{"only undone", "abc", "<", "ab a -!"},
		{"redone", "abc<<", ">", "ab a -!"},
		{"saved before", "a!", "bcd", "abcd a! -"},
		{"saved in between", "a", "bc!de", "abcde abc! a -"},
		{"saved after the first", "a", "b!cd", "abcd ab! a -"},
		{"saved at the end", "a", "bcd!", "abcd! a -"},
		{"saved, and undone since", "ab!<", "cd", "acd a -"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := FromString("")
			do := func(steps string) {
				for _, s := range steps {
					switch s {
					case '<':
						b.Undo()
					case '>':
						b.Redo()
					case '!':
						b.saved()
					default:
						b.Insert(b.End(), string(s))
					}
				}
			}
			do(tt.before)
			last := b.Undoable()
			do(tt.then)
			b.Join(last)
			state := func() string { return cmp.Or(b.Line(0), "-") + map[bool]string{false: "!"}[b.Modified()] }
			states := []string{state()}
			for b.Undoable() != 0 {
				b.Undo()
				states = append(states, state())
			}
			got := strings.Join(states, " ")
			if got != tt.want {
				t.Errorf("undoing goes through %q, want %q", got, tt.want)
			}
			for _, want := range slices.Backward(states[:len(states)-1]) {
				if b.Redo(); state() != want {
					t.Errorf("redoing gives %q, want %q", state(), want)
				}
			}
		})
	}
}

// Apply random edits, then check that undo retraces every state exactly.
func TestUndoRetracesRandomEdits(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	bits := []string{"", "a", "\n", "é", "x\ny", "\n\n", "👩‍🚀", "\t", "e\u0301", "\xff"}
	for range 300 {
		b := FromString("one\ntwo\n\nthree")
		states := []string{b.Slice(Pos{}, b.End())}
		randPos := func() Pos {
			l := r.IntN(b.Len())
			return Pos{l, r.IntN(len(b.Line(l)) + 1)}
		}
		for range 20 {
			n := len(b.undo)
			b.Begin(Pos{})
			for range 1 + r.IntN(3) {
				b.Replace(randPos(), randPos(), bits[r.IntN(len(bits))])
			}
			b.Commit()
			if len(b.undo) > n {
				states = append(states, b.Slice(Pos{}, b.End()))
			}
		}
		for i := len(states) - 2; i >= 0; i-- {
			b.Undo()
			if got := b.Slice(Pos{}, b.End()); got != states[i] {
				t.Fatalf("undo to state %d gave %q, want %q", i, got, states[i])
			}
		}
		for i := 1; i < len(states); i++ {
			b.Redo()
			if got := b.Slice(Pos{}, b.End()); got != states[i] {
				t.Fatalf("redo to state %d gave %q, want %q", i, got, states[i])
			}
		}
	}
}

func TestBecome(t *testing.T) {
	tests := []struct{ name, from, to, changes string }{
		{"the same", "a\nb\n", "a\nb\n", "[]"},
		{"a line changed", "a\nb\nc\n", "a\nx\nc\n", "[{{1 0} {1 1} {1 1}}]"},
		{"lines added and removed", "a\nb\nc\nd\n", "x\na\nb\nd\n", "[{{2 0} {3 0} {2 0}} {{0 0} {0 0} {1 0}}]"},
		{"a line added at the end", "a\n", "a\nb\n", "[{{0 1} {0 1} {1 1}}]"},
		{"to nothing", "a\nb\n", "", "[{{0 0} {1 1} {0 0}}]"},
		{"from nothing", "", "a\nb\n", "[{{0 0} {0 0} {1 1}}]"},
		{"other line breaks", "a\nb\n", "a\r\nb\r\n", "[]"},
		{"other line breaks and text", "a\r\nb\r\n", "a\nx\n", "[{{1 0} {1 1} {1 1}}]"},
		{"line breaks that no longer agree", "a\r\nb\r\n", "a\r\nb\n", "[{{0 0} {0 1} {0 2}}]"},
		{"a missing line break at the end", "a\nb\n", "a\nb", "[]"},
		{"a byte order mark", "a\n", "\ufeffa\n", "[]"},
		{"nothing to a blank line", "", "\n", "[]"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := FromString(tt.from)
			changes := []Change{}
			b.OnChange = func(c Change) { changes = append(changes, c) }
			b.Become(FromString(tt.to), Pos{})
			if got := string(b.Bytes()); got != tt.to {
				t.Errorf("became %q, want %q", got, tt.to)
			}
			if got := fmt.Sprint(changes); got != tt.changes {
				t.Errorf("changed %s, want %s", got, tt.changes)
			}
		})
	}
}

// However two texts and the way they are stored differ, one can become the
// other, and undo and redo go back and forth between exactly those.
func TestBecomeAnything(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	bits := []string{"a", "b", "c", "\n", "\n", "\r\n", "\r\n", "\r", "é", "\xff"}
	random := func() string {
		s := []string{"", "", "", bom}[r.IntN(4)]
		for range r.IntN(12) {
			s += bits[r.IntN(len(bits))]
		}
		if r.IntN(2) == 0 { // or else hardly any would have only Windows line breaks
			s = strings.ReplaceAll(strings.ReplaceAll(s, "\r", ""), "\n", "\r\n")
		}
		return s
	}
	for range 5000 {
		one, two, three := random(), random(), random()
		b := FromString(one)
		for _, s := range []string{two, three} {
			if b.Become(FromString(s), Pos{}); string(b.Bytes()) != s {
				t.Fatalf("from %q, %q became %q", one, s, b.Bytes())
			}
		}
		for b.Undoable() != 0 {
			b.Undo()
		}
		if got := string(b.Bytes()); got != one {
			t.Fatalf("by way of %q and %q, %q came back as %q", two, three, one, got)
		}
		for b.Redoable() != 0 {
			b.Redo()
		}
		if got := string(b.Bytes()); got != three {
			t.Fatalf("by way of %q and %q, redoing gave %q, want %q", one, two, got, three)
		}
	}
}

func TestSame(t *testing.T) {
	tests := []struct {
		a, b string
		want bool
	}{
		{"a\n", "a\n", true}, {"a\n", "b\n", false}, {"a\n", "a", false}, {"a\n", "a\r\n", false}, {"", "\n", false}, {"a\n", "\ufeffa\n", false},
	}
	for _, tt := range tests {
		if got := FromString(tt.a).Same(FromString(tt.b)); got != tt.want {
			t.Errorf("Same(%q, %q) = %v", tt.a, tt.b, got)
		}
	}
}

// A change to nothing but how a file is stored is one to save and to undo.
func TestOnlyFormatChanges(t *testing.T) {
	b := FromString("a\nb\n")
	b.Become(FromString("a\r\nb\r\n"), Pos{1, 0})
	steps := []struct {
		name     string
		do       func() (Pos, bool)
		want     string
		modified bool
	}{
		{"changed", func() (Pos, bool) { return Pos{1, 0}, true }, "a\r\nb\r\n", true},
		{"undone", b.Undo, "a\nb\n", false},
		{"redone", b.Redo, "a\r\nb\r\n", true},
	}
	for _, s := range steps {
		if at, ok := s.do(); at != (Pos{1, 0}) || !ok || string(b.Bytes()) != s.want || b.Modified() != s.modified {
			t.Errorf("%s: at %v, %q, modified %v", s.name, at, b.Bytes(), b.Modified())
		}
	}
}

// Undoing a change to how a file is stored has to undo that too, or carriage
// returns could be doubled or lost.

// However much is typed, one undo takes it back, and nothing copies all of it
// for every key.
func TestUndoTyping(t *testing.T) {
	b := FromString("a")
	b.Begin(Pos{})
	p := b.End()
	for range 3000 {
		p = b.Insert(b.Insert(p, "xyz"), "\n")
	}
	b.Commit()
	if n := len(b.undo[0].edits); n < 2 || n > 10 {
		t.Errorf("it was kept in %d parts", n)
	}
	typed := string(b.Bytes())
	if b.Undo(); string(b.Bytes()) != "a" {
		t.Errorf("undo gave %.50q", b.Bytes())
	}
	if b.Redo(); string(b.Bytes()) != typed {
		t.Errorf("redo gave %.50q", b.Bytes())
	}
}

func TestEndLike(t *testing.T) {
	for _, s := range []string{"a", "a\n", "b\r\nc", "b\r\nc\r\n"} {
		b := FromString("x\ny\n")
		b.EndLike(FromString(s))
		if want := map[bool]string{true: "x\ny\n", false: "x\ny"}[strings.HasSuffix(s, "\n")]; string(b.Bytes()) != want {
			t.Errorf("like %q it is %q", s, b.Bytes())
		}
	}
}

func TestUndoFormat(t *testing.T) {
	const one, two = "a\r\nb\n", "a\r\nc\r\n"
	b := FromString(one)
	b.Become(FromString(two), Pos{})
	b.Insert(b.End(), "!")
	b.Undo()
	for range 2 {
		if b.Undo(); string(b.Bytes()) != one {
			t.Errorf("undo gave %q, want %q", b.Bytes(), one)
		}
		if b.Redo(); string(b.Bytes()) != two {
			t.Errorf("redo gave %q, want %q", b.Bytes(), two)
		}
	}
}

// Opening a file and saving it untouched must not change a single byte.
func FuzzRoundTrip(f *testing.F) {
	for _, s := range []string{"", "\n", "\r\n", "a", "a\n", "a\r\nb\r\n", "a\r\nb\n", "a\r\nb", "\n\n", "\ufeff", "\ufeffa\n", "\xff\x00\n", "\r"} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		b := FromString(string(data))
		if got := b.Bytes(); !bytes.Equal(got, data) {
			t.Fatalf("got %q, want %q", got, data)
		}
		if b.Modified() {
			t.Fatal("a freshly loaded buffer is marked modified")
		}
	})
}

func TestFormat(t *testing.T) {
	tests := []struct{ text, want string }{
		{"a\n", ""},
		{"a", "noeol"},
		{"a\r\n", "crlf"},
		{"\ufeffa\r\nb", "crlf bom noeol"},
		{"a\r\nb\n", ""}, // mixed, so the "\r" stays in the text
	}
	for _, tt := range tests {
		if got := FromString(tt.text).Format(); got != tt.want {
			t.Errorf("Format of %q = %q, want %q", tt.text, got, tt.want)
		}
	}
}

func TestClamp(t *testing.T) {
	b := FromString("aé\nb")
	tests := []struct{ in, want Pos }{
		{Pos{-1, 5}, Pos{0, 0}},
		{Pos{0, -1}, Pos{0, 0}},
		{Pos{0, 2}, Pos{0, 1}}, // inside the é
		{Pos{0, 9}, Pos{0, 3}},
		{Pos{9, 0}, Pos{1, 1}},
	}
	for _, tt := range tests {
		if got := b.Clamp(tt.in); got != tt.want {
			t.Errorf("Clamp(%v) = %v, want %v", tt.in, got, tt.want)
		}
	}
}

func TestAtByte(t *testing.T) {
	tests := []struct {
		name, text string
		n          int
		want       Pos
	}{
		{"start", "ab\ncd\n", 0, Pos{0, 0}},
		{"line break", "ab\ncd\n", 2, Pos{0, 2}},
		{"next line", "ab\ncd\n", 3, Pos{1, 0}},
		{"past the end", "ab\ncd\n", 99, Pos{1, 2}},
		{"longer line breaks", "ab\r\ncd\r\n", 4, Pos{1, 0}},
		{"in the middle of one", "ab\r\ncd\r\n", 3, Pos{0, 2}},
		{"in the middle of a character", "é\n", 1, Pos{0, 0}},
		{"byte order mark", "\ufeffab\n", 1, Pos{0, 1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := FromString(tt.text)
			if got := b.AtByte(tt.n); got != tt.want {
				t.Errorf("got %v, want %v", got, tt.want)
			}
			if got, want := b.LineBreak(), 1+strings.Count(tt.text[:min(4, len(tt.text))], "\r"); got != want {
				t.Errorf("a line break takes %d bytes, want %d", got, want)
			}
		})
	}
}

func TestVersionChangesWithText(t *testing.T) {
	b := FromString("a")
	seen := map[int]bool{b.Version(): true}
	for _, step := range []func(){
		func() { b.Insert(Pos{}, "x") },
		func() { b.Undo() },
		func() { b.Redo() },
	} {
		step()
		if seen[b.Version()] {
			t.Errorf("version %d was used before", b.Version())
		}
		seen[b.Version()] = true
	}
	if _, ok := b.Redo(); ok {
		t.Error("there was nothing left to redo")
	}
}

func TestTypingIntoEmptyFileEndsWithNewline(t *testing.T) {
	b := New("")
	b.Insert(Pos{}, "hi")
	if got := string(b.Bytes()); got != "hi\n" {
		t.Errorf("got %q", got)
	}
}

func TestCRLFKeptForNewLines(t *testing.T) {
	b := FromString("a\r\nb\r\n")
	b.InsertLines(1, "new")
	if got := string(b.Bytes()); got != "a\r\nnew\r\nb\r\n" {
		t.Errorf("got %q", got)
	}
}

func BenchmarkTypeInLargeFile(b *testing.B) {
	buf := FromString(strings.Repeat("some line of text\n", 500_000))
	for i := range b.N {
		buf.Insert(Pos{250_000, i % 10}, "x")
	}
}

func BenchmarkNewlineInLargeFile(b *testing.B) {
	buf := FromString(strings.Repeat("some line of text\n", 500_000))
	for b.Loop() {
		buf.Insert(Pos{10, 0}, "\n")
	}
}

func TestCopy(t *testing.T) {
	b := FromString("one\r\ntwo\r\n")
	b.Path = "f"
	c := b.Copy()
	c.Insert(Pos{}, "x")
	b.Insert(Pos{1, 0}, "y")
	if got := string(c.Bytes()); got != "xone\r\ntwo\r\n" || c.Path != "f" {
		t.Errorf("the copy %q has %q", c.Path, got)
	}
	if got := string(b.Bytes()); got != "one\r\nytwo\r\n" {
		t.Errorf("the original has %q", got)
	}
}

func TestPart(t *testing.T) {
	tests := []struct {
		text       string
		first, end int
		want       string
	}{
		{"a\nb\nc\n", 0, 2, "a\nb\n"},
		{"a\nb\nc\n", 1, 3, "b\nc\n"},
		{"a\nb\nc", 1, 2, "b\n"},
		{"a\nb\nc", 1, 3, "b\nc"},
		{"a\r\nb\r\n", 1, 2, "b\r\n"},
		{"a\n\nb\n", 1, 2, "\n"},
		{"\n", 0, 1, "\n"},
		{"", 0, 1, ""},
	}
	for _, tt := range tests {
		b := FromString(tt.text)
		p := b.Part(tt.first, tt.end)
		if got := string(p.Bytes()); got != tt.want || p.Path != "" {
			t.Errorf("lines %d to %d of %q: got %q", tt.first, tt.end, tt.text, got)
		}
		if p.Insert(Pos{}, "x"); string(b.Bytes()) != tt.text {
			t.Errorf("changing the part changed %q to %q", tt.text, b.Bytes())
		}
	}
}

func TestLines(t *testing.T) {
	b := FromString("a\nb\n")
	b.Insert(Pos{Line: 1}, "x\n")
	if got := b.Lines(); !slices.Equal(got, []string{"a", "x", "b"}) {
		t.Errorf("got %q", got)
	}
}
