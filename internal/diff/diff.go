// Package diff finds the lines that differ between two versions of a text.
package diff

import "slices"

// Hunk says that some lines of the old text, from OldFrom up to OldTo, were
// replaced by those of the new one from NewFrom up to NewTo. Either may be
// empty, but not both.
type Hunk struct{ OldFrom, OldTo, NewFrom, NewTo int }

// maxEdits limits how many lines may have been added and removed. Beyond that,
// everything from the first difference to the last counts as one, since finding
// out more would take too long.
const maxEdits = 1000

// Lines returns the differences between two texts, in order.
func Lines(old, new []string) []Hunk {
	start := 0
	for start < len(old) && start < len(new) && old[start] == new[start] {
		start++
	}
	a, b := old[start:], new[start:]
	for len(a) > 0 && len(b) > 0 && a[len(a)-1] == b[len(b)-1] {
		a, b = a[:len(a)-1], b[:len(b)-1]
	}
	found := compare(a, b)
	for i := range found {
		found[i] = found[i].down(start)
	}
	var hunks []Hunk
	for i, h := range found {
		// Lines that were added or removed next to others like them could be
		// any of those. The last are usually what a person would say.
		endOld, endNew := len(old), len(new)
		if i+1 < len(found) {
			endOld, endNew = found[i+1].OldFrom, found[i+1].NewFrom
		}
		for h.OldTo < endOld && h.NewTo < endNew &&
			(h.OldFrom == h.OldTo && new[h.NewFrom] == new[h.NewTo] || h.NewFrom == h.NewTo && old[h.OldFrom] == old[h.OldTo]) {
			h = h.down(1)
		}
		hunks = add(hunks, h)
	}
	return hunks
}

// Follow returns where a line of the old text is in the new one. For one that was
// replaced, that is the line in its place.
func Follow(hunks []Hunk, line int) int {
	by := 0
	for _, h := range hunks {
		if line < h.OldFrom {
			break
		}
		if line < h.OldTo {
			return h.NewFrom + min(line-h.OldFrom, max(0, h.NewTo-h.NewFrom-1))
		}
		by = h.NewTo - h.OldTo
	}
	return line + by
}

// down returns a hunk of the same size n lines further on.
func (h Hunk) down(n int) Hunk {
	return Hunk{h.OldFrom + n, h.OldTo + n, h.NewFrom + n, h.NewTo + n}
}

// add appends a hunk, joining it to the last if they touch.
func add(hunks []Hunk, h Hunk) []Hunk {
	if n := len(hunks); n > 0 && hunks[n-1].OldTo == h.OldFrom && hunks[n-1].NewTo == h.NewFrom {
		hunks[n-1].OldTo, hunks[n-1].NewTo = h.OldTo, h.NewTo
		return hunks
	}
	return append(hunks, h)
}

// compare finds the fewest lines to remove from a and add from b that turn one
// into the other, with the algorithm by Eugene Myers. See
// http://www.xmailserver.org/diff2.pdf.
func compare(a, b []string) []Hunk {
	if len(a) == 0 && len(b) == 0 {
		return nil
	}
	whole := []Hunk{{0, len(a), 0, len(b)}}
	if len(a) == 0 || len(b) == 0 {
		return whole
	}
	// far[k] is how much of a can be used up on diagonal k, which is where
	// k more lines of a than of b have been.
	limit := min(len(a)+len(b), maxEdits)
	offset := limit + 1
	far := make([]int, 2*offset+1)
	var history [][]int // the part of far that each step started from
	for d := 0; d <= limit; d++ {
		history = append(history, slices.Clone(far[offset-d-1:offset+d+2]))
		for k := -d; k <= d; k += 2 {
			x := far[offset+k-1] + 1
			if k == -d || k != d && far[offset+k-1] < far[offset+k+1] {
				x = far[offset+k+1]
			}
			for x < len(a) && x-k < len(b) && a[x] == b[x-k] {
				x++
			}
			far[offset+k] = x
			if x >= len(a) && x-k >= len(b) {
				return trace(history, len(a), len(b))
			}
		}
	}
	return whole
}

// trace follows the steps of compare back from the end.
func trace(history [][]int, x, y int) []Hunk {
	var steps []Hunk // of a single line each
	for d := len(history) - 1; d > 0; d-- {
		far, middle := history[d], d+1
		k := x - y
		if k == -d || k != d && far[middle+k-1] < far[middle+k+1] {
			x = far[middle+k+1]
			y = x - k - 1
			steps = append(steps, Hunk{x, x, y, y + 1})
		} else {
			x = far[middle+k-1]
			y = x - k + 1
			steps = append(steps, Hunk{x, x + 1, y, y})
		}
	}
	var hunks []Hunk
	for _, s := range slices.Backward(steps) {
		hunks = add(hunks, s)
	}
	return hunks
}
