package editor

import "testing"

func TestTagObjects(t *testing.T) {
	runKeys(t, []keyTest{
		{"", "<p>a <b>b|c</b> d</p>", "dit", "<p>a <b>|</b> d</p>"},
		{"", "<p>a <b>b|c</b> d</p>", "dat", "<p>a | d</p>"},
		{"", "<p>a <b>b|c</b> d</p>", "citx<Esc>", "<p>a <b>|x</b> d</p>"},
		{"further out", "<p>a <b>b|c</b> d</p>", "d2it", "<p>|</p>"},
		{"after one that is closed", "<p>a <b>bc</b> |d</p>", "dit", "<p>|</p>"},
		{"on the first tag", "a <|b>c</b> d", "dit", "a <b>|</b> d"},
		{"on the last tag", "a <b>c</|b> d", "dit", "a <b>|</b> d"},
		{"on the end of the last tag", "a <b>c</b|> d", "dat", "a | d"},
		{"nothing in it", "<b|></b>", "citx<Esc>", "<b>|x</b>"},
		{"over several lines", "<ul>\n  <li>\n    |a\n  </li>\n</ul>", "dit", "<ul>\n  <li>|</li>\n</ul>"},
		{"over several lines, further out", "<ul>\n  <li>\n    |a\n  </li>\n</ul>", "d2at", "|"},
		{"from the indentation", "<p>\n | <b>a</b>\n</p>", "dit", "<p>\n  <b>|</b>\n</p>"},
		{"attributes", `<a href="x>y" title='>' b>c|d</a>`, "dit", `<a href="x>y" title='>' b>|</a>`},
		{"attributes on lines of their own", "<a\n  b=\"c\"\n>d|e</a>", "dit", "<a\n  b=\"c\"\n>|</a>"},
		{"tags that are never closed", "<p>a<br>b|<img src=x>c</p>", "dit", "<p>|</p>"},
		{"tags that close themselves", "<p>a<br/>b|<img src='x' />c</p>", "dit", "<p>|</p>"},
		{"one closed without being opened", "<p>a</b> |c</p>", "dit", "<p>|</p>"},
		{"capitals", "<P>a|b</p>", "dit", "<P>|</p>"},
		{"in a comment", "<p>a <!-- </p> --> b|c</p>", "dit", "<p>|</p>"},
		{"the same name inside", "<div>a<div>b</div>c|d</div>", "dit", "<div>|</div>"},
		{"names with signs", "<x:a-b.c>d|e</x:a-b.c>", "dit", "<x:a-b.c>|</x:a-b.c>"},
		{"code in an attribute", "<a on={() => { b > c }}>d|e</a>", "dit", "<a on={() => { b > c }}>|</a>"},
		{"with no name", "<>a|b</>", "dit", "<>|</>"},
		{"less and greater than", "<p>a < b > c|d</p>", "dit", "<p>|</p>"},
		{"selected", "<p>a <b>b|c</b> d</p>", "vitd", "<p>a <b>|</b> d</p>"},
		{"selected, and again", "<p>a <b>|bc</b> d</p>", "vititd", "<p>|</p>"},
		{"selected, and again at the end", "<u><p><b>|bc</b></p></u>", "vitititd", "<u>|</u>"},
		{"none", "a |b", "dit", "a |b"},
		{"none around it", "<b>a</b> |c", "dit", "<b>a</b> |c"},
		{"not as many", "<b>|a</b>", "d2it", "<b>|a</b>"},
		{"not closed", "<b>|a", "dit", "<b>|a"},
	})
}
