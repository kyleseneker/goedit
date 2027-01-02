package editor

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/kyleseneker/goedit/internal/text"
)

// character makes a command that says what the character under the cursor is made of.
func character(say func(s string) string) action {
	do := func(e *Editor, v *View, _ command) {
		s := v.line()[v.Cursor.Col:]
		if s = s[:text.Next(s, 0)]; s == "" {
			e.fail("There's no character here")
			return
		}
		msg := say(s)
		if r, size := utf8.DecodeRuneInString(s); unicode.IsPrint(r) && (r != utf8.RuneError || size > 1) {
			msg = s + ": " + msg
		}
		e.info(msg)
	}
	return action{do, do}
}

// inUnicode is for "ga". An accent and the like has a number of its own.
func inUnicode(s string) string {
	var all []string
	for len(s) > 0 {
		r, size := utf8.DecodeRuneInString(s)
		if r == utf8.RuneError && size == 1 {
			return fmt.Sprintf("%#x isn't a character", s[0])
		}
		all = append(all, fmt.Sprintf("%U (%d)", r, r))
		s = s[size:]
	}
	return strings.Join(all, " ")
}

// inBytes is for "g8".
func inBytes(s string) string { return fmt.Sprintf("% x", s) }

// tally is how much there is of something.
type tally struct{ lines, words, chars, bytes int }

// tallyOf counts what is in some lines, with a line break after each.
func tallyOf(lines []string, lineBreak int) tally {
	t := tally{lines: len(lines)}
	for _, line := range lines {
		t.words += len(strings.Fields(line))
		t.chars += utf8.RuneCountInString(line) + 1
		t.bytes += len(line) + lineBreak
	}
	return t
}

// countWords is "g Ctrl-G", which says where the cursor is in the file by every
// measure there is, or how much is selected.
func countWords(e *Editor, v *View, _ command) {
	lineBreak := v.LineBreak()
	all := tallyOf(v.Lines(), lineBreak)
	if strings.Contains(v.Format(), "noeol") {
		all.chars, all.bytes = all.chars-1, all.bytes-lineBreak
	}
	if e.selecting() {
		var r Register
		if e.mode == VisualBlock {
			r = e.selectedBlock().contents(v)
		} else {
			r = v.contents(e.selected())
		}
		t := tallyOf(strings.Split(r.Text, "\n"), lineBreak)
		none := 1 // the line breaks that aren't selected, such as the last one
		if r.Lines {
			none = 0
		} else if r.Block {
			none = t.lines
		}
		t.chars, t.bytes = t.chars-none, t.bytes-none*lineBreak
		e.info(fmt.Sprintf("Selected: %d/%d lines, %d/%d words, %d/%d characters, %d/%d bytes",
			t.lines, all.lines, t.words, all.words, t.chars, all.chars, t.bytes, all.bytes))
		return
	}
	line, p := v.line(), v.Cursor
	t := tallyOf(v.Lines()[:p.Line], lineBreak)
	before, width := line[:p.Col], text.Column(line, len(line), v.TabWidth)
	e.info(fmt.Sprintf("Line %d/%d, column %d/%d, word %d/%d, character %d/%d, byte %d/%d",
		p.Line+1, all.lines, min(v.CursorColumn()+1, width), width,
		t.words+len(strings.Fields(line[:text.Next(line, p.Col)])), all.words,
		t.chars+utf8.RuneCountInString(before)+1, all.chars, t.bytes+len(before)+1, all.bytes))
}
