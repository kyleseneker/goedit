package editor

import (
	"math/rand"
	"slices"
	"testing"
)

// However it is changed, a lineup must have the same as if each thing were moved by
// itself, which takes longer.
func TestLineup(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	for range 300 {
		var want []aLine
		for n := range r.Intn(40) {
			want = append(want, aLine(10*n))
		}
		l := newLineup(slices.Clone(want))
		for range 60 {
			from := r.Intn(len(want) + 1)
			to := min(from+r.Intn(3), len(want))
			with := slices.Clone(want[from:to]) // some of these, and maybe one twice
			if with = with[:r.Intn(len(with)+1)]; len(with) > 0 && r.Intn(3) == 0 {
				with = append(with, with[len(with)-1])
			}
			by := r.Intn(4) // none is before another after this
			want = slices.Replace(want, from, to, with...)
			for i := from + len(with); i < len(want); i++ {
				want[i] += aLine(by)
			}
			l.replace(from, to, with, by)

			got := make([]aLine, l.len())
			for i := range got {
				got[i] = l.at(i)
			}
			if !slices.Equal(got, want) {
				t.Fatalf("got %v, want %v", got, want)
			}
			line := r.Intn(450)
			if got, want := l.below(line), len(want)-below(want, line); got != want {
				t.Fatalf("below line %d is thing %d, want %d", line, got, want)
			}
		}
	}
}

// below counts the lines below one.
func below(lines []aLine, line int) (n int) {
	for _, x := range lines {
		if int(x) > line {
			n++
		}
	}
	return n
}

// Changes that go back and forth between two places mustn't touch all there is
// between them each time.
func TestLineupBackAndForth(t *testing.T) {
	const n = 1000
	tests := []struct {
		name  string
		other int // where lines are put that are taken from further and further down
	}{
		{"start", 0},
		{"middle", n / 2},
		{"end", n},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l, far := newLineup(make([]aLine, n)), 0
			move := func(at, by int) {
				a, b := l.a.at, l.b.at
				l.replace(at, at, nil, by)
				far += max(a-l.a.at, l.a.at-a) + max(b-l.b.at, l.b.at-b)
			}
			for i := range n {
				move(i, -1)
				move(tt.other, 1)
			}
			if far > 10*n {
				t.Errorf("passed %d things, for %d changes", far, 2*n)
			}
			if first, last := l.at(0), l.at(n-1); tt.other == n && (first != -1 || last != -n) {
				t.Errorf("the first is on line %d, and the last on %d", first, last)
			}
		})
	}
}
