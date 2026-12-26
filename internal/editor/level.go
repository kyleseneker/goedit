package editor

import (
	"regexp"
	"slices"
	"strings"
)

var (
	startsRun   = regexp.MustCompile(`^(while|(\}\s*)?(else\s+)?(if|for|foreach|catch|with))\b`) // "} while" ends a "do"
	bareRun     = regexp.MustCompile(`^(\}\s*)?(else|do)$`)
	anIf        = regexp.MustCompile(`^(\}\s*)?(else\s+)?if\b`)
	aControl    = regexp.MustCompile(`^(\}\s*)?(else\s+)?(if|for|while|switch|select|func|fn|function|impl|match|else|catch|class|interface|struct|enum|trait|export|public|private|protected|static|async|unsafe|pub|foreach|with|synchronized|try)\b`)
	aSwitch     = regexp.MustCompile(`\bswitch\b|^select$`)
	startsCases = regexp.MustCompile(`^(case\s|default\s*(->.*|:)$)`)
	aNamespace  = regexp.MustCompile(`^(inline |export )*(namespace|extern)\b`)
	anEnum      = regexp.MustCompile(`\benum\b`)
	endsHead    = regexp.MustCompile(`(\)|\w)$`) // of a function, before its "{"
	endsOpen    = regexp.MustCompile(`(&&|\|\||[^+]\+|[^-]-|[^*/]\*|[^*/]/|%|=|=>|[^|]\||&|\^|\?|[^.\d]\.|<<|\s<)$`)
	someVars    = regexp.MustCompile(`^(var|let|const)\b`)
	someJSX     = regexp.MustCompile(`(^|[(=>?:&|{,]|\breturn)\s*<([A-Za-z][\w.:-]*[\s/>]|>|[A-Za-z][\w.:-]*$)`)
	aProperty   = regexp.MustCompile(`^[-\w$]+:(\s|$)`)
	anImpl      = regexp.MustCompile(`^(unsafe |const |default )*impl\b`)
	aRepeat     = regexp.MustCompile(`\?$|\)\S?[*+]$`) // in a macro, or a "?" that passes on an error
)

// margin is how far in a line starts, once "=" is done with it and before.
type margin struct{ now, was int }

// along returns where a line goes that moves along with this one.
func (s margin) along(was int) int { return s.now + was - s.was }

// level is what a bracket opened, or the file itself.
type level struct {
	open  byte
	line  margin // that it belongs to
	body  int    // the width of the lines in it
	last  bool   // the bracket came at the end of its line
	fresh bool   // nothing has been in it yet
	list  bool   // it holds values, not statements
	run   bool   // it is the "(x)" of an "if (x)"
	cases int    // the width of the "case" lines in a switch, or -1

	// The rest is about the statement that was read last.

	at      margin // its first line
	first   byte   // what it starts with
	begun   bool   // it may go on, if the next line starts with an operator
	carries bool   // it does go on
	loose   bool   // it goes on if the next line is further in
	flat    bool   // the next line may start where the first one does, even if it goes on
	inline  bool   // it started right after the bracket
	control bool   // it is an "if" or the like, whose block goes by its first line
	inCase  bool   // it is a "case" that hasn't got to its ":" yet
	bare    int    // how many "if (x)" and the like it comes after
	ifs     []int  // the widths of the "if" lines that an "else" may belong to

	frozen bool // it is JSX, which only moves along with its first line
	by     int  // how far that is

	// In JavaScript:
	vars   bool  // it declares variables
	value  bool  // the next line is a value of its own, after "=" or "=>"
	apart  bool  // this is in such a value
	meant  bool  // which starts further in than the statement already
	branch bool  // the last line starts with "?" or ":"
	prior  int   // the width of the last line
	asks   []int // the widths of the lines with a "?" that wait for their ":"

	// In Rust:
	impl   bool // it is an "impl"
	bounds bool // these are the ones after "where"
	closed int  // the width of the last line if that started by closing something, or -1
	chain  int  // the width of the lines that start with ".", or -1
}

func (in *indenter) newLevel(open byte, line margin) level {
	return level{open: open, line: line, at: line, body: line.now + in.v.ShiftWidth, cases: -1, closed: -1, chain: -1}
}

// row is a line that is being read.
type row struct {
	n        int
	code     string
	at       margin
	settled  bool // it is right as it is
	inString bool // it starts in a string from an earlier line

	fresh  bool // it starts a statement
	isCase bool
	went   bool // it goes on with a statement, or returns something
	depth  int  // how many levels there were before it
	done   bool // it ends in an "if (x)" with nothing after it
}

func closes(code string) bool { return strings.IndexByte(closers, code[0]) >= 0 }

// read follows the brackets in a line, and works out whether its statement ends
// there.
func (in *indenter) read(r row) {
	in.begin(&r)
	in.brackets(&r)
	in.end(r)
}

// begin takes note of what a line starts with.
func (in *indenter) begin(r *row) {
	b := in.top()
	goesOn := b.carries || b.begun && in.follows(r.code) || b.loose && r.at.was > b.at.was
	r.fresh = !r.inString && !goesOn
	r.isCase = b.cases >= 0 && aCase.MatchString(r.code)
	r.went = !r.inString && (b.carries || strings.HasPrefix(r.code, "return "))
	r.depth = len(in.levels)
	if r.fresh {
		b.at, b.first, b.inline, b.control = r.at, r.code[0], false, aControl.MatchString(r.code)
		b.impl = in.is("rust") && anImpl.MatchString(r.code)
		b.vars = in.is("javascript") && someVars.MatchString(r.code)
		b.apart, b.meant, b.asks, b.branch = false, false, nil, false
	}
	switch {
	case r.isCase:
		b.cases, b.body, b.inCase = r.at.now, r.at.now+in.v.ShiftWidth, true
	case r.fresh && r.settled && b.bare == 0 && !closes(r.code) && !aLabel.MatchString(r.code):
		b.body = r.at.now // the lines around it go by it
	}
	b.fresh = false
	switch {
	case r.inString:
	case in.is("javascript"):
		in.beginJS(r)
	case in.is("rust"):
		in.beginRust(r)
	}
	if r.fresh && in.style.bare {
		in.beginIf(r)
	}
	if r.code[0] == '>' && b.open == '<' {
		in.pop()
	}
}

func (in *indenter) beginJS(r *row) {
	b := in.top()
	if !b.frozen && someJSX.MatchString(r.code) {
		b.frozen, b.by = true, r.at.now-r.at.was
	}
	if b.value {
		b.meant = r.at.was > b.at.was
		b.at, b.first, b.inline, b.apart = r.at, r.code[0], false, true
	}
	b.value, b.prior = false, r.at.now
	b.branch = strings.HasPrefix(r.code, "? ") || strings.HasPrefix(r.code, ": ")
	if b.branch && r.code[0] == '?' {
		b.asks = append(slices.Clip(b.asks), r.at.now)
	} else if b.branch && len(b.asks) > 0 {
		b.asks = b.asks[:len(b.asks)-1]
	}
}

func (in *indenter) beginRust(r *row) {
	b := in.top()
	if r.fresh {
		b.closed, b.chain = -1, -1
	}
	if r.code[0] == '.' {
		b.chain = r.at.now
	} else if !r.fresh && !closes(r.code) { // as in "&& self"
		b.chain = r.at.now + in.v.ShiftWidth
	}
}

// beginIf keeps track of which "if" an "else" belongs to.
func (in *indenter) beginIf(r *row) {
	b := in.top()
	switch {
	case closes(r.code) || r.code[0] == '{':
	case anElse.MatchString(r.code) && len(b.ifs) > 0:
		b.ifs = b.ifs[:len(b.ifs)-1]
		b.bare = max(0, (r.at.now-b.body)/in.v.ShiftWidth)
	case b.bare == 0:
		b.ifs = nil
	}
	if anIf.MatchString(r.code) {
		b.ifs = append(slices.Clip(b.ifs), r.at.now)
	}
}

func (in *indenter) pop() { in.levels = in.levels[:len(in.levels)-1] }

func (in *indenter) brackets(r *row) {
	var ended *level // the last one from an earlier line that ends in this one
	head := in.style.bare && startsRun.MatchString(r.code)
	for i := range len(r.code) {
		switch c := r.code[i]; {
		case strings.IndexByte(openers, c) >= 0:
			b := in.opened(r, i, ended)
			if c == '(' && head {
				b.run, head = true, false
			}
			in.levels = append(in.levels, b)
		case strings.IndexByte(closers, c) >= 0:
			for in.top().open == '<' {
				in.pop()
			}
			if len(in.levels) == 1 { // it closes something from before the lines that were read
				in.levels[0] = in.newLevel(0, r.at)
				in.levels[0].body = r.at.now
				continue
			}
			old := *in.top()
			if ended = nil; old.at.now != r.at.now || !old.inline {
				ended = &old
			}
			in.pop()
			rest := strings.TrimSpace(r.code[i+1:])
			if r.done = old.run && rest == ""; r.done {
				in.top().bare++
			}
			head = head || old.run && startsRun.MatchString(rest)
		}
	}
}

// opened returns the level that a bracket in a line opens.
func (in *indenter) opened(r *row, i int, ended *level) level {
	t, c, step := in.top(), r.code[i], in.v.ShiftWidth
	before, rest := strings.TrimSpace(r.code[:i]), strings.TrimSpace(r.code[i+1:])
	branch := in.is("javascript") && aBranch.MatchString(r.code)
	line := r.at
	switch {
	case r.inString && ended == nil,
		c == '{' && t.control && !branch,
		c == '{' && !r.fresh && t.open != '(' && in.is("c", "java") && endsHead.MatchString(before):
		line = t.at
	case ended != nil && (c == '{' && t.open != '(' || c == '(' && in.is("javascript")):
		line = ended.line
	}
	b := in.newLevel(c, line)
	b.at, b.inline, b.begun, b.last, b.fresh = r.at, rest != "", rest != "", rest == "", rest == ""
	b.list = c != '{' || before == "" && t.list || in.is("c", "java") && anEnum.MatchString(before) ||
		before != "" && (r.code[i-1] != ' ' || strings.IndexByte(",:=({[", before[len(before)-1]) >= 0) // which is how Go writes them
	if t.frozen && b.inline {
		b.frozen, b.by = true, t.by
	}
	if c == '{' {
		t.bare, t.bounds = 0, false
	}
	if !b.last {
		return b
	}
	switch next := in.widthOf(in.next(r.n)); {
	case branch && (next <= line.was || next >= line.was+2+step): // Prettier goes by what is after the "? "
		b.line.now, b.line.was, b.body = line.now+2, line.was+2, b.body+2
	case c == '{':
		in.look(&b, before, r.n)
	case in.is("c", "java"):
		b.body = max(b.body, line.along(next))
	}
	return b
}

// look finds out about a "{" at the end of a line what depends on taste, from
// the way it is now.
func (in *indenter) look(b *level, before string, n int) {
	next := in.next(n)
	code, further := in.code(next), in.widthOf(next) > b.line.was
	switch {
	case in.is("css"):
	case aSwitch.MatchString(before) || startsCases.MatchString(code):
		b.cases = b.line.now
		if !in.is("go") && (further || in.flattened(next)) {
			b.cases += in.v.ShiftWidth
		}
		b.body = b.cases + in.v.ShiftWidth
	case in.is("c") && aNamespace.MatchString(before) && !further:
		b.body = b.line.now
	}
}

// flattened reports whether what is in a "case" isn't further in than the case
// itself, so that there is no taste to go by.
func (in *indenter) flattened(first int) bool {
	n := first
	for n < in.v.Len()-1 && aCase.MatchString(in.code(n)) {
		n = in.next(n)
	}
	return n > first && in.widthOf(n) == in.widthOf(first) && !strings.HasPrefix(in.code(n), "}")
}

// end works out what the end of a line says about the next one.
func (in *indenter) end(r row) {
	b, last := in.top(), r.code[len(r.code)-1]
	if b.fresh {
		return
	}
	if strings.HasSuffix(r.code, "<") && in.is("rust", "c", "java", "javascript") { // of a type that goes over several lines
		types := in.newLevel('<', r.at)
		types.last, types.fresh, types.list = true, true, true
		b.begun = true
		in.levels = append(in.levels, types)
		return
	}
	b.carries, b.begun, b.loose, b.flat = false, true, false, false
	switch {
	case b.inCase || r.isCase && len(in.levels) == r.depth:
		in.endCase(r.code)
		return
	case r.done:
		b.begun = false
		return
	case in.style.bare && bareRun.MatchString(r.code):
		b.bare++
		b.begun = false
		return
	case last == ';':
		b.begun, b.bounds, b.frozen = false, false, b.frozen && b.open == '('
	default:
		b.carries = in.endsOpen(r)
		if !b.carries && (last == ',' || last == '}' && in.style.carriesOn == nil || aLabel.MatchString(r.code)) {
			b.begun = false
			b.loose = last == ',' && !in.style.strict && !b.list && !in.is("css")
		}
	}
	joined := strings.HasSuffix(r.code, "&&") || strings.HasSuffix(r.code, "||")
	switch {
	case in.is("javascript"):
		b.value = last == ':' || strings.HasSuffix(r.code, "=") || strings.HasSuffix(r.code, "=>")
		b.flat = b.apart && b.carries
	case in.is("c"):
		b.flat = last == '*' || last == '&' && !joined // a type, above the name of a function
	case in.is("rust") && closes(r.code) && !strings.Contains(r.code, "} else"):
		b.closed = r.at.now
		b.begun = last != ';' && last != ','
	}
	if !in.style.strict {
		b.flat = b.flat || joined && (b.list || b.open == '(' && b.last) || last == ':' && strings.Contains(r.code, "?")
	}
	if in.is("c", "java") {
		b.loose = b.loose || b.begun
	}
	if !b.carries {
		b.bare = 0
	}
}

// endCase is end for a "case", which goes on until its ":".
func (in *indenter) endCase(code string) {
	b, last := in.top(), code[len(code)-1]
	if last != ':' && last != '{' && !strings.Contains(code, "->") {
		b.carries = last == ',' || code == "case" || endsOpen.MatchString(code)
	}
	b.inCase = b.carries && !strings.Contains(code, ":")
	b.begun = b.carries
}

// endsOpen reports whether a statement can't be over at the end of a line.
func (in *indenter) endsOpen(r row) bool {
	b, last := in.top(), r.code[len(r.code)-1]
	switch in.lang {
	case "json":
		return false
	case "css":
		return b.open == '{' && last != '}' && (r.went || aProperty.MatchString(r.code))
	case "go":
		if last == ',' && !b.list && r.went && len(in.levels) == r.depth { // as in "return a,"
			return true
		}
	case "rust":
		if b.bounds || last == ':' || r.code == "where" || strings.HasSuffix(r.code, " where") {
			b.bounds = b.bounds || last != ':'
			return true
		}
		if aRepeat.MatchString(r.code) {
			return false
		}
	case "javascript":
		if last == ',' && b.vars || last == ':' || strings.HasSuffix(r.code, " >") {
			return true
		}
	default:
		if last == ':' && strings.Contains(r.code, "?") {
			return true
		}
	}
	return endsOpen.MatchString(r.code)
}
