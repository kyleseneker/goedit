package editor

import (
	"slices"
	"strings"
	"testing"
	"time"
)

// mapped returns an editor showing some text, with these lines as its
// configuration. Nothing waits for the rest of a mapping for long.
func mapped(t *testing.T, text, config string) *Editor {
	t.Helper()
	e := open(t, text)
	e.mapDelay = 0
	if err := e.Configure(config); err != nil {
		t.Fatal(err)
	}
	return e
}

func TestMappings(t *testing.T) {
	tests := []struct {
		name, config, text, keys string
		want                     string
	}{
		{"one key", "nmap Y y$", "a|bc", "Y$p", "abcb|c"},
		{"several", "nmap gb dw", "|a b", "gb", "|b"},
		{"to nothing", "nmap x <Nop>", "|abc", "xx", "|abc"},
		{"what it stands for isn't mapped", "nmap x dw\nnmap d x", "|a b c", "x", "|b c"},
		{"two keys that trade places", "nmap j k\nnmap k j", "a\n|b\nc", "jj", "|a\nb\nc"},
		{"the longest", "nmap s x\nnmap ss dw", "|abc de fg", "ss", "|de fg"},
		{"the shorter", "nmap s x\nnmap ss dw", "|abc de", "sll", "bc| de"},
		{"not what it seemed", "nmap xyz dd", "|abcd", "xyx", "|bcd"},
		{"begins again", "nmap xy dd", "|abc\nd", "xxy", "|d"},
		{"other keys", "nmap <C-s> dd\nnmap <Down> x", "|abc", "<Down><C-s>", "|"},
		{"with Ctrl or Shift", "nmap <C-Left> dd\nnmap <S-Left> x", "|abc", "<S-Left><Left><C-Left>", "|"},
		{"with an argument", "nmap Q fb", "|abc", "Q", "a|bc"},

		{"count before it", "nmap Q x", "|abcd", "3Q", "|d"},
		{"count that contains it", "nmap 1 x\nnmap 0 $", "|" + strings.Repeat("a", 12), "20l0", strings.Repeat("a", 11) + "|a"},
		{"count in it", "nmap Q 2x", "|abcd", "Q", "|cd"},
		{"register before it", "nmap Q dd", "|a\nb", `"xQ"xp`, "b\n|a"},
		{"register of that name", "nmap x dd", "|a\nb", `"xyyp`, "a\n|a\nb"},
		{"argument of that name", "nmap x dd", "|axb", "fxrx", "a|xb"},
		{"second key of that name", "nmap g x", "a\n|b", "ZQ", "a\n|b"},

		{"for an operator", "map H ^", "  ab|c", "dH", "  |c"},
		{"for an operator with a count", "map L w", "|a b c d", "d2L", "|c d"},
		{"not for an operator", "nmap w x", "|a b", "dw", "|b"},
		{"of an operator", "nmap Q d", "|a b", "Qw", "|b"},

		{"for a selection", "vmap x U", "|abc", "vlx", "|ABc"},
		{"only for a selection", "vmap x U", "|abc", "x", "|bc"},
		{"not for a selection", "nmap U x", "|abc", "vU", "|Abc"},
		{"for both", "map H $", "|abc", "vHd", "|"},
		{"on the selected lines", "vmap s :s/a/b/<CR>", "|a\na\na", "Vjs", "b\n|b\na"},
		{"keeps the selection", "vmap > >gv", "|a\nb", "V>>", "\t\t|a\nb"},

		{"out of insert mode", "imap jk <Esc>", "|abc", "ixjkx", "|abc"},
		{"almost out of it", "imap jk <Esc>", "|", "ijjjkx", "|j"},
		{"only typing", "imap jk <Esc>", "|", "ijust jam<Esc>", "just ja|m"},
		{"ends with a letter of it", "imap jk <Esc>", "|", "ij<Esc>x", "|"},
		{"typing something longer", "imap ,b <b></b><Left><Left><Left><Left>", "|", "i,bhi<Esc>", "<b>h|i</b>"},
		{"with spaces in it", "imap ,, one  two", "|", "i,,<Esc>", "one  tw|o"},
		{"in replace mode", "imap jk <Esc>", "|abc", "Rxjk", "|xbc"},
		{"not in insert mode", "nmap x dd", "|abc", "ix<Esc>", "|xabc"},

		{"in the menu", "nmap <Space>w dw", "|a b", " w", "|b"},
		{"by another name for it", "nmap <leader>w dw", "|a b", " w", "|b"},
		{"instead of the menu's", "nmap <Space>f dw", "|a b", " f", "|b"},
		{"over the menu", "nmap <Space> x", "|abc", "  ", "|c"},
		{"not while typing a command", "nmap x dd\nimap x y", "|ax", ":s/x/xx<Enter>", "|axx"},

		{"that fails half way", "nmap Q fzx", "|abc", "Q", "|abc"},
		{"after one that failed", "nmap Q fzx\nnmap W x", "|abc", "QW", "|bc"},
		{"repeated", "nmap Q dw", "|a b c", "Q.", "|c"},
		{"repeated insertion", "imap jk <Esc>", "|", "iabjk.", "aa|bb"},
		{"in a macro", "nmap Q dw", "|a b c d", "qaQq2@a", "|d"},
		{"a macro in it", "nmap Q @a", "|a b c d", "qadwqQQ", "|d"},
		{"undone", "nmap Q dw", "|a b", "Qu", "|a b"},
		{"undone in one go", "nmap Q xxA!<Esc>x0x", "|abcde", "xQu", "|bcde"},

		{"replaced", "nmap Q x\nnmap Q dw", "|ab c", "Q", "|c"},
		{"forgotten", "nmap x dw\nnunmap x", "|ab c", "x", "|b c"},
		{"forgotten for one mode", "map x U\nnunmap x", "|abc", "xvx", "|Bc"},
		{"as Vim's users write it", "nnoremap <silentish> x\nnnoremap Y y$", "|abc", "Yx", "|bc"},
		{"set apart by tabs", "\tnmap\tQ\t dw", "|ab c", "Q", "|c"},
		{"with Windows line endings", "nmap Q x\r\nnmap W dw\r\n", "|ab c", "QW", "|c"},
		{"not a comment", "nmap # x", "|abc", "#", "|bc"},
		{"typed", "", "|ab c", ":nmap x dw<Enter>x", "|c"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := mapped(t, tt.text, tt.config)
			typeKeys(e, tt.keys)
			if got := marked(e); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

// Keys that could be the start of a mapping wait for the rest of it, but not
// forever.
func TestMappingWaits(t *testing.T) {
	tests := []struct {
		name, config, keys string // on "abc de"
		before, after      string // the wait
		pending            string
	}{
		{"shorter one", "nmap s x\nnmap ss dw", "s", "|abc de", "|bc de", "s"},
		{"no mapping", "nmap xy dw", "x", "|abc de", "|bc de", "x"},
		{"first of two", "nmap xyz dd", "xy", "|abc de", "|bc de", "xy"},
		{"while typing", "imap jk <Esc>", "ij", "|abc de", "j|abc de", "j"},
		{"while typing a space", "imap <Space>x y", "i ", "|abc de", " |abc de", " "},
		{"a second time", "nmap xy dw", "xlx", "b|c de", "b| de", "x"},
		{"with a count", "nmap xy dw", "2x", "|abc de", "|c de", "2x"},
		{"the menu, for as long as it takes", "nmap <Space>xy dw", " ", "|abc de", "|abc de", " "},
		{"in the menu", "nmap <Space>xy dw", " x", "|abc de", "|abc de", " x"},
		{"finished", "nmap xy dw", "xy", "|de", "|de", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := mapped(t, "abc de", tt.config)
			typeKeys(e, tt.keys)
			if got := marked(e); got != tt.before || e.Pending() != tt.pending {
				t.Errorf("got %q with %q pending, want %q with %q", got, e.Pending(), tt.before, tt.pending)
			}
			settle(e)
			if got := marked(e); got != tt.after {
				t.Errorf("got %q in the end, want %q", got, tt.after)
			}
		})
	}
	if e := New(DefaultSettings(), nil); e.mapDelay < time.Second/2 || e.mapDelay > 2*time.Second {
		t.Errorf("it waits %v, which nobody can type in, or wants to sit through", e.mapDelay)
	}
}

func TestMapCommand(t *testing.T) {
	const config = "map H ^\nnmap <Space>w :w<CR>\nimap jk <Esc>\nnmap Q <Nop>\nvmap H $"
	tests := []struct {
		command, want string
		isError       bool
	}{
		{"nmap H", "H is ^", false},
		{"vmap H", "H is $", false},
		{"map H", "H is ^", false},
		{"nmap <leader>w", "<Space>w is :w<Enter>", false},
		{"nmap Q", "Q is <Nop>", false},
		{"nmap jk", "jk isn't mapped", true},
		{"unmap H", "", false},
		{"nunmap jk", "jk isn't mapped", true},
		{"iunmap", "Usage: :iunmap keys", true},
		{"nmap <F5> x", "Can't map <F5>", true},
		{"nmap <S-Tab> x", "Can't map <S-Tab>", true},
		{"nmap <C-Up> x", "Can't map <C-Up>", true},
		{"nmap <C-c> x", "Can't map <C-c>", true},
		{"nmap <silent> x dd", "Can't map <silent>", true},
		{"nmap x <Cmd>w<CR>", "Can't map <Cmd>", true},
	}
	for _, tt := range tests {
		t.Run(tt.command, func(t *testing.T) {
			e := mapped(t, "abc", config)
			e.Execute(tt.command)
			if msg, isError := e.Message(); msg != tt.want || isError != tt.isError {
				t.Errorf("got message %q (error %v), want %q", msg, isError, tt.want)
			}
		})
	}
}

func TestListMappings(t *testing.T) {
	const config = "map H ^\nnmap Q dd\nimap jk <Esc>\nvmap Q dd"
	tests := []struct {
		config, command string
		want            []string
	}{
		{config, "map", []string{"H  ^  Normal, Visual, after an operator", "Q  dd  Normal, Visual", "jk  <Esc>  Insert"}},
		{config, "nmap", []string{"H  ^  Normal", "Q  dd  Normal"}},
		{config, "imap", []string{"jk  <Esc>  Insert"}},
		{"nmap Q dd", "imap", nil},
	}
	for _, tt := range tests {
		t.Run(tt.command, func(t *testing.T) {
			e := mapped(t, "abc", tt.config)
			e.Execute(tt.command)
			var got []string
			if p := e.Picker(); p != nil {
				for _, r := range p.Rows(10) {
					got = append(got, r.Text)
				}
				typeKeys(e, "<Enter>") // which is only a way out
			} else if msg, _ := e.Message(); msg != "Nothing is mapped" {
				t.Errorf("got message %q", msg)
			}
			if !slices.Equal(got, tt.want) || marked(e) != "|abc" {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestParseMapped(t *testing.T) {
	tests := []struct{ keys, want string }{
		{"", "<Nop>"},
		{"abc", "abc"},
		{"<cr><CR><Return><enter>", "<Enter><Enter><Enter><Enter>"},
		{"<BS><Backspace><del><Delete>", "<BS><BS><Del><Del>"},
		{"<C-W><c-w><C-]>", "<C-w><C-w><C-]>"},
		{"<C-i><C-m><C-[>", "<Tab><Enter><Esc>"},
		{"<Space><Leader> ", "<Space><Space><Space>"},
		{"<lt>b><bar>|", "<lt>b>||"},
		{"<b>é</b>", "<lt>b>é<lt>/b>"},
		{"<<>>", "<lt><lt>>>"},
		{"a<Nop>b", "ab"},
		{"<pageup><Up>", "<PageUp><Up>"},
	}
	for _, tt := range tests {
		keys, bad := parseMapped(tt.keys)
		if got := notation(keys); got != tt.want || bad != "" {
			t.Errorf("%q is %q (bad: %q), want %q", tt.keys, got, bad, tt.want)
			continue
		}
		if again, bad := parseMapped(notation(keys)); !slices.Equal(again, keys) || bad != "" {
			t.Errorf("%q isn't the same when read again: %v (bad: %q)", notation(keys), again, bad)
		}
	}
}

// Commands that come from a mapping aren't ones that anybody typed.
func TestMappedCommandsAreNotHistory(t *testing.T) {
	e := mapped(t, "abc", "nmap Q :nu<Enter>\nnmap S :s/a/")
	typeKeys(e, ":noh<Enter>QSx/<Enter>")
	if got := strings.Join(e.memory.History[":"], " "); got != "noh s/a/x/" {
		t.Errorf("the history has %q", got)
	}
}
