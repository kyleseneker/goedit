package editor

import (
	"errors"
	"path/filepath"
	"slices"

	"github.com/kyleseneker/goedit/internal/buffer"
)

// other is a text to compare a file with in place of Git's copy of it.
type other struct {
	name, short string
	disk        bool // it is what the file itself holds on disk
	lines       []string
}

func (o *other) same() string { return "Nothing differs from " + o.name }

func diskCopy(b *buffer.Buffer) *other {
	return &other{name: "the file on disk", short: "disk", disk: true, lines: textLines(b)}
}

// compare makes the signs and the commands that go with them about another
// text, or about Git's copy again if that is nil.
func (f *File) compare(o *other) { f.other, f.git.compared = o, false }

// compareWithDisk updates a comparison with the file on disk to what that holds
// by now.
func (f *File) compareWithDisk() {
	if f.other != nil && f.other.disk && f.disk.now != nil {
		f.compare(diskCopy(f.disk.now))
	}
}

// compareWith compares the text with another file, or with its own on disk.
func compareWith(e *Editor, v *View, x exCommand) {
	path, own := v.Path, true
	if x.arg != "" {
		path = tidy(expandHome(x.arg))
		own = e.opened(path) == v.File
	}
	if path == "" {
		e.fail("No file name")
		return
	}
	b, err := e.existing(path, own)
	if err != nil {
		e.fail("Can't compare with " + path + ": " + err.Error())
		return
	}
	o := diskCopy(b)
	if !own {
		o = &other{name: path, short: filepath.Base(path), lines: slices.Clone(textLines(b))} // which may be being edited
	}
	v.compare(o)
	n := len(e.hunks(v.File))
	if n == 0 {
		v.compare(nil)
		e.info(o.same())
		return
	}
	e.info(plural(n, "difference") + " from " + o.name + " (]c goes to the next, :diffoff ends this)")
}

var errMissing = errors.New("it doesn't exist")

// existing returns the text of a file, which has to exist. If it is open, that
// is the text in the editor, unless the one on disk is asked for.
func (e *Editor) existing(path string, disk bool) (*buffer.Buffer, error) {
	if f := e.opened(path); f != nil && !disk {
		return f.Buffer, nil
	}
	b, err := buffer.Load(path)
	if err == nil && b.IsNew() {
		err = errMissing
	}
	return b, err
}
