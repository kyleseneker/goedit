package editor

import (
	"strings"
	"testing"

	"github.com/kyleseneker/goedit/internal/buffer"
)

func TestGoToChanges(t *testing.T) {
	const five = "|1 x\n2 x\n3 x\n4 x\n5 x"
	runKeys(t, []keyTest{
		{"the last one", five, "jwxGg;", "1 x\n2| \n3 x\n4 x\n5 x"},
		{"older ones", five, "xjjxGg;g;", "| x\n2 x\n x\n4 x\n5 x"},
		{"with a count", five, "xjxjxG3g;", "| x\n x\n x\n4 x\n5 x"},
		{"and newer ones again", five, "xjxjxG3g;g,", " x\n| x\n x\n4 x\n5 x"},
		{"no further than the last", five, "xjxjxG3g;9g,", " x\n x\n| x\n4 x\n5 x"},
		{"one for changes in a row to a line", five, "xjx$xGg;g;", "| x\n \n3 x\n4 x\n5 x"},
		{"where typing ended", five, "jAabc<Esc>Gg;", "1 x\n2 xab|c\n3 x\n4 x\n5 x"},
		{"they move with the text", five, "jjxggdd:1t0<Enter>Gg;g;g;", "2 x\n2 x\n| x\n4 x\n5 x"},
		{"with a selection", five, "jjxggvg;d", "|x\n4 x\n5 x"},
	})
	runMessages(t, "a\nb", []messageTest{
		{"g;", "There's no older change to go to", true},
		{"g,", "There's no newer change to go to", true},
		{"xg;g;", "There's no older change to go to", true},
		{"xjxg;g,", "There's no newer change to go to", true},
	})
}

func TestChangesAreLimited(t *testing.T) {
	e := open(t, "|"+strings.Repeat("a\n", maxChanges+20))
	typeKeys(e, strings.Repeat("xj", maxChanges+10))
	if n := len(e.View().changes.places); n != maxChanges {
		t.Errorf("remembers %d places, want %d", n, maxChanges)
	}
}

func TestMarksOfTheLastChange(t *testing.T) {
	runKeys(t, []keyTest{
		{"the last change", "|a b\nc", "wrxj`.", "a |x\nc"},
		{"its line", "  |a b\nc", "wrxj'.", "  |a x\nc"},
		{"undone", "|a b\nc", "wrxju`.", "a |b\nc"},
		{"where typing stopped", "|a b", "axy<Esc>$`^", "axy| b"},
		{"what was put", "|a b", "ywP$`]", "a| a b"},
		{"words that were put, selected", "|ab cd", "yee$p`[v`]d", "ab c|d"},
		{"lines that were put", "|a\nb\nc", "yyjpgg`[d`]", "a\nb\n|a\nc"},
		{"lines that were put, selected", "|ab\nb", "yyjp`[v`]d", "ab\nb\n|"},
		{"lines put above", "a\n|bc\nd", "yykPG`]", "b|c\na\nbc\nd"},
		{"lines that start with an empty one", "|\na\nb", "yjGP`[", "\na\n|\na\nb"},
		{"all of the lines that were changed", "|a\na\nb\na\nb", ":%s/a/cc/<Enter>gg`]v`[d", "|\nb"},
		{"what was copied", "a |bc d", "yiw0`]", "a b|c d"},
		{"lines that were copied", "  a\n  |b\nc", "ykG`[", "|  a\n  b\nc"},
		{"in a range", "|a\na\na", "yyjp:'[,']s/a/b/<Enter>", "a\na\n|b\na"},
		{"where something was deleted", "ab|c", "x0`[", "a|b"},
	})
}

func TestInsertAgain(t *testing.T) {
	runKeys(t, []keyTest{
		{"", "|a b\nc", "axy<Esc>Ggiz<Esc>", "axy|z b\nc"},
		{"at the end of a line", "|a\nc", "Axy<Esc>Ggiz<Esc>", "axy|z\nc"},
		{"with a count", "|a\nc", "Ax<Esc>G3giz<Esc>", "axzz|z\nc"},
		{"after the text moved", "|a\nc", "jAx<Esc>ggOb<Esc>:2d<Enter>Ggiz<Esc>", "b|z\ncx"},
		{"without having typed", "a|b", "gix<Esc>", "a|xb"},
	})
}

func TestTouch(t *testing.T) {
	const text = "ab\n\ncd"
	at := func(line, col int) buffer.Pos { return buffer.Pos{Line: line, Col: col} }
	tests := []struct {
		name                       string
		from, to, wantFrom, wantTo buffer.Pos
	}{
		{"part of a line", at(0, 0), at(0, 2), at(0, 0), at(0, 1)},
		{"nothing", at(0, 1), at(0, 1), at(0, 1), at(0, 1)},
		{"a line and its break", at(0, 0), at(1, 0), at(0, 0), at(0, 1)},
		{"a break and two lines", at(0, 2), at(2, 2), at(1, 0), at(2, 1)},
		{"only a break", at(0, 2), at(1, 0), at(1, 0), at(1, 0)},
		{"an empty line at the end", at(0, 0), at(2, 0), at(0, 0), at(1, 0)},
	}
	for _, tt := range tests {
		f := open(t, "|"+text).View().File
		f.touch(tt.from, tt.to)
		if from, to := f.marks["["], f.marks["]"]; from != tt.wantFrom || to != tt.wantTo {
			t.Errorf("%s: from %v to %v, want %v to %v", tt.name, from, to, tt.wantFrom, tt.wantTo)
		}
	}
}
