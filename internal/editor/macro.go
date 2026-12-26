package editor

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// macro is what a register has in it after recording: the exact keys, for as
// long as nothing else is put there. Not everything about them can be written
// down as text, such as whether something was typed or pasted.
type macro struct {
	text string
	keys []Key
}

func startMacro(e *Editor, _ *View, c command) {
	if r, _ := utf8.DecodeRuneInString(c.arg); !unicode.IsLetter(r) && !unicode.IsDigit(r) {
		e.fail("Macros are named with a letter or digit")
		return
	}
	e.recording, e.recorded = c.arg, nil
}

// stopMacro puts what was recorded in a register, as text that can be changed
// like any other. A capital adds it to what is there.
func (e *Editor) stopMacro() {
	name := strings.ToLower(e.recording)
	keys := e.recorded[:max(0, len(e.recorded)-1)] // the "q" that got us here is in there too
	if name != e.recording {
		keys = append(clone(e.keysIn(name)), keys...)
	}
	m := macro{writeKeys(keys), keys}
	e.registers[name], e.macros[name] = Register{Text: m.text}, m
	e.recording, e.recorded = "", nil
}

// keysIn returns the keys that a register stands for.
func (e *Editor) keysIn(name string) []Key {
	r := e.registers[name]
	if m, ok := e.macros[name]; ok && r == (Register{Text: m.text}) {
		return m.keys
	}
	return keysOf(r.Text)
}

// keysOf reads text as keys. A line break is Enter.
func keysOf(s string) []Key {
	return ParseKeys(strings.NewReplacer("\n", "<Enter>", "\t", "<Tab>").Replace(s))
}

// longestName is more keys than it takes to type the name of one, as in "<Esc>".
const longestName = 12

// writeKeys writes keys so that keysOf can read them. It is easier on the eye
// than notation, as a space is only a space.
func writeKeys(keys []Key) string {
	all := make([]string, len(keys))
	for i, k := range slices.Backward(keys) {
		all[i] = k.String()
		if k.Code == Paste {
			all[i] = strings.NewReplacer("<", "<lt>", "\n", "<Enter>", "\t", "<Tab>").Replace(normalizeBreaks(k.Text))
		}
		if all[i] == "<" {
			next := strings.Join(all[i+1:min(i+longestName, len(all))], "")
			if _, n := readKey("<" + next); n > 1 {
				all[i] = "<lt>" // or else it would start the name of a key
			}
		}
	}
	return strings.Join(all, "")
}

const maxMacroDepth = 200

// runMacro is "@", which types what is in a register. "@@" does the last one
// again, and "@:" the last command.
func runMacro(e *Editor, _ *View, c command) {
	name := strings.ToLower(c.arg)
	if name == "@" {
		name = e.lastMacro
	}
	if name == "" {
		e.fail("Nothing to repeat yet")
		return
	}
	r, ok := e.recall(name)
	if !ok {
		return
	}
	if e.macroDepth >= maxMacroDepth {
		e.fail("Macro runs itself without end")
		return
	}
	keys := keysOf(r.Text)
	if _, own := e.registers[name]; own {
		keys = e.keysIn(name)
	}
	e.lastMacro = name
	e.macroDepth++
	e.undoneAsOne(func() {
		for i := 0; i < c.times() && !e.failed; i++ {
			if name == ":" {
				e.execute(r.Text)
			} else {
				e.asOne(func() { e.feed(keys) })
			}
		}
	})
	e.macroDepth--
	e.unrepeatable = true
}

// undoneAsOne runs something that presses keys the user didn't, so that a single
// "u" takes back whatever they change.
func (e *Editor) undoneAsOne(f func()) {
	last := map[*File]int{}
	for _, file := range e.files {
		last[file] = file.Undoable()
	}
	f()
	for _, file := range e.files {
		file.Join(last[file])
	}
}
