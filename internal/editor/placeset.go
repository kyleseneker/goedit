package editor

import (
	"cmp"
	"slices"

	"github.com/kyleseneker/goedit/internal/buffer"
)

// placeSet has the places of a list that are in one file, which stay with their text
// while that changes. There may be very many, and as many changes, so a change only
// touches the places around it. The ones further down all move by as many lines,
// which is noted once for all of them.
type placeSet struct {
	in    []*choice // in the order of the text
	above []shared  // down to the last change
	below []shared  // after that, from the end of the file up
	by    int       // how many lines the ones below are further down than they say

	nested bool // some end before one that starts earlier does
	moved  bool // since the choices were told
}

// shared is where one or more places are. Once they are the same, they stay so.
type shared struct {
	span
	first, end int // which of them
}

func newPlaceSet(in []*choice) *placeSet {
	slices.SortStableFunc(in, func(a, b *choice) int { return compare(a.from, b.from) })
	s := &placeSet{in: in, nested: !slices.IsSortedFunc(in, func(a, b *choice) int { return compare(a.to, b.to) })}
	for i, c := range in {
		s.put(shared{span{from: c.from, to: c.to}, i, i + 1})
	}
	return s
}

func compare(a, b buffer.Pos) int {
	return cmp.Or(cmp.Compare(a.Line, b.Line), cmp.Compare(a.Col, b.Col))
}

// put adds what comes after the ones above.
func (s *placeSet) put(p shared) {
	if n := len(s.above); n > 0 && s.above[n-1].span == p.span {
		s.above[n-1].end = p.end
		return
	}
	s.above = append(s.above, p)
}

// down returns the same some lines further down.
func (p shared) down(by int) shared {
	p.from.Line += by
	p.to.Line += by
	return p
}

func (s *placeSet) changed(c buffer.Change) {
	for n := len(s.above) - 1; n >= 0 && s.above[n].from.Line > c.To.Line; n-- {
		s.below, s.above = append(s.below, s.above[n].down(-s.by)), s.above[:n]
	}
	for n := len(s.below) - 1; n >= 0 && s.below[n].from.Line+s.by <= c.To.Line; n-- {
		s.put(s.below[n].down(s.by))
		s.below = s.below[:n]
	}
	s.by += c.End.Line - c.To.Line

	// Above, only the last few can be affected. One that ends where the change starts
	// is, if that only adds something.
	n := len(s.above)
	for n > 0 && (s.nested || c.From.Before(s.above[n-1].to) || c.From == c.To && c.From == s.above[n-1].to) {
		n--
	}
	near := s.above[n:]
	s.above = s.above[:n]
	for _, p := range near { // none is overwritten before its turn
		p.from, p.to = c.Adjust(p.from), c.Adjust(p.to)
		s.put(p)
	}
	s.moved = true
}

// settle tells the choices where their places are now.
func (s *placeSet) settle() {
	if !s.moved {
		return
	}
	s.moved = false
	tell := func(p shared) {
		for _, c := range s.in[p.first:p.end] {
			c.from, c.to = p.from, p.to
		}
	}
	for _, p := range s.above {
		tell(p)
	}
	for _, p := range s.below {
		tell(p.down(s.by))
	}
}
