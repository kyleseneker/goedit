package editor

import "testing"

func TestOperators(t *testing.T) {
	runKeys(t, []keyTest{
		{"", "|one two", "dw", "|two"},
		{"", "one |two\nthree", "dw", "one| \nthree"},
		{"dw keeps the next line", "one |two\n\n  three", "dw", "one| \n\n  three"},
		{"dw over a blank line", "one |two\n  \n  three", "dw", "one| \n  \n  three"},
		{"", "|one\ntwo three", "d2w", "|three"},
		{"", "|one two three", "2dw", "|three"},
		{"", "one t|wo", "db", "one |wo"},
		{"", "|one two", "de", "| two"},
		{"", "a|bc", "dl", "a|c"},
		{"", "ab|c", "dl", "a|b"},
		{"", "a|bc", "dh", "|bc"},
		{"", "a|bc", "d$", "|a"},
		{"", "a|bc", "d0", "|bc"},
		{"", "|a,b,c", "d2f,", "|c"},
		{"", "|a,b", "dt,", "|,b"},
		{"", "a,|b", "dF,", "a|b"},
		{"", "|a,b,c", "df,d;", "|c"},
		{"d; with no search", "|abc", "d;", "|abc"},
		{"", "|(a)b", "d%", "|b"},
		{"dd", "a\n|b\nc", "dd", "a\n|c"},
		{"", "a\n|b\nc", "d9d", "|a"},
		{"dd on the last line", "a\n|b", "dd", "|a"},
		{"dd on the only line", "a|b", "dd", "|"},
		{"", "a\n|b\nc\nd", "dj", "a\n|d"},
		{"", "a\nb\n|c\nd", "dk", "a\n|d"},
		{"dj at the end", "a\n|b", "dj", "a\n|b"},
		{"", "a\n|b\nc", "dG", "|a"},
		{"", "a\n|b\nc", "dgg", "|c"},
		{"d} takes whole lines", "|a\nb\n\nc", "d}", "|\nc"},
		{"d} from mid-line", "a|b\nc\n\nd", "d}", "|a\n\nd"},
		{"cursor goes to the indent", "|a\n\tb", "dd", "\t|b"},
		{"", "\t|a", "dd", "|"},

		{"", "|one two", "cwX<Esc>", "|X two"},
		{"", "|one two three", "c2wX<Esc>", "|X three"},
		{"", "|a b", "cwX<Esc>", "|X b"},
		{"cw on space", "a|  b", "cwX<Esc>", "a|Xb"},
		{"", "|a.b c", "cWX<Esc>", "|X c"},
		{"cw on an empty line", "|\na", "cwX<Esc>", "|X\na"},
		{"cc keeps the indent", "\to|ne\ntwo", "ccX<Esc>", "\t|X\ntwo"},
		{"", "|a\nb\nc", "2ccX<Esc>", "|X\nc"},
		{"", "a|bc", "C<Esc>", "|a"},

		{"", "|one two", "ywP", "one| one two"},
		{"", "one t|wo", "yiwP", "one tw|otwo"},
		{"yy leaves the cursor", "a|b", "yyx", "|a"},
		{"", "\ta|B", "guu", "\t|ab"},
		{"copying selected lines", "a\nb|c\nd", "Vjy", "a\n|bc\nd"},
		{"copying them from the end", "abc\nb|c\nd", "Vky", "a|bc\nbc\nd"},
		{"yk moves up", "a\n|b\nc", "ykp", "a\n|a\nb\nb\nc"},
		{"empty yank", "(|)", "yi(p", "(|)"},

		{"", "|a\nb\nc", ">j", "\t|a\n\tb\nc"},
		{"", "\t\t|a", "<<", "\t|a"},
		{"", "|a", "<<", "|a"},
		{"", "|a\n\nb", "3>>", "\t|a\n\n\tb"},
		{"spaces stay spaces", "|a\n  b\n  c", ">>", "  |a\n  b\n  c"},
		{"odd indents become tabs", "\tx\n\ty\n      |a", ">>", "\tx\n\ty\n\t\t  |a"},
		{"", "|a\nb", "V2>", "\t\t|a\nb"},

		{"", "|One two", "gUw", "|ONE two"},
		{"", "|One two", "guw", "|one two"},
		{"", "|One two", "g~w", "|oNE two"},
		{"", "O|ne\ntwo", "gUU", "|ONE\ntwo"},
		{"", "O|ne\ntwo", "gUj", "O|NE\nTWO"},
		{"length can change", "|ⱥx", "gUl", "|Ⱥx"},
		{"", "|Nop, é1 xyz", "g?$", "|Abc, é1 klm"},
		{"", "a|b\nc", "g??", "|no\nc"},
		{"", "a|b\nc", "Vjg?", "|no\np"},
	})
}

// "v", "V", and Ctrl-V before a motion say what to take.
func TestForcedMotions(t *testing.T) {
	const text = "one tw|o\nthree four\n\nfive"
	runKeys(t, []keyTest{
		{"characters", text, "dvj", "one tw|four\n\nfive"},
		{"not as many", text, "dvb", "one| \nthree four\n\nfive"},
		{"one more", "|one two", "dvw", "|wo"},
		{"one less", "|one two", "dve", "|e two"},
		{"all but the last", "|one two", "dv$", "|o"},
		{"past a short line", "on|e\na\nb", "dvj", "o|n\na\nb"},
		{"lines", text, "dVb", "|three four\n\nfive"},
		{"lines up to a match", text, "dV/five<Enter>", "|"},
		{"a block", "o|ne\ntwo\nsix", "d<C-v>2j", "o|e\nto\nsx"},
		{"a block across", "o|ne two\nthree", "d<C-v>fw", "o|o\nthree"},
		{"a block to the end of each line", "o|ne\nthree", "y<C-v>$P", "o|nene\nthree"},
		{"a block that ends at a short line", "on|e\n\nb", "d<C-v>j", "|\n\nb"},
		{"a block changed", "o|ne\ntwo", "c<C-v>jx<Esc>", "o|xe\ntxo"},
		{"the last one counts", "|one two", "dVvw", "|wo"},
		{"again", "|a\nb\nc\nd", "dVwu.", "|b\nc\nd"},

		{"a word without its last letter", "|one two", "dviw", "|e two"},
		{"the line of a word", "one\n|two\nsix", "dViw", "one\n|six"},
		{"a paragraph's characters", "|a\nb\n\nc", "dvip", "|b\n\nc"},
		{"a match", "|a\nbcd", "/bcd<Enter>dvgn", "a\n|d"},
		{"nothing in there", "(|)", "dvi(", "(|)"},
		{"a changed word", "|one two", "cvwx<Esc>", "|xe two"},
		{"the line of a changed word", "a\n|one two", "cVwx<Esc>", "a\n|x"},
	})
}

func TestOperatorFailures(t *testing.T) {
	runMessages(t, "|a\nb\nc\nd", []messageTest{
		{"3yy", "3 lines yanked", false},
		{"2yy", "", false},
		{`"!yy`, "Invalid register: !", true},
		{`"!dd`, "Invalid register: !", true},
		{`"!cc`, "Invalid register: !", true},
	})
	for _, keys := range []string{`"!dd`, `"!cc`} {
		e := open(t, "|abc")
		typeKeys(e, keys)
		if got := marked(e); got != "|abc" || e.Mode() != Normal {
			t.Errorf("%s with a bad register left %q in mode %v", keys, got, e.Mode())
		}
	}
}
