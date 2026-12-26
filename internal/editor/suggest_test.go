package editor

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/kyleseneker/goedit/internal/buffer"
	"github.com/kyleseneker/goedit/internal/syntax"
)

// offered returns the suggestions on screen, with ">" by the chosen one.
func offered(e *Editor) string {
	all, _ := e.Suggestions(10)
	var out []string
	for _, s := range all {
		mark := ""
		if s.Chosen {
			mark = ">"
		}
		out = append(out, mark+s.Text)
	}
	return strings.Join(out, " ")
}

const printers = `[{"label":"Println","kind":3,"sortText":"2"},{"label":"Printf","kind":3,"sortText":"1"},{"label":"Errorf","detail":"func\n()"}]`

func TestSuggestWords(t *testing.T) {
	const text = "apple apricot\nbanana ap\n|\ncherry apex apple\n"
	tests := []struct{ keys, offered, want string }{
		{"iap", "", "ap|"},
		{"iap<C-n>", ">apex apple apricot", "ap|"},
		{"iap<C-n><C-n>", "apex >apple apricot", "ap|"},
		{"iap<C-n><C-p>", "apex apple >apricot", "ap|"},
		{"iap<C-p>", ">apex apple apricot", "ap|"},
		{"iap<C-n><Down><Up>", ">apex apple apricot", "ap|"},
		{"iap<C-n><Enter>", "", "apex|"},
		{"iap<C-n><C-n><Tab>", "", "apple|"},
		{"iap<C-n><C-y>!", "", "apex!|"},
		{"iap<C-n><C-e>", "", "ap|"},
		{"iap<C-n>r", "apricot", "apr|"},
		{"iap<C-n>r<Tab>", "", "apricot|"},
		{"iap<C-n>r<Enter>", "", "apr\n|"},
		{"iap<C-n>rx", "", "aprx|"},
		{"iap<C-n>rx<BS>", "apricot", "apr|"},
		{"iap<C-n><BS><BS>", "", "|"},
		{"iap<C-n> ", "", "ap |"},
		{"iap<C-n><Left>", "", "a|p"},
		{"iap<C-n><Esc>", "", "a|p"},
		{"iap<C-n><C-c>", "", "a|p"},
		{"izzz<C-n>", "", "zzz|"},
		{"iche<C-n><Tab>", "", "cherry|"},
		{"icherry<C-n>", "", "cherry|"},
		{"i<C-n>", ">banana cherry apex apple apricot", "|"},
	}
	for _, tt := range tests {
		t.Run(tt.keys, func(t *testing.T) {
			e := open(t, text)
			typeKeys(e, tt.keys)
			if got := offered(e); got != tt.offered {
				t.Errorf("offered %q, want %q", got, tt.offered)
			}
			want := strings.Replace(text, "|", tt.want, 1)
			if got := marked(e) + "\n"; got != want {
				t.Errorf("got %q, want %q", got, want)
			}
		})
	}
}

// Words from other files count too, after those of this one.
func TestSuggestFromOtherFiles(t *testing.T) {
	e := library(t)
	typeKeys(e, ":e sub/deep.txt<Enter>:e a<Enter>oon<C-n>")
	if got := offered(e); got != ">one" {
		t.Errorf("offered %q", got)
	}
}

// "." and macros repeat what was accepted, and don't look anything up.
func TestSuggestAgain(t *testing.T) {
	tests := []struct{ keys, want string }{
		{"Goap<C-n><C-n><Enter>!<Esc>.", "apple apricot\napricot!\napricot|!"},
		{"qaGoap<C-n><Down><Tab><Esc>qggD@a", "|\napricot\nap"},
		{"qaGoap<C-n><Down><Tab><Esc>q@a", "apple apricot\napricot\naprico|t"},
		{"Goap<C-n><C-e><Esc>.", "apple apricot\nap\na|p"},
		{"G2oap<C-n><Tab><Esc>", "apple apricot\napple\nappl|e"},
	}
	for _, tt := range tests {
		t.Run(tt.keys, func(t *testing.T) {
			e := open(t, "|apple apricot")
			typeKeys(e, tt.keys)
			if strings.HasPrefix(tt.want, "|") {
				if got := string(e.View().Bytes()); got != "\napricot\napricot" {
					t.Errorf("got %q", got)
				}
				return
			}
			if got := marked(e); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestSuggestCode(t *testing.T) {
	const partly = `{"isIncomplete":true,"items":[{"label":"Print"}]}`
	edit := func(text, more string) string {
		return `[{"label":"Print","textEdit":` + textEdit(0, 3, 0, 5, text) + more + `}]`
	}
	tests := []struct{ name, answer, resolve, keys, offered, want string }{
		{"on a letter", printers, "", "P", "Printf Println", "fmt.P|"},
		{"on a trigger", printers, "", ".", "Printf Println Errorf", "fmt..|"},
		{"not on a space", printers, "", " ", "", "fmt. |"},
		{"narrowed down", printers, "", "Pln", "Println", "fmt.Pln|"},
		{"accepted", printers, "", "P<Tab>(", "", "fmt.Printf(|"},
		{"moved", printers, "", "P<C-n><C-n><Enter>", "", "fmt.Println|"},
		{"Enter alone", printers, "", "P<Enter>", "", "fmt.P\n|"},
		{"what begins with it first", `[{"label":"hsl print"},{"label":"Println"},{"label":"x_print"}]`, "", "pri", "Println hsl print x_print", "fmt.pri|"},
		{"asked", printers, "", "<C-n>", ">Printf Println Errorf", "fmt.|"},
		{"asked again after accepting", printers, "", "P<Tab><C-n>", "", "fmt.Printf|"},
		{"refused", "!no", "", "P", "", "fmt.P|"},
		{"nonsense", "3", "", "P", "", "fmt.P|"},
		{"nothing", "null", "", "P", "", "fmt.P|"},
		{"others for longer words", partly + "||" + printers, "", "Pr", "Printf Println", "fmt.Pr|"},
		{"text to insert", `[{"label":"Print(…)","insertText":"Print()"}]`, "", "P<Tab>", "", "fmt.Print()|"},
		{"filter", `[{"label":"• Print","filterText":"Print"}]`, "", "P<Tab>", "", "fmt.• Print|"},
		{"replacing more than the word", edit("->Print", ""), "", "P<Tab>", "", "fmt->Print|"},
		{"with an import", edit(".Print", `,"additionalTextEdits":[`+textEdit(0, 0, 0, 0, "import\n")+`]`), "", "P<Tab>!", "", "import\nfmt.Print!|"},
		{"with an import that comes later", printers, `{"additionalTextEdits":[` + textEdit(0, 0, 0, 0, "import\n") + `]}`, "P<Tab>!", "", "import\nfmt.Printf!|"},
		{"an import that never comes", printers, "!no", "P<Tab>!", "", "fmt.Printf!|"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, _ := coding(t, "fmt.\n", answers{"textDocument/completion": tt.answer, "completionItem/resolve": tt.resolve})
			typeSlowly(e, "A"+tt.keys)
			if got := offered(e); got != tt.offered {
				t.Errorf("offered %q, want %q", got, tt.offered)
			}
			if got := marked(e); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
			if typeSlowly(e, "<Esc>u"); string(e.View().Bytes()) != "fmt.\n" {
				t.Errorf("undo gave %q", e.View().Bytes())
			}
		})
	}
}

// Answers may arrive after any amount of further typing.
func TestSuggestLate(t *testing.T) {
	const partly = `{"isIncomplete":true,"items":[{"label":"Print"}]}`
	tests := []struct{ name, answer, keys, offered string }{
		{"more of the word", printers, "Pln", "Println"},
		{"more of the word, with others for that", partly + "||" + printers, "Pr", "Printf Println"},
		{"past the word", printers, "P(", ""},
		{"stopped", printers, "P<Esc>", ""},
		{"started again", printers, "P.P", "Printf Println"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, _ := coding(t, "fmt.\n", answers{"textDocument/completion": tt.answer})
			typeKeys(e, "A"+tt.keys)
			settle(e)
			if got := offered(e); got != tt.offered {
				t.Errorf("offered %q, want %q", got, tt.offered)
			}
		})
	}
	const changed = "The text changed before gopls answered"
	above, below := textEdit(0, 0, 0, 0, "import\n"), textEdit(2, 0, 2, 0, "end\n")
	extras := []struct{ name, edits, keys, want, message string }{
		{"while typing on", above, "!<Enter>?", "import\n\nfmt.Printf!\n?|\nlast", ""},
		{"after a change above", above, "<Esc>kixy<Esc>", "x|y\nfmt.Printf\nlast", changed},
		{"after reading it again", above, "<Esc>:e!<Enter>", "\nfmt|.\nlast", changed},
		{"after undoing it", above, "<Esc>u", "\nfmt|.\nlast", changed},
		{"further down", below, "", "\nfmt.Printf|\nend\nlast", ""},
		{"further down while typing on", below, "<Enter>", "\nfmt.Printf\n|\nlast", changed},
		{"nowhere", below + "," + textEdit(9, 0, 9, 0, "x"), "", "\nfmt.Printf|\nlast", "gopls: the changes to main.go make no sense, so none were made"},
	}
	for _, tt := range extras {
		t.Run("the rest "+tt.name, func(t *testing.T) {
			e, _ := coding(t, "\n|fmt.\nlast\n", answers{"textDocument/completion": printers, "completionItem/resolve": `{"additionalTextEdits":[` + tt.edits + `]}`})
			typeSlowly(e, "AP")
			typeKeys(e, "<Tab>"+tt.keys)
			settle(e)
			if got := marked(e); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
			if msg, _ := e.Message(); msg != tt.message {
				t.Errorf("got message %q, want %q", msg, tt.message)
			}
		})
	}

	e, _ := coding(t, "fmt.\n", answers{"textDocument/completion": printers})
	typeSlowly(e, ":set nosuggest<Enter>AP")
	typeKeys(e, "r")
	if e.jobs > 0 {
		t.Error("it asked for suggestions that aren't wanted")
	}
	typeSlowly(e, "<C-n>")
	if got := offered(e); got != ">Printf Println" {
		t.Errorf("offered %q when asked", got)
	}
}

// Something else may change the text while there are suggestions.
func TestSuggestWhileChanging(t *testing.T) {
	e, _ := coding(t, "one\nfmt.|\n", answers{"textDocument/completion": printers})
	typeSlowly(e, "AP")
	f := e.View().File
	e.Do(func() {
		f.Replace(buffer.Pos{}, buffer.Pos{}, "zero\n")
		e.View().moveTo(buffer.Pos{Line: 2, Col: 5})
	})
	if got := offered(e); got != "Printf Println" {
		t.Errorf("offered %q after a new line above", got)
	}
	e.Do(func() { f.Replace(buffer.Pos{Line: 2}, buffer.Pos{Line: 2, Col: 5}, "") })
	if got := offered(e); got != "" {
		t.Errorf("offered %q for a word that is gone", got)
	}
	if typeKeys(e, "<Tab>"); marked(e) != "zero\none\n\t|" {
		t.Errorf("got %q", marked(e))
	}
}

func TestSuggestions(t *testing.T) {
	e := open(t, "\t|")
	var words []string
	for i := range 20 {
		words = append(words, fmt.Sprintf("word%02d", i))
	}
	typeKeys(e, "a"+strings.Join(words, " ")+"<Enter>wo<C-n><C-p><C-p><C-p>")
	all, back := e.Suggestions(4)
	if len(all) != 4 || !all[3].Chosen || back != 2 {
		t.Errorf("got %v, %d columns back", all, back)
	}
	e, _ = coding(t, "fmt.\n", answers{"textDocument/completion": printers})
	typeSlowly(e, "A<C-n>")
	all, _ = e.Suggestions(9)
	if all[0].Detail != "function" || all[2].Detail != "func ()" {
		t.Errorf("got %v", all)
	}
}

// Whatever is typed and however late the answers are, the server's text stays
// right and undo brings back the original.
func FuzzSuggest(f *testing.F) {
	for _, s := range []string{"oP<Tab><Esc>u", "aP<C-n><C-n><Enter>.<Esc>.", "qaoP<Tab><Esc>q@au<C-r>", "iP<Enter>.<C-p><BS>x<C-c>", "3iP<Tab><Esc>", "oP\x92\x92u", "ofo<Tab>x<Esc>.u", "3ofo<Tab>x<Esc>"} {
		f.Add(s, uint8(3))
	}
	f.Fuzz(func(t *testing.T, s string, pace uint8) {
		if len(s) > 40 {
			return
		}
		const original = "one (two) é\n\n\tthree\nlast"
		e := open(t, original)
		more := `,"additionalTextEdits":[` + textEdit(0, 0, 0, 0, "import\n") + `]`
		srv := serve(t, e, answers{"textDocument/completion": `[{"label":"Print"},{"label":"one"` + more + `},{"label":"é"},{"label":"for","insertText":"for $1é {\\n\\t$2\\n}","insertTextFormat":2}]`})
		e.View().Path = "main.go"
		e.View().setLanguage(syntax.Named("go"))
		e.Do(func() {})
		settle(e)
		for i, k := range ParseKeys(s) {
			if e.picker != nil || e.mode == Normal && k.Text == "Z" {
				break
			}
			if e.prompt != nil && k.Code == Enter {
				k.Code = Esc
			}
			e.HandleKey(k)
			if i%int(pace%4+1) == 0 {
				settle(e)
			}
		}
		settle(e)
		v := e.View()
		if v.Path != "main.go" {
			return
		}
		var want string // as it arrives, without bytes that aren't text
		if data, err := json.Marshal(v.text(0, v.Len()-1)); err != nil || json.Unmarshal(data, &want) != nil {
			t.Fatal(err)
		}
		until(t, e, fmt.Sprintf("the text %q", want), func() bool { return srv.text("main.go") == want })
		typeKeys(e, "<Esc><Esc><Esc>:<C-u><Esc>999u")
		if got := string(e.View().Bytes()); got != original {
			t.Fatalf("undo gave %q", got)
		}
	})
}

// Some suggestions have a place to go on typing, and others that follow.
func TestSuggestSnippet(t *testing.T) {
	const colors = `[{"label":"red"},{"label":"rebeccapurple"}]`
	snippet := func(label, text, more string) string {
		return fmt.Sprintf(`[{"label":%q,"insertText":%q,"insertTextFormat":2%s}]`, label, text, more)
	}
	then := func(command string) string { return `,"command":{"command":"` + command + `"}` }
	tests := []struct{ name, answer, keys, offered, want string }{
		{"in the middle", snippet("color", "color: $0;", ""), "co<Tab>red", "", "a {\n  color: red|;\n}"},
		{"taken back", snippet("color", "color: $0;", ""), "co<Tab>red<Esc>u", "", "a {\n | \n}"},
		{"at the end", snippet("color", "color$0", ""), "co<Tab>!", "", "a {\n  color!|\n}"},
		{"again", snippet("color", "color: $0;", ""), "co<Tab>red<Esc>j.", "", "a {\n  color: red;\n}color: re|d;"},
		{"several lines", snippet("grid", "grid {\n\t$1é\n}", ""), "gr<Tab>x", "", "a {\n  grid {\n  \tx|é\n  }\n}"},
		{"several lines with spaces", snippet("grid", "grid {\n\t$1é\n}", ""), "<Esc>:set et sw=3<Enter>agr<Tab>x", "", "a {\n  grid {\n     x|é\n  }\n}"},
		{"several lines again", snippet("grid", "grid {\n\t$1é\n}", ""), "gr<Tab>x<Esc>:$<Enter>.", "", "a {\n  grid {\n  \txé\n  }\n}grid {\n  \t|xé\n  }"},
		{"plain text", `[{"label":"cost","insertText":"$1\n\tx"}]`, "co<Tab>", "", "a {\n  $1\n\tx|\n}"},
		{"all typed already", snippet("co", "co$0", ""), "co", "", "a {\n  co|\n}"},
		{"more to follow", snippet("color", "color: $0;", then("editor.action.triggerSuggest")) + "||" + snippet("color", "color: $0;", then("editor.action.triggerSuggest")) + "||" + colors,
			"c<BS>c<Tab>", "rebeccapurple red", "a {\n  color: |;\n}"},
		{"something else to do", snippet("color", "color: $0;", then("other")), "co<Tab>", "", "a {\n  color: |;\n}"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, _ := coding(t, "a {\n | \n}\n", answers{"textDocument/completion": tt.answer})
			typeSlowly(e, "a"+tt.keys)
			if got := offered(e); got != tt.offered {
				t.Errorf("offered %q, want %q", got, tt.offered)
			}
			if got := marked(e); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

// What counts as the word is up to the server.
func TestSuggestForLongerWords(t *testing.T) {
	items := func(from int, labels ...string) string {
		var all []string
		for _, l := range labels {
			all = append(all, fmt.Sprintf(`{"label":%q,"textEdit":%s}`, l, textEdit(0, from, 0, 8, l)))
		}
		return strings.Join(all, ",")
	}
	tests := []struct{ name, answer, keys, offered, want string }{
		{"with a dash", items(2, "align-items", "align-content", "place-items"), "it", "align-items", "a align-it|"},
		{"narrowed down", items(2, "align-items", "align-content"), "", "align-content align-items", "a align-|"},
		{"accepted", items(2, "align-items", "align-content"), "it<Tab>", "", "a align-items|"},
		{"one more dash", items(2, "align-items", "align-content"), "x-", "", "a align-x-|"},
		{"back too far", items(2, "align-items"), "it<BS><BS><BS>", "", "a align|"},
		{"different places", items(2, "align-items") + "," + items(8, "items"), "it", "items align-items", "a align-it|"},
		{"another line", `{"label":"items","textEdit":` + textEdit(1, 0, 1, 0, "items") + `}`, "it", "items", "a align-it|"},
		{"after the word", items(9, "items"), "it", "items", "a align-it|"},
		{"not all have a place", items(2, "align-items") + `,{"label":"items"}`, "it", "items align-items", "a align-it|"},
		{"not what it's called", items(2, "items"), "it", "items", "a align-it|"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, _ := coding(t, "a align-\nb\n", answers{"textDocument/completion": "[" + tt.answer + "]"})
			typeKeys(e, "A<C-n>")
			settle(e)
			typeSlowly(e, tt.keys)
			if got := strings.ReplaceAll(offered(e), ">", ""); got != tt.offered {
				t.Errorf("offered %q, want %q", got, tt.offered)
			}
			if got := strings.TrimSuffix(marked(e), "\nb"); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}
