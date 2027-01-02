package editor

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/kyleseneker/goedit/internal/syntax"
)

func TestLanguage(t *testing.T) {
	const script = "i#!/bin/sh<Enter>if<Esc>"
	tests := []struct{ name, keys, want string }{
		{"known from its name", ":e new.go<Enter>", "ft=go"},
		{"not known", ":e a<Enter>", "ft=text"},
		{"named when saved", ":w new.py<Enter>", "ft=python"},
		{"first line written later", ":e new<Enter>" + script + ":w<Enter>", "ft=shell"},
		{"saved along with others", ":e new<Enter>" + script + ":wa<Enter>", "ft=shell"},
		{"not guessed again once set", ":e new<Enter>" + script + ":set ft=lua<Enter>:w<Enter>", "ft=lua"},
		{"saving a copy changes nothing", ":e a<Enter>:w new.go<Enter>", "ft=text"},
		{"kept when read again", ":e a<Enter>:set ft=sql<Enter>:e!<Enter>", "ft=sql"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := workspace(t)
			typeKeys(e, tt.keys+":set ft?<Enter>")
			if got, _ := e.Message(); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestColors(t *testing.T) {
	keyword := []syntax.Span{{Start: 0, End: 2, Kind: syntax.Keyword}}
	comment := []syntax.Span{{Start: 0, End: 2, Kind: syntax.Comment}}
	tests := []struct {
		name, keys string
		want       []syntax.Span // of the last line, which is "if"
	}{
		{"none without a language", "", nil},
		{"code", ":set ft=go<Enter>", keyword},
		{"turned off", ":set ft=go nosyntax<Enter>", nil},
		{"edit above", ":set ft=go<Enter>i/*<Esc>", comment},
		{"edit above undone", ":set ft=go<Enter>i/*<Esc>u", keyword},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := open(t, "|a\nif")
			for _, k := range ParseKeys(tt.keys) {
				e.HandleKey(k)
				e.Colors(e.View().File, 1) // as drawing the screen does
			}
			if got := e.Colors(e.View().File, 1); !slices.Equal(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

// Marks and jumps must stay with the text they were set on.
func TestPositionsFollowEdits(t *testing.T) {
	runKeys(t, []keyTest{
		{"line added above", "a\n|b\nc", "maggOx<Esc>'a", "x\na\n|b\nc"},
		{"line removed above", "a\n|b\nc", "maggdd'a", "|b\nc"},
		{"text added before", "one t|wo", "ma0ix<Esc>`a", "xone t|wo"},
		{"text added after", "o|ne", "maAx<Esc>`a", "o|nex"},
		{"inside deleted text", "one t|wo x", "mabdw`a", "one |x"},
		{"undo", "a\n|b", "maggOx<Esc>u'a", "a\n|b"},
		{"jump list", "a\n|b\nc", "GggOx<Esc><C-o>", "x\na\nb\n|c"},
		{"further back in the jump list", "a\n|b\nc", "GggOx<Esc><C-o><C-o>", "x\na\n|b\nc"},
	})
}

// Closing a file leaves a window that has gone back where it was in its list.
func TestClosedWhileGoingBack(t *testing.T) {
	const start = ":e b<Enter> /needle<Enter>gg" // from b to line 2 of the other file, and then to line 1
	const closeB = ":sp<Enter>:b b<Enter>:bd<Enter>:clo<Enter>"
	tests := []struct{ name, keys, want string }{ // want is file:line
		{"forward again", "<C-o>" + closeB + "<Tab>", "sub/deep.txt:1"},
		{"no further back", "<C-o>" + closeB + "<C-o>", "sub/deep.txt:2"},
		{"back and forward", "<C-o>" + closeB + "<C-o><Tab>", "sub/deep.txt:1"},
		{"not gone back yet", closeB + "<C-o>", "sub/deep.txt:2"},
		{"a file from further on", "<C-o><C-o>:sp<Enter>:b sub<Enter>:bd<Enter>:clo<Enter><Tab>", "b:1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := library(t)
			typeSlowly(e, start+tt.keys)
			v := e.View()
			if got := v.Path + ":" + itoa(v.Cursor.Line+1); got != tt.want || len(e.windows()) != 1 {
				t.Errorf("got %s in %d windows, want %s", got, len(e.windows()), tt.want)
			}
		})
	}
}

func TestGoBack(t *testing.T) {
	const nowhere = "There's nowhere to go back to"
	tests := []struct{ name, keys, want, message string }{
		{"", "gf<C-t>", "start:1:3", ""},
		{"past other moves", "gfG$gg<C-t>", "start:1:3", ""},
		{"from the one after that", "gfjgf<C-t>", "sub/one:2:1", ""},
		{"all the way", "gfjgf<C-t><C-t>", "start:1:3", ""},
		{"all at once", "gfjgf2<C-t>", "start:1:3", ""},
		{"too far", "gfjgf3<C-t>", "start:1:1", nowhere},
		{"once more", "gf<C-t><C-t>", "start:1:3", nowhere},
		{"on from there", "gfjgf<C-t>gg0gf<C-t><C-t>", "start:1:3", ""},
		{"undone", "gfG$<C-t><C-o>", "sub/one:3:4", ""},
		{"nowhere", "<C-t>", "start:1:3", nowhere},
		{"after it failed", "jgf<C-t>", "start:2:3", nowhere},
		{"with an edit before it", "gf:b start<Enter>Ox<Esc>:b sub/one<Enter><C-t>", "start:2:3", ""},
		{"to a file that is closed", "gf:b start<Enter>:bd<Enter>:b sub/one<Enter><C-t>", "sub/one:1:1", nowhere},
		{"in a window split off", "gf:sp<Enter><C-t>", "start:1:3", ""},
		{"in the other window", "gf:sp<Enter><C-t><C-w>j", "sub/one:1:1", ""},
		{"a hundred times", strings.Repeat("gf:b start<Enter>", 101) + "100<C-t>", "start:1:3", ""},
		{"more than that", strings.Repeat("gf:b start<Enter>", 101) + "101<C-t>", "start:1:3", nowhere},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			workspace(t)
			write(t, "start", "a sub/one\na none\n")
			write(t, "sub/one", "start\nstart\nlast\n")
			e := New(DefaultSettings(), nil)
			e.Resize(40, 10)
			typeKeys(e, ":e start<Enter>2l"+tt.keys)
			msg, _ := e.Message()
			if got := where(e); got != tt.want || tt.message != "" && !strings.HasPrefix(msg, tt.message) {
				t.Errorf("at %s with message %q, want %s with %q", got, msg, tt.want, tt.message)
			}
		})
	}
}

func TestOpened(t *testing.T) {
	e := workspace(t)
	full, err := filepath.Abs("a")
	if err != nil {
		t.Fatal(err)
	}
	typeKeys(e, ":e a<Enter>")
	tests := []struct {
		path string
		want bool
	}{
		{"a", true}, {"./a", true}, {full, true}, {"b", false}, {"", false},
	}
	for _, tt := range tests {
		if got := e.opened(tt.path) != nil; got != tt.want {
			t.Errorf("opened(%q) is %v", tt.path, got)
		}
	}
}

// A file is the same one whichever way it is reached. Language servers tend to
// give the way without symlinks.
func TestOpenedThroughLinks(t *testing.T) {
	e := workspace(t)
	write(t, "real/a", "one\n")
	write(t, "real/b", "two\n")
	links := errors.Join(os.Symlink("real", "way"), os.Symlink(filepath.Join("real", "a"), "a2"), os.Link("real/a", "real/hard"))
	if links != nil {
		t.Skip(links) // on Windows they need extra privileges
	}
	full, err := filepath.EvalSymlinks("real")
	if err == nil {
		full, err = filepath.Abs(full)
	}
	if err != nil {
		t.Fatal(err)
	}
	typeKeys(e, ":e way/a<Enter>:e way/new<Enter>")
	tests := []struct {
		path string
		want string // the path of the open file, if it is one
	}{
		{"real/a", "way/a"}, {"way/a", "way/a"}, {filepath.Join(full, "a"), "way/a"}, {"a2", "way/a"},
		{"real/new", "way/new"}, {"real/b", ""}, {"real/hard", ""}, {"new", ""}, {"gone/a", ""},
	}
	for _, tt := range tests {
		got := ""
		if f := e.opened(tt.path); f != nil {
			got = f.Path
		}
		if got != tt.want {
			t.Errorf("%s is open as %q, want %q", tt.path, got, tt.want)
		}
	}
	typeKeys(e, ":e real/a<Enter>")
	if got := e.View().Path; got != "way/a" || len(e.files) != 2 {
		t.Errorf("opening it again shows %q, with %d files open", got, len(e.files))
	}
}

// Without a current directory, paths can only be compared as they are.
// Whether capitals matter is up to the disk, and it may differ from one to the
// next.
func TestOpenedInOtherLetters(t *testing.T) {
	e := workspace(t)
	write(t, "README", "one\n")
	_, err := os.Stat("readme")
	matters := err != nil
	tests := []struct {
		name, keys string
		files      int
	}{
		{"same", ":e README<Enter>:e README<Enter>", 1},
		{"other letters", ":e readme<Enter>", map[bool]int{true: 2, false: 1}[matters]},
		{"something else", ":e reedme<Enter>", map[bool]int{true: 3, false: 2}[matters]},
	}
	for _, tt := range tests {
		typeKeys(e, tt.keys)
		if len(e.files) != tt.files {
			t.Errorf("%s: %d files are open, want %d", tt.name, len(e.files), tt.files)
		}
	}
}

func TestSameFile(t *testing.T) {
	workspace(t)
	tests := []struct {
		a, b string
		want bool
	}{{"a", "./a", true}, {"a", "b", false}, {"a", "gone", false}, {"gone", "gone", false}}
	for _, tt := range tests {
		if got := sameFile(tt.a, tt.b); got != tt.want {
			t.Errorf("sameFile(%q, %q) = %v", tt.a, tt.b, got)
		}
	}
}

func TestOpenedNowhere(t *testing.T) {
	e := workspace(t)
	typeKeys(e, ":e a<Enter>")
	here, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(here); err != nil {
		t.Skip(err) // Windows doesn't allow it
	}
	if e.opened("a") == nil || e.opened("b") != nil {
		t.Error("one file was taken for another")
	}
}

func TestTidy(t *testing.T) {
	tests := []struct{ in, want string }{
		{"a", "a"},
		{"./a//b/../c", "a/c"},
		{filepath.Join("..", "a", "b"), "../a/b"},
		{"~/a", "~/a"},
	}
	for _, tt := range tests {
		if got := tidy(tt.in); got != tt.want {
			t.Errorf("tidy(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestViewIsKeptWhileHidden(t *testing.T) {
	e := workspace(t)
	if err := os.WriteFile("a", []byte(strings.Repeat("x\n", 100)), 0o644); err != nil {
		t.Fatal(err)
	}
	typeKeys(e, ":e a<Enter>50G:e b<Enter>:bp<Enter>")
	if v := e.View(); v.Path != "a" || v.Cursor.Line != 49 {
		t.Errorf("came back to line %d of %q", v.Cursor.Line+1, v.Path)
	}
}

// The place that a file is left at goes with the text, whatever changes that in the
// meantime.
func TestHiddenViewFollowsEdits(t *testing.T) {
	const replace = ` R<C-u>top<Enter>top\nnew<Enter><Enter>`
	tests := []struct{ name, keys, want string }{
		{"changed along with others", ":e a<Enter>/here<Enter>:e b<Enter>" + replace + ":b1<Enter>", "top\nnew\nx\n|here"},
		{"and changed back", ":e a<Enter>/here<Enter>:e b<Enter>" + replace + " u:b1<Enter>", "top\nx\n|here"},
		{"what was selected in it", ":e a<Enter>/here<Enter>v<Esc>gg:e b<Enter>" + replace + ":b1<Enter>gvd", "top\nnew\nx\n|ere"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := workspace(t)
			write(t, "a", "top\nx\nhere\n")
			write(t, "b", "top\n")
			typeSlowly(e, tt.keys)
			if got := marked(e); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}
