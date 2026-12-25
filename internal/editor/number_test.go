package editor

import "testing"

func TestAddHere(t *testing.T) {
	runKeys(t, []keyTest{
		{"at the cursor", "a |7 b", "<C-a>", "a |8 b"},
		{"further on", "|a 7 b", "<C-a>", "a |8 b"},
		{"from its last digit", "1|7", "<C-a>", "1|8"},
		{"not what is behind", "7 |a 1", "<C-a>", "7 a |2"},
		{"less", "|7", "<C-x>", "|6"},
		{"with a count", "|7", "12<C-a>", "1|9"},
		{"longer", "|99", "<C-a>", "10|0"},
		{"shorter", "|100", "<C-x>", "9|9"},
		{"below zero", "|1", "3<C-x>", "-|2"},
		{"from below zero", "|-1", "3<C-a>", "|2"},
		{"on the sign", "a |-1", "<C-a>", "a |0"},
		{"zeros at the start", "|007", "<C-a>", "00|8"},
		{"zeros at the start, longer", "|099", "<C-a>", "10|0"},
		{"zeros at the start, below zero", "|001", "3<C-x>", "-00|2"},
		{"too long for a machine word", "|99999999999999999999", "<C-a>", "10000000000000000000|0"},
		{"a date", "2026-|01-05", "<C-a>", "2026-0|2-05"},
		{"the end of a date", "2026-01|-05", "<C-a>", "2026-01-0|6"},
		{"after a bracket", "a[1]|-5", "<C-a>", "a[1]-|6"},
		{"after a space", "a |-5", "<C-a>", "a -|4"},
		{"part of a name", "|h1", "<C-a>", "h|2"},
		{"in another script", "é|-5", "<C-a>", "é-|6"},

		{"hexadecimal", "|0x0f", "<C-a>", "0x1|0"},
		{"hexadecimal, from a letter", "0x0|f", "<C-x>", "0x0|e"},
		{"hexadecimal, longer", "|0xff", "<C-a>", "0x10|0"},
		{"hexadecimal, capitals", "|0XAF", "<C-a>", "0XB|0"},
		{"hexadecimal, no letters", "|0x09", "<C-a>", "0x0|a"},
		{"hexadecimal, below zero", "|0x01", "2<C-x>", "|0x01"},
		{"binary", "|0b0111", "<C-a>", "0b100|0"},
		{"zero", "|0", "<C-a>", "|1"},

		{"no number", "|a", "<C-a>", "|a"},
		{"no number left", "1 |a", "<C-a>", "1 |a"},
		{"on an empty line", "|\n1", "<C-a>", "|\n1"},
		{"repeated", "|1", "5<C-a>.", "1|1"},
		{"repeated with a count", "|1", "5<C-a>2.", "|8"},
	})
	runMessages(t, "0x0 a", []messageTest{
		{"<C-x>", belowZero, true}, {"$<C-a>", noNumber, true}, {"$v<C-a>", noNumber, true}, {"V<C-x>", belowZero, true},
	})
}

func TestAddToSelected(t *testing.T) {
	const list = "|0. a\n0. b\nc\n0. d 9"
	runKeys(t, []keyTest{
		{"lines", list, "VG<C-a>", "|1. a\n1. b\nc\n1. d 9"},
		{"lines, from the end", "1\n|1", "Vk<C-x>", "|0\n0"},
		{"counting up", list, "VGg<C-a>", "|1. a\n2. b\nc\n3. d 9"},
		{"counting up by more", list, "VG5g<C-a>", "|5. a\n10. b\nc\n15. d 9"},
		{"counting down", "|9\n9", "Vjg<C-x>", "|8\n7"},
		{"with a count", list, "VG5<C-a>", "|5. a\n5. b\nc\n5. d 9"},
		{"characters", "1 |1 1\n1 1 1", "vj<C-a>", "1 |2 1\n2 1 1"},
		{"part of a number", "1|23", "v<C-a>", "1|33"},
		{"a block", "1 |1 1\n1 1 1", "<C-v>j<C-a>", "1 |2 1\n1 2 1"},
		{"a sign outside of the selection", "a -|5", "v<C-a>", "a -|6"},
		{"a date", "|2026-01-05", "f-vlll<C-a>", "2026|-02-05"},
		{"some can't", "|0x0\n1", "Vj<C-x>", "|0x0\n0"},
		{"repeated", "|1\n1", "Vj<C-a>.", "|3\n3"},
		{"not in Normal mode", "|1", "g<C-a>", "|1"},
	})
}
