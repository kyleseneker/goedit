// Package regex finds text by regular expression. It gives the same answers as
// the standard library, but sooner in a large file where few lines match.
package regex

import (
	"regexp"
	"regexp/syntax"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Regex is a regular expression. Lines that lack what every match has in it are
// ruled out without trying to match them, which takes far longer.
type Regex struct {
	*regexp.Regexp
	needs []literal // each match has one of these in it; none if that can't be said
}

// Compile builds one from Go's syntax.
func Compile(s string) (*Regex, error) {
	re, err := regexp.Compile(s)
	if err != nil {
		return nil, err
	}
	tree, _ := syntax.Parse(s, syntax.Perl) // which is what Compile did
	return &Regex{re, needed(tree)}, nil
}

// MustCompile is for what can't be wrong.
func MustCompile(s string) *Regex {
	regexp.MustCompile(s)
	re, _ := Compile(s)
	return re
}

func (re *Regex) canMatch(s string) bool {
	for _, l := range re.needs {
		if l.in(s) {
			return true
		}
	}
	return len(re.needs) == 0
}

// MatchString reports whether there is a match in s.
func (re *Regex) MatchString(s string) bool { return re.canMatch(s) && re.Regexp.MatchString(s) }

// FindStringIndex returns where the first match in s is, or nil.
func (re *Regex) FindStringIndex(s string) []int {
	if !re.canMatch(s) {
		return nil
	}
	return re.Regexp.FindStringIndex(s)
}

// FindAllStringIndex returns where the first n matches in s are, or all if n is
// below 0.
func (re *Regex) FindAllStringIndex(s string, n int) [][]int {
	if !re.canMatch(s) {
		return nil
	}
	return re.Regexp.FindAllStringIndex(s, n)
}

// FindAllStringSubmatchIndex does the same, and says where the groups are too.
func (re *Regex) FindAllStringSubmatchIndex(s string, n int) [][]int {
	if !re.canMatch(s) {
		return nil
	}
	return re.Regexp.FindAllStringSubmatchIndex(s, n)
}

// literal is text that is to be found as it is, or in capitals or not. In that
// case it is in ASCII, and in small letters.
type literal struct {
	text string
	fold bool

	at   int      // the character in it that is likely to be the rarest
	odd  []string // the characters outside ASCII that are a capital or small form of one of its letters
	both string   // that character, as a small letter and a capital
}

// commonness has letters from the most common to the rarest. Spaces and digits
// are in many lines too.
const commonness = " etaoinsrhldcumfpgwybvkxjqz0123456789"

func newLiteral(s string, fold bool) literal {
	l := literal{text: s, fold: fold}
	if !fold {
		return l
	}
	l.text = strings.ToLower(s)
	rarest := -1
	for i := range len(l.text) {
		rank := strings.IndexByte(commonness, l.text[i])
		if rank < 0 {
			rank = len(commonness)
		}
		if rank > rarest {
			rarest, l.at = rank, i
		}
	}
	l.both = l.text[l.at : l.at+1]
	if upper := strings.ToUpper(l.both); upper != l.both {
		l.both += upper
	}
	for small, odd := range map[string]string{"s": "ſ", "k": "\u212a"} { // the Kelvin sign
		if strings.Contains(l.text, small) {
			l.odd = append(l.odd, odd)
		}
	}
	return l
}

// in reports whether s has the literal in it. It may be wrong about that, but
// not if it says no.
func (l literal) in(s string) bool {
	if !l.fold {
		return strings.Contains(s, l.text)
	}
	after := len(l.text) - l.at
	for i := range len(l.both) {
		for at := l.at; at+after <= len(s); at++ {
			next := strings.IndexByte(s[at:], l.both[i])
			if next < 0 {
				break
			}
			if at += next; at+after <= len(s) && strings.EqualFold(s[at-l.at:at+after], l.text) {
				return true
			}
		}
	}
	for _, odd := range l.odd {
		if strings.Contains(s, odd) {
			return true
		}
	}
	return false
}

// needed returns literals of which each match has at least one in it, or none if
// it can do without.
func needed(re *syntax.Regexp) []literal {
	switch re.Op {
	case syntax.OpLiteral:
		if s, fold := plain(re.Rune, re.Flags&syntax.FoldCase != 0); s != "" {
			return []literal{newLiteral(s, fold)}
		}
	case syntax.OpCapture, syntax.OpPlus:
		return needed(re.Sub[0])
	case syntax.OpRepeat:
		if re.Min > 0 {
			return needed(re.Sub[0])
		}
	case syntax.OpConcat:
		var best []literal
		for _, sub := range re.Sub {
			if l := needed(sub); shortest(l) > shortest(best) {
				best = l
			}
		}
		return best
	case syntax.OpAlternate:
		const most = 8 // more would take as long as matching
		var all []literal
		for _, sub := range re.Sub {
			l := needed(sub)
			if all = append(all, l...); len(l) == 0 || len(all) > most {
				return nil
			}
		}
		return all
	}
	return nil
}

// shortest returns the length of the shortest literal. A long one is in fewer
// lines.
func shortest(all []literal) int {
	n := 0
	for i, l := range all {
		if i == 0 || len(l.text) < n {
			n = len(l.text)
		}
	}
	return n
}

// plain returns the longest part of a literal that can be looked for byte by
// byte, and whether capitals make a difference to it.
func plain(runes []rune, fold bool) (string, bool) {
	var longest, part string
	letters := false
	for _, r := range runes {
		// An invalid byte counts as RuneError, whatever it is.
		if r == utf8.RuneError || fold && r > unicode.MaxASCII {
			part = ""
			continue
		}
		if part += string(r); len(part) > len(longest) {
			longest = part
		}
		letters = letters || unicode.IsLetter(r)
	}
	return longest, fold && letters
}
