package editor

import (
	"sort"

	"github.com/kyleseneker/goedit/internal/gap"
)

// lineup has things in the order that they come in a text, which stay with their
// lines while that changes. There may be very many, and as many changes, so a change
// only touches what is around it. What comes after that all moves by as many lines,
// which is noted once. That is done for two places, as changes may go back and forth
// between them: where lines are taken from, say, and where they are put.
type lineup[T lined[T]] struct {
	all  gap.List[T]
	a, b slide // in this order, if not at the same place
}

// slide is where things begin to be some lines further down than they say.
type slide struct{ at, by int }

// lined is something on a line.
type lined[T any] interface {
	line() int
	down(by int) T // the same some lines further down
}

// newLineup returns one of the things given, which it takes over.
func newLineup[T lined[T]](all []T) lineup[T] {
	end := slide{at: len(all)}
	return lineup[T]{all: gap.Of(all), a: end, b: end}
}

func (l *lineup[T]) len() int { return l.all.Len() }

func (l *lineup[T]) at(i int) T { return l.all.At(i).down(l.offset(i)) }

// offset returns how much further down the ith is than it says.
func (l *lineup[T]) offset(i int) int {
	by := 0
	if i >= l.a.at {
		by = l.a.by
	}
	if i >= l.b.at {
		by += l.b.by
	}
	return by
}

// below returns which is the first below a line.
func (l *lineup[T]) below(line int) int {
	low, high := 0, l.len()
	for _, i := range [...]int{l.a.at - 1, l.a.at + 1, l.b.at - 1, l.b.at + 1} {
		switch { // most changes are right after an earlier one, so this leaves little
		case i < low || i >= high:
		case l.at(i).line() > line:
			high = i
		default:
			low = i + 1
		}
	}
	return low + sort.Search(high-low, func(i int) bool { return l.at(low+i).line() > line })
}

// replace swaps those from one up to another for others, and moves all that come
// after them some lines down.
func (l *lineup[T]) replace(from, to int, with []T, by int) {
	if by != 0 {
		a, b := gap.Reach(l.a.at, l.b.at, to, to)
		l.move(&l.a, a)
		l.move(&l.b, b)
		if a == to {
			l.a.by += by
		} else {
			l.b.by += by
		}
	}
	for _, s := range []*slide{&l.a, &l.b} {
		if s.at >= to {
			s.at += len(with) - (to - from)
		} else {
			s.at = min(s.at, from)
		}
	}
	for i, x := range with {
		with[i] = x.down(-l.offset(from))
	}
	l.all.Replace(from, to, with...)
}

// move makes a slide begin somewhere else, without that making a difference.
func (l *lineup[T]) move(s *slide, at int) {
	if s.by != 0 {
		for i := at; i < s.at; i++ {
			l.all.Set(i, l.all.At(i).down(-s.by))
		}
		for i := s.at; i < at; i++ {
			l.all.Set(i, l.all.At(i).down(s.by))
		}
	}
	s.at = at
}
