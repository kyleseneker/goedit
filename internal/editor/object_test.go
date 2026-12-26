package editor

import "testing"

func TestTextObjects(t *testing.T) {
	const block = "f() {\n\ta\n\t|b\n}"
	runKeys(t, []keyTest{
		{"", "one t|wo three", "diw", "one | three"},
		{"", "one t|wo three", "daw", "one |three"},
		{"daw at the end takes the space before", "one tw|o", "daw", "on|e"},
		{"daw alone", "tw|o", "daw", "|"},
		{"diw on space", "one|  two", "diw", "one|two"},
		{"daw on space", "one|  two x", "daw", "one| x"},
		{"", "|one two three", "d2iw", "|two three"},
		{"", "|one two three", "d2aw", "|three"},
		{"", "a |b.c d", "diW", "a | d"},
		{"diw on an empty line", "|", "diw", "|"},

		{"", `x = "a|b" + 1`, `di"`, `x = "|" + 1`},
		{"", `x = "a|b" + 1`, `da"`, `x = |+ 1`},
		{"", `x = "a|b"`, `da"`, `x |=`},
		{"finds the next string", `|x = "ab"`, `di"`, `x = "|"`},
		{"skips a closed string", `"a" |b "c"`, `di"`, `"a" b "|"`},
		{"escaped quote", `"a\"|b"`, `di"`, `"|"`},
		{"no string", "a|b", `di"`, "a|b"},
		{"unclosed", `"a|b`, `di"`, `"a|b`},
		{"", "'a|b'", "di'", "'|'"},
		{"", "`a|b`", "di`", "`|`"},

		{"", "f(a, (b|), c)", "di(", "f(a, (|), c)"},
		{"", "f(a, (b|), c)", "d2ib", "f(|)"},
		{"past a closed pair", "((a) b|c)", "di(", "(|)"},
		{"", "f(a|)", "da)", "|f"},
		{"on the opening bracket", "f|(a)", "di(", "f(|)"},
		{"", "a[1|]", "di]", "a[|]"},
		{"", "<a|b>", "di<", "<|>"},
		{"", "{a|b}", "diB", "{|}"},
		{"whole lines", block, "di{", "f() {\n|}"},
		{"", block, "ci{x<Esc>", "f() {\n\t|x\n}"},
		{"braces with nothing between", "{\n|}", "ci{x<Esc>", "{|x\n}"},
		{"outside", "a|b", "di(", "a|b"},
		{"unclosed bracket", "(a|b", "di(", "(a|b"},
		{"unknown object", "a|b", "diz", "a|b"},

		{"repeated", "f(a, (b |cd), e)", "vi(i(d", "f(|)"},
		{"repeated again", "(((|abc)))", "vi(i(i(d", "(|)"},
		{"repeated with the brackets", "(((|abc)))", "va(a(d", "(|)"},
		{"repeated as far as they go", "((|abc))", "vi(i(i(d", "(|)"},
		{"after selecting by hand", "((a|b c) d)", "vlllli(d", "(|)"},
		{"repeated on whole lines", "a {\n\tb {\n\t\t|c\n\t\td\n\t}\n}", "vi{i{d", "a {\n|}"},
		{"repeated from there to brackets in a line", "f(g{\n\t|c\n\td\n})", "vi{i(d", "f(|)"},

		{"", "a\n\nb\n|c\n\nd", "dip", "a\n\n|\nd"},
		{"", "a\n\nb\n|c\n\nd", "dap", "a\n\n|d"},
		{"dap at the end", "a\n\nb\n|c", "dap", "|a"},
		{"dip on blank lines", "a\n|\n\nb", "dip", "a\n|b"},
		{"more than there are", "|a\n\nb", "d9ip", "|"},
	})
}
