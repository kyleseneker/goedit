package editor

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestSwitchBack(t *testing.T) {
	const none = "There's no file to go back to"
	tests := []struct{ keys, want, message string }{
		{":e a<Enter>:e b<Enter><C-^>", "a:1:1", `"a" 1 line`},
		{":e a<Enter>l:e b<Enter><C-6><C-6>", "b:1:1", `"b" 1 line`},
		{":e a<Enter>l:e b<Enter><C-^>", "a:1:2", ""},
		{":e a<Enter>:e b<Enter>:e #<Enter>", "a:1:1", ""},
		{":e a<Enter>:e b<Enter>:b #<Enter>", "a:1:1", ""},
		{":e a<Enter>:e b<Enter>:sp #<Enter>", "a:1:1", ""},
		{":e a<Enter>:e b<Enter>:e crlf<Enter><C-^><C-^>", "crlf:1:1", ""},
		{":e a<Enter>:e b<Enter><C-^><C-o>", "b:1:1", ""},
		{":e a<Enter>:e b<Enter>:sp<Enter>:e crlf<Enter><C-w>w<C-^>", "a:1:1", ""}, // each window has its own
		{":e a<Enter>:e b<Enter><C-w>^", "a:1:1", `"a" 1 line`},
		{":e a<Enter>l:e b<Enter><C-w>^<C-w>j", "b:1:1", ""},
		{":e a<Enter>l:e b<Enter><C-w><C-^><C-w>c", "b:1:1", ""},
		{":e a<Enter>l:e b<Enter><C-w><C-6>", "a:1:2", ""},
		{"<C-w>^", "[No Name]:1:1", none},
		{"<C-^>", "[No Name]:1:1", none},
		{":e a<Enter><C-^>", "a:1:1", none}, // the empty file from the start is gone
		{":e a<Enter>:e b<Enter><C-^>:bd<Enter><C-^>", "b:1:1", none},
	}
	for _, tt := range tests {
		e := workspace(t)
		typeKeys(e, tt.keys)
		msg, _ := e.Message()
		if got := where(e); got != tt.want || tt.message != "" && msg != tt.message {
			t.Errorf("%s goes to %s with message %q, want %s with %q", tt.keys, got, msg, tt.want, tt.message)
		}
	}
}

func TestGoToFile(t *testing.T) {
	tests := []struct {
		name, line string // "|" marks the cursor
		keys, want string
		message    string
	}{
		{"beside this one", "see |other.md", "gf", "docs/other.md:1:1", ""},
		{"with the cursor inside", "see oth|er.md", "gf", "docs/other.md:1:1", ""},
		{"further along", "|see: other.md", "gf", "docs/page.md:1:1", "No such file: see:"},
		{"after a space", "see:| other.md", "gf", "docs/other.md:1:1", ""},
		{"from the current folder", "in |a", "gf", "a:1:1", ""},
		{"from the top of the project", "in |sub/deep.txt", "gf", "sub/deep.txt:1:1", ""},
		{"by its full path", "in |FULL/a", "gf", "a:1:1", ""},
		{"from home", "in |~/b", "gf", "b:1:1", ""},
		{"with a line", "sub/|deep.txt:2", "gf", "sub/deep.txt:2:1", ""},
		{"with a line and column", "sub/|deep.txt:2:3: error", "gF", "sub/deep.txt:2:3", ""},
		{"with a line that isn't there", "sub/|deep.txt:99", "gf", "sub/deep.txt:2:10", ""},
		{"with line 0", "sub/|deep.txt:0", "gf", "sub/deep.txt:1:1", ""},
		{"at the end of a sentence", "It's in |other.md.", "gf", "docs/other.md:1:1", ""},
		{"at the end of an unfinished one", "It's in |../a...", "gf", "a:1:1", ""},
		{"in a link", "[a](|other.md#part)", "gf", "docs/other.md:1:1", ""},
		{"in quotes", `import "|./other.md"`, "gf", "docs/other.md:1:1", ""},
		{"with the end left out", `import "|./other"`, "gf", "docs/other.md:1:1", ""},
		{"after an equals sign", "--file=|other.md", "gf", "docs/other.md:1:1", ""},
		{"with a colon in it", "|odd:1", "gf", "docs/odd:1:1:1", ""},
		{"with a space in it, selected", "|two words", "v$hgf", "docs/two words:1:1", ""},
		{"with spaces around it", "|  a  ", "Vgf", "a:1:1", ""},
		{"in this file", "|page.md:1:4", "gf", "docs/page.md:1:4", ""},
		{"in a new window", "|other.md", "<C-w>f", "docs/other.md:1:1", ""},
		{"no such file, in a new window", "|nowhere.md", "<C-w>f", "docs/page.md:1:1", "No such file: nowhere.md"},
		{"nothing there", "a.md  |", "gf", "docs/page.md:1:6", "No file name under the cursor"},
		{"nothing at all", "|", "gf", "docs/page.md:1:1", "No file name under the cursor"},
		{"only signs", "|=", "gf", "docs/page.md:1:1", "No such file: ="},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := library(t)
			full, _ := filepath.Abs(".")
			t.Setenv("HOME", full)
			t.Setenv("USERPROFILE", full)
			line := strings.Replace(tt.line, "FULL", filepath.ToSlash(full), 1)
			write(t, "docs/page.md", strings.Replace(line, "|", "", 1)+"\n")
			write(t, "docs/other.md", "other\n")
			write(t, "docs/two words", "x\n")
			if strings.Contains(line, "odd") {
				if os.WriteFile("docs/odd:1", nil, 0o644) != nil || runtime.GOOS == "windows" {
					t.Skip("Windows has no such names")
				}
			}
			typeKeys(e, ":e docs/page.md<Enter>")
			e.View().Cursor.Col = strings.IndexByte(line, '|')
			typeKeys(e, tt.keys)
			msg, isError := e.Message()
			if got := where(e); got != tt.want || tt.message != "" && (msg != tt.message || !isError) {
				t.Errorf("at %s with message %q, want %s with %q", got, msg, tt.want, tt.message)
			}
			if windows := len(e.windows()); (windows > 1) != (tt.keys == "<C-w>f" && tt.message == "") {
				t.Errorf("there are %d windows", windows)
			}
		})
	}
}

func TestGoToFolder(t *testing.T) {
	e := library(t)
	typeKeys(e, "isub<Esc>")
	typeSlowly(e, "gf")
	if e.Picker() == nil {
		t.Fatal("no list of what's in there")
	}
	var rows []string
	for _, r := range e.Picker().Rows(10) {
		rows = append(rows, r.Text)
	}
	if got := strings.Join(rows, " "); got != "image deep.txt" && got != "deep.txt image" {
		t.Errorf("got %q", got)
	}
}
