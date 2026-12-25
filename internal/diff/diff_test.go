package diff

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestLines(t *testing.T) {
	tests := []struct{ name, old, new, want string }{
		{"same", "a b c", "a b c", "[]"},
		{"nothing", "", "", "[]"},
		{"from nothing", "", "a b", "[{0 0 0 2}]"},
		{"to nothing", "a b", "", "[{0 2 0 0}]"},
		{"added at the start", "b c", "a b c", "[{0 0 0 1}]"},
		{"added", "a c", "a b c", "[{1 1 1 2}]"},
		{"added at the end", "a b", "a b c", "[{2 2 2 3}]"},
		{"removed", "a b c", "a c", "[{1 2 1 1}]"},
		{"changed", "a b c", "a x c", "[{1 2 1 2}]"},
		{"changed to more", "a b c", "a x y z c", "[{1 2 1 4}]"},
		{"everything", "a b", "x y z", "[{0 2 0 3}]"},
		{"several", "a b c d e f", "a x c e f g", "[{1 2 1 2} {3 4 3 3} {6 6 5 6}]"},
		{"moved", "a b c d", "b c d a", "[{0 1 0 0} {4 4 3 4}]"},
		{"one more of the same", "a a a b", "a a a a b", "[{3 3 3 4}]"},
		{"one less of the same", "a a a b", "a a b", "[{2 3 2 2}]"},
		{"a function after another", "f { } - h { }", "f { } - g { } - h { }", "[{4 4 4 8}]"},
		{"added after others like it", "a a", "b a a b a", "[{0 0 0 1} {2 2 3 5}]"},
		{"removed after others like it", "b a a b a", "a a", "[{0 1 0 0} {3 5 2 2}]"},
		{"slid up against the next", "a b b c", "a b b b x", "[{3 4 3 5}]"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := fmt.Sprint(Lines(strings.Fields(tt.old), strings.Fields(tt.new)))
			if got != tt.want {
				t.Errorf("got %s, want %s", got, tt.want)
			}
		})
	}
}

func TestFollow(t *testing.T) {
	tests := []struct{ name, old, new, want string }{
		{"same", "a b", "a b", "0 1"},
		{"added before", "a b", "x y a b", "2 3"},
		{"added between", "a b", "a x b", "0 2"},
		{"removed before", "a b c", "c", "0 0 0"},
		{"removed at the end", "a b", "a", "0 1"}, // which is just past it
		{"changed", "a b c", "a x c", "0 1 2"},
		{"changed to more", "a b c", "a x y z c", "0 1 4"},
		{"changed to less", "a b c d e", "a x e", "0 1 1 1 2"},
		{"several", "a b c d e f", "a x c e f g", "0 1 2 3 3 4"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			old, got := strings.Fields(tt.old), ""
			hunks := Lines(old, strings.Fields(tt.new))
			for n := range old {
				got += fmt.Sprint(" ", Follow(hunks, n))
			}
			if got != " "+tt.want {
				t.Errorf("got%s, want %s", got, tt.want)
			}
		})
	}
}

// Texts with next to nothing in common mustn't take forever.
func TestTooDifferent(t *testing.T) {
	var old, new []string
	for i := range 3 * maxEdits {
		old = append(old, fmt.Sprint("old", i))
		new = append(new, fmt.Sprint("new", i))
	}
	old[0], new[0], old[2000], new[2000] = "same", "same", "same", "same"
	want := []Hunk{{1, len(old), 1, len(new)}}
	if got := Lines(old, new); !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

// Whatever the texts, the hunks have to turn one into the other, leave out no
// line that differs, and be as few lines as possible.
func FuzzLines(f *testing.F) {
	f.Add("abcabba", "cbabac")
	f.Add("aaab", "aab")
	f.Add("", "x")
	f.Fuzz(func(t *testing.T, a, b string) {
		if len(a) > 40 || len(b) > 40 {
			return
		}
		old, new := strings.Split(a, ""), strings.Split(b, "")
		var built []string
		at, changed := Hunk{}, 0
		for i, h := range Lines(old, new) {
			if h.OldFrom-at.OldTo != h.NewFrom-at.NewTo || h.OldFrom < at.OldTo || i > 0 && h.OldFrom == at.OldTo ||
				h.OldFrom == h.OldTo && h.NewFrom == h.NewTo {
				t.Fatalf("%q to %q: hunk %v can't follow %v", a, b, h, at)
			}
			built = append(built, old[at.OldTo:h.OldFrom]...)
			built = append(built, new[h.NewFrom:h.NewTo]...)
			changed += h.OldTo - h.OldFrom + h.NewTo - h.NewFrom
			at = h
		}
		if built = append(built, old[at.OldTo:]...); !slices.Equal(built, new) {
			t.Fatalf("%q to %q: got %q", a, b, built)
		}
		if fewest := len(old) + len(new) - 2*common(old, new); changed != fewest {
			t.Fatalf("%q to %q: %d lines changed, but %d would do", a, b, changed, fewest)
		}
	})
}

// common returns the length of the longest common subsequence.
func common(a, b []string) int {
	row := make([]int, len(b)+1)
	for i := range a {
		corner := 0
		for j := range b {
			above := row[j+1]
			if a[i] == b[j] {
				row[j+1] = corner + 1
			} else {
				row[j+1] = max(above, row[j])
			}
			corner = above
		}
	}
	return row[len(b)]
}

func BenchmarkLines(b *testing.B) {
	var old []string
	for i := range 50_000 {
		old = append(old, fmt.Sprint("line ", i%700))
	}
	new := slices.Clone(old)
	for i := 0; i < len(new); i += 500 {
		new[i] = "changed"
	}
	for b.Loop() {
		Lines(old, new)
	}
}
