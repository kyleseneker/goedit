package editor

import (
	"strings"
	"testing"

	"github.com/kyleseneker/goedit/internal/buffer"
)

func TestSentenceMotions(t *testing.T) {
	runKeys(t, []keyTest{
		{"", "|One. Two. Three.", ")", "One. |Two. Three."},
		{"", "|One. Two. Three.", "2)", "One. Two. |Three."},
		{"to the end", "One. T|wo", ")", "One. Tw|o"},
		{"", "One. Two. Th|ree.", "(", "One. Two. |Three."},
		{"", "One. Two. |Three.", "(", "One. |Two. Three."},
		{"", "One. Two. Th|ree.", "9(", "|One. Two. Three."},
		{"other signs", "|One! Two? Three", "))", "One! Two? |Three"},
		{"in quotes and brackets", "|\"One.\" (Two.) 'Three.' **Four.** x", "))))", "\"One.\" (Two.) 'Three.' **Four.** |x"},
		{"not in a number or name", "|One 1.5 a.b? Two", ")", "One 1.5 a.b? |Two"},
		{"on the next line", "|One\ntwo.\n  Three", ")", "One\ntwo.\n  |Three"},
		{"back over lines", "One.\nTwo\nthr|ee", "(", "One.\n|Two\nthree"},
		{"a paragraph ends one", "|One\n\n\nTwo", ")", "One\n|\n\nTwo"},
		{"and the next starts one", "|One\n\n\nTwo", "))", "One\n\n\n|Two"},
		{"back over blank lines", "One\n\n\n|Two", "(", "One\n|\n\nTwo"},
		{"blank lines at the start", "|\n\nOne", ")", "\n\n|One"},
		{"back to the start", "\n\nO|ne", "((", "|\n\nOne"},
		{"with an operator", "One. |Two. Three.", "d)", "One. |Three."},
		{"with an operator, to the end", "One. |Two.", "d)", "One.| "},
		{"whole lines with an operator", "|One.\nTwo.", "d)", "|Two."},
		{"back with an operator", "One. Two| x. Three.", "d(", "One. | x. Three."},
		{"and back where it was", "|One.\nTwo.", ")<C-o>", "|One.\nTwo."},
	})
}

func TestSentenceObjects(t *testing.T) {
	runKeys(t, []keyTest{
		{"", "One. T|wo. Three.", "dis", "One. | Three."},
		{"", "One. T|wo. Three.", "das", "One. |Three."},
		{"", "One. T|wo. Three.", "cisx<Esc>", "One. |x Three."},
		{"the first", "|One. Two.", "das", "|Two."},
		{"the last takes the space before", "One. T|wo.", "das", "One|."},
		{"the last, inside", "One. T|wo.", "dis", "One.| "},
		{"the only one", "a\n\nO|ne.\n\nb", "das", "a\n\n|\nb"},
		{"the only one, inside", "a\n\nO|ne.\n\nb", "dis", "a\n\n|\n\nb"},
		{"the only one, changed", "a\n\n  O|ne.\n\nb", "casx<Esc>", "a\n\n  |x\n\nb"},
		{"the only text", "O|ne", "das", "|"},
		{"over several lines", "One. Two\nth|ree. Four.", "das", "One. |Four."},
		{"whole lines", "One\nt|wo.\nThree.", "das", "|Three."},
		{"ending where the line does", "One. Two\nth|ree.\nFour.", "das", "One|.\nFour."},
		{"on the space after one", "One.|  Two. Three.", "dis", "One.|Two. Three."},
		{"on the space, around", "One.|  Two. Three.", "das", "One.| Three."},
		{"on space at the end of a line", "One. | \n\nTwo.", "dis", "One|.\n\nTwo."},
		{"on space at the end of a line, around", "One. | \n\nTwo.", "das", "One|.\n\nTwo."},
		{"space before the line's end", "One. T|wo. \nThree.", "das", "One.| \nThree."},
		{"several", "|One. Two. Three. Four.", "d2as", "|Three. Four."},
		{"several, inside", "|One. Two. Three. Four.", "d3is", "| Three. Four."},
		{"more than there are", "One. |Two. Three.\n\nFour.", "d9as", "One|.\n\nFour."},
		{"more than there are, inside", "One. |Two. Three.\n\nFour.", "d9is", "One.| \n\nFour."},
		{"in the indentation", "|  One. Two.", "dis", "  | Two."},
		{"on blank lines", "One.\n|\n\nTwo.", "dis", "One.\n|Two."},
		{"on blank lines, around", "One.\n|\n\nTwo.\n\nx", "das", "One.\n|\nx"},
		{"selected", "One. T|wo. Three.", "visd", "One. | Three."},
	})
}

// Whatever the text, a sentence contains the cursor, or it is on space.
func FuzzSentences(f *testing.F) {
	for _, s := range []string{"One. Two.\n\n  Three. ", "a.\n\n\n.b! c", "...\n? !", "a. \u0301b. c", "\t\n.\n"} {
		f.Add(s, uint(3))
	}
	f.Fuzz(func(t *testing.T, s string, at uint) {
		s = strings.ReplaceAll(s, "\r", "")
		e := open(t, strings.ReplaceAll(s, "|", ""))
		v := e.View()
		for range at % 50 {
			p, _ := v.forward(v.Cursor)
			v.moveTo(p)
		}
		v.clampCursor(false)
		was := v.Cursor
		for _, around := range []bool{false, true} {
			got := v.sentenceObject(around, 1)
			from, to := got.from, got.to
			if got.lines {
				from.Col, to = 0, v.lineEnd(to.Line)
			}
			if v.Clamp(from) != from || v.Clamp(to) != to || to.Before(from) {
				t.Fatalf("around %v at %v in %q: %v", around, was, s, got)
			}
			indent := buffer.Pos{Line: was.Line, Col: len(v.line())}
			if strings.TrimSpace(v.line()[:was.Col]) == "" {
				indent = v.firstNonBlank(was.Line) // the object starts after it
			}
			if was.Before(from) && from != indent || to.Before(was) {
				t.Errorf("around %v at %v in %q: %v", around, was, s, got)
			}
		}
		next, prev := v.nextSentence(was, false), v.prevSentence(was, false)
		if next.Before(was) || was.Before(prev) || next == was && was != v.End() {
			t.Errorf("at %v in %q the next is at %v, the one before at %v", was, s, next, prev)
		}
	})
}
