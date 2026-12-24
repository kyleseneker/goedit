package fuzzy

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestMatch(t *testing.T) {
	tests := []struct {
		query, s, want string // the matched characters in brackets, or "" for no match
	}{
		{"", "abc", "abc"},
		{"abc", "abc", "[abc]"},
		{"ac", "abc", "[a]b[c]"},
		{"ca", "abc", ""},
		{"abcd", "abc", ""},
		{"mg", "main.go", "[m]ain.[g]o"},
		{"main", "domain/main.go", "domain/[main].go"},
		{"et", "internal/editor/text.go", "internal/[e]ditor/[t]ext.go"},
		{"fb", "fooBar_fab", "[f]oo[B]ar_fab"},
		{"FB", "foobar FooBar", "foobar [F]oo[B]ar"},
		{"Fb", "foobar", ""},
		{"go main", "main.go", "[main].[go]"},
		{"go zz", "main.go", ""},
		{"é", "caf\u00e9", "caf[\u00e9]"},
		{"é", "\u00c9cole.txt", "[\u00c9]cole.txt"},
		{"École", "l'école École", "l'école [École]"},
		{"é", "àΩ.txt", ""}, // they have a byte in common
		{"é", "a/cafe\u0301.txt", "a/caf[e]\u0301.txt"},
		{"e\u0301", "café", "caf[é]"},
		{"e", "cafe\u0301", ""},
		{"ab", "xe\u0301a-b", "xe\u0301[a]-[b]"},
		{"мир", "привет/Мир.md", "привет/[Мир].md"},
		{"界", "世界.txt", "世[界].txt"},
		{"世界", "世/x/界", "[世]/x/[界]"},
		{"ii", "İstanbul/i", "[İ]stanbul/[i]"},
		{"nb", "naïve—bar_b", "[n]aïve—[b]ar_b"},
		{"é", "plain", ""},
		{"ab", "a" + strings.Repeat("é", 200) + "b", "[a]" + strings.Repeat("é", 200) + "[b]"},
	}
	for _, tt := range tests {
		t.Run(tt.query+" in "+tt.s, func(t *testing.T) {
			_, at, ok := Match(tt.query, tt.s)
			got := ""
			if ok {
				for i, r := range tt.s {
					if slices.Contains(at, i) {
						got += "[" + string(r) + "]"
					} else {
						got += string(r)
					}
				}
				got = strings.ReplaceAll(got, "][", "")
			}
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestFilter(t *testing.T) {
	files := []string{"internal/editor/editor.go", "editor_test.go", "docs/edit.md", "cmd/main.go", "e/d/i/t.go"}
	tests := []struct {
		query    string
		shortest bool
		want     []string
	}{
		{"", true, files},
		{"edit", true, []string{"docs/edit.md", "editor_test.go", "internal/editor/editor.go", "e/d/i/t.go"}},
		{"edit", false, []string{"internal/editor/editor.go", "editor_test.go", "docs/edit.md", "e/d/i/t.go"}},
		{"main", true, []string{"cmd/main.go"}},
		{"go ed", true, []string{"editor_test.go", "internal/editor/editor.go", "e/d/i/t.go"}},
		{"zzz", true, nil},
		{"é", true, nil},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprint(tt.query, tt.shortest), func(t *testing.T) {
			var got []string
			for _, i := range Filter(tt.query, len(files), tt.shortest, func(i int) string { return files[i] }) {
				got = append(got, files[i])
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

// With enough texts the work is shared out, which mustn't change the order.
func TestFilterManyTexts(t *testing.T) {
	text := func(i int) string { return fmt.Sprintf("dir%05d/file.go", i) }
	got := Filter("file", 20_000, true, text)
	if len(got) != 20_000 || !slices.IsSorted(got) {
		t.Errorf("%d results, sorted: %v", len(got), slices.IsSorted(got))
	}
}

func FuzzMatch(f *testing.F) {
	f.Add("ed go", "internal/Editor/é.go")
	f.Add("e\u0301", "\u00c9\u0301\xff")
	f.Fuzz(func(t *testing.T, query, s string) {
		if len(query) > 30 || len(s) > 200 {
			return
		}
		_, at, ok := Match(query, s)
		if ok != (len(Filter(query, 1, true, func(int) string { return s })) == 1) {
			t.Fatal("Match and Filter disagree")
		}
		if !slices.IsSorted(at) || len(at) > 0 && (at[0] < 0 || at[len(at)-1] >= len(s)) {
			t.Fatalf("%q in %q matches at %v", query, s, at)
		}
	})
}

func BenchmarkFilter(b *testing.B) {
	for _, bb := range []struct{ name, query, text string }{
		{"plain", "edgo", "internal/some/deep/path/editor/file_name.go"},
		{"no match", "edgz", "internal/some/deep/path/editor/file_name.go"},
		{"accents", "édgo", "internal/some/deep/path/éditor/file_name.go"},
		{"accents apart", "édgo", "internal/some/deep/path/e\u0301ditor/file_name.go"},
	} {
		b.Run(bb.name, func(b *testing.B) {
			texts := []string{bb.text, bb.text + "x"} // never the same one twice running
			for b.Loop() {
				Filter(bb.query, 100_000, true, func(i int) string { return texts[i%2] })
			}
		})
	}
}
