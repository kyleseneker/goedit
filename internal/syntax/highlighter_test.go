package syntax

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

// document is text that tells a highlighter about its edits.
type document struct {
	lines []string
	reads int
	*Highlighter
}

func newDocument(lang, content string) *document {
	d := &document{lines: strings.Split(content, "\n")}
	d.Highlighter = NewHighlighter(Named(lang), func(n int) string { d.reads++; return d.lines[n] })
	return d
}

// replace swaps lines from through to for others, of which there is at least
// one.
func (d *document) replace(from, to int, with ...string) {
	d.lines = slices.Replace(d.lines, from, to+1, with...)
	d.Edited(from, to, from+len(with)-1)
}

func (d *document) check(t *testing.T) {
	t.Helper()
	st := State{}
	for n, line := range d.lines {
		var want []Span
		want, st = d.lang.Line(line, st)
		if got := d.Line(n); !slices.Equal(got, want) {
			t.Fatalf("line %d of %q\n got %v\nwant %v", n+1, d.lines, got, want)
		}
	}
}

func TestEdits(t *testing.T) {
	const text = "if\n1\nif\n2\nif"
	tests := []struct {
		name string
		edit func(*document)
	}{
		{"none", func(*document) {}},
		{"open a comment", func(d *document) { d.replace(1, 1, "/*") }},
		{"open and close it", func(d *document) { d.replace(1, 1, "/*"); d.replace(3, 3, "*/") }},
		{"insert lines", func(d *document) { d.replace(1, 1, "a", "/*", "b") }},
		{"delete lines", func(d *document) { d.replace(1, 3, "/*") }},
		{"delete past what has been read", func(d *document) { d.replace(0, 4, "/*") }},
		{"edit below then above", func(d *document) { d.replace(3, 3, "/*"); d.replace(0, 1, "x") }},
		{"edit above then below", func(d *document) { d.replace(0, 0, "/*", "a"); d.replace(4, 5, "*/") }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, read := range []int{0, 2, 4} { // how far it had got beforehand
				d := newDocument("go", text)
				d.Line(read)
				tt.edit(d)
				d.check(t)
			}
		})
	}
}

// However a file is edited, the colors must match reading it from the top.
func TestRandomEdits(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	bits := []string{"", "/*", "*/", "`", "a if", "/* b */", "// c", `"d`}
	for range 400 {
		d := newDocument("go", strings.Repeat("a\nif\n", 6))
		for range 12 {
			from := r.IntN(len(d.lines))
			to := min(from+r.IntN(4), len(d.lines)-1)
			var with []string
			for range 1 + r.IntN(4) {
				with = append(with, bits[r.IntN(len(bits))])
			}
			d.replace(from, to, with...)
			if r.IntN(2) == 0 { // sometimes let several edits pile up
				d.Line(r.IntN(len(d.lines)))
			}
		}
		d.check(t)
	}
}

func TestWorkIsLimited(t *testing.T) {
	const size = 50_000
	tests := []struct {
		name string
		edit func(*document)
		most int // lines read afterwards to show the line edited
	}{
		{"ordinary edit", func(d *document) { d.replace(100, 100, "x") }, 5},
		{"edit that affects the whole file", func(d *document) { d.replace(100, 100, "/*") }, maxCatchUp + 10},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := newDocument("go", strings.Repeat("if\n", size))
			d.Line(size)
			tt.edit(d)
			d.reads = 0
			d.Line(100)
			if d.reads > tt.most {
				t.Errorf("read %d lines, want at most %d", d.reads, tt.most)
			}
			if got, want := fmt.Sprint(d.Line(size-1)), fmt.Sprint(newDocument("go", strings.Join(d.lines, "\n")).Line(size-1)); got != want {
				t.Errorf("the last line is %s, want %s", got, want)
			}
		})
	}
}

// No text may upset any language: spans must be in order, inside the line, and
// every line must be finished with.
func FuzzLine(f *testing.F) {
	for _, s := range []string{"/* a\n*/ b", "\"\\", "'''\n'", "```\n# a", "<a b='\n'>&c;", "# define x", "--[[\n]]", "0x1e+", "$@é"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		if len(s) > 200 {
			return
		}
		for _, l := range languages {
			st := State{}
			for line := range strings.SplitSeq(s, "\n") {
				var spans []Span
				spans, st = l.Line(line, st)
				at := 0
				for _, sp := range spans {
					if sp.Start < at || sp.End <= sp.Start || sp.End > len(line) {
						t.Fatalf("%s: bad span %v in %q", l.Name, sp, line)
					}
					at = sp.End
				}
			}
		}
	})
}

func BenchmarkReadLargeFile(b *testing.B) {
	line := `	if x := fmt.Sprintf("%d of %d", i, len(all)); x != "" { // report it`
	lines := slices.Repeat([]string{line}, 100_000)
	b.SetBytes(int64(len(line) * len(lines)))
	for b.Loop() {
		NewHighlighter(Named("go"), func(n int) string { return lines[n] }).Line(len(lines) - 1)
	}
}

func TestInside(t *testing.T) {
	d := newDocument("go", "a := `b\nc`\n/* d\ne */ f\ng")
	for n, want := range []struct{ comment, str bool }{{}, {str: true}, {}, {comment: true}, {}} {
		if comment, str := d.Inside(n); comment != want.comment || str != want.str {
			t.Errorf("line %d: got %v, %v", n+1, comment, str)
		}
	}
}
