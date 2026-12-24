// Package fuzzy finds text from a few of its letters, typed in order.
package fuzzy

import (
	"cmp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// What a match is worth. Letters that start a word or follow one another are
// most likely to be what someone had in mind.
const (
	perLetter = 16
	wordStart = 10
	following = 9
	inName    = 4 // after the last slash of a path
	sameCase  = 1
	gap       = 1
	none      = -1 << 30
)

// Match looks for each word of the query in s. A higher score is a better
// match, and at holds the offsets of the characters that matched. Case counts
// only in words with a capital letter.
func Match(query, s string) (score int, at []int, ok bool) {
	var m matcher
	for _, w := range words(query) {
		n, ok := m.match(w, s)
		if !ok {
			return 0, nil, false
		}
		score += n
		at = append(at, m.path(w)...)
	}
	slices.Sort(at)
	return score, slices.Compact(at), true
}

// Filter returns which of n texts match the query, best first. Those that
// match equally well keep their order, after sorting by length if shortest is
// set.
func Filter(query string, n int, shortest bool, text func(int) string) []int {
	type hit struct{ i, score, size int }
	words := words(query)
	parts := min(runtime.GOMAXPROCS(0), n/2000+1)
	found := make([][]hit, parts)
	var wg sync.WaitGroup
	for part := range parts {
		wg.Go(func() {
			var m matcher
			for i := part * n / parts; i < (part+1)*n/parts; i++ {
				s, total, ok := text(i), 0, true
				for _, word := range words {
					score, matched := m.match(word, s)
					if total += score; !matched {
						ok = false
						break
					}
				}
				if ok {
					found[part] = append(found[part], hit{i, total, len(s)})
				}
			}
		})
	}
	wg.Wait()
	hits := slices.Concat(found...)
	if len(words) > 0 {
		slices.SortStableFunc(hits, func(a, b hit) int {
			if a.score != b.score || !shortest {
				return cmp.Compare(b.score, a.score)
			}
			return cmp.Compare(a.size, b.size)
		})
	}
	out := make([]int, len(hits))
	for i, h := range hits {
		out[i] = h.i
	}
	return out
}

// word is a part of a query.
type word struct {
	text    string
	letters []rune
	exact   bool // it has a capital, so case counts
}

func words(query string) []word {
	var all []word
	for _, s := range strings.Fields(norm.NFC.String(query)) {
		all = append(all, word{s, []rune(s), strings.ToLower(s) != s})
	}
	return all
}

// hopeless is a quick test for texts that can't match, which is most of them.
// It doesn't know about those that aren't plain ASCII.
func (w word) hopeless(s string) bool {
	i := 0
	for j := 0; j < len(s) && i < len(w.text); j++ {
		b := s[j]
		if b >= utf8.RuneSelf {
			return false
		}
		if a := w.text[i]; a == b || !w.exact && b >= 'A' && b <= 'Z' && a == b+'a'-'A' {
			i++
		}
	}
	return i < len(w.text)
}

// matcher finds the best way to match a word, keeping its memory for the next.
type matcher struct {
	text    string // what the letters are of
	letters []rune
	lower   []rune // the same without capitals
	at      []int  // where each of them begins
	bonus   []int  // what each is worth for its place
	name    int    // which one follows the last slash

	// Each has a row for every letter of the word and a column for every one
	// of the text, plus one of each for nothing at all.
	ending []int // best score with this letter matched exactly here
	best   []int // best score with this letter matched here or earlier
}

// read takes a text apart. An accent may be part of a letter or come after it,
// depending on where a file was named, so all are made part of it.
func (m *matcher) read(s string) {
	if m.text == s {
		return
	}
	m.text, m.letters, m.at = s, m.letters[:0], m.at[:0]
	switch {
	case plain(s):
		m.letters, m.at = slices.Grow(m.letters, len(s))[:len(s)], slices.Grow(m.at, len(s))[:len(s)]
		for i := range len(s) {
			m.letters[i], m.at[i] = rune(s[i]), i
		}
	case norm.NFC.IsNormalString(s):
		for i, r := range s {
			m.letters, m.at = append(m.letters, r), append(m.at, i)
		}
	default:
		var it norm.Iter
		it.InitString(norm.NFC, s)
		for !it.Done() {
			at := it.Pos()
			for part := it.Next(); len(part) > 0; {
				r, n := utf8.DecodeRune(part)
				m.letters, m.at, part = append(m.letters, r), append(m.at, at), part[n:]
			}
		}
	}

	n := len(m.letters)
	m.lower, m.bonus, m.name = slices.Grow(m.lower[:0], n)[:n], slices.Grow(m.bonus[:0], n)[:n], 0
	was := kindOf('/')
	for i, r := range m.letters {
		low, is, worth := r, kindOf(r), 0
		if is == upper {
			low = unicode.ToLower(r)
		}
		if was == other && is != other || was == lower && is == upper || i == 0 {
			worth = wordStart
		}
		if r == '/' {
			m.name = i + 1
		}
		m.lower[i], m.bonus[i], was = low, worth, is
	}
}

func plain(s string) bool {
	for i := range len(s) {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

type kind byte

const (
	other kind = iota // not part of a word
	lower
	upper
	caseless // a digit, or a letter that comes in only one form
)

var plainKinds = func() (all [utf8.RuneSelf]kind) {
	for r := range rune(utf8.RuneSelf) {
		all[r] = findKind(r)
	}
	return all
}()

func kindOf(r rune) kind {
	if r < utf8.RuneSelf {
		return plainKinds[r]
	}
	return findKind(r)
}

func findKind(r rune) kind {
	switch {
	case unicode.IsLower(r):
		return lower
	case unicode.IsUpper(r):
		return upper
	case unicode.IsLetter(r), unicode.IsDigit(r), unicode.IsMark(r):
		return caseless
	}
	return other
}

func (m *matcher) match(word word, s string) (int, bool) {
	if word.hopeless(s) {
		return 0, false
	}
	m.read(s)
	w := len(m.letters) + 1
	if size := (len(word.letters) + 1) * w; cap(m.best) < size {
		m.ending, m.best = make([]int, size), make([]int, size)
	}
	m.ending, m.best = m.ending[:cap(m.ending)], m.best[:cap(m.best)]
	for j := range w {
		m.ending[j], m.best[j] = none, 0
	}
	letters := m.lower
	if word.exact {
		letters = m.letters
	}
	for i, want := range word.letters {
		row := (i + 1) * w
		lastEnding, lastBest := m.ending[row-w:row], m.best[row-w:row]
		ending, best := m.ending[row:row+w], m.best[row:row+w]
		ending[0], best[0] = none, none
		so := none // the best so far
		for j, r := range letters {
			end := none
			if want == r {
				worth := m.bonus[j]
				end = max(lastBest[j]+worth, lastEnding[j]+max(worth, following)) + perLetter
				if j >= m.name {
					end += inName
				}
				if want == m.letters[j] {
					end += sameCase
				}
			}
			so = max(end, so-gap)
			ending[j+1], best[j+1] = end, so
		}
	}
	row := len(word.letters) * w
	score := slices.Max(m.ending[row : row+w])
	return score, score > none/2 // which leaves room for what is added on the way
}

// path returns the offsets behind the score that match just worked out.
func (m *matcher) path(word word) []int {
	w := len(m.letters) + 1
	at := make([]int, len(word.letters))
	row := len(word.letters) * w
	j := 0
	for k := range w {
		if m.ending[row+k] > m.ending[row+j] {
			j = k
		}
	}
	for i := len(at); i > 0; i-- {
		at[i-1] = m.at[j-1]
		row -= w
		j--
		worth := m.bonus[j]
		if m.ending[row+j]+max(worth, following) >= m.best[row+j]+worth {
			continue
		}
		for m.ending[row+j] != m.best[row+j] && j > 0 {
			j--
		}
	}
	return at
}
