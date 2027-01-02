package editor

import (
	"maps"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/kyleseneker/goedit/internal/text"
)

// Register holds yanked or deleted text.
type Register struct {
	Text  string // without a final line break when Lines is set
	Lines bool   // whole lines, which go above or below the current one
	Block bool   // rows of a block, which go one below the other
}

const (
	unnamed   = `"`
	yanked    = "0"
	blackHole = "_"
)

func isClipboard(name string) bool { return name == "+" || name == "*" }

// store saves text to a register, and to the unnamed one so that "p" always
// puts what was last taken. A clipboard that nobody asked for by name mustn't get
// in the way of editing, so what it doesn't take is kept here only.
func (e *Editor) store(name string, r Register, isYank bool) bool {
	if name == "" && e.Clipboard {
		wrong := e.copyOut(r)
		if wrong != "" && !e.clipboardFails {
			e.Warn(wrong)
		}
		if e.clipboardFails = wrong != ""; !e.clipboardFails {
			e.registers[unnamed] = r
			return true
		}
	}
	switch {
	case name == blackHole:
		return true
	case name == "" || name == unnamed:
		if isYank {
			e.registers[yanked] = r
		}
	case isClipboard(name):
		if wrong := e.copyOut(r); wrong != "" {
			e.fail(wrong)
			return false
		}
		e.clipboardFails = false
	default:
		first, _ := utf8.DecodeRuneInString(name)
		if !unicode.IsLetter(first) && !unicode.IsDigit(first) {
			e.fail("Invalid register: " + name)
			return false
		}
		if lower := strings.ToLower(name); lower != name {
			name = lower
			r = e.appendTo(e.registers[name], r)
		}
		e.registers[name] = r
	}
	e.registers[unnamed] = r
	return true
}

// appendTo joins two registers. If either holds lines or a block, so does the
// result, and lines win.
func (e *Editor) appendTo(old, r Register) Register {
	if old == (Register{}) {
		return r
	}
	sep := ""
	lines, block := old.Lines || r.Lines, old.Block || r.Block
	if lines || block {
		sep = "\n"
	}
	// Adding to the same register over and over, as in ":g/x/d A", mustn't copy all of
	// it each time. What a builder has given out stays as it was when it gets more.
	if e.appended.String() != old.Text {
		e.appended.Reset()
		e.appended.WriteString(old.Text)
	}
	e.appended.WriteString(sep)
	e.appended.WriteString(r.Text)
	return Register{Text: e.appended.String(), Lines: lines, Block: block && !lines}
}

const noClipboard = "No clipboard available"

// copyOut puts text in the clipboard, or says what is wrong.
func (e *Editor) copyOut(r Register) (wrong string) {
	if e.clipboard == nil {
		return noClipboard
	}
	s := r.Text
	if r.Lines {
		s += "\n"
	}
	if err := e.clipboard.Write(s); err != nil {
		return "Clipboard: " + err.Error()
	}
	return ""
}

// copyIn returns what is in the clipboard, or says what is wrong.
func (e *Editor) copyIn() (r Register, wrong string) {
	if e.clipboard == nil {
		return Register{}, noClipboard
	}
	s, err := e.clipboard.Read()
	if err != nil {
		return Register{}, "Clipboard: " + err.Error()
	}
	s = normalizeBreaks(s)
	if last := e.registers[unnamed]; last.Block && last.Text == s {
		return last, "" // the clipboard itself can't say that it's a block
	}
	s, lines := strings.CutSuffix(s, "\n")
	return Register{Text: s, Lines: lines}, ""
}

// recall reads a register.
func (e *Editor) recall(name string) (Register, bool) {
	if name == "" && e.Clipboard && !e.clipboardFails {
		r, wrong := e.copyIn()
		if wrong == "" {
			return r, true
		}
		if _, ok := e.registers[unnamed]; !ok {
			e.fail(wrong)
			return Register{}, false
		}
		e.Warn(wrong)
	}
	if name == "" {
		name = unnamed
	}
	if isClipboard(name) {
		r, wrong := e.copyIn()
		if wrong != "" {
			e.fail(wrong)
		}
		return r, wrong == ""
	}
	r, ok := e.registers[strings.ToLower(name)]
	if s := e.known(name); s != "" {
		r, ok = Register{Text: s}, true
	}
	if !ok {
		e.fail("Nothing in register " + name)
	}
	return r, ok
}

// known returns what is in the registers that can only be read, or "" for any
// other.
func (e *Editor) known(name string) string {
	switch history := e.memory.History[":"]; {
	case name == "%":
		return e.View().Path
	case name == "/" && e.search.re != nil:
		return strings.TrimPrefix(e.search.re.String(), "(?i)")
	case name == ":" && len(history) > 0:
		return history[len(history)-1]
	}
	return ""
}

// listRegisters is ":reg", which lists what is in every register, or only in
// those named. Choosing one puts it after the cursor.
func listRegisters(e *Editor, _ *View, x exCommand) {
	names := slices.Sorted(maps.Keys(e.registers))
	names = append(names, "%", "/", ":")
	if e.clipboard != nil {
		names = append(names, "+")
	}
	if x.arg != "" {
		names = slices.DeleteFunc(names, func(name string) bool { return !strings.Contains(strings.ToLower(x.arg), name) })
	}
	var all []choice
	for _, name := range names {
		r, _ := e.recall(name)
		if e.failed = false; r.Text == "" {
			continue
		}
		s := strings.NewReplacer("\n", "↵", "\t", " ").Replace(r.Text[:text.Snap(r.Text, min(len(r.Text), 500))])
		all = append(all, choice{text: name + "  " + s, run: func() { put(e, e.View(), command{reg: name, name: "p"}) }})
	}
	if len(all) == 0 {
		e.info("There's nothing in them")
		return
	}
	e.info("")
	e.pick("Registers", all).ordered = true
}

// normalizeBreaks makes every line break a "\n". Terminals send pasted ones as
// "\r".
func normalizeBreaks(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
}
