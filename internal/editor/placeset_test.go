package editor

import (
	"math/rand"
	"slices"
	"strings"
	"testing"

	"github.com/kyleseneker/goedit/internal/buffer"
)

// Places must end up exactly where adjusting each of them for every change puts
// them, which takes longer.
func TestPlaceSet(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	tests := []struct {
		name  string
		place func(lines int) span
	}{
		{"on one line", func(lines int) span {
			p := buffer.Pos{Line: r.Intn(lines)}
			return span{from: p, to: buffer.Pos{Line: p.Line, Col: 2}}
		}},
		{"empty", func(lines int) span {
			p := buffer.Pos{Line: r.Intn(lines), Col: r.Intn(3)}
			return span{from: p, to: p}
		}},
		{"within each other", func(lines int) span {
			a, b := buffer.Order(buffer.Pos{Line: r.Intn(lines), Col: r.Intn(3)}, buffer.Pos{Line: r.Intn(lines), Col: r.Intn(3)})
			return span{from: a, to: b}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for range 300 {
				b := buffer.FromString(strings.Repeat("abcd\n", 1+r.Intn(30)))
				in := make([]*choice, r.Intn(20))
				for i := range in {
					at := tt.place(b.Len())
					in[i] = &choice{from: at.from, to: at.to}
				}
				s := newPlaceSet(in)
				var want []span
				for _, c := range in { // in order by now
					want = append(want, span{from: c.from, to: c.to})
				}
				b.OnChange = func(c buffer.Change) {
					s.changed(c)
					for i, p := range want {
						want[i].from, want[i].to = c.Adjust(p.from), c.Adjust(p.to)
					}
				}
				for range 40 {
					n := r.Intn(b.Len())
					switch r.Intn(5) {
					case 0:
						b.DeleteLines(n, min(n+r.Intn(3), b.Len()-1))
					case 1:
						b.InsertLines(n, strings.TrimSuffix(strings.Repeat("new\n", 1+r.Intn(2)), "\n"))
					case 2:
						from, to := buffer.Pos{Line: n, Col: r.Intn(4)}, buffer.Pos{Line: n + r.Intn(2), Col: r.Intn(4)}
						b.Replace(from, to, []string{"", "x", "x\ny"}[r.Intn(3)])
					case 3:
						b.Undo()
					case 4:
						s.settle() // which may happen at any time
					}
				}
				s.settle()
				for i, c := range in {
					if c.from != want[i].from || c.to != want[i].to {
						t.Fatalf("place %d of %d is %v to %v, want %v", i, len(in), c.from, c.to, want[i])
					}
				}
			}
		})
	}
}

// Changes all through a file must only take up the places near them, and deleting
// the text of places next to each other makes them one.
func TestPlacesNearby(t *testing.T) {
	var in []*choice
	for n := range 100 {
		in = append(in, &choice{from: buffer.Pos{Line: n}, to: buffer.Pos{Line: n, Col: 1}})
	}
	s := newPlaceSet(slices.Clone(in))
	if s.nested {
		t.Error("they aren't within each other")
	}
	for range 50 {
		s.changed(buffer.Change{From: buffer.Pos{Line: 10}, To: buffer.Pos{Line: 11}, End: buffer.Pos{Line: 10}})
	}
	if above, below := len(s.above), len(s.below); above != 12 || below != 39 {
		t.Errorf("there are %d above and %d below", above, below)
	}
}
