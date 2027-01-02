package editor

import (
	"slices"
	"strings"
	"testing"
)

// Each operator does something with a block, even if it is only for lines.
func TestOperatorsOnBlocks(t *testing.T) {
	const text = "{\n\tb  B\nc\n}"
	same := []string{"y", "gu", "gq", "gw", "!"} // gq leaves code alone, and ! asks for a command
	for name := range operators {
		e := inLanguage(t, "go", strings.Replace(text, "b", "|b", 1))
		typeKeys(e, "<C-v>j"+name+"<Esc>")
		if e.mode != Normal {
			t.Errorf("%s left it in %v mode", name, e.mode)
		}
		if msg, isError := e.Message(); isError {
			t.Errorf("%s says %q", name, msg)
		}
		if changed := string(e.View().Bytes()) != text; changed == slices.Contains(same, name) {
			t.Errorf("%s made it %q", name, e.View().Bytes())
		}
	}
}

func TestBlocks(t *testing.T) {
	runKeys(t, []keyTest{
		{"delete", "a|bcd\nefgh\nijkl", "<C-v>jld", "a|d\neh\nijkl"},
		{"other key", "a|bcd\nefgh\nijkl", "<C-q>jld", "a|d\neh\nijkl"},
		{"backwards", "abcd\nef|gh", "<C-v>khd", "a|d\neh"},
		{"past short lines", "abc|d\ne\nijkl", "<C-v>jjd", "ab|c\ne\nijk"},
		{"to the ends of lines", "a|bcd\ne\nijklmn", "<C-v>jj$d", "|a\ne\ni"},
		{"wide character", "|世x\nabc", "<C-v>jd", "|x\nc"},
		{"tab", "a|\tb\nabcdef", "<C-v>jd", "a|b\naef"},
		{"turned off", "a|bcd\nefgh", "<C-v>j<C-v>x", "abcd\ne|gh"},
		{"made into lines", "a|b\ncd\nef", "<C-v>jVd", "|ef"},
		{"motion to another corner", "a|bcd\nefgh", "<C-v>jlOhd", "|d\nh"},
		{"motion to the other end", "a|bcd\nefgh", "<C-v>jlohd", "|d\nh"},
		{"other corner without a block", "ab|cd", "vlOhd", "|a"},
		{"select again", "a|bcd\nefgh", "<C-v>jl<Esc>gg0gvd", "a|d\neh"},
		{"select to the ends again", "a|bcd\nefghij", "<C-v>j$<Esc>gvd", "|a\ne"},
		{"repeat", "a|b\ncd\nef\ngh", "<C-v>jd2j.", "a\nc\n|f\nh"},

		{"change", "a|bcd\ne\nijkl", "<C-v>jjlcX<Esc>", "a|Xd\ne\niXl"},
		{"insert", "a|bcd\ne\nijkl", "<C-v>jjIXY<Esc>", "a|XYbcd\ne\niXYjkl"},
		{"append", "a|bcd\ne\nijkl", "<C-v>jjAX<Esc>", "ab|Xcd\ne X\nijXkl"},
		{"append at the ends", "a|b\ne\nijkl", "<C-v>jj$AX<Esc>", "ab|X\neX\nijklX"},
		{"append beyond the first line", "a|b\ncdef", "<C-v>jllAX<Esc>", "ab  |X\ncdefX"},
		{"append nothing", "a|b\ncdef", "<C-v>jllA<Esc>", "a|b\ncdef"},
		{"correct while typing", "|ab\ncd", "<C-v>jIXY<BS>Z<Esc>", "|XZab\nXZcd"},
		{"type a line break", "|ab\ncd", "<C-v>jIX<Enter>Y<Esc>", "X\n|Yab\ncd"},
		{"erase before the block", "a|b\ncd", "<C-v>jI<BS>X<Esc>", "|Xb\ncd"},
		{"erase after the block", "|ab\ncd", "<C-v>jI<Del>X<Esc>", "|Xb\ncd"},
		{"repeat typing", "|a\nb\nc\nd", "<C-v>jIX<Esc>2j.", "Xa\nXb\n|Xc\nXd"},
		{"insert needs a block", "a|b", "vIx", "|a"},

		{"replace", "a|bcd\nefgh", "<C-v>jlrx", "a|xxd\nexxh"},
		{"replace with line breaks", "a|bc\ndef", "<C-v>jr<Enter>", "|a\nc\nd\nf"},
		{"upper case", "a|bcd\nefgh", "<C-v>jlU", "a|BCd\neFGh"},
		{"letters 13 places on", "a|bcd\nefgh", "<C-v>jlg?", "a|opd\nesth"},
		{"swap case", "a|Bcd\nefgh", "<C-v>jl~", "a|bCd\neFGh"},
		{"indent", "a|b\nc", "<C-v>j>", "\t|ab\n\tc"},
		{"fill", "a|a bb\ncc\n\ndd", "<C-v>jgq", "|aa bb cc\n\ndd"},
		{"join", "a|b\ncd\nef", "<C-v>jJ", "ab| cd\nef"},
		{"delete the rest", "a|bcd\nefgh", "<C-v>jD", "|a\ne"},
		{"change the rest", "a|bcd\nefgh", "<C-v>jCX<Esc>", "a|X\neX"},
		{"delete whole lines", "a|b\ncd\nef", "<C-v>jX", "|ef"},
		{"command", "a|b\ncd\nef", "<C-v>j:d<Enter>", "|ef"},
	})
}

func TestPutBlock(t *testing.T) {
	runKeys(t, []keyTest{
		{"after", "a|bcd\nefgh", "<C-v>jly$p", "abcd|bc\nefghfg"},
		{"before", "a|bcd\nefgh", "<C-v>jYP", "a|bbcd\neffgh"},
		{"several times", "|a\nb", "<C-v>jy3P", "|aaaa\nbbbb"},
		{"rows of different lengths", "|ab\nc\nwx\nyz", "<C-v>j$y2jP", "ab\nc\n|abwx\nc yz"},
		{"several times with different lengths", "|ab\nc\nwx\nyz", "<C-v>j$y2jp2u2P", "ab\nc\n|ababwx\nc c yz"},
		{"onto short lines", "|ab\ncd\nxyz\nw", "<C-v>jy2j$p", "ab\ncd\nxyz|a\nw  c"},
		{"past the last line", "a|b\nc\nde\nxyz", "<C-v>jjyG$p", "ab\nc\nde\nxyz|b\n\n   e"},

		{"and stay after it", "a|bcd\nefgh", "<C-v>jlygP", "abcbcd\nefg|fgh"},
		{"after several times", "a|bcd\nefgh", "<C-v>jly2gP", "abcbcbcd\nefgfg|fgh"},
		{"gp over a block", "|x\nabc\ndef", "yljl<C-v>jgp", "x\nax|c\ndxf"},
		{"a block with gp over one", "|ab\ncd\nwxyz\nwxyz", "<C-v>jy2jl<C-v>jgp", "ab\ncd\nwayz\nwc|yz"},
		{"text over a block", "|x\nabc\ndef", "yljl<C-v>jp", "x\na|xc\ndxf"},
		{"text over a block several times", "|x\nabc\ndef", "yljl<C-v>j2p", "x\nax|xc\ndxxf"},
		{"line over a block", "|x\nabc\ndef", "yyjl<C-v>jp", "x\na|xc\ndxf"},
		{"block over a block", "|ab\ncd\nwxyz\nwxyz", "<C-v>jy2jl<C-v>jlp", "ab\ncd\nw|az\nwcz"},
		{"what was replaced is kept", "|ab\ncd\nwxyz\nwxyz", "<C-v>jy2jl<C-v>jlp$p", "ab\ncd\nwaz|xy\nwczxy"},
		{"block over characters", "|ab\ncd\nwxyz", "<C-v>jy2jlvlp", "ab\ncd\nw|az\n c"},
		{"block over lines", "|ab\ncd\nwxyz", "<C-v>jy2jVp", "ab\ncd\n|a\nc"},
	})
}

func TestPasteOverBlock(t *testing.T) {
	tests := []struct{ name, paste, want string }{
		{"one line", "X\r", "a|Xc\ndXf"},
		{"several", "X\rY", "a|Xc\ndYf"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := open(t, "a|bc\ndef")
			typeKeys(e, "<C-v>j")
			e.HandleKey(Key{Code: Paste, Text: tt.paste})
			if got := marked(e); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
			if r := e.registers[unnamed]; r != (Register{Text: "b\ne", Block: true}) {
				t.Errorf("kept %+v", r)
			}
		})
	}
}

func TestPutBlockTooBig(t *testing.T) {
	e := open(t, "|x")
	e.registers[unnamed] = Register{Text: strings.Repeat("a", 1<<20) + strings.Repeat("\n", 1<<10), Block: true}
	typeKeys(e, "p")
	if msg, isError := e.Message(); !isError || msg != tooMuch {
		t.Errorf("got message %q", msg)
	}
	if got := marked(e); got != "|x" {
		t.Error("the text changed")
	}
}

func TestSelectedInBlock(t *testing.T) {
	const text = "a|bcd\ne\n\nijkl\nm"
	tests := []struct {
		keys string
		want [][2]int // for each line; zeros mean nothing
	}{
		{"<C-v>", [][2]int{{1, 2}, {}, {}, {}, {}}},
		{"<C-v>3jl", [][2]int{{1, 3}, {}, {}, {1, 3}, {}}},
		{"<C-v>3j$", [][2]int{{1, 4}, {}, {}, {1, 4}, {}}},
		{"<C-v>jo", [][2]int{{0, 2}, {0, 1}, {}, {}, {}}},
	}
	for _, tt := range tests {
		t.Run(tt.keys, func(t *testing.T) {
			e := open(t, text)
			typeKeys(e, tt.keys)
			if e.Mode().String() != "V-BLOCK" {
				t.Errorf("in %v mode", e.Mode())
			}
			for n, want := range tt.want {
				from, to, ok := e.SelectedIn(e.View(), n)
				if ok != (want != [2]int{}) || ok && (from != want[0] || to != want[1]) {
					t.Errorf("line %d: got %d to %d (%v), want %v", n+1, from, to, ok, want)
				}
			}
		})
	}
}
