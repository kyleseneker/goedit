package editor

import (
	"math/big"
	"regexp"
	"strings"

	"github.com/kyleseneker/goedit/internal/buffer"
	"github.com/kyleseneker/goedit/internal/text"
)

// numbers matches what Ctrl-A and Ctrl-X can change.
var numbers = regexp.MustCompile(`0[xX][0-9a-fA-F]+|0[bB][01]+|-?[0-9]+`)

func numberActions() map[string]action {
	return map[string]action{
		"<C-a>":  {run: addHere(1), visual: addToSelected(1, false)},
		"<C-x>":  {run: addHere(-1), visual: addToSelected(-1, false)},
		"g<C-a>": {visual: addToSelected(1, true)},
		"g<C-x>": {visual: addToSelected(-1, true)},
	}
}

const (
	noNumber  = "There is no number here"
	belowZero = "That would go below zero"
)

// addHere adds to the number at the cursor, or the next one in the line.
func addHere(sign int) func(*Editor, *View, command) {
	return func(e *Editor, v *View, c command) {
		line, n := v.line(), v.Cursor.Line
		for _, m := range numbers.FindAllStringIndex(line, -1) {
			if m[1] <= v.Cursor.Col {
				continue
			}
			from := m[0] + minus(line, m[0])
			sum, ok := add(line[from:m[1]], sign*c.times())
			if !ok {
				e.fail(belowZero)
				return
			}
			v.Replace(buffer.Pos{Line: n, Col: from}, buffer.Pos{Line: n, Col: m[1]}, sum)
			v.moveTo(buffer.Pos{Line: n, Col: from + len(sum) - 1})
			return
		}
		e.fail(noNumber)
	}
}

// addToSelected adds to the first number that is selected in each line. If rise
// is set, it adds more to each than to the one before, which makes a list count
// up.
func addToSelected(sign int, rise bool) func(*Editor, *View, command) {
	return func(e *Editor, v *View, c command) {
		from, to := buffer.Order(v.Clamp(v.anchor), v.Cursor)
		var all []span // the part of each line that is selected
		for n := from.Line; n <= to.Line; n++ {
			if a, b, ok := e.SelectedIn(v, n); ok {
				all = append(all, span{from: buffer.Pos{Line: n, Col: a}, to: buffer.Pos{Line: n, Col: min(b, len(v.Line(n)))}})
			}
		}
		if len(all) > 0 {
			from = all[0].from
		}
		e.stopVisual()
		v.Begin(from)
		defer v.Commit()
		found, by := false, 0
		for _, s := range all {
			line := v.Line(s.from.Line)
			m := numbers.FindStringIndex(line[s.from.Col:s.to.Col])
			if m == nil {
				continue
			}
			found = true
			if by += sign * c.times(); !rise {
				by = sign * c.times()
			}
			s.from.Col, s.to.Col = s.from.Col+m[0], s.from.Col+m[1]
			s.from.Col += minus(line, s.from.Col)
			sum, ok := add(line[s.from.Col:s.to.Col], by)
			if !ok {
				e.fail(belowZero) // but the others are fine
				continue
			}
			v.Replace(s.from, s.to, sum)
		}
		if v.moveTo(from); !found {
			e.fail(noNumber)
		}
	}
}

// minus returns 1 if there is a "-" at a place in a line that isn't the sign of
// a number, but stands between two things, as in "2026-01-05" or "n-1".
func minus(line string, at int) int {
	if line[at] != '-' || at == 0 {
		return 0
	}
	before := text.Prev(line, at)
	if text.ClassOf(line, before, false) == text.Word || strings.Contains(closers, line[before:at]) {
		return 1
	}
	return 0
}

// add returns the sum of a number, as it is written, and another. It keeps
// zeros at the start and the way that hexadecimal and binary ones are written,
// neither of which can be negative.
func add(s string, by int) (string, bool) {
	prefix, digits, base := "", s, 10
	if len(s) > 2 && s[0] == '0' && s[1] > '9' {
		prefix, digits, base = s[:2], s[2:], 16
		if s[1]|0x20 == 'b' {
			base = 2
		}
	}
	n, _ := new(big.Int).SetString(digits, base) // which has digits and nothing else
	n.Add(n, big.NewInt(int64(by)))
	if base != 10 && n.Sign() < 0 {
		return s, false
	}
	sign, digits := "", strings.TrimPrefix(digits, "-")
	if n.Sign() < 0 {
		sign = "-"
	}
	sum := n.Abs(n).Text(base)
	if digits != strings.ToLower(digits) {
		sum = strings.ToUpper(sum)
	}
	if digits[0] == '0' || base != 10 {
		sum = strings.Repeat("0", max(0, len(digits)-len(sum))) + sum
	}
	return sign + prefix + sum, true
}
