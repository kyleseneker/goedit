package regex

import (
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestNeeds(t *testing.T) {
	tests := []struct {
		pattern string
		want    []string // with "i:" in front if capitals make no difference
	}{
		{"needle", []string{"needle"}},
		{"(?i)needle", []string{"i:needle"}},
		{"(?i)NEEDLE", []string{"i:needle"}},
		{"(?i)12:30", []string{"12:30"}},
		{`\bfoo\b`, []string{"foo"}},
		{"^a(bcd)e$", []string{"bcd"}},
		{"(ab)+", []string{"ab"}},
		{"(ab){2,}", []string{"ab"}},
		{"(ab){0,3}c", []string{"c"}},
		{"ab*", []string{"a"}},
		{"foo|ba[rz]", []string{"foo", "ba"}},
		{"x(foo|bar)", []string{"foo", "bar"}},
		{"foo|[0-9]", nil},
		{"foo|", nil},
		{"a1|b2|c3|d4|e5|f6|g7|h8|i9", nil},
		{"[0-9]+", nil},
		{"a?", nil},
		{"", nil},
		{"(?i)été", []string{"i:t"}},
		{"été", []string{"été"}},
		{"(?i)éé", nil},
		{"a\uFFFDbc", []string{"bc"}},
	}
	for _, tt := range tests {
		re, err := Compile(tt.pattern)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, l := range re.needs {
			if l.fold {
				l.text = "i:" + l.text
			}
			got = append(got, l.text)
		}
		if !slices.Equal(got, tt.want) {
			t.Errorf("%q needs %q, want %q", tt.pattern, got, tt.want)
		}
	}
}

func TestCompile(t *testing.T) {
	if re, err := Compile("("); err == nil || re != nil {
		t.Errorf("got %v and no error", re)
	}
	defer func() {
		if recover() == nil {
			t.Error("MustCompile took a pattern that is wrong")
		}
	}()
	if MustCompile("a").String() != "a" {
		t.Error("the pattern isn't what was given")
	}
	MustCompile("(")
}

// same compares every answer with the standard library's.
func same(t *testing.T, pattern, s string) {
	t.Helper()
	want, err := regexp.Compile(pattern)
	if err != nil {
		return
	}
	got := MustCompile(pattern)
	for _, pair := range [][2]any{
		{got.MatchString(s), want.MatchString(s)},
		{got.FindStringIndex(s), want.FindStringIndex(s)},
		{got.FindAllStringIndex(s, -1), want.FindAllStringIndex(s, -1)},
		{got.FindAllStringIndex(s, 1), want.FindAllStringIndex(s, 1)},
		{got.FindAllStringSubmatchIndex(s, -1), want.FindAllStringSubmatchIndex(s, -1)},
	} {
		if !reflect.DeepEqual(pair[0], pair[1]) {
			t.Errorf("%q in %q: got %v, want %v", pattern, s, pair[0], pair[1])
		}
	}
}

var samples = []struct{ pattern, text string }{
	{"(?i)needle", "a nEEdle, a NEEDLE and a needl"},
	{"(?i)needle", "needl"},
	{"(?i)needle", "dneedl needle"},
	{"(?i)is", "This ſ and Iſ"}, // the long s is a small form of S
	{"(?i)ok", "o\u212a"},       // and the Kelvin sign a capital of k
	{"(?i)sky", "S"},
	{"(?i)ß", "ẞ"},
	{"(?i)été", "ÉTÉ"},
	{"(?i)zz top", "ZZ TOP zz top"},
	{"(foo|bar)+x", "foobarx bar"},
	{`\bfoo\b`, "food foo"},
	{"\uFFFD", "a\xffb"}, // what isn't UTF-8 is taken for that
	{"a\uFFFD", "a\xff"},
	{"^$", ""},
	{"b*", "abba"},
	{"(?i)(?-i:A)b", "aB AB"},
}

func TestSameAsStandard(t *testing.T) {
	for _, tt := range samples {
		same(t, tt.pattern, tt.text)
	}
}

func FuzzSameAsStandard(f *testing.F) {
	for _, tt := range samples {
		f.Add(tt.pattern, tt.text)
	}
	f.Fuzz(func(t *testing.T, pattern, s string) {
		if len(pattern) > 50 || len(s) > 200 {
			t.Skip()
		}
		same(t, pattern, s)
		same(t, "(?i)"+pattern, s)
		same(t, "(?i)"+regexp.QuoteMeta(pattern), s+strings.ToUpper(pattern)+s)
		same(t, pattern+"|"+pattern+"s", s+pattern)
	})
}

func BenchmarkNoMatch(b *testing.B) {
	re := MustCompile("(?i)needle")
	const line = "0000000 the quick brown fox jumps over the lazy dog, again"
	for b.Loop() {
		if re.MatchString(line) {
			b.Fatal("there is none")
		}
	}
}
