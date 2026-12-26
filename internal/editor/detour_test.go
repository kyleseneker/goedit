package editor

import "testing"

func TestDetour(t *testing.T) {
	runKeys(t, []keyTest{
		{"a motion", "|one two", "ix<C-o>wy<Esc>", "xone |ytwo"},
		{"at the end of a line", "|one", "A<C-o>0x<Esc>", "|xone"},
		{"coming back there", "|one", "A<C-o>zzx<Esc>", "one|x"},
		{"to the end", "|one two", "i<C-o>$x<Esc>", "one two|x"},
		{"back from the end", "|one two", "A<C-o>bx<Esc>", "one |xtwo"},
		{"on an empty line", "|\na", "i<C-o>jx<Esc>", "\n|xa"},
		{"an operator", "|one two three", "i<C-o>dwx<Esc>", "|xtwo three"},
		{"deleting to the end", "one| two", "i<C-o>Dx<Esc>", "one|x"},
		{"a command", "|a\nb\nc", "ix<C-o>:3<Enter>y<Esc>", "xa\nb\n|yc"},
		{"a search", "|a\nb foo", "ix<C-o>/foo<Enter>y<Esc>", "xa\nb |yfoo"},
		{"a selection", "|one two", "i<C-o>vex<Esc>", "| two"},
		{"nothing", "|one", "ix<C-o><Esc>y<Esc>", "x|yone"},
		{"one that fails", "|one", "ix<C-o>fzy<Esc>", "x|yone"},
		{"one that starts to type", "|one", "i<C-o>Ax<Esc>iy<Esc>", "one|yx"},
		{"one that's repeated afterwards", "|one\ntwo", "ix<C-o>$y<Esc>j0.", "xoney\nxtwo|y"},
		{"twice", "|one two", "i<C-o>w<C-o>xy<Esc>", "one |ywo"},
		{"undone in steps", "|one", "ix<C-o>$y<Esc>u", "xon|e"},
		{"with a count", "|a", "3ix<C-o>$y<Esc>", "xa|y"},
		{"typing over text", "|one two", "Rx<C-o>wy<Esc>", "xne |ywo"},
		{"in a block", "|ab\ncd", "<C-v>jIx<C-o>$y<Esc>", "xab|y\nxcd"},
		{"repeating a deletion", "|one two", "xi<C-o>.y<Esc>", "|ye two"},
		{"repeating something typed", "|one two", "ix<Esc>wi<C-o>.y<Esc>", "xone |yxtwo"},
		{"running a macro", "|one two three", "qqxwq0i<C-o>@qy<Esc>", "e |ytwo three"},
		{"running a macro that types", "|one two", "qqAx<Esc>q0i<C-o>@qy<Esc>", "one twox|yx"},
		{"keys from a command", "|one two three", "i<C-o>:norm xwx<Enter>y<Esc>", "ne |ywo three"},
		{"changing each match", "|a a", "i<C-o>:s/a/b/gc<Enter>yyz<Esc>", "b |zb"},
		{"keys on every line", "|a\nb", "i<C-o>:%norm Ax<Enter>y<Esc>", "ax\nb|yx"},
		{"in a macro", "|a b\nc d", "qqix<C-o>wy<Esc>q@q", "xa xyb\n|yc d"},
	})
	e := open(t, "|one two")
	for _, tt := range []struct {
		keys, pending string
		mode          Mode
	}{
		{"i", "", Insert},
		{"<C-o>", "", Normal},
		{"d", "d", Normal},
		{"w", "", Insert},
		{"<C-o>v", "", Visual},
		{"e", "", Visual},
		{"y", "", Insert},
		{"<Esc>", "", Normal},
		{"R<C-o>l", "", Replace},
	} {
		typeKeys(e, tt.keys)
		if e.Mode() != tt.mode || e.Pending() != tt.pending {
			t.Errorf("after %s: %v, waiting for %q", tt.keys, e.Mode(), e.Pending())
		}
	}
}
