package editor

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Register holds yanked or deleted text.
type Register struct {
	Text  string // without a final line break when Lines is set
	Lines bool   // whole lines, which go above or below the current one
}

const (
	unnamed   = `"`
	yanked    = "0"
	blackHole = "_"
)

func isClipboard(name string) bool { return name == "+" || name == "*" }

// store saves text to a register, and to the unnamed one so that "p" always
// puts what was last taken.
func (e *Editor) store(name string, r Register, isYank bool) bool {
	if name == "" && e.Clipboard {
		name = "+"
	}
	switch {
	case name == blackHole:
		return true
	case name == "" || name == unnamed:
		if isYank {
			e.registers[yanked] = r
		}
	case isClipboard(name):
		s := r.Text
		if r.Lines {
			s += "\n"
		}
		if e.clipboard == nil {
			e.fail("No clipboard available")
			return false
		}
		if err := e.clipboard.Write(s); err != nil {
			e.fail("Clipboard: " + err.Error())
			return false
		}
	default:
		first, _ := utf8.DecodeRuneInString(name)
		if !unicode.IsLetter(first) && !unicode.IsDigit(first) {
			e.fail("Invalid register: " + name)
			return false
		}
		if lower := strings.ToLower(name); lower != name {
			name = lower
			r = appendTo(e.registers[name], r)
		}
		e.registers[name] = r
	}
	e.registers[unnamed] = r
	return true
}

// appendTo joins two registers. If either holds lines, so does the result.
func appendTo(old, r Register) Register {
	if old.Text == "" && !old.Lines {
		return r
	}
	sep := ""
	if old.Lines || r.Lines {
		sep = "\n"
	}
	return Register{old.Text + sep + r.Text, old.Lines || r.Lines}
}

// recall reads a register.
func (e *Editor) recall(name string) (Register, bool) {
	if name == "" && e.Clipboard {
		name = "+"
	}
	if name == "" {
		name = unnamed
	}
	if isClipboard(name) {
		if e.clipboard == nil {
			e.fail("No clipboard available")
			return Register{}, false
		}
		s, err := e.clipboard.Read()
		if err != nil {
			e.fail("Clipboard: " + err.Error())
			return Register{}, false
		}
		s, lines := strings.CutSuffix(normalizeBreaks(s), "\n")
		return Register{s, lines}, true
	}
	r, ok := e.registers[strings.ToLower(name)]
	if !ok {
		e.fail("Nothing in register " + name)
	}
	return r, ok
}

// normalizeBreaks makes every line break a "\n". Terminals send pasted ones as
// "\r".
func normalizeBreaks(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
}
