package gap

import (
	"math/rand"
	"slices"
	"testing"
)

// check compares a list with what should be in it, and makes sure that the room to
// spare is in order, with nothing left in it.
func check(t *testing.T, l *List[int], want []int) {
	t.Helper()
	if l.Len() != len(want) {
		t.Fatalf("%d items, want %d", l.Len(), len(want))
	}
	for i, x := range want {
		if l.At(i) != x {
			t.Fatalf("item %d is %d, want %d", i, l.At(i), x)
		}
	}
	if l.a.at < 0 || l.a.at > l.b.at || l.b.at > l.Len() || l.a.size < 0 || l.b.size < 0 {
		t.Fatalf("there is room at %v and %v of %d items", l.a, l.b, l.Len())
	}
	second := l.b.at + l.a.size
	for _, room := range [][]int{l.all[l.a.at : l.a.at+l.a.size], l.all[second : second+l.b.size]} {
		for i, x := range room {
			if x != 0 {
				t.Fatalf("%d is still there, %d into the room", x, i)
			}
		}
	}
}

func TestReplace(t *testing.T) {
	type step struct {
		from, to int
		with     []int
	}
	tests := []struct {
		name  string
		steps []step
		want  []int
	}{
		{"nothing", nil, []int{1, 2, 3, 4, 5}},
		{"add at the start", []step{{0, 0, []int{8, 9}}}, []int{8, 9, 1, 2, 3, 4, 5}},
		{"add in the middle", []step{{2, 2, []int{9}}}, []int{1, 2, 9, 3, 4, 5}},
		{"add at the end", []step{{5, 5, []int{9}}}, []int{1, 2, 3, 4, 5, 9}},
		{"remove", []step{{1, 3, nil}}, []int{1, 4, 5}},
		{"remove everything", []step{{0, 5, nil}}, []int{}},
		{"and start again", []step{{0, 5, nil}, {0, 0, []int{7}}}, []int{7}},
		{"as many", []step{{1, 3, []int{8, 9}}}, []int{1, 8, 9, 4, 5}},
		{"as many, on both sides of the room", []step{{2, 3, nil}, {1, 3, []int{8, 9}}}, []int{1, 8, 9, 5}},
		{"fewer", []step{{1, 4, []int{9}}}, []int{1, 9, 5}},
		{"more", []step{{1, 2, []int{7, 8, 9}}}, []int{1, 7, 8, 9, 3, 4, 5}},
		{"one after the other", []step{{0, 1, nil}, {1, 2, nil}, {2, 3, nil}}, []int{2, 4}},
		{"backward", []step{{4, 5, nil}, {2, 3, nil}, {0, 1, nil}}, []int{2, 4}},
		{"around the room", []step{{2, 3, nil}, {1, 3, nil}}, []int{1, 5}},
		{"into the room", []step{{1, 4, nil}, {1, 1, []int{7, 8}}}, []int{1, 7, 8, 5}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := Of([]int{1, 2, 3, 4, 5})
			for _, s := range tt.steps {
				l.Replace(s.from, s.to, s.with...)
			}
			check(t, &l, tt.want)
			if got := l.All(); !slices.Equal(got, tt.want) {
				t.Errorf("All gives %v, want %v", got, tt.want)
			}
			check(t, &l, tt.want)
		})
	}
}

func TestZeroValue(t *testing.T) {
	var l List[int]
	check(t, &l, nil)
	l.Replace(0, 0, 1, 2)
	check(t, &l, []int{1, 2})
}

// Whatever is done to it, a list must hold the same as a slice does.
func TestLikeASlice(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	var l List[int]
	var want []int
	for n := 1; n < 20_000; n++ {
		from := r.Intn(len(want) + 1)
		to := min(from+r.Intn(4), len(want))
		switch {
		case r.Intn(500) == 0:
			from, to = 0, len(want)
		case r.Intn(3) == 0 && from < len(want):
			l.Set(from, n)
			want[from] = n
			continue
		}
		with := slices.Repeat([]int{n}, r.Intn(5))
		l.Replace(from, to, with...)
		want = slices.Replace(want, from, to, with...)
		check(t, &l, want)
		if got := l.Copy(from, len(want)); !slices.Equal(got, want[from:]) {
			t.Fatalf("Copy from %d gives %v, want %v", from, got, want[from:])
		}
		if got := l.Copy(0, from); !slices.Equal(got, want[:from]) {
			t.Fatalf("Copy up to %d gives %v, want %v", from, got, want[:from])
		}
		if r.Intn(10) == 0 && !slices.Equal(l.All(), want) {
			t.Fatalf("All gives %v, want %v", l.All(), want)
		}
	}
}

// What All returns may be added to without that ending up in the list, and a copy
// has nothing to do with it at all.
func TestApart(t *testing.T) {
	l := Of([]int{1, 2, 3})
	l.Replace(1, 2)
	_ = append(l.All(), 9)
	l.Copy(0, 2)[0] = 9
	check(t, &l, []int{1, 3})
}

func TestOutOfRange(t *testing.T) {
	l := Of([]int{1, 2, 3})
	l.Replace(1, 2)
	for _, i := range []int{-1, 2, 3} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("there is an item %d", i)
				}
			}()
			l.At(i)
		}()
	}
}

func TestReach(t *testing.T) {
	tests := []struct {
		name           string
		a, b, from, to int
		wantA, wantB   int
	}{
		{"before both", 5, 9, 1, 2, 2, 9},
		{"after both", 5, 9, 11, 12, 5, 11},
		{"nearer to the first", 1, 9, 3, 4, 3, 7},
		{"nearer to the second", 1, 9, 6, 7, 3, 7},
		{"the first is there", 5, 9, 4, 5, 5, 9},
		{"the second is there", 5, 9, 9, 9, 5, 9},
		{"both are", 5, 9, 1, 12, 5, 9},
		{"both are at the same place", 5, 5, 7, 7, 5, 7},
	}
	for _, tt := range tests {
		if a, b := Reach(tt.a, tt.b, tt.from, tt.to); a != tt.wantA || b != tt.wantB {
			t.Errorf("%s: got %d and %d, want %d and %d", tt.name, a, b, tt.wantA, tt.wantB)
		}
	}
}

// Going back and forth between two places mustn't take the whole way each time, also
// while one of them is moving along.
func TestBackAndForth(t *testing.T) {
	const n = 1000
	there := func(i int) int { return i }
	tests := []struct {
		name     string
		from, to func(i int) int // where an item is taken from, and put
	}{
		{"to the start", there, func(int) int { return 0 }},
		{"to the end", func(int) int { return 0 }, func(int) int { return n - 1 }},
		{"from the end", func(int) int { return n - 1 }, there},
		{"from both ends", there, func(i int) int { return n - 1 - i }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l, far := Of(make([]int, n)), 0
			replace := func(from, to int, with ...int) {
				a, b := l.a.at, l.b.at
				l.Replace(from, to, with...)
				far += max(a-l.a.at, l.a.at-a) + max(b-l.b.at, l.b.at-b)
			}
			for i := range n {
				x := l.At(tt.from(i))
				replace(tt.from(i), tt.from(i)+1)
				replace(tt.to(i), tt.to(i), x)
			}
			if far > 10*n {
				t.Errorf("the room moved past %d items, for %d changes", far, 2*n)
			}
		})
	}
}

// What is left over where items were taken out isn't kept for good.
func TestRoomIsGivenUp(t *testing.T) {
	l := Of(make([]int, 100))
	for range 100_000 {
		l.Replace(99, 100)
		l.Replace(0, 0, 1)
	}
	if len(l.all) > 200 {
		t.Errorf("100 items take up the place of %d", len(l.all))
	}
}

func BenchmarkMoveEveryOther(b *testing.B) {
	for b.Loop() {
		l := Of(make([]string, 1_000_000))
		for i := range 500_000 {
			l.Replace(2*i, 2*i+1)
			l.Replace(0, 0, "")
		}
	}
}

func BenchmarkRemoveEveryOther(b *testing.B) {
	for b.Loop() {
		l := Of(make([]string, 1_000_000))
		for i := range 500_000 {
			l.Replace(i, i+1)
		}
	}
}
