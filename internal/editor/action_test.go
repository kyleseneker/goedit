package editor

import (
	"math/rand"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/kyleseneker/goedit/internal/syntax"
)

func TestActions(t *testing.T) {
	runKeys(t, []keyTest{
		{"", "a|b", "ax<Esc>", "ab|x"},
		{"", "a|bc", "Ax<Esc>", "abc|x"},
		{"", "\ta|b", "Ix<Esc>", "\t|xab"},
		{"", "a|\nb", "ox<Esc>", "a\n|x\nb"},
		{"", "a\n|b", "ox<Esc>", "a\nb\n|x"},
		{"", "a\n\t|b", "Ox<Esc>", "a\n\t|x\n\tb"},
		{"", "|a", "Ox<Esc>", "|x\na"},

		{"", "a|bcd", "2x", "a|d"},
		{"", "a|b", "9x", "|a"},
		{"", "a|b", "<Del>", "|a"},
		{"", "a|b", "X", "|b"},
		{"X at the start", "|ab", "X", "|ab"},
		{"x on an empty line", "|\na", "x", "|\na"},
		{"", "a|bc", "D", "|a"},
		{"", "a|bc", "sx<Esc>", "a|xc"},
		{"s on an empty line", "|\na", "sx<Esc>", "|x\na"},
		{"", "a|bc", "Sx<Esc>", "|x"},
		{"", "a|bc", "Yp", "abc\n|abc"},

		{"", "|abc", "ylp", "a|abc"},
		{"", "|abc", "yl3p", "aaa|abc"},
		{"", "a|bc", "ylP", "a|bbc"},
		{"several lines put within a line", "|ab\ncd", "vjyP", "|ab\ncab\ncd"},
		{"", "|a\nb", "yyp", "a\n|a\nb"},
		{"", "|a\nb", "yyP", "|a\na\nb"},
		{"", "|a\nb", "yyjp", "a\nb\n|a"},
		{"", "|a\nb", "yy2p", "a\n|a\na\nb"},
		{"an empty line", "|\na", "yyjp", "\na\n|"},
		{"put lines goes to the indent", "|\ta\nb", "yyjP", "\ta\n\t|a\nb"},
		{"onto an empty line", "|a\n\nb", "yljp", "a\n|a\nb"},

		{"and stay after it", "|ab c", "yegp", "aab|b c"},
		{"", "|ab c", "yegP", "ab|ab c"},
		{"", "|ab c", "ye2gP", "abab|ab c"},
		{"after lines", "|a\nb", "yygp", "a\na\n|b"},
		{"after several", "|a\nb", "yy2gP", "a\na\n|a\nb"},
		{"after the last line", "a\n|b", "yygp", "a\nb\n|b"},
		{"after text with line breaks", "a|b\ncd", "vjy0gP", "b\ncd|ab\ncd"},

		{"indented like this line", "|a\n\tb\nc", "yyj]p", "a\n\tb\n\t|a\nc"},
		{"above it", "|a\n\tb\nc", "yyj[p", "a\n\t|a\n\tb\nc"},
		{"", "|a\n\tb\nc", "yyj]P", "a\n\t|a\n\tb\nc"},
		{"", "|a\n\tb\nc", "yyj2[P", "a\n\t|a\n\ta\n\tb\nc"},
		{"further out, and blank lines stay blank", "|\t\ta\n\n\t\t\tb\nc", "y2jG]p", "\t\ta\n\n\t\t\tb\nc\n|a\n\n\tb"},
		{"as far out as there is", "|\ta\nb\nc", "yjG]p", "\ta\nb\nc\n|a\nb"},
		{"with spaces", "|a\n  b\n  c", "yyj]p", "a\n  b\n  |a\n  c"},
		{"what isn't lines goes as it is", "|a\n\tb", "ylj]p", "a\n\t|ab"},

		{"", "|abc", "rx", "|xbc"},
		{"", "|abc", "2ré", "é|éc"},
		{"r needs enough characters", "a|b", "2rx", "a|b"},
		{"", "\ta|b", "r<Enter>", "\ta\n|\t"},
		{"", "|aBc", "2~", "Ab|c"},
		{"", "|a\nb\nc", "J", "a| b\nc"},
		{"", "|a\nb\nc", "3J", "a b| c"},
		{"", "|a\n  b", "J", "a| b"},
		{"", "|a\n  b", "gJ", "a|  b"},
		{"", "|f(\n)", "J", "f(|)"},
		{"", "|a \nb", "J", "a |b"},
		{"", "|a\n\nb", "J", "|a\nb"},
		{"J on the last line", "|a", "J", "|a"},
		{"", "|a\nb\nc", "9J", "a b| c"},
		{"", "|a\n\n  \n\tb \n)\nc", "6J", "a b )| c"},
		{"", "|\n\n  a\nb", "4J", "a| b"},
		{"", "|a\n  b\n\nc", "4gJ", "a  b|c"},
		{"", "|a\nb\nc", "3Ju", "|a\nb\nc"},

		{"", "|abc", "x.", "|c"},
		{"", "|abcdef", "x3.", "|ef"},
		{". in what . repeats", "|abc a\nabc a\nabc a", "v0p.0.X.p", "\na|abc a\nbc a\nabc a"},
		{"", "|abcdef", "2x3.", "|f"},
		{"", "|a b c", "cwx<Esc>w.", "x |x c"},
		{"", "|a\nb", "Ax<Esc>j.", "ax\nb|x"},
		{"", "|abcd", "x\"_x.", "|d"},
		{"count after a register", "|abcdef", "\"_x2.", "|def"},
		{"undo isn't repeated", "|abc", "xu.", "|bc"},
		{"moving isn't repeated", "|abc", "xl.", "|b"},
		{"text object", "(|a) (b)", "ci(x<Esc>f(.", "(x) (|x)"},
		{"selection", "|abcd", "vld.", "|"},
		{". with nothing to repeat", "|abc", ".", "|abc"},
		{". stops if it can't run", "a,b|", "0df,.", "|b"},
		{"redo", "|abc", "xxuu<C-r>", "|bc"},
		{"undo several", "|abc", "xx2u", "|abc"},
		{"redo too many", "|abc", "xxuu9<C-r>", "|c"},
		{"Esc cancels a command", "|abc", "d<Esc>w", "ab|c"},
		{"invalid commands do nothing", "|abc", "dxK", "|abc"},
		{"U does nothing in Normal mode", "|abc", "U", "|abc"},
	})
}

func TestVisual(t *testing.T) {
	runKeys(t, []keyTest{
		{"", "a|bcd", "vld", "a|d"},
		{"", "a|bcd", "vhd", "|cd"},
		{"", "ab|c\nd", "vjd", "a|b"},
		{"$ takes the line break", "a|b\nc", "v$d", "a|c"},
		{"without $ it doesn't", "a|b\nc", "vld", "|a\nc"},
		{"", "a|bc", "vcx<Esc>", "a|xc"},
		{"", "a|bc", "vsx<Esc>", "a|xc"},
		{"R takes whole lines", "a\nb|c\nd", "vRx<Esc>", "a\n|x\nd"},
		{"", "a|bc", "vyP", "a|bbc"},
		{"", "a\n|b\nc", "Vd", "a\n|c"},
		{"", "a\n|b\nc", "vD", "a\n|c"},
		{"", "a\n|b\nc", "vX", "a\n|c"},
		{"", "a\n|b\nc", "vCx<Esc>", "a\n|x\nc"},
		{"", "a\n|b\nc", "vSx<Esc>", "a\n|x\nc"},
		{"", "a\n|b\nc", "vYP", "a\n|b\nb\nc"},
		{"", "|a\nb", "V>", "\t|a\nb"},
		{"", "\t|a\nb", "V<", "|a\nb"},
		{"", "|abc", "vlU", "|ABc"},
		{"", "|ABc", "vlu", "|abc"},
		{"", "|aBc", "vl~", "|Abc"},
		{"", "|abc\ndef", "vjrx", "|xxx\nxef"},
		{"", "|a\nb\nc", "VjJ", "a| b\nc"},
		{"J on one line joins the next", "|a\nb\nc", "vJ", "a| b\nc"},
		{"", "a|bcd", "vlohd", "|d"},
		{"", "o|ne two", "viwd", "| two"},
		{"", "a (b|c)", "vi(d", "a (|)"},
		{"paragraph selects lines", "a|\nb\n\nc", "vipd", "|\nc"},
		{"nothing to select", "(|)", "vi(<Esc>", "(|)"},

		{"p swaps", "|a b", "ylwvp", "a |a"},
		{"and ends on the last character", "|ab c", "yewvp", "ab a|b"},
		{"P doesn't swap", "|a b c", "ylwvPwvP", "a a |a"},
		{"P over a block doesn't swap", "|a b\na b", "ylw<C-v>jPp", "a a|a\na a"},
		{"", "|a b c", "ylwvgp", "a a| c"},
		{"", "|a b c", "ylwvgPp", "a a |bc"},
		{"gp over lines", "|a\nb\nc", "yyjVgp", "a\na\n|c"},
		{"gp over the last line", "|a\nb", "yyjVgp", "a\n|a"},
		{"lines over characters", "|a\nbcd", "yyjlvp", "a\nb\n|a\nd"},
		{"gp of lines over characters", "|a\nbcd", "yyjlvgp", "a\nb\na\n|d"},
		{"p keeps what it replaced", "|a b", "ylwvp0P", "|ba a"},
		{"", "|ab\nc", "yljVp", "ab\n|a"},
		{"lines over characters", "|ab\ncd", "yyjvp", "ab\n\n|ab\nd"},
		{"", "|a b", "ylwv2p", "a a|a"},

		{"gv", "|abc def", "vl<Esc>wgvd", "|c def"},
		{"gv with no selection", "|abc", "gvx", "|bc"},
		{"no undo while selecting", "|abc", "xvZZ<Esc>", "|bc"},
		{"mark ends of selection", "a|bcd", "vl<Esc>0`>x", "ab|d"},
		{"command on the selection", "|a\nb\nc", "Vj:d<Enter>", "|c"},
		{"paging", "|a\nb", "v<C-f>d", "|"},
	})
}

func TestPasteOutsideInsertMode(t *testing.T) {
	tests := []struct{ name, text, keys, paste, want string }{
		{"normal", "a|b", "", "x\r\ny", "ax\ny|b"},
		{"normal, half-typed command", "a|b", "d", "x", "ax|b"},
		{"over characters", "a|bc", "v", "x", "ax|c"},
		{"over lines", "a\n|b\nc", "V", "x", "a\n|x\nc"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := open(t, tt.text)
			typeKeys(e, tt.keys)
			e.HandleKey(Key{Code: Paste, Text: tt.paste})
			if got := marked(e); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
			typeKeys(e, "u")
			if got, orig := string(e.View().Bytes()), strings.Replace(tt.text, "|", "", 1); got != orig {
				t.Errorf("one undo gave %q, want %q", got, orig)
			}
		})
	}
}

// numbered returns the lines 1 to n.
func numbered(n int) string {
	var lines []string
	for i := range n {
		lines = append(lines, itoa(i+1))
	}
	return strings.Join(lines, "\n")
}

func TestScrolling(t *testing.T) {
	tests := []struct {
		keys      string
		line, top int // from 1
	}{
		{"", 1, 1},
		{"6j", 7, 1},
		{"7j", 8, 2}, // three lines stay visible below
		{"G", 100, 91},
		{"50Gzz", 50, 45},
		{"50Gzt", 50, 47},
		{"50Gzb", 50, 44},
		{"50Gz<Enter>", 50, 47},
		{"50Gz.", 50, 45},
		{"50Gz-", 50, 44},
		{"50zt", 50, 47},
		{"50zz", 50, 45},
		{"50zb", 50, 44},
		{"50z<Enter>", 50, 47},
		{"999z-", 100, 91},
		{"50zt<C-o>", 1, 1},
		{"50z+", 50, 47},
		{"z+", 11, 8},
		{"z+z+", 18, 15},
		{"Gz+", 100, 97},
		{"z+<C-o>", 11, 8}, // as that wasn't a jump
		{"50Gztz^", 46, 40},
		{"z^", 1, 1},
		{"50z^", 44, 38},
		{"Vz+d", 1, 1},
		{"50Gzt<C-e>", 51, 48},
		{"50Gzt5<C-y>", 48, 42},
		{"<C-e>", 5, 2},
		{"<C-y>", 1, 1},
		{"G9<C-e>", 100, 97},
		{"<C-d>", 6, 6 - 3},
		{"<C-d><C-d>", 11, 8},
		{"50G<C-u>", 45, 39},
		{"<C-f>", 9, 6},
		{"2<C-f>", 17, 14},
		{"<PageDown><PageUp>", 1, 1},
		{"<C-f><C-b>", 1, 1},
		{"G<C-f>", 100, 91},
		{"99<C-f>", 100, 97},
	}
	for _, tt := range tests {
		t.Run(tt.keys, func(t *testing.T) {
			e := open(t, numbered(100))
			typeKeys(e, tt.keys)
			v := e.View()
			if v.Cursor.Line+1 != tt.line || v.Top+1 != tt.top {
				t.Errorf("cursor on %d, top %d; want %d, %d", v.Cursor.Line+1, v.Top+1, tt.line, tt.top)
			}
			if v.Cursor.Line < v.Top || v.Cursor.Line >= v.Top+10 {
				t.Error("the cursor is off screen")
			}
		})
	}
}

func TestJumps(t *testing.T) {
	tests := []struct {
		keys string
		line int
	}{
		{"30G60G<C-o>", 30},
		{"30G60G<C-o><C-o>", 1},
		{"30G60G2<C-o>", 1},
		{"30G60G<C-o><C-o><Tab>", 30},
		{"30G60G<C-o><C-o>2<Tab>", 60},
		{"30G60G<C-o><Tab><Tab>", 60},
		{"30G60G9<C-o>", 60},
		{"30Gj60G30G<C-o>", 60},
		{"<Tab>", 1},
	}
	for _, tt := range tests {
		t.Run(tt.keys, func(t *testing.T) {
			e := open(t, numbered(100))
			typeKeys(e, tt.keys)
			if got := e.View().Cursor.Line + 1; got != tt.line {
				t.Errorf("on line %d, want %d", got, tt.line)
			}
		})
	}
}

func TestActionMessages(t *testing.T) {
	runMessages(t, "|a\nb", []messageTest{
		{"u", "oldest change", true},
		{"<C-r>", "newest change", true},
		{".", "Nothing to repeat", true},
		{"gv", "Nothing has been selected", true},
		{"<C-g>", `"[No Name]" new file`, false},
	})
	e := open(t, "|x")
	e.registers[unnamed] = Register{Text: strings.Repeat("a", 1<<20)}
	typeKeys(e, "9999p")
	if msg, isError := e.Message(); !isError || !strings.Contains(msg, "too much text") {
		t.Errorf("got message %q", msg)
	}
}

// Joining many lines at once is the same as joining them one at a time.
func TestJoiningOneByOne(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	parts := []string{"a", "b.", " ", "\t", ")", "é", "\n", "\n", "\n"}
	for range 500 {
		s := "|"
		for range r.Intn(20) {
			s += parts[r.Intn(len(parts))]
		}
		for _, key := range []string{"J", "gJ"} {
			n := 1 + min(strings.Count(s, "\n"), 1+r.Intn(8))
			all, each := open(t, s), open(t, s)
			typeKeys(all, itoa(n)+key)
			typeKeys(each, strings.Repeat(key, max(1, n-1)))
			if got, want := marked(all), marked(each); got != want {
				t.Fatalf("%d%s on %q gives %q, and one by one %q", n, key, s, got, want)
			}
		}
	}
}

// manyTimes is in what only takes long, such as pasting a million copies.
var manyTimes = regexp.MustCompile(`\d{4}`)

// No sequence of keys may crash the editor or lose track of the cursor, and
// undoing everything must bring back the original text.
func FuzzKeys(f *testing.F) {
	for _, s := range []string{
		"dwu.", "vjd", "qaxq9@a", "3ix<Enter><Esc>", ":%s/a/b/g<Enter>", "yyjp<C-r>", "ggVGJ", "/a<Enter>cgn",
		"o<Tab>x<Esc>>>..", "\"ayiw\"Ap", "d}dapci(", ":e!<Enter>", "v$o~gvp", "ylv9p", "<C-d><C-o><Tab>",
		"O/*<Esc>jo*/<Esc>ggdju", "i`<Enter>`<Esc>u<C-r>", "gjgkg$dgjg0", "Gzt<C-e><C-y>LHM",
		"<C-v>jlIx<Esc>gvA y<Esc>u.", "j$<C-v>jjy3Gp<C-v>klp", "<C-v>3j$Ab<BS><Esc>.", "<C-v>jOocz<Enter><Esc>gvr<Enter>",
		"*cgnx<Esc>.g;g,gix<C-o>2w<C-t><Esc>", "gqGu`[v`]gqgvgn", "i<C-v><Tab><C-v>u4e16<C-d><C-r>\"<Esc>",
		"<C-w>s<C-w>v2<C-w>+<C-w>Hdd<C-w>jggP<C-w>=", "ma[{d]}50%g*`.=G", "yis(cit<Esc>)dat&",
		"<C-v>j=<C-v>jgq", "v0p.0.X.p", "Ax<Esc>0i<C-o>.y<Esc>.", "qaix<Esc>wq0i<C-o>@ay<Esc>u.",
		"Vj!sort<Esc>!!<C-c>!ip", "PPqad9LL@aq@a",
		"dg^g<Down>dgmgMygojp3go<C-j>d<C-h>", "majmb[`d]'g`ay`}:'{,'}d<Esc>", "]]d][[[y[]P]md]M", "d<C-Right>c<S-Left>x<Esc><C-End>d<C-Home>",
		":set nowrap<Esc>3zlzszezHz+z^", "yyjgpygP]p3[PVPvgp", "dvjd<C-v>jdVwdvipu.", "gwipg?jgwGg??", "gag8vjg<C-g>",
		"ab<C-y><C-e><Esc>o<C-a><C-v>u4<C-a><Esc>3.", "Aab<C-w><C-u><C-u><C-t><C-w><Esc>R<C-a><C-u><Esc>", "i<C-r><C-r>\"<C-j><Left><C-a><Esc>",
		"<C-w>v<C-w>s2<C-w>x<C-w>r3<C-w>R<C-w>p<C-w>t<C-w>bv<C-w>W", "3<C-w>s<C-w>J<C-w>p<C-w>c<C-w>p<C-w>^<C-t><C-l>",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		if len(s) > 60 || manyTimes.MatchString(s) {
			return
		}
		const text = "one (two) é\n\n\tthree \"four\"\n  five 世界\n\nlast"
		e := open(t, text)
		e.Resize(10+len(s)%8, 7)
		e.Wrap = len(s)%2 == 0
		golang := syntax.Named("go")
		e.View().setLanguage(golang)
		for _, k := range ParseKeys(s) {
			if e.picker != nil {
				typeKeys(e, "<Esc>") // it may be listing the whole disk
				settle(e)
				return // choosing something would open real files
			}
			if e.prompt != nil && k.Code == Enter {
				k.Code = Esc // commands such as ":w" would touch real files
			}
			if e.mode == Normal && k.Text == "Z" {
				return // ZZ saves
			}
			e.HandleKey(k)
			v := e.View()
			if c := v.Clamp(v.Cursor); c != v.Cursor {
				t.Fatalf("cursor at %v isn't on a character, nearest is %v", v.Cursor, c)
			}
			if s, ok := screen(v); !ok {
				t.Fatalf("cursor at %v is off screen, which shows\n%s", v.Cursor, s)
			}
			if v.language != golang {
				continue // a different file
			}
			fresh := syntax.NewHighlighter(golang, v.Line)
			for n := range v.Len() {
				if got, want := e.Colors(v.File, n), fresh.Line(n); !slices.Equal(got, want) {
					t.Fatalf("line %d of %q is colored %v, want %v", n+1, v.Bytes(), got, want)
				}
			}
		}
		e.recording = ""
		typeKeys(e, "<Esc><Esc><Esc>")
		if e.mode != Normal {
			t.Fatalf("still in %v mode", e.mode)
		}
		for { // a macro makes many changes
			if _, ok := e.View().Undo(); !ok {
				break
			}
		}
		if got := string(e.View().Bytes()); len(e.files) == 1 && got != text {
			t.Fatalf("undoing everything gave %q", got)
		}
	})
}

func TestRedraw(t *testing.T) {
	e, n := open(t, "|ab"), 0
	typeKeys(e, "<C-l>") // without a screen
	e.Redraw = func() { n++ }
	if typeKeys(e, "<C-l>v<C-l>"); n != 2 || e.Mode() != Visual {
		t.Errorf("drawn again %d times, in %v mode", n, e.Mode())
	}
}
