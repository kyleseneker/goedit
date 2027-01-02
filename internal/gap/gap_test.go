package gap

import (
	"math/rand"
	"slices"
	"testing"
)

// check compares a list with what should be in it, and makes sure that there is
// nothing left in the room to spare.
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
	for i, x := range l.all[l.at : l.at+l.room] {
		if x != 0 {
			t.Fatalf("%d is still there, %d into the room", x, i)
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

func BenchmarkRemoveEveryOther(b *testing.B) {
	for b.Loop() {
		l := Of(make([]string, 1_000_000))
		for i := range 500_000 {
			l.Replace(i, i+1)
		}
	}
}
