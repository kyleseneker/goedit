package editor

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/kyleseneker/goedit/internal/buffer"
	"github.com/kyleseneker/goedit/internal/text"
)

func itoa(n int) string { return strconv.Itoa(n) }

func plural(n int, thing string) string {
	if n == 1 {
		return "1 " + thing
	}
	return itoa(n) + " " + thing + "s"
}

// askCommand opens the ":" prompt.
func (e *Editor) askCommand(c command) {
	e.unrepeatable = true
	p := &prompt{label: ":", submit: e.execute}
	if e.selecting() {
		p.text = "'<,'>"
	} else if c.count > 0 {
		p.text = ".,.+" + itoa(c.count-1)
	}
	p.cursor = len(p.text)
	e.prompt = p
}

// exCommand is a parsed ":" command.
type exCommand struct {
	from, to int  // lines, from 0
	ranged   bool // the lines were given explicitly
	bang     bool
	arg      string
}

// exCommands maps every name a command answers to.
var exCommands map[string]func(e *Editor, v *View, x exCommand)

func init() {
	add := func(f func(*Editor, *View, exCommand), names ...string) {
		for _, n := range names {
			exCommands[n] = f
		}
	}
	exCommands = map[string]func(*Editor, *View, exCommand){}
	add(func(e *Editor, v *View, x exCommand) { e.save(v, x, nil) }, "w", "write")
	add(func(e *Editor, v *View, x exCommand) {
		e.save(v, x, func() { e.tryQuit(x.bang) })
	}, "wq")
	add(func(e *Editor, v *View, x exCommand) {
		if x.arg == "" && !v.Modified() {
			e.tryQuit(x.bang)
			return
		}
		e.save(v, x, func() { e.tryQuit(x.bang) })
	}, "x", "xit")
	add(func(e *Editor, _ *View, x exCommand) { e.tryQuit(x.bang) }, "q", "quit", "qa", "qall")
	add(func(e *Editor, _ *View, x exCommand) { e.saveAll(x.bang) }, "wa", "wall")
	add(func(e *Editor, _ *View, x exCommand) {
		if e.saveAll(x.bang) {
			e.quit = true
		}
	}, "wqa", "wqall", "xa", "xall")

	add(edit, "e", "edit")
	add(func(e *Editor, _ *View, _ exCommand) {
		e.show(newView(buffer.New(""), e.Settings))
	}, "enew")
	add(func(e *Editor, _ *View, _ exCommand) { e.cycle(1) }, "bn", "bnext")
	add(func(e *Editor, _ *View, _ exCommand) { e.cycle(-1) }, "bp", "bprevious")
	add(switchTo, "b", "buffer")
	add(closeFile, "bd", "bdelete")
	add(listFiles, "ls", "files", "buffers")

	add(func(e *Editor, v *View, x exCommand) { e.linesOp("d", v, x) }, "d", "delete")
	add(func(e *Editor, v *View, x exCommand) { e.linesOp("y", v, x) }, "y", "yank")
	add(func(e *Editor, v *View, x exCommand) { e.linesOp(">", v, x) }, ">")
	add(func(e *Editor, v *View, x exCommand) { e.linesOp("<", v, x) }, "<")
	add(func(e *Editor, v *View, _ exCommand) { undo(e, v, command{}) }, "u", "undo")
	add(func(e *Editor, v *View, _ exCommand) { redo(e, v, command{}) }, "red", "redo")
	add(substitute, "s", "substitute")
	add(set, "se", "set")
	add(func(e *Editor, _ *View, _ exCommand) { e.search.hidden = true }, "noh", "nohlsearch")
}

// execute runs a line typed at the ":" prompt.
func (e *Editor) execute(line string) {
	v := e.View()
	rest := strings.TrimLeft(line, " :")
	x, rest, err := parseRange(v, rest)
	if err != nil {
		e.fail(err.Error())
		return
	}
	n := 0
	for n < len(rest) && (rest[n] >= 'a' && rest[n] <= 'z') {
		n++
	}
	if n == 0 && rest != "" {
		n = 1 // names that aren't words, such as ">"
	}
	name, rest := rest[:n], rest[n:]
	// "s" runs straight into its argument: ":s/a/b/".
	if len(name) == 0 {
		if x.ranged {
			v.addJump()
			v.moveTo(v.firstNonBlank(x.to))
		}
		return
	}
	if name != "s" && name != "substitute" {
		rest, x.bang = strings.CutPrefix(rest, "!")
	}
	x.arg = strings.TrimSpace(rest)
	f, ok := exCommands[name]
	if !ok {
		e.fail("Unknown command: " + line)
		return
	}
	f(e, v, x)
}

// parseRange reads the lines a command applies to: "%", or one or two
// addresses such as "3", ".", "$", "'a" or ".+2".
func parseRange(v *View, s string) (exCommand, string, error) {
	x := exCommand{from: v.Cursor.Line, to: v.Cursor.Line}
	if rest, ok := strings.CutPrefix(s, "%"); ok {
		x.from, x.to, x.ranged = 0, v.Len()-1, true
		return x, strings.TrimLeft(rest, " "), nil
	}
	line, rest, found, err := parseAddress(v, s)
	if err != nil {
		return x, s, err
	}
	if found {
		x.from, x.to, x.ranged = line, line, true
	}
	if after, ok := strings.CutPrefix(rest, ","); ok {
		x.ranged = true
		if line, rest, found, err = parseAddress(v, after); err != nil {
			return x, s, err
		}
		if x.to = v.Cursor.Line; found {
			x.to = line
		}
	}
	if x.from > x.to {
		x.from, x.to = x.to, x.from
	}
	x.from = max(0, min(x.from, v.Len()-1))
	x.to = max(0, min(x.to, v.Len()-1))
	return x, strings.TrimLeft(rest, " "), nil
}

func parseAddress(v *View, s string) (line int, rest string, found bool, err error) {
	line = v.Cursor.Line
	digits := func() int {
		i := 0
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
		}
		n, err := strconv.Atoi(s[:i])
		if err != nil && i > 0 {
			n = maxCount
		}
		s = s[i:]
		return n
	}
	switch {
	case s == "":
		return line, s, false, nil
	case s[0] == '.':
		s, found = s[1:], true
	case s[0] == '$':
		line, s, found = v.Len()-1, s[1:], true
	case s[0] >= '0' && s[0] <= '9':
		line, found = digits()-1, true
	case s[0] == '\'' && len(s) > 1:
		end := text.Next(s, 1)
		p, ok := v.marks[s[1:end]]
		if !ok {
			return 0, s, false, errors.New("Mark not set: " + s[1:end])
		}
		line, s, found = p.Line, s[end:], true
	}
	for len(s) > 0 && (s[0] == '+' || s[0] == '-') {
		sign := 1
		if s[0] == '-' {
			sign = -1
		}
		s = s[1:]
		n := 1
		if len(s) > 0 && s[0] >= '0' && s[0] <= '9' {
			n = digits()
		}
		line, found = line+sign*n, true
	}
	return line, s, found, nil
}

func (e *Editor) linesOp(op string, v *View, x exCommand) {
	e.apply(v, span{buffer.Pos{Line: x.from}, buffer.Pos{Line: x.to}, true}, command{op: op, reg: x.arg}, v.Cursor)
}

func displayName(v *View) string {
	if v.Path == "" {
		return "[No Name]"
	}
	return v.Path
}

// describe summarises a file, for Ctrl-G and after opening it.
func (v *View) describe() string {
	s := fmt.Sprintf("%q %s", displayName(v), plural(v.Len(), "line"))
	if v.IsNew() {
		s = fmt.Sprintf("%q new file", displayName(v))
	}
	if f := v.Format(); f != "" {
		s += " [" + f + "]"
	}
	return s
}

// save writes a file, asking for a name if it has none. then runs if that
// succeeds; it may be nil.
func (e *Editor) save(v *View, x exCommand, then func()) {
	if x.ranged {
		e.fail("Writing part of a file isn't supported")
		return
	}
	if x.arg == "" && v.Path == "" {
		e.prompt = &prompt{
			label: "Save as: ",
			submit: func(name string) {
				if name == "" {
					e.fail("Not saved")
					return
				}
				x.arg = name
				e.save(v, x, then)
			},
			cancel: func() { e.fail("Not saved") },
		}
		return
	}
	path, err := v.Path, error(nil)
	if x.arg != "" {
		path = expandHome(x.arg)
		err = v.SaveAs(path, x.bang)
	} else {
		err = v.Save(x.bang)
	}
	if err != nil {
		e.saveFailed(path, err)
		return
	}
	e.info(fmt.Sprintf("%q saved, %s", path, plural(v.Len(), "line")))
	if then != nil {
		then()
	}
}

func (e *Editor) saveFailed(path string, err error) {
	hint := ""
	if errors.Is(err, buffer.ErrChanged) || errors.Is(err, buffer.ErrExists) {
		hint = " (add ! to overwrite)"
	}
	e.fail(fmt.Sprintf("Can't save %s: %v%s", path, err, hint))
}

// saveAll saves every modified file, stopping at the first that fails.
func (e *Editor) saveAll(force bool) bool {
	n := 0
	for i, v := range e.views {
		if !v.Modified() {
			continue
		}
		if err := v.Save(force); err != nil {
			e.cur = i // show the one that needs attention
			e.saveFailed(displayName(v), err)
			return false
		}
		n++
	}
	e.info(plural(n, "file") + " saved")
	return true
}

func (e *Editor) tryQuit(force bool) {
	if !force {
		for i, v := range e.views {
			if v.Modified() {
				e.cur = i
				e.fail("Unsaved changes in " + displayName(v) + " (:w saves, :q! discards)")
				return
			}
		}
	}
	e.quit = true
}

// Open loads a file and shows it, or switches to it if it is already open.
func (e *Editor) Open(path string) error {
	path = filepath.Clean(expandHome(path))
	for i, v := range e.views {
		if v.Path != "" && filepath.Clean(v.Path) == path {
			e.cur = i
			return nil
		}
	}
	b, err := buffer.Load(path)
	if err != nil {
		return err
	}
	v := newView(b, e.Settings)
	e.show(v)
	e.info(v.describe())
	if name := v.Recovered(); name != "" {
		e.info("Unsaved changes from a crash are in " + name)
	}
	return nil
}

// Show switches to an open file, counting from 0 in the order they were opened.
func (e *Editor) Show(n int) { e.cur = max(0, min(n, len(e.views)-1)) }

// Execute runs a ":" command, given without the colon.
func (e *Editor) Execute(command string) { e.execute(command) }

// show adds a file after the current one and switches to it. It takes the
// place of an empty buffer that was never used.
func (e *Editor) show(v *View) {
	if cur := e.View(); cur.Path == "" && !cur.Modified() && cur.Len() == 1 && cur.Line(0) == "" {
		e.views[e.cur] = v
		return
	}
	e.cur++
	e.views = slices.Insert(e.views, e.cur, v)
}

func edit(e *Editor, v *View, x exCommand) {
	if x.arg != "" {
		if err := e.Open(x.arg); err != nil {
			e.fail("Can't open " + x.arg + ": " + err.Error())
		}
		return
	}
	// With no name, read the current file again.
	if v.Path == "" {
		e.fail("No file name")
		return
	}
	if v.Modified() && !x.bang {
		e.fail("Unsaved changes (:e! discards them)")
		return
	}
	b, err := buffer.Load(v.Path)
	if err != nil {
		e.fail("Can't open " + v.Path + ": " + err.Error())
		return
	}
	v.Buffer = b
	v.moveTo(v.Cursor)
	e.info(v.describe())
}

func (e *Editor) cycle(by int) {
	e.cur = (e.cur + by + len(e.views)) % len(e.views)
	e.info(e.View().describe())
}

func switchTo(e *Editor, _ *View, x exCommand) {
	n, err := strconv.Atoi(x.arg)
	if err != nil {
		n = 0
		for i, v := range e.views {
			if x.arg != "" && strings.Contains(v.Path, x.arg) {
				if n > 0 {
					e.fail("More than one file matches " + x.arg)
					return
				}
				n = i + 1
			}
		}
	}
	if n < 1 || n > len(e.views) {
		e.fail("No such file: " + x.arg)
		return
	}
	e.cur = n - 1
	e.info(e.View().describe())
}

func closeFile(e *Editor, v *View, x exCommand) {
	if v.Modified() && !x.bang {
		e.fail("Unsaved changes (:bd! discards them)")
		return
	}
	e.views = slices.Delete(e.views, e.cur, e.cur+1)
	if len(e.views) == 0 {
		e.views = []*View{newView(buffer.New(""), e.Settings)}
	}
	e.cur = min(e.cur, len(e.views)-1)
}

func listFiles(e *Editor, _ *View, _ exCommand) {
	var names []string
	for i, v := range e.views {
		s := itoa(i+1) + ":" + displayName(v)
		if v.Modified() {
			s += "+"
		}
		if i == e.cur {
			s = "[" + s + "]"
		}
		names = append(names, s)
	}
	e.info(strings.Join(names, "  "))
}

func substitute(e *Editor, v *View, x exCommand) {
	if x.arg == "" {
		e.fail("Usage: :s/old/new/g")
		return
	}
	parts := splitUnescaped(x.arg[1:], x.arg[0])
	parts = append(parts, "", "") // the last parts are optional
	pattern, repl, flags := parts[0], parts[1], parts[2]
	re := e.search.re
	if pattern != "" {
		if strings.Contains(flags, "i") {
			pattern = "(?i)" + pattern
		}
		var err error
		if re, err = compile(pattern); err != nil {
			e.fail("Invalid pattern: " + pattern)
			return
		}
	}
	if re == nil {
		e.fail("Nothing to search for yet")
		return
	}
	count, lines, last := 0, 0, 0
	v.Begin(v.Cursor)
	defer v.Commit()
	// Work upwards, so that line breaks in the replacement don't move the
	// lines still to be done.
	for n := x.to; n >= x.from; n-- {
		line := v.Line(n)
		found := re.FindAllStringSubmatchIndex(line, -1)
		if len(found) == 0 {
			continue
		}
		if !strings.Contains(flags, "g") {
			found = found[:1]
		}
		var sb strings.Builder
		at := 0
		for _, m := range found {
			sb.WriteString(line[at:m[0]])
			sb.WriteString(expand(repl, line, m))
			at = m[1]
		}
		sb.WriteString(line[at:])
		end := v.Replace(buffer.Pos{Line: n}, v.lineEnd(n), sb.String())
		if lines == 0 {
			last = end.Line
		} else {
			last += end.Line - n
		}
		count += len(found)
		lines++
	}
	if count == 0 {
		e.fail("Not found: " + strings.TrimPrefix(re.String(), "(?i)"))
		return
	}
	e.search.re, e.search.hidden = re, false
	v.moveTo(v.firstNonBlank(min(last, v.Len()-1)))
	e.info(plural(count, "replacement") + " on " + plural(lines, "line"))
}

// splitUnescaped splits s at each sep that has no backslash before it.
func splitUnescaped(s string, sep byte) []string {
	var parts []string
	var cur strings.Builder
	for i := 0; i < len(s); i++ {
		switch {
		case s[i] == '\\' && i+1 < len(s):
			if s[i+1] != sep {
				cur.WriteByte('\\')
			}
			i++
			cur.WriteByte(s[i])
		case s[i] == sep:
			parts = append(parts, cur.String())
			cur.Reset()
		default:
			cur.WriteByte(s[i])
		}
	}
	return append(parts, cur.String())
}

// expand fills in a replacement: "&" and "\0" are the whole match, "\1" and up
// are groups, "\n" is a line break and "\t" a tab.
func expand(repl, line string, m []int) string {
	group := func(n int) string {
		if 2*n+1 >= len(m) || m[2*n] < 0 {
			return ""
		}
		return line[m[2*n]:m[2*n+1]]
	}
	var sb strings.Builder
	for i := 0; i < len(repl); i++ {
		c := repl[i]
		if c == '&' {
			sb.WriteString(group(0))
			continue
		}
		if c != '\\' || i+1 == len(repl) {
			sb.WriteByte(c)
			continue
		}
		i++
		switch c = repl[i]; {
		case c >= '0' && c <= '9':
			sb.WriteString(group(int(c - '0')))
		case c == 'n':
			sb.WriteByte('\n')
		case c == 't':
			sb.WriteByte('\t')
		default:
			sb.WriteByte(c)
		}
	}
	return sb.String()
}
