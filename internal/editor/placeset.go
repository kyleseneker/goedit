package editor

import (
	"cmp"
	"slices"

	"github.com/kyleseneker/goedit/internal/buffer"
)

// placeSet has the places of a list that are in one file, which stay with their text
// while that changes.
type placeSet struct {
	in     []*choice // in the order of the text
	places lineup[shared]
	near   []shared // those around a change, kept so as not to need another each time

	nested bool // some end before one that starts earlier does
	moved  bool // since the choices were told
}

// shared is where one or more places are. Once they are the same, they stay so.
type shared struct {
	span
	first, end int // which of them
}

func (p shared) line() int { return p.from.Line }

func (p shared) down(by int) shared {
	p.from.Line += by
	p.to.Line += by
	return p
}

func newPlaceSet(in []*choice) *placeSet {
	slices.SortStableFunc(in, func(a, b *choice) int { return compare(a.from, b.from) })
	s := &placeSet{in: in, nested: !slices.IsSortedFunc(in, func(a, b *choice) int { return compare(a.to, b.to) })}
	var all []shared
	for i, c := range in {
		all = addPlace(all, shared{span{from: c.from, to: c.to}, i, i + 1})
	}
	s.places = newLineup(all)
	return s
}

func compare(a, b buffer.Pos) int {
	return cmp.Or(cmp.Compare(a.Line, b.Line), cmp.Compare(a.Col, b.Col))
}

// addPlace adds what comes after the others.
func addPlace(all []shared, p shared) []shared {
	if n := len(all); n > 0 && all[n-1].span == p.span {
		all[n-1].end = p.end
		return all
	}
	return append(all, p)
}

func (s *placeSet) changed(c buffer.Change) {
	// Of those that don't start below the change, only the last few can be affected.
	// One that ends where it starts is, if it only adds something.
	to := s.places.below(c.To.Line)
	from := to
	for from > 0 {
		end := s.places.at(from - 1).to
		if !s.nested && !c.From.Before(end) && (c.From != c.To || c.From != end) {
			break
		}
		from--
	}
	from = max(0, from-1) // another one may now be at the same place as this
	s.near = s.near[:0]
	for i := from; i < to; i++ {
		p := s.places.at(i)
		p.from, p.to = c.Adjust(p.from), c.Adjust(p.to)
		s.near = addPlace(s.near, p)
	}
	s.places.replace(from, to, s.near, c.End.Line-c.To.Line)
	s.moved = true
}

// settle tells the choices where their places are now.
func (s *placeSet) settle() {
	if !s.moved {
		return
	}
	s.moved = false
	for i := range s.places.len() {
		p := s.places.at(i)
		for _, c := range s.in[p.first:p.end] {
			c.from, c.to = p.from, p.to
		}
	}
}
