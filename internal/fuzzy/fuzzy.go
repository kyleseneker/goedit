// Package fuzzy finds text from a few of its letters, typed in order.
package fuzzy

import (
	"cmp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"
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
	for _, word := range strings.Fields(query) {
		n, ok := m.match(word, s)
		if !ok {
			return 0, nil, false
		}
		score += n
		at = append(at, m.path(word, s)...)
	}
	slices.Sort(at)
	return score, slices.Compact(at), true
}

// Filter returns which of n texts match the query, best first. Those that
// match equally well keep their order, after sorting by length if shortest is
// set.
func Filter(query string, n int, shortest bool, text func(int) string) []int {
	type hit struct{ i, score, size int }
	words := strings.Fields(query)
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

// matcher finds the best way to match a word, keeping its memory for the next.
type matcher struct {
	// Each has a row for every letter of the word and a column for every byte
	// of the text, plus one of each for nothing at all.
	ending []int // best score with this letter matched exactly here
	best   []int // best score with this letter matched here or earlier
}

func (m *matcher) match(word, s string) (int, bool) {
	exact := strings.ToLower(word) != word
	if !contains(word, s, exact) {
		return 0, false
	}
	w := len(s) + 1
	if size := (len(word) + 1) * w; cap(m.best) < size {
		m.ending, m.best = make([]int, size), make([]int, size)
	}
	m.ending, m.best = m.ending[:cap(m.ending)], m.best[:cap(m.best)]
	for j := range w {
		m.ending[j], m.best[j] = none, 0
	}
	name := strings.LastIndexByte(s, '/') + 1
	for i := 1; i <= len(word); i++ {
		row := i * w
		m.ending[row], m.best[row] = none, none
		for j := 1; j < w; j++ {
			end := none
			if same(word[i-1], s[j-1], exact) {
				worth := bonus(s, j-1)
				end = max(m.best[row-w+j-1]+worth, m.ending[row-w+j-1]+max(worth, following)) + perLetter
				if j-1 >= name {
					end += inName
				}
				if word[i-1] == s[j-1] {
					end += sameCase
				}
			}
			m.ending[row+j], m.best[row+j] = end, max(end, m.best[row+j-1]-gap)
		}
	}
	row := len(word) * w
	return slices.Max(m.ending[row : row+w]), true
}

// path returns the offsets behind the score that match just worked out.
func (m *matcher) path(word, s string) []int {
	w := len(s) + 1
	at := make([]int, len(word))
	row := len(word) * w
	j := 0
	for k := range w {
		if m.ending[row+k] > m.ending[row+j] {
			j = k
		}
	}
	for i := len(word); i > 0; i-- {
		at[i-1] = j - 1
		for at[i-1] > 0 && !utf8.RuneStart(s[at[i-1]]) {
			at[i-1]-- // point at whole characters
		}
		row -= w
		j--
		worth := bonus(s, j)
		if m.ending[row+j]+max(worth, following) >= m.best[row+j]+worth {
			continue
		}
		for m.ending[row+j] != m.best[row+j] && j > 0 {
			j--
		}
	}
	return at
}

// contains is a quick test for whether word can match at all.
func contains(word, s string, exact bool) bool {
	i := 0
	for j := 0; j < len(s) && i < len(word); j++ {
		if same(word[i], s[j], exact) {
			i++
		}
	}
	return i == len(word)
}

func same(a, b byte, exact bool) bool {
	return a == b || !exact && b >= 'A' && b <= 'Z' && a == b+'a'-'A'
}

func bonus(s string, i int) int {
	if i == 0 {
		return wordStart
	}
	was, is := s[i-1], s[i]
	switch {
	case !letter(was) && letter(is), was >= 'a' && was <= 'z' && is >= 'A' && is <= 'Z':
		return wordStart
	}
	return 0
}

func letter(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' || b >= utf8.RuneSelf
}
