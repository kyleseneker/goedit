// Package gap has lists that stay fast to change however long they are, as long as
// the changes are near each other, come in order, or go back and forth between two
// places.
package gap

// List is a list with room to spare at two places, where it was changed before.
// Adding or removing something moves only what lies between there and the next
// change, instead of all that comes after. The zero value is an empty list.
type List[T any] struct {
	all  []T  // those in the room to spare are zero, so that nothing is kept for them
	a, b room // in this order, if not at the same place
}

type room struct {
	at   int // the item that it comes before
	size int
}

// Of returns a list of the items given, which it takes over.
func Of[T any](all []T) List[T] {
	end := room{at: len(all)}
	return List[T]{all: all, a: end, b: end}
}

// Len returns the number of items.
func (l *List[T]) Len() int { return len(l.all) - l.a.size - l.b.size }

// At returns item i.
func (l *List[T]) At(i int) T { return l.all[l.index(i)] }

// Set changes item i.
func (l *List[T]) Set(i int, x T) { l.all[l.index(i)] = x }

func (l *List[T]) index(i int) int {
	if i < l.a.at {
		return i
	}
	if i < l.b.at {
		return i + l.a.size
	}
	return i + l.a.size + l.b.size
}

// parts returns the items from one up to another, as the room divides them.
func (l *List[T]) parts(from, to int) [3][]T {
	part := func(start, end, before int) []T {
		if start, end = max(start, from), min(end, to); start >= end {
			return nil
		}
		return l.all[start+before : end+before]
	}
	return [3][]T{
		part(0, l.a.at, 0),
		part(l.a.at, l.b.at, l.a.size),
		part(l.b.at, to, l.a.size+l.b.size),
	}
}

// All returns every item. They are the list's own, to look at before the next
// change and not to be modified.
func (l *List[T]) All() []T {
	n := l.Len()
	l.moveB(n)
	l.moveA(n)
	return l.all[:n:n]
}

// Copy returns the items from one up to another, for the caller to keep.
func (l *List[T]) Copy(from, to int) []T {
	out := make([]T, 0, to-from)
	for _, part := range l.parts(from, to) {
		out = append(out, part...)
	}
	return out
}

// Replace swaps the items from one up to another for others.
func (l *List[T]) Replace(from, to int, with ...T) {
	if len(with) == to-from {
		for i, x := range with {
			l.Set(from+i, x)
		}
		return
	}
	a, b := Reach(l.a.at, l.b.at, from, to)
	l.moveA(a)
	l.moveB(b)
	l.remove(from, to)
	l.add(from, with)
}

// Reach says where to move a or b, which isn't before it, for one of them to be
// somewhere from one place up to another.
//
// If that is between them, both come closer until one is there. If only the nearest
// did, it might have to go back and forth for very long while the other stays where
// it is. This way they never go more than about twice as far as they would have to if
// all the places to come were known. It is called "double coverage".
func Reach(a, b, from, to int) (int, int) {
	switch {
	case to < a:
		return to, b
	case from > b:
		return a, from
	case a < from && to < b:
		by := min(from-a, b-to)
		return a + by, b - by
	}
	return a, b
}

// remove turns items into room, next to what there is.
func (l *List[T]) remove(from, to int) {
	for _, part := range l.parts(from, to) {
		clear(part)
	}
	if l.a.at < from {
		l.b.at, l.b.size = from, l.b.size+to-from
		return
	}
	first := min(l.b.at, to) - from // as many go to a, and any others to b
	l.a.at, l.a.size = from, l.a.size+first
	l.b.at, l.b.size = l.b.at-first, l.b.size+to-from-first
}

// add puts items where one of the rooms is, whether or not it is large enough.
func (l *List[T]) add(at int, items []T) {
	n := len(items)
	if l.a.at == at {
		if n > l.a.size {
			l.grow(&l.a, &l.b, n)
		}
		copy(l.all[at:], items)
		l.a.at, l.a.size = at+n, l.a.size-n
	} else {
		if n > l.b.size {
			l.grow(&l.b, &l.a, n)
		}
		copy(l.all[at+l.a.size:], items)
		l.b.size -= n
	}
	l.b.at += n
}

// moveA brings the first room to before an item that isn't beyond the second.
func (l *List[T]) moveA(at int) { l.move(&l.a, at, 0) }

// moveB brings the second room to before an item that the first isn't beyond.
func (l *List[T]) moveB(at int) { l.move(&l.b, at, l.a.size) }

// move brings a room to before an item. There is some other room before both.
func (l *List[T]) move(r *room, at, before int) {
	from, to := r.at+before, at+before
	switch {
	case to < from:
		copy(l.all[to+r.size:], l.all[to:from])
		clear(l.all[to:min(to+r.size, from)])
	case to > from:
		copy(l.all[from:], l.all[from+r.size:to+r.size])
		clear(l.all[max(to, from+r.size) : to+r.size])
	default:
		return // without writing anything, as others may be reading
	}
	r.at = at
}

// grow makes a room large enough for n items, and some more so as not to do this
// each time. The other one gives up what it has beyond that.
func (l *List[T]) grow(r, other *room, n int) {
	parts := l.parts(0, l.Len())
	more := (l.Len() + n) / 4
	all := make([]T, l.Len()+n+more+min(other.size, more))
	r.size, other.size = n+more, min(other.size, more)
	l.all = all
	for i, part := range l.parts(0, l.Len()) {
		copy(part, parts[i])
	}
}
