package editor

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"

	"github.com/kyleseneker/goedit/internal/buffer"
	"github.com/kyleseneker/goedit/internal/shell"
)

const cantRun = "Can't run anything from here"

// bang is ":!", which runs a command. With lines, it gives them to the command
// and puts what comes out in their place.
func bang(e *Editor, v *View, x exCommand) {
	line := x.arg
	if x.bang { // ":!!" is the last one again, with anything after it added
		if e.lastBang == "" {
			e.fail("Nothing to repeat yet")
			return
		}
		line = strings.TrimSpace(e.lastBang + " " + line)
	}
	if line == "" {
		e.fail("Usage: :!command")
		return
	}
	e.lastBang = line
	if !x.ranged {
		e.visit(v, line, nil)
		return
	}
	s := v.contents(span{buffer.Pos{Line: x.from}, buffer.Pos{Line: x.to}, true}).Text
	out, ok := e.filter(v, line, s+"\n")
	if !ok {
		return
	}
	v.Begin(v.Cursor)
	defer v.Commit()
	n := x.to - x.from + 1
	if out == "" {
		v.DeleteLines(x.from, x.to)
		v.moveTo(v.firstNonBlank(min(x.from, v.Len()-1)))
		e.info(plural(n, "line") + " gone, as nothing came out")
		return
	}
	out = strings.TrimSuffix(out, "\n")
	// Only what is different, so that marks and the like stay where they were.
	for _, t := range slices.Backward(v.split(swap{buffer.Pos{Line: x.from}, v.lineEnd(x.to), out})) {
		v.Replace(t.from, t.to, t.text)
	}
	v.moveTo(v.firstNonBlank(x.from))
	if now := strings.Count(out, "\n") + 1; now == n {
		e.info(plural(n, "line") + " filtered")
	} else {
		e.info(plural(n, "line") + " became " + itoa(now))
	}
}

// filter gives a command some text and returns what it makes of that.
func (e *Editor) filter(v *View, line, input string) (out string, ok bool) {
	run, ok := e.fillIn(v.Path, line)
	if !ok {
		return "", false
	}
	if e.Filter == nil {
		e.fail(cantRun)
		return "", false
	}
	out, err := e.Filter(run, input)
	switch {
	case errors.Is(err, context.Canceled):
		e.fail("Stopped, and nothing was changed")
	case err != nil:
		first, _, _ := strings.Cut(normalizeBreaks(err.Error()), "\n")
		e.fail(first)
	}
	return normalizeBreaks(out), err == nil
}

// visit gives a command the terminal until the user has seen what it does. If
// there is an input, it gets that instead of what is typed.
func (e *Editor) visit(v *View, line string, input *string) {
	run, ok := e.fillIn(v.Path, line)
	if !ok {
		return
	}
	if e.Visit == nil {
		e.fail(cantRun)
		return
	}
	note := ""
	if input == nil && v.Modified() {
		note = v.Name() + " has changes that aren't saved"
	}
	if err := e.Visit(run, input, note); err != nil {
		first, _, _ := strings.Cut(line, " ")
		e.fail(first + ": " + err.Error())
	}
	e.Refresh()
}

// sendLines is ":w !command", which gives lines to a command to read, or all of
// them. What is in the file stays as it is.
func (e *Editor) sendLines(v *View, x exCommand, line string) {
	if line == "" {
		e.fail("Usage: :w !command")
		return
	}
	if !x.ranged {
		x.from, x.to = 0, v.Len()-1
	}
	s := v.contents(span{buffer.Pos{Line: x.from}, buffer.Pos{Line: x.to}, true}).Text + "\n"
	e.visit(v, line, &s)
}

// askFilter is "!", which asks for a command to send lines through.
func askFilter(e *Editor, v *View, s span, _ command) {
	if s.from.Line != v.Cursor.Line {
		v.moveTo(v.firstNonBlank(s.from.Line))
	}
	text := ".!"
	if more := s.to.Line - s.from.Line; more > 0 {
		text = ".,.+" + itoa(more) + "!"
	}
	e.prompt = &prompt{label: ":", text: text, cursor: len(text), submit: e.execute}
}

// fillIn puts the name of the file being edited in place of "%", unless that is
// part of a word, as in "date +%Y". Letters after a colon pick a part of it, as
// in "%:h" for its folder. "\%" is an ordinary "%".
func (e *Editor) fillIn(file, line string) (string, bool) {
	var sb strings.Builder
	in := func(i int) bool { // whether there is something that a "%" would be part of
		if i < 0 || i >= len(line) {
			return false
		}
		c := line[i]
		return c == '%' || c >= '0' && c <= '9' || c|0x20 >= 'a' && c|0x20 <= 'z'
	}
	for i := 0; i < len(line); i++ {
		switch {
		case line[i] == '\\' && i+1 < len(line) && line[i+1] == '%':
			i++
			sb.WriteByte('%')
		case line[i] != '%' || in(i-1) || in(i+1):
			sb.WriteByte(line[i])
		case file == "":
			e.fail(`This file has no name to put in place of % (\% is an ordinary one)`)
			return "", false
		default:
			name, start := file, i
			for i+2 < len(line) && line[i+1] == ':' && strings.IndexByte("phtre", line[i+2]) >= 0 && !in(i+3) {
				name = partOf(name, line[i+2])
				i += 2
			}
			quoted, ok := shell.Quote(name, line[:start])
			if !ok {
				e.fail("Can't tell what the shell would make of this file's name there")
				return "", false
			}
			sb.WriteString(quoted)
		}
	}
	return sb.String(), true
}

// partOf returns a part of a path by the letter that Vim has for it.
func partOf(path string, letter byte) string {
	switch letter {
	case 'p':
		full, _ := filepath.Abs(path)
		return filepath.ToSlash(full)
	case 'h':
		return filepath.ToSlash(filepath.Dir(path))
	case 't':
		return filepath.Base(path)
	case 'r':
		return strings.TrimSuffix(path, filepath.Ext(path))
	}
	return strings.TrimPrefix(filepath.Ext(path), ".")
}
