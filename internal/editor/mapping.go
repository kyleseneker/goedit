package editor

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/kyleseneker/goedit/internal/text"
)

// mapping has some keys stand for others in one mode. The others mean what they
// always do, whatever else is mapped, so there is no going round in circles.
type mapping struct {
	mode     mapMode
	from, to []Key
}

// mapMode is what goedit is waiting for when a mapping applies.
type mapMode byte

const (
	noMapping     mapMode = 0
	forNormal     mapMode = 'n'
	forVisual     mapMode = 'v'
	afterOperator mapMode = 'o'
	forInsert     mapMode = 'i'
)

// mapDelay is how long keys wait for the rest of a mapping that they may be the
// start of.
const mapDelay = time.Second

// awaited returns which mappings apply to the next key. None do if it belongs to
// something that has begun, such as the letter after f.
func (e *Editor) awaited() mapMode {
	mode := forNormal
	switch {
	case e.picker != nil || e.prompt != nil:
		return noMapping
	case e.mode == Insert:
		return forInsert
	case e.selecting():
		mode = forVisual
	}
	p := parser{keys: e.pending}
	for p.peek() == `"` {
		if p.next(); p.done() {
			return noMapping
		}
		p.next()
	}
	if p.count(); p.done() {
		return mode
	}
	if name, _ := p.name(); mode == forNormal && operators[name] != nil {
		if p.count(); p.done() {
			return afterOperator
		}
	}
	return noMapping
}

// mappingFor returns the longest mapping that keys start with, if any, and
// whether they may be the start of a longer one.
func (e *Editor) mappingFor(keys []Key) (found *mapping, more bool) {
	if len(e.maps) == 0 {
		return nil, false
	}
	mode := e.awaited()
	if n := len(e.pending); n > 0 && e.pending[n-1].isDigit() && keys[0].isDigit() {
		return nil, false // it is part of a count
	}
	for i, m := range e.maps {
		switch n := min(len(m.from), len(keys)); {
		case m.mode != mode || !slices.Equal(m.from[:n], keys[:n]):
		case n < len(m.from):
			more = true
		case found == nil || n > len(found.from):
			found = &e.maps[i]
		}
	}
	return found, more
}

// resolve carries out keys, or what they stand for. It holds on to them if they
// may be the start of a mapping, unless there is nothing more to come.
func (e *Editor) resolve(keys []Key, final bool) {
	e.held = nil
	for len(keys) > 0 {
		m, more := e.mappingFor(keys)
		if more && !final {
			e.hold(keys)
			return
		}
		e.failed = false
		if m == nil {
			e.do(keys[0])
			keys = keys[1:]
			continue
		}
		e.mapped = true
		for _, k := range m.to {
			if !e.failed {
				e.do(k)
			}
		}
		e.mapped = false
		keys = keys[len(m.from):]
	}
}

// hold keeps keys until the next one, or until it has been too long.
func (e *Editor) hold(keys []Key) {
	e.held = keys
	e.holds++
	if e.mode != Insert && keys[0].String() == " " {
		return // the menu shows what can follow, so there is no hurry
	}
	n, wait := e.holds, e.mapDelay
	e.background(func() func() {
		time.Sleep(wait)
		return func() {
			if n == e.holds && len(e.held) > 0 {
				e.resolve(e.held, true)
			}
		}
	})
}

// do carries out one key.
func (e *Editor) do(k Key) {
	if e.recording != "" {
		e.recorded = append(e.recorded, k)
	}
	e.press(k)
}

// mapCommands are the commands about mappings, with the modes that each is for.
// The names with "nore" do the same as the others, which in Vim they don't.
var mapCommands = map[string]struct {
	modes string
	undo  bool
}{
	"map": {"nvo", false}, "nmap": {"n", false}, "vmap": {"v", false}, "imap": {"i", false},
	"noremap": {"nvo", false}, "nnoremap": {"n", false}, "vnoremap": {"v", false}, "inoremap": {"i", false},
	"unmap": {"nvo", true}, "nunmap": {"n", true}, "vunmap": {"v", true}, "iunmap": {"i", true},
}

// mapCommand is ":map keys others", ":map keys", ":map", ":unmap keys", and the
// same for fewer modes.
func mapCommand(name string) func(*Editor, *View, exCommand) {
	return func(e *Editor, _ *View, x exCommand) {
		c := mapCommands[name]
		left, right := x.arg, ""
		if i := strings.IndexAny(x.arg, " \t"); i >= 0 {
			left, right = x.arg[:i], strings.TrimSpace(x.arg[i:])
		}
		from, bad := parseMapped(left)
		to, worse := parseMapped(right)
		switch bad := cmp.Or(bad, worse); {
		case bad != "":
			e.fail("Can't map " + bad)
		case c.undo && len(from) == 0:
			e.fail("Usage: :" + name + " keys")
		case c.undo:
			if !e.unmap(c.modes, from) {
				e.fail(notation(from) + " isn't mapped")
			}
		case len(from) == 0 && len(c.modes) > 1:
			e.listMappings("nvoi") // which in Vim leaves out Insert mode
		case len(from) == 0:
			e.listMappings(c.modes)
		case right == "":
			e.showMapping(c.modes, from)
		default:
			e.unmap(c.modes, from)
			for _, mode := range []byte(c.modes) {
				e.maps = append(e.maps, mapping{mapMode(mode), from, to})
			}
		}
	}
}

// unmap forgets a mapping, and reports whether there was one.
func (e *Editor) unmap(modes string, from []Key) bool {
	n := len(e.maps)
	e.maps = slices.DeleteFunc(e.maps, func(m mapping) bool { return m.isFor(modes) && slices.Equal(m.from, from) })
	return len(e.maps) < n
}

func (m mapping) isFor(modes string) bool { return strings.IndexByte(modes, byte(m.mode)) >= 0 }

func (e *Editor) showMapping(modes string, from []Key) {
	for _, m := range e.maps {
		if m.isFor(modes) && slices.Equal(m.from, from) {
			e.info(notation(from) + " is " + notation(m.to))
			return
		}
	}
	e.fail(notation(from) + " isn't mapped")
}

// listMappings lists each mapping once, with every mode that it is for.
func (e *Editor) listMappings(modes string) {
	names := map[mapMode]string{forNormal: "Normal", forVisual: "Visual", afterOperator: "after an operator", forInsert: "Insert"}
	var all []choice
	at := map[string]int{}
	for _, m := range e.maps {
		if !m.isFor(modes) {
			continue
		}
		s := notation(m.from) + "  " + notation(m.to)
		if i, ok := at[s]; ok {
			all[i].text += ", " + names[m.mode]
			continue
		}
		at[s] = len(all)
		all = append(all, choice{text: s + "  " + names[m.mode], run: func() {}})
	}
	if len(all) == 0 {
		e.info("Nothing is mapped")
		return
	}
	e.pick("Key mappings", all)
}

// The names of keys in mappings, along with those in codeNames. Vim takes them
// in capitals or not.
var keyNames = func() map[string]Key {
	all := map[string]Key{
		"cr": {Code: Enter}, "return": {Code: Enter}, "backspace": {Code: Backspace}, "delete": {Code: Delete},
		"space": {Text: " "}, "leader": {Text: " "}, "lt": {Text: "<"}, "bar": {Text: "|"},
		"c-i": {Code: Tab}, "c-m": {Code: Enter}, "c-[": {Code: Esc}, // which a terminal can't tell apart
	}
	for name, code := range codeNames {
		all[strings.ToLower(name)] = Key{Code: code}
	}
	return all
}()

// noSuchKey is what Vim would take for a key or an option, and goedit can't.
// Ctrl-C and Ctrl-Z always do the same. Anything else in angle brackets that
// isn't a key is only text, such as "<b>".
var noSuchKey = regexp.MustCompile(`^(?:c-[cz]|c-..+|[samdt]-.+|f[0-9]+|insert|help|undo|plug|sid|cmd|localleader|silent|buffer|expr|nowait|unique|script)$`)

// parseMapped reads the keys in a mapping. "<Nop>" stands for none. If there is
// something that can't be mapped, it returns that.
func parseMapped(s string) (keys []Key, bad string) {
	for s != "" {
		if name, rest, ok := strings.Cut(s[1:], ">"); ok && s[0] == '<' {
			lower := strings.ToLower(name)
			if noSuchKey.MatchString(lower) {
				return nil, "<" + name + ">"
			}
			k, known := keyNames[lower]
			if ch, ctrl := strings.CutPrefix(lower, "c-"); !known && ctrl && ch != "" {
				k, known = Key{Text: ch, Ctrl: true}, true
			}
			if known {
				keys = append(keys, k)
			}
			if known || lower == "nop" {
				s = rest
				continue
			}
		}
		n := text.Next(s, 0)
		keys = append(keys, Key{Text: s[:n]})
		s = s[n:]
	}
	return keys, ""
}

// notation writes keys so that parseMapped can read them.
func notation(keys []Key) string {
	if len(keys) == 0 {
		return "<Nop>"
	}
	var sb strings.Builder
	for _, k := range keys {
		switch s := k.String(); s {
		case " ":
			sb.WriteString("<Space>")
		case "<":
			sb.WriteString("<lt>")
		default:
			sb.WriteString(s)
		}
	}
	return sb.String()
}
