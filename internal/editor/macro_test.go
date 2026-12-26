package editor

import (
	"slices"
	"strings"
	"testing"
)

func TestMacros(t *testing.T) {
	runKeys(t, []keyTest{
		{"", "|a\nb\nc", "qaAx<Esc>jq@a", "ax\nbx\n|c"},
		{"stops when it fails", "|a\nb\nc", "qaAx<Esc>jq99@a", "ax\nbx\nc|x"},
		{"", "|a\nb\nc", "qaAx<Esc>jq@a@@", "ax\nbx\nc|x"},
		{"stops part way when it fails", "|abc", "qafzxq@a", "|bc"},
		{"can undo inside", "|abc", "qaxuxq@a", "|c"},
		{". after a macro repeats its last change", "|abcd", "qaxq@a.", "|d"},
		{"unknown", "|abc", "@z", "|abc"},

		{"recorded in a register", "|ab", "qaA!<Esc>0q\"aP", "A!<Esc>|0ab!"},
		{"and changed there", "|ab", "qaA!<Esc>qo<Esc>\"apF!r?\"add@a", "ab!|?"},
		{"added to", "|ab\ncd\nef", "qaA!<Esc>qqAjq@a", "ab!\ncd!\ne|f"},
		{"added to when there is none", "|ab", "qBxq@b", "|"},
		{"written in the text", "|3lx\nabcdef", "\"ayyj@a", "3lx\nabc|ef"},
		{"of several lines, each ending in Enter", "|x\nx\na\nb\nc", "\"ayj2j@a", "x\nx\n\n|\nc"},
		{"with Tab in it", "|iq\tr\nx", "\"ayyj@a<Esc>", "iq\tr\nq\t|rx"},
		{"by any register", "|x\nabc", "yyj@\"@0", "x\n|c"},
		{"by the name of the register in capitals", "|abc", "qaxq@A", "|c"},
		{"a register that got something else since", "|abc x", "qaxqw\"ayl0@a", "|c x"},
		{"the last command", "|a\na\na", ":s/a/b<Enter>j@:j@@", "b\nb\n|b"},
		{"the last command several times", "|a\nb\nc\nd", ":d<Enter>2@:", "|d"},
	})
	runMessages(t, "a", []messageTest{
		{"@z", "Nothing in register z", true},
		{"@@", "Nothing to repeat yet", true},
		{"q!", "named with a letter", true},
		{"qaix<Esc>q@a", "", false},
		{"@:", "Nothing in register :", true},
	})
}

func TestUndoMacro(t *testing.T) {
	tests := []struct{ name, text, keys, want string }{
		{"all it did", "|abc\nabc\nabc", "qaxjxq@au", "bc\n|bc\nabc"},
		{"every time it ran", "|a\na\na\na", "qaAx<Esc>jq3@au", "ax\n|a\na\na"},
		{"one that runs another", "|abcdefghijk", "qaxxqqb@axq@bu", "|fghijk"},
		{"what came before it", "|abcd", "xqaxxqu", "|cd"},
		{"a command", "|a\na\na\na", ":d<Enter>3@:u", "|a\na\na"},
		{"and back", "|abcdef", "qaxxq@au<C-r>", "|ef"},
		{"what it undid is undone", "|abcdef", "qaxxuq@au", "|bcdef"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := open(t, tt.text)
			typeKeys(e, tt.keys)
			if got := marked(e); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

// While a macro runs, nothing is drawn. Keys that go by what's on the screen
// still end up where they would if someone typed them.
func TestMacrosOnScreen(t *testing.T) {
	text := "|1"
	for n := range 99 {
		text += "\n" + itoa(n+2)
	}
	tests := []struct {
		keys string
		want int // the line it ends up in
	}{
		{"GH", 81}, {"GM", 90}, {"GL", 100}, {"G2H", 82}, {"G2L", 99},
		{"G<C-e>", 98}, {"50G5<C-y>", 45}, {"G<C-u>", 90}, {"50G<C-d>", 60}, {"G<C-b>", 82}, {"50G<C-f>", 68},
		{"<C-w>sL", 9}, {":4,$d<Enter>L", 3}, {":4,$d<Enter>M", 2},
	}
	for _, tt := range tests {
		for _, keys := range []string{tt.keys, "@q"} {
			t.Run(tt.keys+" by "+keys, func(t *testing.T) {
				e := open(t, text)
				e.Resize(80, 21)
				e.registers["q"] = Register{Text: tt.keys}
				typeKeys(e, keys)
				if got := e.View().Cursor.Line + 1; got != tt.want {
					t.Errorf("it ends in line %d, want %d", got, tt.want)
				}
			})
		}
	}
}

func TestMacroThatRunsItselfStops(t *testing.T) {
	e := open(t, "|")
	typeKeys(e, "qaix<Esc>@aq9@a")
	if msg, isError := e.Message(); !isError || !strings.Contains(msg, "without end") {
		t.Errorf("got message %q", msg)
	}
	if e.macroDepth != 0 {
		t.Errorf("macro depth left at %d", e.macroDepth)
	}
}

// What is recorded has to run the same whether or not it can be written down.
func TestExactMacros(t *testing.T) {
	e := open(t, "|\nb")
	typeKeys(e, "qai")
	e.HandleKey(Key{Code: Paste, Text: "\tx\n\t<Esc>y"})
	typeKeys(e, "<Esc>q")
	if got, want := e.registers["a"].Text, "i<Tab>x<Enter><Tab><lt>Esc>y<Esc>"; got != want {
		t.Errorf("recorded as %q, want %q", got, want)
	}
	typeKeys(e, "G0@a")
	if got, want := marked(e), "\tx\n\t<Esc>y\n\tx\n\t<Esc>|yb"; got != want {
		t.Errorf("the macro gives %q, want %q", got, want)
	}
	typeKeys(e, "qAx<Esc>q")
	if keys := e.keysIn("a"); keys[1].Code != Paste {
		t.Errorf("once added to, it is %v", keys)
	}
}

func TestWriteKeys(t *testing.T) {
	tests := []struct {
		keys []Key
		want string
	}{
		{nil, ""},
		{ParseKeys("A, b<Esc>0<C-r>a<Enter><Tab><BS>"), "A, b<Esc>0<C-r>a<Enter><Tab><BS>"},
		{ParseKeys("<<<<j"), "<<<<j"},
		{ParseKeys("a<b<lt>c>d"), "a<b<c>d"},
		{ParseKeys("<lt>Esc>"), "<lt>Esc>"},
		{ParseKeys("<<lt>esc>"), "<<lt>esc>"},
		{ParseKeys("<lt>lt>"), "<lt>lt>"},
		{ParseKeys("<lt>C-é>"), "<lt>C-é>"},
		{ParseKeys("<lt>C-<Esc>"), "<C-<Esc>"},
		{ParseKeys("<C-<>"), "<C-<>"},
	}
	for _, tt := range tests {
		got := writeKeys(tt.keys)
		if got != tt.want {
			t.Errorf("%v is written %q, want %q", tt.keys, got, tt.want)
		}
		if again := keysOf(got); !slices.Equal(again, tt.keys) {
			t.Errorf("%q is read as %v, want %v", got, again, tt.keys)
		}
	}
}

func FuzzWriteKeys(f *testing.F) {
	for _, s := range []string{"<<Esc>", "<<lt>C-x>", "<C-<Esc>", "<C-é>", "a\tb\n<"} {
		f.Add(s, s)
	}
	f.Fuzz(func(t *testing.T, a, b string) {
		keys := keysOf(a) // and with keys that only look like the names of others
		for i := 0; i < len(b); i++ {
			keys = append(keys, Key{Text: b[i : i+1]})
		}
		keys = slices.DeleteFunc(keys, func(k Key) bool { return k.isChar() && (len(k.Text) > 1 || k.Text[0] < ' ' || k.Text[0] > '~') })
		if got := keysOf(writeKeys(keys)); !slices.Equal(got, keys) {
			t.Errorf("%v is written %q, and read as %v", keys, writeKeys(keys), got)
		}
	})
}
