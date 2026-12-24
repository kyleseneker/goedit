// Package text answers questions about a single line of text: where one
// character ends and the next begins, and which screen columns each occupies.
//
// "Character" here means a grapheme cluster, i.e. what a reader would call one
// character, which may be several runes ("é" typed as e + accent, or an emoji
// family). Positions are byte offsets that always fall on cluster boundaries.
package text

import (
	"fmt"
	"iter"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/clipperhouse/displaywidth"
)

// Next returns the offset just past the character starting at i.
func Next(s string, i int) int {
	if i >= len(s) {
		return len(s)
	}
	if s[i] < utf8.RuneSelf && (i+1 == len(s) || s[i+1] < utf8.RuneSelf) {
		return i + 1
	}
	// Treat a byte that isn't valid UTF-8 as a character of its own, so it can
	// be seen, stepped over, and deleted individually.
	if r, n := utf8.DecodeRuneInString(s[i:]); r == utf8.RuneError && n <= 1 {
		return i + 1
	}
	g := displaywidth.StringGraphemes(s[i:])
	g.Next()
	// The segmenter can attach a stray byte to a valid character before it.
	cluster := g.Value()
	for j, r := range cluster {
		if r == utf8.RuneError {
			if _, n := utf8.DecodeRuneInString(cluster[j:]); n <= 1 {
				return i + j
			}
		}
	}
	return i + max(1, len(cluster)) // always move on, whatever the segmenter says
}

// Prev returns the offset of the character that ends at or spans i.
func Prev(s string, i int) int {
	if i <= 0 {
		return 0
	}
	i = min(i, len(s))
	if s[i-1] < utf8.RuneSelf && (i == 1 || s[i-2] < utf8.RuneSelf) {
		return i - 1
	}
	// Clusters can only be found reliably by scanning forwards.
	p := 0
	for {
		n := Next(s, p)
		if n >= i {
			return p
		}
		p = n
	}
}

// Snap returns the start of the character containing offset i, or len(s) if i
// is at or past the end.
func Snap(s string, i int) int {
	if i <= 0 {
		return 0
	}
	if i >= len(s) {
		return len(s)
	}
	return Prev(s, i+1)
}

// Last returns the offset of the last character in s, or 0 if s is empty.
func Last(s string) int { return Prev(s, len(s)) }

// Cell is one character laid out on screen.
type Cell struct {
	Start, End int    // byte range in the line
	Col, Width int    // display columns
	Show       string // what to draw; empty for a tab, which draws as blanks
	Escaped    bool   // Show is a stand-in such as "^A", not the text itself
}

// Cells lays out a line from left to right.
//
// Anything that could disturb the terminal or hide from the reader (control
// characters, invalid bytes, zero-width and text-direction characters) comes
// back as a visible stand-in, so a file's contents can never act as terminal
// commands.
func Cells(s string, tab int) iter.Seq[Cell] {
	return func(yield func(Cell) bool) {
		col := 0
		for i := 0; i < len(s); {
			c := cell(s, i, col, tab)
			if !yield(c) {
				return
			}
			i, col = c.End, c.Col+c.Width
		}
	}
}

func cell(s string, i, col, tab int) Cell {
	end := Next(s, i)
	c := Cell{Start: i, End: end, Col: col, Width: 1}
	b := s[i]
	switch {
	case b == '\t':
		c.Width = tab - col%tab
	case b < ' ' || b == 0x7f:
		c.Show, c.Escaped = "^"+string(rune(b^0x40)), true
		c.Width = 2
	case b < utf8.RuneSelf && end == i+1:
		c.Show = s[i:end]
	default:
		c.Show = s[i:end]
		if r, n := utf8.DecodeRuneInString(c.Show); r == utf8.RuneError && n <= 1 {
			c.Show, c.Escaped = fmt.Sprintf("<%02x>", b), true
			c.Width = len(c.Show)
			return c
		}
		if c.Width = displaywidth.String(c.Show); c.Width <= 0 {
			var sb strings.Builder
			for _, r := range c.Show {
				fmt.Fprintf(&sb, "<%04x>", r)
			}
			c.Show, c.Escaped = sb.String(), true
			c.Width = len(c.Show)
		}
	}
	return c
}

// Column returns the display column of byte offset i.
func Column(s string, i, tab int) int {
	col := 0
	for c := range Cells(s, tab) {
		if c.Start >= i {
			return c.Col
		}
		col = c.Col + c.Width
	}
	return col
}

// AtColumn returns the offset of the character covering display column col, or
// len(s) if the line is shorter than that.
func AtColumn(s string, col, tab int) int {
	for c := range Cells(s, tab) {
		if col < c.Col+c.Width {
			return c.Start
		}
	}
	return len(s)
}

// Indent returns the leading spaces and tabs of s.
func Indent(s string) string {
	return s[:len(s)-len(strings.TrimLeft(s, " \t"))]
}

// Blank reports whether s has nothing but whitespace.
func Blank(s string) bool { return strings.TrimSpace(s) == "" }

// Class groups characters for word motions.
type Class int

const (
	Space Class = iota
	Punct
	Word
)

// ClassOf returns the class of the character at offset i. With big set, every
// non-space character counts as part of a word (the motions W, B and E).
func ClassOf(s string, i int, big bool) Class {
	if i >= len(s) {
		return Space
	}
	r, _ := utf8.DecodeRuneInString(s[i:])
	switch {
	case unicode.IsSpace(r):
		return Space
	case big, r == '_', unicode.IsLetter(r), unicode.IsDigit(r), unicode.IsMark(r):
		return Word
	default:
		return Punct
	}
}
