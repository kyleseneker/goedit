package editor

import "testing"

func TestSubstitute(t *testing.T) {
	runKeys(t, []keyTest{
		{"", "|a a\na a", ":s/a/b<Enter>", "|b a\na a"},
		{"", "|a a\na a", ":s/a/b/g<Enter>", "|b b\na a"},
		{"", "|a a\na a", ":%s/a/b/g<Enter>", "b b\n|b b"},
		{"", "|a A", ":s/A/b/gi<Enter>", "|b b"},
		{"spaces before the flags", "|a A", ":s/A/b/ g i<Enter>", "|b b"},
		{"unknown flag", "|a a", ":%s/a/b/gz<Enter>", "|a a"},
		{"separator that isn't escaped", "|/usr/bin", ":s/usr/a/b/<Enter>", "|/usr/bin"},
		{"other separators", "|a/b", ":s#a/b#c#<Enter>", "|c"},
		{"escaped separator", "|a/b", `:s/a\/b/c/<Enter>`, "|c"},
		{"groups", "|ab cd", `:s/(\w+) (\w+)/\2 \1/<Enter>`, "|cd ab"},
		{"whole match", "|ab", `:s/b/[&\0\&]/<Enter>`, "|a[bb&]"},
		{"missing group", "|ab", `:s/(x)?b/[\1\2]/<Enter>`, "|a[]"},
		{"tab", "|a b", `:s/ /\t/<Enter>`, "|a\tb"},
		{"trailing backslash", "|ab", `:s/b/\<Enter>`, `|a\`},
		{"line breaks", "|a,b\nc,d", `:%s/,/\n/<Enter>`, "a\nb\nc\n|d"},
		{"delete matches", "|abab", ":s/a//g<Enter>", "|bb"},
		{"last pattern", "|x a", "/a<Enter>:s//b/<Enter>", "|x b"},
		{"empty matches", "|ab", ":s/x*/-/g<Enter>", "|-a-b-"},
		{"no match", "|a", ":s/z/b/<Enter>", "|a"},

		{"again", "|a a\na a", ":s/a/b/g<Enter>j&", "b b\n|b a"},
		{"again, on several lines", "|a\na\na\na", ":s/a/b/<Enter>j2&", "b\nb\n|b\na"},
		{"again, past the end", "|a\na", ":s/a/b/<Enter>j9&", "b\n|b"},
		{"again, everywhere", "|a a\nc\na a", ":s/a/b/g<Enter>g&", "b b\nc\n|b b"},
		{"again, in a range", "|a\na\na", ":s/a/b/<Enter>:2,3s<Enter>", "b\nb\n|b"},
		{"again after another search", "|a c\na c", ":s/a/b/<Enter>/c<Enter>j0&", "b c\n|b c"},
		{"and once more", "|aaa", ":s/a/b/<Enter>&.", "|bbb"},
		{"again, asking", "|a\na\na", ":s/a/b/c<Enter>ng&yny", "b\na\n|b"},
	})
}

func TestSubstituteMessages(t *testing.T) {
	runMessages(t, "a a\na", []messageTest{
		{"&", "Nothing has been replaced with :s yet", true},
		{"g&", "Nothing has been replaced with :s yet", true},
		{":s/zz/b/<Enter>&", "Not found: zz", true},
		{":%s/a/b/g<Enter>", "3 replacements on 2 lines", false},
		{":s/a/b<Enter>", "1 replacement on 1 line", false},
		{":s/z/b<Enter>", "Not found: z", true},
		{":s/(/b<Enter>", "Invalid pattern: (", true},
		{":s//b<Enter>", "Nothing to search for yet", true},
		{":s<Enter>", "Usage: :s/old/new/g", true},
		{":%s/a/b/gz<Enter>", "Unknown flag: z (there are only c, g and i)", true},
		{":s/a/b/é<Enter>", "Unknown flag: é (there are only c, g and i)", true},
		{":s/a/b/x/g<Enter>", "Unknown flag: x (there are only c, g and i)", true},
		{":s/a/b/g/i<Enter>", "Unknown flag: / (there are only c, g and i)", true},
	})
}
