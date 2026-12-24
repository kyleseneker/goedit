package editor

import "testing"

func TestMotions(t *testing.T) {
	const code = "if (a[1]) {\n\tcall(x, y)\n}\n\nnext para\nmore\n\n\nlast one"
	runKeys(t, []keyTest{
		{"", "a|bc", "h", "|abc"},
		{"h at start", "|abc", "h", "|abc"},
		{"", "abc|d", "2<Left>", "a|bcd"},
		{"", "abc|d", "9<BS>", "|abcd"},
		{"", "|abc", "l", "a|bc"},
		{"", "|abc", "9l", "ab|c"},
		{"l over accents", "|éa", "l", "é|a"},
		{"l on empty line", "|", "l", "|"},

		{"", "|a\nb\nc", "j", "a\n|b\nc"},
		{"", "|a\nb\nc", "9j", "a\nb\n|c"},
		{"", "a\nb\n|c", "2k", "|a\nb\nc"},
		{"", "a\nb|", "<Up>", "|a\nb"},
		{"column is kept", "abc|d\nx\nabcd", "jj", "abcd\nx\nabc|d"},
		{"column is by display width", "\t|x\nabcdef", "j", "\tx\nabcd|ef"},
		{"$ sticks to line ends", "|ab\nabcd\na", "$jj", "ab\nabcd\n|a"},
		{"$ sticks while going back up", "|ab\nabcd\na", "$jjk", "ab\nabc|d\na"},

		{"", "ab|c", "0", "|abc"},
		{"", "ab|c", "<Home>", "|abc"},
		{"", "|abc", "$", "ab|c"},
		{"", "|abc", "<End>", "ab|c"},
		{"", "|abc\nde", "2$", "abc\nd|e"},
		{"", "\tab|c", "^", "\t|abc"},
		{"^ on blank line", " |  ", "^", "  | "},
		{"", "|abc  ", "g_", "ab|c  "},
		{"", "|abcdef", "4|", "abc|def"},

		{"", "|a\n\tb", "+", "a\n\t|b"},
		{"", "|a\n\tb", "<Enter>", "a\n\t|b"},
		{"", "\ta\n|b", "-", "\t|a\nb"},
		{"", "a|\n b", "2_", "a\n |b"},

		{"", "|one two", "w", "one |two"},
		{"", "|a.b c", "3w", "a.b |c"},
		{"", "|a.b c", "W", "a.b |c"},
		{"w to next line", "|one\n  two", "w", "one\n  |two"},
		{"w stops on empty line", "|one\n\ntwo", "w", "one\n|\ntwo"},
		{"w at end", "on|e", "w", "on|e"},
		{"w from last word", "|one", "w", "on|e"},
		{"", "|one two", "e", "on|e two"},
		{"", "on|e two", "e", "one tw|o"},
		{"e over lines", "on|e\n\n two.", "e", "one\n\n tw|o."},
		{"", "|a.b c", "E", "a.|b c"},
		{"e at end", "one|", "e", "on|e"},
		{"e with the line break selected", "|one", "v$ed", "|"},
		{"e past trailing space", "|a  ", "e", "a | "},
		{"", "one tw|o", "b", "one |two"},
		{"", "one |two", "b", "|one two"},
		{"b over lines", "one\n  |two", "b", "|one\n  two"},
		{"b stops on empty line", "one\n\n|two", "b", "one\n|\ntwo"},
		{"b at start", "|one", "b", "|one"},
		{"", "a.b |c", "B", "|a.b c"},
		{"", "one tw|o", "ge", "on|e two"},
		{"", "a.b |c", "gE", "a.|b c"},
		{"ge at start", "on|e", "ge", "|one"},
		{"ge over lines", "one\n\n|two", "2ge", "on|e\n\ntwo"},
		{"accents are letters", "|naïve été x", "2w", "naïve été |x"},

		{"", "|a\nb\n\nc", "}", "a\nb\n|\nc"},
		{"", "|a\n\n\nb\n\nc", "2}", "a\n\n\nb\n|\nc"},
		{"} at the end", "|abc", "}", "ab|c"},
		{"", "a\n\nb\n|c", "{", "a\n|\nb\nc"},
		{"", "a\n\n\n|b", "2{", "|a\n\n\nb"},

		{"", "a\nb\n |c", "gg", "|a\nb\n c"},
		{"", "|a\nb\n c", "G", "a\nb\n |c"},
		{"", "|a\nb\nc", "2G", "a\n|b\nc"},
		{"", "|a\nb\nc", "2gg", "a\n|b\nc"},
		{"", "|a\nb", "99G", "a\n|b"},
		{"", "a\nb\n|c", "H", "|a\nb\nc"},
		{"", "|a\nb\nc", "M", "a\n|b\nc"},
		{"", "|a\nb\nc", "L", "a\nb\n|c"},
		{"", "|a\nb\nc", "2L", "a\n|b\nc"},

		{"", "|f(a[1])", "%", "f(a[1]|)"},
		{"", "f(a[1]|)", "%", "f|(a[1])"},
		{"% over lines", "|" + code, "$%", "if (a[1]) {\n\tcall(x, y)\n|}\n\nnext para\nmore\n\n\nlast one"},
		{"% back over lines", "{\n(\n|}", "%", "|{\n(\n}"},
		{"% without a bracket", "a|b", "%", "a|b"},
		{"% unclosed", "|(a", "%", "|(a"},
		{"% unopened", "a|)", "%", "a|)"},

		{"", "|abcabc", "fc", "ab|cabc"},
		{"", "|abcabc", "2fc", "abcab|c"},
		{"", "|abcabc", "tc", "a|bcabc"},
		{"", "abcab|c", "Fa", "abc|abc"},
		{"", "abcab|c", "Ta", "abca|bc"},
		{"", "|abc", "fz", "|abc"},
		{"", "ab|c", "Fz", "ab|c"},
		{"", "|abcabc", "fc;", "abcab|c"},
		{"", "|abcabcabc", "fc;,", "ab|cabcabc"},
		{"; after t moves on", "|abcabc", "tc;", "abca|bc"},
		{"; after T moves on", "abcabc|x", "Tc;", "abc|abcx"},
		{", after T", "abcab|ca", "Ta,", "abcab|ca"},
		{"; with no search", "|abc", ";", "|abc"},
		{"", "|aéa", "fé", "a|éa"},
	})
}

func TestMarks(t *testing.T) {
	runKeys(t, []keyTest{
		{"", "a |b\nc", "majgg`a", "a |b\nc"},
		{"", "a |b\nc", "maj'a", "|a b\nc"},
		{"", "|a\nb\nc", "G``", "|a\nb\nc"},
		{"", "|a\nb\nc", "G''", "|a\nb\nc"},
		{"unset", "a|b", "`z", "a|b"},
		{"clamped after deletion", "a\nb|", "maggdG`a", "|"},
	})
	runMessages(t, "a", []messageTest{
		{"`z", "Mark not set: z", true},
		{"m1", "named with a letter", true},
	})
}
