package editor

import (
	"cmp"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/kyleseneker/goedit/internal/buffer"
	"github.com/kyleseneker/goedit/internal/regex"
	"github.com/kyleseneker/goedit/internal/text"
)

// place reads where ":m" and ":t" put lines, which is below another one. -1 is
// above the first.
func (e *Editor) place(v *View, x exCommand) (line int, ok bool) {
	line, rest, found, err := parseAddress(v, x.arg)
	switch {
	case err != nil:
		e.fail(err.Error())
	case !found || strings.TrimSpace(rest) != "":
		e.fail("Say which line they go below, such as 12 or $ (0 is the top)")
	default:
		return max(-1, min(line, v.Len()-1)), true
	}
	return 0, false
}

// moveLines is ":m".
func moveLines(e *Editor, v *View, x exCommand) {
	to, ok := e.place(v, x)
	n := x.to - x.from + 1
	switch {
	case !ok:
		return
	case to >= x.from && to < x.to:
		e.fail("Can't move lines to between themselves")
		return
	case to == x.to || to == x.from-1: // they are there already
		v.moveTo(v.firstNonBlank(x.to))
		return
	case to > x.to:
		to -= n
	}
	moved := map[string]buffer.Pos{}
	for name, p := range v.marks {
		if p.Line >= x.from && p.Line <= x.to {
			moved[name] = buffer.Pos{Line: to + 1 + p.Line - x.from, Col: p.Col}
		}
	}
	s := v.contents(span{buffer.Pos{Line: x.from}, buffer.Pos{Line: x.to}, true}).Text
	v.Begin(v.Cursor)
	defer v.Commit()
	v.DeleteLines(x.from, x.to)
	v.InsertLines(to+1, s)
	for name, p := range moved {
		v.marks[name] = p
	}
	v.moveTo(v.firstNonBlank(to + n))
}

// copyLines is ":t".
func copyLines(e *Editor, v *View, x exCommand) {
	to, ok := e.place(v, x)
	if !ok {
		return
	}
	s := v.contents(span{buffer.Pos{Line: x.from}, buffer.Pos{Line: x.to}, true}).Text
	v.Begin(v.Cursor)
	defer v.Commit()
	v.InsertLines(to+1, s)
	v.moveTo(v.firstNonBlank(to + 1 + x.to - x.from))
}

// joinCommand is ":join". One line is joined with the next, as for "J".
func joinCommand(e *Editor, v *View, x exCommand) {
	last := max(x.to, x.from+1)
	if x.arg != "" || last >= v.Len() {
		e.fail("Say which lines, such as :2,5j")
		return
	}
	v.join(x.from, last, !x.bang)
	v.moveTo(v.firstNonBlank(x.from))
}

// putLines is ":put", which puts what a register holds below a line, or above it
// with "!". It makes lines of it if it isn't.
func putLines(e *Editor, v *View, x exCommand) {
	r, ok := e.recall(x.arg)
	if !ok {
		return
	}
	at := x.to + 1
	if x.top || x.bang {
		at = x.to
	}
	s := strings.TrimSuffix(r.Text, "\n")
	v.Begin(v.Cursor)
	defer v.Commit()
	v.InsertLines(at, s)
	v.moveTo(v.firstNonBlank(at + strings.Count(s, "\n")))
}

// sortLines is ":sort", for every line unless some are given.
func sortLines(e *Editor, v *View, x exCommand) {
	if !x.ranged {
		x.from, x.to = 0, v.Len()-1
	}
	var fold, numeric, byMatch, unique bool
	var re *regex.Regex
	flags := map[byte]*bool{'i': &fold, 'n': &numeric, 'r': &byMatch, 'u': &unique}
	for s := x.arg; s != ""; s = strings.TrimLeft(s, " ") {
		if f := flags[s[0]]; f != nil {
			*f, s = true, s[1:]
			continue
		}
		if text.ClassOf(s, 0, false) == text.Word {
			e.fail("Unknown flag: " + s[:text.Next(s, 0)] + " (there are only i, n, r and u)")
			return
		}
		pattern, rest := cutUnescaped(s[1:], s[0])
		if re = e.pattern(pattern); re == nil {
			return
		}
		s = rest
	}

	type row struct {
		line, key string
		number    float64
	}
	var rows []row
	for n := x.from; n <= x.to; n++ {
		r := row{line: v.Line(n), number: math.Inf(-1)} // those without a number come first
		r.key = r.line
		if re != nil {
			at := re.FindStringIndex(r.line)
			switch {
			case byMatch && at == nil:
				r.key = ""
			case byMatch:
				r.key = r.line[at[0]:at[1]]
			case at != nil:
				r.key = r.line[at[1]:]
			}
		}
		if fold {
			r.key = strings.ToLower(r.key)
		}
		if numeric {
			r.number = firstNumber(r.key)
		}
		rows = append(rows, r)
	}
	slices.SortStableFunc(rows, func(a, b row) int {
		by := cmp.Compare(a.key, b.key)
		if numeric {
			by = cmp.Compare(a.number, b.number)
		}
		if x.bang {
			return -by
		}
		return by
	})
	var lines []string
	seen := map[string]bool{}
	for _, r := range rows {
		same := r.line
		if fold {
			same = strings.ToLower(same)
		}
		if !unique || !seen[same] {
			lines = append(lines, r.line)
		}
		seen[same] = true
	}
	v.Begin(v.Cursor)
	defer v.Commit()
	v.ReplaceLines(x.from, x.to+1, lines)
	v.moveTo(v.firstNonBlank(x.from))
	msg := plural(len(rows), "line") + " sorted"
	if n := len(rows) - len(lines); n > 0 {
		msg += ", " + plural(n, "duplicate") + " removed"
	}
	e.info(msg)
}

// firstNumber returns the first number in a line, or less than any if there is
// none.
func firstNumber(s string) float64 {
	at := aNumber.FindStringIndex(s)
	if at == nil {
		return math.Inf(-1)
	}
	if from := at[0]; from > 0 && s[from] == '-' && text.ClassOf(s, text.Prev(s, from), false) == text.Word {
		at[0]++ // as in "item-5"
	}
	n, _ := strconv.ParseFloat(s[at[0]:at[1]], 64)
	return n
}

var aNumber = regexp.MustCompile(`-?\d+(\.\d+)?`)

// pattern compiles a pattern in a command. An empty one is the last that was
// searched for. It returns nil, and says why, if there is none.
func (e *Editor) pattern(s string) *regex.Regex {
	if s == "" {
		if e.search.re == nil {
			e.fail("Nothing to search for yet")
		}
		return e.search.re
	}
	re, err := compile(s)
	if err != nil {
		e.fail("Invalid pattern: " + s)
		return nil
	}
	return re
}

// cutUnescaped cuts s at the first sep that has no backslash before it. What
// comes before that loses the backslashes that were there for sep.
func cutUnescaped(s string, sep byte) (before, after string) {
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case sep:
			return splitUnescaped(s[:i], sep)[0], s[i+1:]
		}
	}
	return splitUnescaped(s, sep)[0], ""
}

// global is ":g/pattern/command", which runs a command on every line that
// matches, or for ":v" on every one that doesn't. Without a command it lists
// them.
func global(others bool) func(*Editor, *View, exCommand) {
	return func(e *Editor, v *View, x exCommand) {
		if e.following(v.File) {
			e.fail("Can't use :g inside another one")
			return
		}
		if x.arg == "" {
			e.fail("Usage: :g/pattern/command")
			return
		}
		pattern, do := cutUnescaped(x.arg[1:], x.arg[0])
		re := e.pattern(pattern)
		if re == nil {
			return
		}
		if !x.ranged {
			x.from, x.to = 0, v.Len()-1
		}
		var lines []int
		for n := x.from; n <= x.to; n++ {
			if re.MatchString(v.Line(n)) != (others || x.bang) {
				lines = append(lines, n)
			}
		}
		if len(lines) == 0 {
			e.fail("No such lines")
			return
		}
		e.search.re, e.search.hidden = re, false
		if do = strings.TrimSpace(do); do == "" {
			e.listLines(v, lines, re)
			return
		}
		e.onLines(v, lines, do, func() { e.execute(do) })
	}
}

// normal is ":norm", which types keys on each of the lines given.
func normal(e *Editor, v *View, x exCommand) {
	keys, bad := parseMapped(x.arg)
	switch {
	case bad != "":
		e.fail("Can't type " + bad)
		return
	case len(keys) == 0:
		e.fail("Usage: :norm keys")
		return
	case x.ranged && e.following(v.File):
		e.fail("Can't use :norm with a range inside :g")
		return
	}
	do := func() {
		e.feed(keys)
		e.abandon()
	}
	was := e.replaying
	e.replaying = true
	defer func() { e.replaying = was }()
	if !x.ranged {
		v.Begin(v.Cursor)
		defer v.Commit()
		do()
		return
	}
	var lines []int
	for n := x.from; n <= x.to; n++ {
		lines = append(lines, n)
	}
	e.onLines(v, lines, "norm "+x.arg, do)
}

// abandon ends whatever has begun, without a word about it.
func (e *Editor) abandon() {
	message, isError, failed := e.message, e.isError, e.failed
	for !e.idle() {
		e.press(Key{Code: Esc})
	}
	e.message, e.isError, e.failed = message, isError, failed
}

// listLines lists lines of the file being edited to choose from.
func (e *Editor) listLines(v *View, lines []int, re *regex.Regex) {
	var all []choice
	for _, n := range lines {
		at := span{v.firstNonBlank(n), v.lineEnd(n), false}
		if m := re.FindStringIndex(v.Line(n)); m != nil {
			at.from.Col, at.to.Col = m[0], m[1]
		}
		c := found(v.Name(), n, v.Line(n), at)
		if c.path = v.Path; c.path == "" {
			c.show = v.File
			c.run = func() {
				v.addJump()
				v.arriveAt(at.from)
			}
		}
		all = append(all, c)
	}
	e.pickPlace(plural(len(lines), "line"), all)
}

// onLines does something on each of several lines, as one change to undo. They
// are found again if that moves them about, and left out if they are gone.
func (e *Editor) onLines(v *View, lines []int, name string, do func()) {
	f, total := v.File, len(lines)
	v.addJump()
	v.Begin(v.Cursor)
	defer f.Commit()
	f.follow = &follow{lines: lines}
	defer func() { f.follow = nil }()
	done, why := 0, ""
	for {
		n, ok := f.follow.next()
		if !ok {
			break
		}
		v.moveTo(buffer.Pos{Line: n})
		e.message, e.failed = "", false
		do()
		if e.failed {
			why = e.message
		} else {
			done++
		}
		if e.View() != v || v.File != f || !e.idle() {
			e.abandon()
			e.fail("Stopped, because " + name + " asks for something or leaves the file")
			return
		}
	}
	switch {
	case done == 0:
		e.fail(why)
	case why != "":
		e.failed = false
		e.info("Done on " + itoa(done) + " of " + plural(total, "line"))
	default:
		e.info("Done on " + plural(done, "line"))
	}
}

// following reports whether something is being done on many lines of a file.
func (e *Editor) following(f *File) bool { return f.follow != nil }

// follow keeps track of lines, in order, while the text changes.
type follow struct {
	lines []int
	by    int // how far they all have moved, to be added
}

func (w *follow) next() (line int, ok bool) {
	if len(w.lines) == 0 {
		return 0, false
	}
	line, w.lines = w.lines[0]+w.by, w.lines[1:]
	return line, true
}

func (w *follow) changed(c buffer.Change) {
	// Those further down only move, and there may be very many. So look at the
	// rest alone, from the last one up, and close the gaps that this leaves.
	near := 0
	for near < len(w.lines) && w.lines[near]+w.by <= c.To.Line {
		near++
	}
	by, first := w.by+c.End.Line-c.To.Line, near
	for _, n := range slices.Backward(w.lines[:near]) {
		at := buffer.Pos{Line: n + w.by}
		// A line goes on if its beginning does, or if it is given other text.
		inside := c.From.Before(at) && !c.To.Before(at) && (at.Before(c.To) || c.End.Col > 0)
		whole := c.From == at && c.To.Line > at.Line && c.To.Col == 0 && c.End == c.From
		if !inside && !whole {
			first--
			w.lines[first] = c.Adjust(at).Line - by
		}
	}
	w.lines, w.by = w.lines[first:], by
}
