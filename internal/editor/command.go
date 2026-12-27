package editor

import (
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/kyleseneker/goedit/internal/buffer"
	"github.com/kyleseneker/goedit/internal/lsp"
	"github.com/kyleseneker/goedit/internal/syntax"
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
	top      bool // as line 0, which is above the first
	bang     bool
	arg      string

	move bool   // the file is to have the name in arg from now on
	note string // to add to the message after saving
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
	add(func(e *Editor, v *View, x exCommand) {
		if line, run := strings.CutPrefix(x.arg, "!"); run && !x.bang {
			e.sendLines(v, x, strings.TrimSpace(line))
			return
		}
		e.save(v, x, nil)
	}, "w", "write")
	add(func(e *Editor, v *View, x exCommand) {
		e.save(v, x, func() { e.leave(x.bang) })
	}, "wq")
	add(func(e *Editor, v *View, x exCommand) {
		if x.arg == "" && !v.Modified() {
			e.leave(x.bang)
			return
		}
		e.save(v, x, func() { e.leave(x.bang) })
	}, "x", "xit")
	add(func(e *Editor, v *View, x exCommand) {
		if v.Modified() || v.IsNew() && v.Path != "" || x.arg != "" {
			e.save(v, x, nil)
		}
	}, "up", "update")
	add(saveUnder, "sav", "saveas")
	add(func(e *Editor, _ *View, x exCommand) { e.leave(x.bang) }, "q", "quit")
	add(func(e *Editor, _ *View, x exCommand) { e.tryQuit(x.bang) }, "qa", "qall", "quita", "quitall")
	add(func(e *Editor, _ *View, _ exCommand) {
		e.tryQuit(true)
		e.gaveUp = e.quit
	}, "cq", "cquit")
	add(func(e *Editor, _ *View, x exCommand) { e.saveAll(x.bang) }, "wa", "wall")
	add(func(e *Editor, _ *View, x exCommand) {
		if e.saveAll(x.bang) {
			e.quit = true
		}
	}, "wqa", "wqall", "xa", "xall")

	add(edit, "e", "edit")
	add(readIn, "r", "read")
	add(bang, "!")
	add(func(e *Editor, _ *View, x exCommand) { e.build(x.arg) }, "mak", "make")
	add(func(e *Editor, _ *View, x exCommand) { e.test(x.arg) }, "test")
	add(compareWith, "diff")
	add(func(_ *Editor, v *View, _ exCommand) { v.compare(nil) }, "diffo", "diffoff")
	add(restore, "rec", "recover")
	add(func(e *Editor, _ *View, _ exCommand) { e.add(buffer.New("")) }, "enew")
	add(splitCommand(false), "sp", "split")
	add(splitCommand(true), "vs", "vsplit")
	add(newCommand(false), "new")
	add(newCommand(true), "vne", "vnew")
	add(closeCommand, "clo", "close")
	add(onlyCommand, "on", "only")
	add(func(e *Editor, _ *View, _ exCommand) { e.cycle(1) }, "bn", "bnext")
	add(func(e *Editor, _ *View, _ exCommand) { e.cycle(-1) }, "bp", "bprevious")
	add(switchTo, "b", "buffer")
	add(func(e *Editor, v *View, _ exCommand) { nextResult(1)(e, v, command{}) }, "cn", "cnext")
	add(func(e *Editor, v *View, _ exCommand) { nextResult(-1)(e, v, command{}) }, "cp", "cprevious")
	add(deleteFile, "bd", "bdelete")
	add(listFiles, "ls", "files", "buffers")
	add(describe, "f", "file")

	add(func(e *Editor, v *View, x exCommand) { e.linesOp("d", v, x) }, "d", "delete")
	add(func(e *Editor, v *View, x exCommand) { e.linesOp("y", v, x) }, "y", "yank")
	add(putLines, "pu", "put")
	add(joinCommand, "j", "join")
	add(func(e *Editor, v *View, x exCommand) { e.linesOp(">", v, x) }, ">")
	add(func(e *Editor, v *View, x exCommand) { e.linesOp("<", v, x) }, "<")
	add(func(e *Editor, v *View, _ exCommand) { undo(e, v, command{}) }, "u", "undo")
	add(func(e *Editor, v *View, _ exCommand) { redo(e, v, command{}) }, "red", "redo")
	add(substitute, "s", "substitute")
	add(moveLines, "m", "move")
	add(copyLines, "t", "co", "copy")
	add(sortLines, "sor", "sort")
	add(global(false), "g", "global")
	add(global(true), "v", "vglobal")
	add(normal, "norm", "normal")
	add(set, "se", "set")
	add(listMarks, "marks")
	add(deleteMarks, "delm", "delmarks")
	add(listRegisters, "reg", "registers", "di", "display")
	for name := range mapCommands {
		add(mapCommand(name), name)
	}
	add(serverCommand, "lsp")
	add(func(e *Editor, _ *View, x exCommand) { e.findHelp(x.arg) }, "h", "help")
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
	if why := misread(name, x.arg); why != "" {
		e.fail(why)
		return
	}
	e.asOne(func() { f(e, v, x) })
}

// Commands that write to the file they are given, and those for which "|" is a
// key, a part of a shell command, or what a pattern begins with.
var (
	savers   = strings.Fields("w write wq x xit up update sav saveas")
	takesBar = strings.Fields("s substitute g global v vglobal sor sort norm normal ! mak make test h help")
)

// misread returns what to say about an argument that means more in Vim than it
// does here, or "". Otherwise ":w|q" would save to a file called "|q", and the one
// being edited would only seem to be saved.
func misread(name, arg string) string {
	saves := slices.Contains(savers, name) && !strings.HasPrefix(arg, "!") // or else a command gets the text
	_, maps := mapCommands[name]
	switch {
	case saves && strings.HasPrefix(arg, ">"):
		return "Can't add to the end of a file that way (:w !cat >>name does)"
	case saves && strings.Contains(arg, "|"), strings.HasPrefix(arg, "|") && !maps && !slices.Contains(takesBar, name):
		return "| doesn't join commands here, so nothing was done"
	}
	return ""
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
	x.top = x.to < 0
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

// save writes a file, asking for a name if it has none. then runs if that
// succeeds; it may be nil.
func (e *Editor) save(v *View, x exCommand, then func()) {
	if x.ranged {
		if e.savePart(v.File, x) && then != nil {
			then()
		}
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
	f := v.File
	if !e.finishSaving(f) {
		return
	}
	s := f.doc.server
	if !e.FormatOnSave || !s.ready() || !s.Can(formatting) {
		if e.write(f, x) {
			e.afterSaving(f, then)
		}
		return
	}
	f.waiting = &x
	e.format(f, savingPatience, func(edits []lsp.TextEdit, err error) {
		if f.waiting != &x {
			return // it couldn't wait
		}
		f.waiting = nil
		if err == nil {
			err = e.applyEdits(s, f, edits)
		}
		if err != nil { // which is no reason not to save
			x.note = ", not formatted: " + oneLine(err.Error())
		}
		// By now it may no longer be the time to close anything.
		if idle := e.View() == v && e.idle(); e.write(f, x) && idle {
			e.afterSaving(f, then)
		}
	})
}

// saveUnder is ":saveas", which saves a file under another name and goes on with
// that one.
func saveUnder(e *Editor, v *View, x exCommand) {
	if x.arg == "" || x.ranged {
		e.fail("Usage: :sav name")
		return
	}
	x.move = true
	e.save(v, x, nil)
}

// moveTo saves a file under a name that is its own from then on.
func (e *Editor) moveTo(f *File, path string, force bool) error {
	if o := e.opened(path); o != nil && o != f {
		return errors.New("it's open already (:bd closes it)")
	}
	f.doc.closed(f) // the server knows it by its old name
	f.problems = nil
	if err := f.MoveTo(path, force); err != nil {
		return err
	}
	f.git = tracked{times: f.git.times}
	if l := syntax.Detect(path, f.Line(0)); l != f.language {
		f.setLanguage(l)
		e.chooseIndent(f)
	}
	return nil
}

// savePart writes some of a file's lines to another one.
func (e *Editor) savePart(f *File, x exCommand) bool {
	path := filepath.ToSlash(expandHome(x.arg))
	if x.arg == "" || e.opened(path) == f {
		e.fail("Say which other file these lines go in, as in :2,5w name")
		return false
	}
	part := f.Part(x.from, x.to+1)
	if err := part.SaveAs(path, x.bang); err != nil {
		e.saveFailed(f, path, err)
		return false
	}
	e.info(fmt.Sprintf("%q saved, %s", path, plural(part.Len(), "line")))
	return true
}

// readIn is ":r", which puts what another file holds below a line, or what a
// command prints.
func readIn(e *Editor, v *View, x exCommand) {
	line, run := strings.CutPrefix(x.arg, "!")
	if line = strings.TrimSpace(line); line == "" {
		e.fail("Usage: :r name, or :r !command")
		return
	}
	var b *buffer.Buffer
	if x.bang || run {
		out, ok := e.filter(v, line, "")
		if !ok {
			return
		}
		if out == "" {
			e.info("Nothing came out")
			return
		}
		b = buffer.FromString(out)
	} else {
		var err error
		b, err = buffer.Load(expandHome(line))
		if err == nil && b.IsNew() {
			err = errors.New("there's no such file")
		}
		if err != nil {
			e.fail("Can't read " + line + ": " + err.Error())
			return
		}
	}
	at := x.to + 1
	if x.top {
		at = 0
	}
	v.Begin(v.Cursor)
	defer v.Commit()
	v.InsertLines(at, b.Slice(buffer.Pos{}, b.End()))
	v.moveTo(v.firstNonBlank(at))
	e.info(plural(b.Len(), "line") + " read from " + line)
}

// describe is ":f", which does the same as Ctrl-G.
func describe(e *Editor, v *View, x exCommand) {
	if x.arg != "" {
		e.fail("Use :sav to save this under another name")
		return
	}
	e.info(v.describe())
}

// finishSaving does a save that is still waiting, if there is one, without
// formatting. It has to come before anything that changes the text or lets go
// of it, as what is saved must be what was there when the user said so. It
// reports whether all is well.
func (e *Editor) finishSaving(f *File) bool {
	x := f.waiting
	if x == nil {
		return true
	}
	f.waiting = nil
	x.note = ", not formatted in time"
	return e.write(f, *x)
}

// write saves a file as it is, and reports whether that worked.
func (e *Editor) write(f *File, x exCommand) bool {
	path, err := f.Path, error(nil)
	if x.arg != "" {
		path = filepath.ToSlash(expandHome(x.arg))
	}
	switch {
	case x.move:
		err = e.moveTo(f, path, x.bang)
	case x.arg != "":
		err = f.SaveAs(path, x.bang)
	default:
		err = f.Save(x.bang)
	}
	if err != nil {
		e.saveFailed(f, path, err)
		return false
	}
	if f.detectLanguage() { // it may have a name now, or a first line
		e.chooseIndent(f)
	}
	if f.Path == path { // or else it is only a copy
		e.saved(f)
	}
	e.info(fmt.Sprintf("%q saved, %s", path, plural(f.Len(), "line")) + x.note)
	return true
}

func (e *Editor) saveFailed(f *File, path string, err error) {
	hint := ""
	switch {
	case errors.Is(err, buffer.ErrChanged):
		hint = " (:diff compares, :w! overwrites)"
		e.look([]*File{f}, true)
	case errors.Is(err, buffer.ErrElsewhere):
		hint = " (:w! saves there)"
	case errors.Is(err, buffer.ErrExists):
		hint = " (add ! to overwrite)"
	}
	e.fail(fmt.Sprintf("Can't save %s: %v%s", path, err, hint))
}

// saveAll saves every modified file, stopping at the first that fails.
func (e *Editor) saveAll(force bool) bool {
	n := 0
	for _, f := range e.files {
		if !e.finishSaving(f) {
			e.reveal(f)
			return false
		}
		if !f.Modified() {
			continue
		}
		if err := f.Save(force); err != nil {
			e.reveal(f) // it needs attention
			e.saveFailed(f, f.Name(), err)
			return false
		}
		e.saved(f)
		n++
	}
	e.info(plural(n, "file") + " saved")
	return true
}

// leave closes the window, or quits if it is the only one.
func (e *Editor) leave(force bool) {
	if !e.closeWindow() {
		e.tryQuit(force)
	}
}

func (e *Editor) tryQuit(force bool) {
	for _, f := range e.files {
		if !e.finishSaving(f) {
			e.reveal(f)
			return
		}
	}
	if !force {
		for _, f := range e.files {
			if f.Modified() {
				e.reveal(f)
				e.fail("Unsaved changes in " + f.Name() + " (:w saves, :q! discards)")
				return
			}
		}
	}
	e.quit = true
}

// Execute runs a ":" command, given without the colon.
func (e *Editor) Execute(command string) { e.execute(command) }

func edit(e *Editor, v *View, x exCommand) {
	if x.arg == "#" {
		switchBack(e, v, command{})
		return
	}
	if x.arg != "" {
		if err := e.Open(expandHome(x.arg)); err != nil {
			e.fail("Can't open " + x.arg + ": " + err.Error())
		}
		return
	}
	// With no name, read the current file again.
	if v.Path == "" {
		e.fail("No file name")
		return
	}
	if !e.finishSaving(v.File) {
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
	e.reread(v.File, b)
	v.Follow(b)
	e.info(v.describe())
}

func (e *Editor) cycle(by int) {
	n := len(e.files)
	e.showFile(e.files[(e.current()+by+n)%n])
	e.info(e.View().describe())
}

func switchTo(e *Editor, v *View, x exCommand) {
	if x.arg == "#" {
		switchBack(e, v, command{})
		return
	}
	n, err := strconv.Atoi(x.arg)
	if err != nil {
		var sure bool
		if n, sure = e.numberOf(x.arg); !sure {
			e.fail("More than one file matches " + x.arg)
			return
		}
	}
	if n < 1 || n > len(e.files) {
		e.fail("No such file: " + x.arg)
		return
	}
	e.Show(n - 1)
	e.info(e.View().describe())
}

// numberOf returns the number in ":ls" of the open file that a name is for, or 0
// if there is none. A whole path comes first, then a name without its folder, and
// then a part of either, so that no file is out of reach because of what another
// is called. It isn't sure if several match equally well.
func (e *Editor) numberOf(name string) (n int, sure bool) {
	if name == "" {
		return 0, true
	}
	for _, matches := range []func(path string) bool{
		func(path string) bool { return path == tidy(name) },
		func(path string) bool { return filepath.Base(path) == name },
		func(path string) bool { return strings.Contains(path, name) },
	} {
		for i, f := range e.files {
			if f.Path == "" || !matches(f.Path) {
				continue
			}
			if n > 0 {
				return 0, false
			}
			n = i + 1
		}
		if n > 0 {
			return n, true
		}
	}
	return 0, true
}

func deleteFile(e *Editor, v *View, x exCommand) {
	if !e.finishSaving(v.File) {
		return
	}
	if v.Modified() && !x.bang {
		e.fail("Unsaved changes (:bd! discards them)")
		return
	}
	e.closeFile(v.File)
}

func listFiles(e *Editor, _ *View, _ exCommand) {
	var names []string
	for i, f := range e.files {
		s := itoa(i+1) + ":" + f.Name()
		if f.Modified() {
			s += "+"
		}
		if f == e.View().File {
			s = "[" + s + "]"
		}
		names = append(names, s)
	}
	e.info(strings.Join(names, "  "))
}

// substitution is what a ":s" does.
type substitution struct {
	re    *regexp.Regexp
	repl  string
	flags string
}

func substitute(e *Editor, v *View, x exCommand) {
	if x.arg == "" {
		if e.lastSubst.re == nil {
			e.fail("Usage: :s/old/new/g")
			return
		}
		e.substituteIn(v, x.from, x.to, e.lastSubst, "")
		return
	}
	parts := splitUnescaped(x.arg[1:], x.arg[0])
	for len(parts) < 3 { // the last ones are optional
		parts = append(parts, "")
	}
	pattern, repl, flags := parts[0], parts[1], strings.Join(parts[2:], x.arg[:1])
	if rest := strings.TrimLeft(flags, "cgi "); rest != "" { // better than doing something else than was meant
		e.fail("Unknown flag: " + rest[:text.Next(rest, 0)] + " (there are only c, g and i)")
		return
	}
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
	e.lastSubst = substitution{re, repl, flags}
	e.substituteIn(v, x.from, x.to, e.lastSubst, flags)
}

// substituteAgain is "&", which repeats the last ":s" on this line without its
// flags, and "g&", which does so on every line and keeps them.
func substituteAgain(e *Editor, v *View, c command) {
	switch last := e.lastSubst; {
	case last.re == nil:
		e.fail("Nothing has been replaced with :s yet")
	case c.name == "g&":
		e.substituteIn(v, 0, v.Len()-1, last, last.flags)
	default:
		n := v.Cursor.Line
		e.substituteIn(v, n, min(n+c.times()-1, v.Len()-1), last, "")
	}
}

func (e *Editor) substituteIn(v *View, first, end int, s substitution, flags string) {
	re, repl := s.re, s.repl
	notFound := "Not found: " + strings.TrimPrefix(re.String(), "(?i)")
	if strings.Contains(flags, "c") {
		if !e.confirm(v, first, end, re, repl, strings.Contains(flags, "g")) {
			e.fail(notFound)
			return
		}
		e.search.re, e.search.hidden = re, false
		return
	}
	count, lines, last := 0, 0, 0
	v.Begin(v.Cursor)
	defer v.Commit()
	// Work upwards, so that line breaks in the replacement don't move the
	// lines still to be done.
	for n := end; n >= first; n-- {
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
		e.fail(notFound)
		return
	}
	e.search.re, e.search.hidden = re, false
	v.moveTo(v.firstNonBlank(min(last, v.Len()-1)))
	e.info(replaced(count, lines))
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
