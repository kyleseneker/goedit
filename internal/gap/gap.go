// Package gap has lists that stay fast to change however long they are, as long as
// the changes are near each other or come in order.
package gap

// List is a list with room to spare at the place of the last change. Adding or
// removing something moves only what lies between there and the next change,
// instead of all that comes after. The zero value is an empty list.
type List[T any] struct {
	all  []T // those in the room to spare are zero, so that nothing is kept for them
	at   int // where the room is
	room int
}

// Of returns a list of the items given, which it takes over.
func Of[T any](all []T) List[T] { return List[T]{all: all, at: len(all)} }

// Len returns the number of items.
func (l *List[T]) Len() int { return len(l.all) - l.room }

// At returns item i.
func (l *List[T]) At(i int) T {
	if i >= l.at {
		i += l.room
	}
	return l.all[i]
}

// Set changes item i.
func (l *List[T]) Set(i int, x T) {
	if i >= l.at {
		i += l.room
	}
	l.all[i] = x
}

// All returns every item. They are the list's own, to look at before the next
// change and not to be modified.
func (l *List[T]) All() []T {
	l.move(l.Len())
	return l.all[:l.at:l.at]
}

// Copy returns the items from one up to another, for the caller to keep.
func (l *List[T]) Copy(from, to int) []T {
	out := make([]T, 0, to-from)
	if from < l.at {
		out = append(out, l.all[from:min(to, l.at)]...)
	}
	if to > l.at {
		out = append(out, l.all[max(from, l.at)+l.room:to+l.room]...)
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
	// Once the room is next to what goes, or within it, that can become a part of it.
	l.move(min(max(l.at, from), to))
	clear(l.all[from:l.at])
	clear(l.all[l.at+l.room : to+l.room])
	l.at, l.room = from, l.room+to-from
	if len(with) > l.room {
		l.grow(len(with))
	}
	l.at += copy(l.all[l.at:], with)
	l.room -= len(with)
}

// move brings the room to before item i.
func (l *List[T]) move(i int) {
	switch {
	case i < l.at:
		copy(l.all[i+l.room:], l.all[i:l.at])
		clear(l.all[i:min(i+l.room, l.at)])
	case i > l.at:
		copy(l.all[l.at:], l.all[l.at+l.room:i+l.room])
		clear(l.all[max(i, l.at+l.room) : i+l.room])
	default:
		return // without writing anything, as others may be reading
	}
	l.at = i
}

// grow makes room for n items, and some more so as not to do this each time.
func (l *List[T]) grow(n int) {
	size := l.Len() + n
	all := make([]T, size+size/4+1)
	after := l.all[l.at+l.room:]
	copy(all, l.all[:l.at])
	copy(all[len(all)-len(after):], after)
	l.room += len(all) - len(l.all)
	l.all = all
}
