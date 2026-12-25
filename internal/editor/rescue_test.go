package editor

import (
	"os"
	"strings"
	"testing"
)

func TestMentionRescued(t *testing.T) {
	tests := []struct {
		name   string
		copies []string
		want   string
	}{
		{"none", nil, `"a" 1 line`},
		{"one", []string{"a.goedit-save"}, "Unsaved changes from a crash are in a.goedit-save (:recover brings them back)"},
		{"numbered", []string{"a.goedit-save.4"}, "Unsaved changes from a crash are in a.goedit-save.4 (:recover brings them back)"},
		{"several", []string{"a.goedit-save", "a.goedit-save.1"}, "Unsaved changes from 2 crashes are in a.goedit-save"},
		{"of another file", []string{"b.goedit-save"}, `"a" 1 line`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := workspace(t)
			for _, name := range tt.copies {
				write(t, name, "x\n")
			}
			typeKeys(e, ":e a<Enter>")
			if msg, _ := e.Message(); msg != tt.want && (len(tt.copies) < 2 || !strings.HasPrefix(msg, "Unsaved changes from 2 crashes are in a.goedit-save")) {
				t.Errorf("got message %q, want %q", msg, tt.want)
			}
		})
	}
}

func TestRestore(t *testing.T) {
	const (
		copied = "a.goedit-save"
		back   = "Brought back a.goedit-save (]c shows what it changes, :w saves it, u takes it back)"
		ask    = "Saved. Delete a.goedit-save? (y)es (n)o "
	)
	tests := []struct {
		name, keys string // after opening a, which holds "aaa"
		copy       string // what was rescued, or "" for nothing
		want       string
		message    string
		question   string
		saved      string
		left       bool // whether the copy is still there
	}{
		{"nothing", ":recover<Enter>", "", "|aaa", "There is nothing from a crash for this file", "", "aaa\n", false},
		{"brought back", ":recover<Enter>", "aaa\nlost\n", "|aaa\nlost", back, "", "aaa\n", true},
		{"looked at", ":recover<Enter>]c", "aaa\nlost\n", "aaa\n|lost", "", "", "aaa\n", true},
		{"in part", ":recover<Enter>]c z:w<Enter>", "x\naaa\nlost\n", "x\n|aaa", `"a" saved, 2 lines`, ask, "x\naaa\n", true},
		{"taken back", ":recover<Enter>u", "lost\n", "|aaa", "", "", "aaa\n", true},
		{"instead of other changes", "x:recover<Enter>u", "lost\n", "|aa", "", "", "aaa\n", true},
		{"saved", ":recover<Enter>:w<Enter>", "lost\n", "|lost", `"a" saved, 1 line`, ask, "lost\n", true},
		{"deleted then", ":recover<Enter>:w<Enter>y", "lost\n", "|lost", "Deleted a.goedit-save", "", "lost\n", false},
		{"kept", ":recover<Enter>:w<Enter>n", "lost\n", "|lost", "Kept a.goedit-save", "", "lost\n", true},
		{"kept with Esc", ":recover<Enter>:w<Enter><Esc>", "lost\n", "|lost", "Kept a.goedit-save", "", "lost\n", true},
		{"no answer", ":recover<Enter>:w<Enter>x", "lost\n", "|lost", "", ask, "lost\n", true},
		{"only asked once", ":recover<Enter>:w<Enter>n:w<Enter>", "lost\n", "|lost", `"a" saved, 1 line`, "", "lost\n", true},
		{"a copy elsewhere", ":recover<Enter>:w c<Enter>", "lost\n", "|lost", `"c" saved, 1 line`, "", "aaa\n", true},
		{"the same as the file", ":recover<Enter>", "aaa\n", "|aaa", "", "Nothing is missing from this file. Delete a.goedit-save? (y)es (n)o ", "aaa\n", true},
		{"the same as the file, deleted", ":recover<Enter>y", "aaa\n", "|aaa", "Deleted a.goedit-save", "", "aaa\n", false},
		{"the same as here", "rx:recover<Enter>", "xaa\n", "|xaa", "a.goedit-save holds the same as this", "", "aaa\n", true},
		{"other line breaks, not saved", ":recover<Enter>:q<Enter>", "aaa\r\n", "|aaa", "Unsaved changes in a (:w saves, :q! discards)", "", "aaa\n", true},
		{"other line breaks, taken back", ":recover<Enter>u:q<Enter>", "aaa\r\n", "|aaa", "", "", "aaa\n", true},
		{"other line breaks", ":recover<Enter>:w<Enter>y", "aaa\r\n", "|aaa", "Deleted a.goedit-save", "", "aaa\r\n", false},
		{"by name", ":recover a.goedit-save<Enter>", "lost\n", "|lost", back, "", "aaa\n", true},
		{"by a wrong name", ":recover nowhere<Enter>", "lost\n", "|aaa", "Can't open nowhere: it doesn't exist", "", "aaa\n", true},
		{"a file that is new", ":e new<Enter>:recover b<Enter>", "", "|bbb", "Brought back b (:w saves it, u takes it back)", "", "aaa\n", false},
		{"short name", ":rec<Enter>", "lost\n", "|lost", back, "", "aaa\n", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := workspace(t)
			if tt.copy != "" {
				write(t, copied, tt.copy)
			}
			typeKeys(e, ":e a<Enter>"+tt.keys)
			if got := marked(e); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
			if msg, _ := e.Message(); msg != tt.message {
				t.Errorf("got message %q, want %q", msg, tt.message)
			}
			if got, _, _, _ := e.Prompt(); got != tt.question {
				t.Errorf("asks %q, want %q", got, tt.question)
			}
			if got := contents(t, "a"); got != tt.saved {
				t.Errorf("the file holds %q, want %q", got, tt.saved)
			}
			if _, err := os.Stat(copied); (err == nil) != tt.left {
				t.Errorf("the copy: %v", err)
			}
		})
	}
}

// What was to come after saving waits for the answer.
func TestRestoreAndLeave(t *testing.T) {
	tests := []struct {
		keys       string
		quit, left bool
	}{
		{":wq<Enter>", false, true}, {":wq<Enter>y", true, false}, {":wq<Enter>n", true, true}, {"ZZy", true, false},
		{":wqa<Enter>", true, true}, // which isn't the time for questions
	}
	for _, tt := range tests {
		t.Run(tt.keys, func(t *testing.T) {
			e := workspace(t)
			write(t, "a.goedit-save", "lost\n")
			typeKeys(e, ":e a<Enter>:recover<Enter>"+tt.keys)
			_, err := os.Stat("a.goedit-save")
			if e.Quitting() != tt.quit || (err == nil) != tt.left || contents(t, "a") != "lost\n" {
				t.Errorf("quitting is %v, the copy: %v, the file holds %q", e.Quitting(), err, contents(t, "a"))
			}
		})
	}
}

func TestRestoreOneOfSeveral(t *testing.T) {
	e := workspace(t)
	write(t, "a.goedit-save", "first\n")
	write(t, "a.goedit-save.1", "second\n")
	typeKeys(e, ":e a<Enter>:recover<Enter>")
	p := e.Picker()
	if p == nil || len(p.all) != 2 {
		t.Fatalf("got %v", p)
	}
	shown, _, _ := e.Preview(40, 5)
	if typeKeys(e, ".1<Enter>"); marked(e) != "|second" || shown == nil {
		t.Errorf("got %q", marked(e))
	}
}

func TestRestoreFails(t *testing.T) {
	// The copy goes before the answer.
	e := workspace(t)
	write(t, "a.goedit-save", "lost\n")
	typeKeys(e, ":e a<Enter>:recover<Enter>:w<Enter>")
	meddle(t, "a.goedit-save", gone)
	typeKeys(e, "y")
	if msg, _ := e.Message(); !strings.HasPrefix(msg, "Can't delete a.goedit-save: ") {
		t.Errorf("got message %q", msg)
	}

	// The save that is waiting has to come first, and it can't be done.
	e, _ = coding(t, "abc\n", answers{"textDocument/formatting": "[]"})
	e.FormatOnSave = true
	write(t, "main.go.goedit-save", "lost\n")
	typeKeys(e, "x:w<Enter>")
	write(t, "main.go", "somebody else's\n")
	typeKeys(e, ":recover<Enter>")
	if msg, _ := e.Message(); marked(e) != "|bc" || !strings.HasPrefix(msg, "Can't save main.go") {
		t.Errorf("got %q and message %q", marked(e), msg)
	}
}
