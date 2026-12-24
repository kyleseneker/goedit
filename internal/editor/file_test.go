package editor

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/kyleseneker/goedit/internal/buffer"
	"github.com/kyleseneker/goedit/internal/syntax"
)

func TestDetectIndent(t *testing.T) {
	tests := []struct {
		name, text string
		expand     bool
		shift      int
	}{
		{"nothing to go by", "a\nb", false, 4},
		{"tabs", "a\n\tb\n\tc", false, 4},
		{"two spaces", "a\n  b\n    c", true, 2},
		{"four spaces", "a\n    b\n        c", true, 4},
		{"mostly tabs", "\ta\n\tb\n  c", false, 4},
		{"mostly spaces", "\ta\n  b\n  c", true, 2},
		{"comment alignment", "/*\n * a\n */", false, 4},
		{"blank lines", "  \n   \na", false, 4},
		{"far too deep", "a\n            b", true, 4},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := New(DefaultSettings(), nil).newFile(buffer.FromString(tt.text))
			if v.ExpandTab != tt.expand || v.ShiftWidth != tt.shift {
				t.Errorf("got ExpandTab %v, ShiftWidth %d", v.ExpandTab, v.ShiftWidth)
			}
		})
	}
}

func TestLanguage(t *testing.T) {
	const script = "i#!/bin/sh<Enter>if<Esc>"
	tests := []struct{ name, keys, want string }{
		{"known from its name", ":e new.go<Enter>", "ft=go"},
		{"not known", ":e a<Enter>", "ft=text"},
		{"named when saved", ":w new.py<Enter>", "ft=python"},
		{"first line written later", ":e new<Enter>" + script + ":w<Enter>", "ft=shell"},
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
