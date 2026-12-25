package editor

import (
	"fmt"
	"os"
	"slices"
	"time"

	"github.com/kyleseneker/goedit/internal/buffer"
	"github.com/kyleseneker/goedit/internal/diff"
)

// rescue is a copy of a file's text that was made when goedit crashed, or
// before that.
type rescue struct {
	path string
	name string // for the user
	time time.Time
}

// rescues returns the copies there are of a file, the latest first.
func (e *Editor) rescues(f *File) []rescue {
	var all []rescue
	add := func(path, name string) {
		if info, err := os.Stat(path); err == nil {
			all = append(all, rescue{path, name, info.ModTime()})
		}
	}
	for _, path := range f.Recovered() {
		add(path, path)
	}
	if e.Copies != nil {
		for _, path := range e.Copies.Find(f.rescueName()) {
			add(path, "goedit's copy") // it is in a place that nobody need know about
		}
	}
	slices.SortStableFunc(all, func(a, b rescue) int { return b.time.Compare(a.time) })
	return all
}

// mentionRescued says so if there is text from a crash to go back to.
func (e *Editor) mentionRescued(f *File) {
	switch n := len(e.rescues(f)); n {
	case 0:
	case 1:
		e.info("There are unsaved changes from a crash (:recover brings them back)")
	default:
		e.info(fmt.Sprintf("There are unsaved changes from %d crashes (:recover lists them)", n))
	}
}

// restore brings back text that was rescued from a crash. If there are several
// copies, it asks which.
func restore(e *Editor, v *View, x exCommand) {
	if x.arg != "" {
		path := tidy(expandHome(x.arg))
		e.restore(v.File, rescue{path: path, name: path})
		return
	}
	switch all := e.rescues(v.File); len(all) {
	case 0:
		e.fail("There is nothing from a crash for this file")
	case 1:
		e.restore(v.File, all[0])
	default:
		var choices []choice
		for _, r := range all {
			text := r.name + r.time.Format("  2 Jan 2006 15:04")
			choices = append(choices, choice{text: text, path: r.path, run: func() { e.restore(v.File, r) }})
		}
		e.pick("Rescued from a crash", choices).ordered = true // the latest first
	}
}

func (e *Editor) restore(f *File, r rescue) {
	b, err := e.existing(r.path, true)
	if err != nil {
		e.fail("Can't open " + r.name + ": " + err.Error())
		return
	}
	if !e.finishSaving(f) {
		return
	}
	f.rescued = &r
	if f.Same(b) {
		if f.Modified() {
			e.info(r.name + " holds the same as this")
			return
		}
		e.askToDelete(f, "Nothing is missing from this file.", nil)
		return
	}
	e.rewrite(f, func(at buffer.Pos) []diff.Hunk { return f.Become(b, at) })
	how := "(:w saves it, u takes it back)"
	if now, err := e.existing(f.Path, true); f.Path != "" && err == nil {
		f.compare(diskCopy(now))
		how = "(]c shows what it changes, :w saves it, u takes it back)"
	}
	e.info("Brought back " + r.name + " " + how)
}

// afterSaving goes on to what comes after a file was saved, if anything. Before
// that, it offers to tidy up if its text came from a crash.
func (e *Editor) afterSaving(f *File, then func()) {
	if f.rescued != nil && !f.Modified() {
		e.askToDelete(f, "Saved.", then)
	} else if then != nil {
		then()
	}
}

// askToDelete offers to delete the copy that the text of a file came from, and
// then goes on to something else, which may be nil.
func (e *Editor) askToDelete(f *File, why string, then func()) {
	r := f.rescued
	done := func(msg string) {
		e.prompt, f.rescued = nil, nil
		if e.info(msg); then != nil {
			then()
		}
	}
	e.prompt = &prompt{
		label: why + " Delete " + r.name + "? (y)es (n)o ",
		answer: func(k Key) {
			switch k.String() {
			case "y":
				if err := os.Remove(r.path); err != nil {
					done("Can't delete " + r.name + ": " + err.Error())
					return
				}
				done("Deleted " + r.name)
			case "n", "<Esc>":
				done("Kept " + r.name)
			}
		},
	}
}
