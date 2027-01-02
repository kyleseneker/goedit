package editor

import (
	"io/fs"
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/kyleseneker/goedit/internal/buffer"
	"github.com/kyleseneker/goedit/internal/help"
	"github.com/kyleseneker/goedit/internal/syntax"
)

// documented returns an editor with the real documentation.
func documented(t *testing.T) *Editor {
	t.Helper()
	root, err := os.OpenRoot("../../docs") // before the directory changes
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = root.Close() })
	e := workspace(t)
	e.Resize(80, 24)
	e.Docs = root.FS()
	return e
}

// The page about code has a table of what to install.
func TestServersAreDocumented(t *testing.T) {
	page, err := os.ReadFile("../../docs/code.md")
	if err != nil {
		t.Fatal(err)
	}
	for language, all := range programs {
		for _, p := range all {
			for _, want := range []string{p.Command[0], p.Install} {
				if language == "css" || language == "json" { // these share a row with HTML
					want = strings.Replace(want, language, "html", 1)
				}
				if !strings.Contains(string(page), want) {
					t.Errorf("%s isn't in the table", want)
				}
			}
		}
	}
}

// Whatever there is to type has to be in the documentation.
func TestEverythingIsDocumented(t *testing.T) {
	pages, err := help.Load(os.DirFS("../../docs"))
	if err != nil {
		t.Fatal(err)
	}
	rows := func(title string) (all []string) {
		for _, p := range pages {
			if p.Title == title {
				for _, o := range p.Topics {
					all = append(all, p.Lines[o.Line])
				}
			}
		}
		return all
	}
	missing := func(rows []string, parts ...string) bool {
		return !slices.ContainsFunc(rows, func(row string) bool {
			return !slices.ContainsFunc(parts, func(s string) bool { return !strings.Contains(row, s) })
		})
	}

	commands := rows("Commands")
	for name := range exCommands {
		if missing(commands, "`:"+name+"`") && missing(commands, "`:"+name+" ") && missing(commands, "`:"+name+"/") {
			t.Errorf(":%s isn't documented", name)
		}
	}

	set := rows("Configuration")
	for name := range settings {
		if missing(set, "`"+name+"`") && missing(set, "`"+name+"=") {
			t.Errorf("the setting %s isn't documented", name)
		}
	}

	keys := rows("Keys")
	names := slices.Collect(maps.Keys(actions))
	names = slices.AppendSeq(names, maps.Keys(motions))
	names = slices.AppendSeq(names, maps.Keys(operators))
	names = slices.AppendSeq(names, maps.Keys(sameAs))
	for _, name := range names {
		var parts []string
		for _, k := range ParseKeys(name) {
			switch s := k.String(); {
			case s == " ":
				parts = append(parts, "`Space`")
			case s == "`" && len(parts) > 0:
				parts[0] = "`` " + strings.Trim(parts[0], "`") + "` ``" // as in `` g` ``
			case s == "`":
				parts = append(parts, "`` ` ``")
			case len(parts) > 0 && parts[0] == "`Ctrl-W`": // Ctrl can be held for the second key too
				switch {
				case k.Code == Backspace: // which is what Ctrl-H often comes as
					s = "h"
				case k.Code != Char:
					s = "arrows"
				default:
					s = k.Text
				}
				parts = append(parts, map[bool]string{true: s, false: "`" + s + "`"}[s == "arrows"])
			case k.Ctrl && k.Code == Char:
				parts = append(parts, "`Ctrl-"+strings.ToUpper(k.Text)+"`")
			case k.Code != Char:
				long := map[Code]string{Backspace: "Backspace", Delete: "Delete", PageUp: "PageUp", PageDown: "PageDown"}[k.Code]
				if long == "" {
					long = strings.NewReplacer("<", "", ">", "", "C-", "Ctrl-", "S-", "Shift-").Replace(s)
				}
				parts = append(parts, "`"+long+"`")
			default:
				if n := len(parts); n > 0 && !strings.Contains(parts[n-1], "-") && parts[n-1] != "`Space`" {
					parts[n-1] = strings.TrimSuffix(parts[n-1], "`") + s + "`"
				} else {
					parts = append(parts, "`"+s+"`")
				}
			}
		}
		if missing(keys, parts...) {
			t.Errorf("the key %q isn't documented, as %s", name, parts)
		}
	}
}

// What docs/stability.md promises to keep is in a list, so that nothing goes, or
// comes with a name to be kept for years, without anyone noticing.
func TestPromised(t *testing.T) {
	const list = "testdata/promised.txt"
	var now []string
	add := func(kind, name string) { now = append(now, kind+" "+name) }
	for name := range exCommands {
		add("command", name)
	}
	for name, a := range actions {
		if add("key", name); a.visual != nil {
			add("selecting", name)
		}
	}
	for name := range motions {
		add("motion", name)
	}
	for name := range operators {
		add("operator", name)
	}
	for name := range sameAs {
		add("key", name)
	}
	for name := range settings {
		add("setting", name)
	}
	v := open(t, "<a>'(b)'</a>").View()
	for c := '!'; c <= '~'; c++ {
		v.moveTo(buffer.Pos{Col: 5})
		if _, ok := v.textObject(false, string(c), 1); ok || strings.ContainsRune("[]{}B<>", c) {
			add("object", string(c))
		}
	}
	page, err := os.ReadFile("../../docs/configuration.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, word := range regexp.MustCompile("[a-z]+").FindAllString(string(page), -1) {
		if syntax.Named(word) != nil {
			add("filetype", word)
		}
	}
	slices.Sort(now)
	now = slices.Compact(now)
	data, err := os.ReadFile(list)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.FieldsFunc(string(data), func(r rune) bool { return r == '\n' || r == '\r' })
	promised := slices.DeleteFunc(lines, func(s string) bool { return strings.HasPrefix(s, "#") })
	for _, s := range promised {
		if !slices.Contains(now, s) {
			t.Errorf("%s: there is no %q any more", list, s)
		}
	}
	for _, s := range now {
		if !slices.Contains(promised, s) {
			t.Errorf("%s: %q isn't in there yet", list, s)
		}
	}
}

func TestDocumentedSettings(t *testing.T) {
	pages, err := help.Load(os.DirFS("../../docs"))
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(pages, func(p help.Page) bool { return p.Title == "Configuration" })
	e, n := open(t, ""), 0
	for _, o := range pages[i].Topics {
		if !strings.HasSuffix(o.Text, "(Settings)") || !strings.HasPrefix(pages[i].Lines[o.Line], "`") {
			continue
		}
		name, _, _ := strings.Cut(o.Text, "  ")
		if e.Execute("set " + strings.TrimPrefix(name, ":set ")); e.isError {
			t.Errorf("%s: %s", name, e.message)
		}
		n++
	}
	if n < 15 {
		t.Errorf("only %d settings were found", n)
	}
}

func TestHelp(t *testing.T) {
	const at = "Ctrl-O Tab  Back and forward"
	tests := []struct {
		name, keys string
		first      string // what the list starts with, if there is one
		page, line string // where the cursor is
		windows    int
		files      int
	}{
		{"list", ":help<Enter>", "Motions  (Keys)", "[No Name]", "", 1, 1},
		{"from the menu", " ?", "Motions  (Keys)", "[No Name]", "", 1, 1},
		{"a key", ":h ctrl-o<Enter>", at, "[No Name]", "", 1, 1},
		{"a key as Vim has it", ":h CTRL-O<Enter>", at, "[No Name]", "", 1, 1},
		{"a command", ":h :wa<Enter>", ":wa  :wall  Save every file that has changed", "[No Name]", "", 1, 1},
		{"a setting", ":h tabstop<Enter>", "tabstop=4  ts  4  How wide a tab looks", "[No Name]", "", 1, 1},
		{"a section", ":h text obj<Enter>", "Text Objects  (Keys)", "[No Name]", "", 1, 1},
		{"cancelled", ":h ctrl-o<Enter><Esc>", "", "[No Name]", "", 1, 1},
		{"chosen", ":h ctrl-o<Enter><Enter>", "", "Help: Keys", "`Ctrl-O` `Tab`", 2, 2},
		{"closed", ":h ctrl-o<Enter><Enter>:q<Enter>", "", "[No Name]", "", 1, 1},
		{"closed otherwise", ":h ctrl-o<Enter><Enter>:bd<Enter>", "", "[No Name]", "", 2, 1},
		{"side by side", ":h ctrl-o<Enter><C-v>", "", "Help: Keys", "`Ctrl-O` `Tab`", 2, 2},
		{"another topic", ":h ctrl-o<Enter><Enter>:h tabstop<Enter><Enter>", "", "Help: Configuration", "`tabstop=4`", 2, 3},
		{"another topic from the first window", ":h ctrl-o<Enter><Enter><C-w>w:h tabstop<Enter><Enter>", "", "Help: Configuration", "`tabstop=4`", 2, 3},
		{"back to the first topic", ":h ctrl-o<Enter><Enter>:h tabstop<Enter><Enter><C-o>", "", "Help: Keys", "`Ctrl-O` `Tab`", 2, 3},
		{"another topic in the same page", ":h ctrl-o<Enter><Enter>:h zt<Enter><Enter>", "", "Help: Keys", "`zt` `zz` `zb`", 2, 2},
		{"all closed", ":h ctrl-o<Enter><Enter>:h tabstop<Enter><Enter>:q<Enter>", "", "[No Name]", "", 1, 1},
		{"no room", strings.Repeat(":sp<Enter>", 20) + ":h ctrl-o<Enter><Enter>", "", "Help: Keys", "`Ctrl-O` `Tab`", 12, 2},
		{"written in", ":h ctrl-o<Enter><Enter>ggdG:h zt<Enter><Enter>", "", "Help: Keys", "", 2, 2},
		{"written in and closed", ":h ctrl-o<Enter><Enter>ggdG:q<Enter>:h zt<Enter><Enter>", "", "Help: Keys", "`zt` `zz` `zb`", 2, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := documented(t)
			typeKeys(e, tt.keys)
			first := ""
			if e.Picker() != nil {
				first = e.Picker().Rows(5)[0].Text
			}
			if !strings.HasPrefix(first, tt.first) || tt.first == "" && first != "" {
				t.Errorf("the list starts with %q, want %q", first, tt.first)
			}
			v := e.View()
			if v.Name() != tt.page || !strings.HasPrefix(v.line(), tt.line) {
				t.Errorf("at %q in %s, want %q in %s", v.line(), v.Name(), tt.line, tt.page)
			}
			if len(e.windows()) != tt.windows || len(e.files) != tt.files {
				t.Errorf("%d windows and %d files are open, want %d and %d", len(e.windows()), len(e.files), tt.windows, tt.files)
			}
			if msg, isError := e.Message(); isError || strings.HasPrefix(msg, "Not") {
				t.Errorf("got message %q", msg)
			}
		})
	}
}

// Pages of the documentation don't count as work to save, until they get a name.
func TestHelpIsNotWork(t *testing.T) {
	tests := []struct {
		name, keys string
		quits      bool
	}{
		{"read", "", true},
		{"written in", "x", true},
		{"saved under a name", ":w copy<Enter>", true},
		{"saved under a name and written in", ":w copy<Enter>x", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := documented(t)
			typeKeys(e, ":h ctrl-o<Enter><Enter>"+tt.keys+":qa<Enter>")
			if e.Quitting() != tt.quits {
				t.Errorf("quitting is %v", e.Quitting())
			}
			if paths, err := e.Recover(); len(paths) > 0 == tt.quits || err != nil {
				t.Errorf("rescued %v, %v", paths, err)
			}
		})
	}
}

func TestHelpPreview(t *testing.T) {
	e := documented(t)
	typeKeys(e, ":h ctrl-o<Enter>")
	v, from, to := e.Preview(30, 9)
	if v == nil || v.Name() != "Help: Keys" || !strings.HasPrefix(v.Line(from.Line), "`Ctrl-O`") || to.Col != len(v.Line(from.Line)) || from.Col != 0 {
		t.Fatalf("got %v, %v to %v", v, from, to)
	}
	n := 0
	for _, row := range v.Rows() {
		if row.Line == from.Line {
			n++
		}
	}
	if n < 2 {
		t.Errorf("the line takes up %d rows, so the end of it can't be read", n)
	}
	if len(e.Colors(v.File, from.Line)) == 0 {
		t.Error("it has no colors")
	}
}

func TestNoHelp(t *testing.T) {
	tests := []struct {
		name string
		docs fs.FS
		want string
	}{
		{"nothing", nil, "There is no help here"},
		{"incomplete", fstest.MapFS{}, "Can't open the help: open keys.md: file does not exist"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := open(t, "|one")
			e.Docs = tt.docs
			typeKeys(e, ":help<Enter>")
			if msg, isError := e.Message(); msg != tt.want || !isError || e.Picker() != nil {
				t.Errorf("got message %q", msg)
			}
			if e.View().Cursor != (buffer.Pos{}) {
				t.Error("the cursor moved")
			}
		})
	}
}
