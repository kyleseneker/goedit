package syntax

import "testing"

func TestMarkdown(t *testing.T) {
	runColors(t, []colorTest{
		{"headings", "markdown", []string{
			`# One`, `hhhhh`,
			`####### Seven`, `.............`,
			`#hashtag`, `........`,
		}},
		{"lists and quotes", "markdown", []string{
			`  - a`, `..k..`,
			`12. a`, `kkk..`,
			`3) a`, `kk..`,
			`> a`, `k..`,
			`>`, `k`,
			`-a`, `..`,
		}},
		{"inline", "markdown", []string{
			"a `b` **c** [d](e) [f]",
			"..sss.CCCCC.fffsss.fff",
		}},
		{"unmatched marks", "markdown", []string{
			"a ** [ (\\`x`",
			"............",
		}},
		{"code block", "markdown", []string{
			"```go", "sssss",
			"# not a heading", "sssssssssssssss",
			"~~~", "sss",
			"```", "sss",
			"~~~", "sss",
			"~~~", "sss",
		}},
	})
}

func TestMarkup(t *testing.T) {
	runColors(t, []colorTest{
		{"tags", "html", []string{
			`<a href="x">it's</a> 1 < 2`,
			`kk.KKKK.sssk....kkkk......`,
		}},
		{"attributes over lines", "html", []string{
			`<a b='1`, `kk.K.ss`,
			`2' c`, `ss.K`,
			`/>`, `.k`,
		}},
		{"comments over lines", "html", []string{
			`a <!-- <b>`, `..cccccccc`,
			`--> b`, `ccc..`,
		}},
		{"entities", "html", []string{
			`&amp; a & b &x y;`,
			`CCCCC............`,
		}},
		{"declaration", "html", []string{`<!DOCTYPE html>`, `kkkkkkkkk.KKKKk`}},
	})
}

func TestByPrefix(t *testing.T) {
	runColors(t, []colorTest{
		{"patch", "diff", []string{
			`diff --git a b`, `hhhhhhhhhhhhhh`,
			`--- a`, `hhhhh`,
			`@@ -1 +1 @@`, `CCCCCCCCCCC`,
			`-old`, `----`,
			`+new`, `++++`,
			` same`, `.....`,
		}},
		{"message", "commit", []string{
			`fix #12, don't crash`, `....................`,
			`# On branch main`, `cccccccccccccccc`,
		}},
	})
}
