package editor

import "testing"

// Going up and down keeps to the column that the cursor was last put in.
func TestAim(t *testing.T) {
	runKeys(t, []keyTest{
		{"", "ab|cd\n\nabcd", "jj", "abcd\n\nab|cd"},
		{"", "abc|d\nabcd", "xj", "abc\nab|cd"},
		{"", "ab|cd\nabcd", "Dj", "ab\na|bcd"},
		{"", "a|b\nabcd", "A<Esc>j", "ab\na|bcd"},
		{"", "a|b\nabcd", "A<Down>x<Esc>", "ab\nab|xcd"},
		{"", "|ab\nabcd\na\nabcd", "$jjj", "ab\nabcd\na\nabc|d"},
		{"in columns", "|\tb\nabcdef", "lj", "\tb\nabcd|ef"},
	})
}

func TestJumpListIsLimited(t *testing.T) {
	e := open(t, numbered(200))
	for i := range 150 {
		typeKeys(e, itoa(i+2)+"G")
	}
	if got := len(e.View().jumps); got != 100 {
		t.Errorf("kept %d jumps, want 100", got)
	}
}
