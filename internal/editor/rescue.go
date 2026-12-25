package editor

import (
	"fmt"
	"os"

	"github.com/kyleseneker/goedit/internal/buffer"
	"github.com/kyleseneker/goedit/internal/diff"
)

// mentionRescued says so if there is text from a crash to go back to.
func (e *Editor) mentionRescued(f *File) {
	switch all := f.Recovered(); len(all) {
	case 0:
	case 1:
		e.info("Unsaved changes from a crash are in " + all[0] + " (:recover brings them back)")
	default:
		e.info(fmt.Sprintf("Unsaved changes from %d crashes are in %s and others (:recover lists them)", len(all), all[0]))
	}
}

// restore brings back text that was rescued from a crash. If there are several
// copies, it asks which.
func restore(e *Editor, v *View, x exCommand) {
	if x.arg != "" {
		e.restore(v.File, tidy(expandHome(x.arg)))
		return
	}
	switch all := v.Recovered(); len(all) {
	case 0:
		e.fail("There is nothing from a crash for this file")
	case 1:
		e.restore(v.File, all[0])
	default:
		var choices []choice
		for _, path := range all {
			when := ""
			if info, err := os.Stat(path); err == nil {
				when = info.ModTime().Format("  2 Jan 2006 15:04")
			}
			choices = append(choices, choice{text: path + when, path: path, run: func() { e.restore(v.File, path) }})
		}
		e.pick("Rescued from a crash", choices).ordered = true // the latest first
	}
}

func (e *Editor) restore(f *File, path string) {
	b, err := e.existing(path, true)
	if err != nil {
		e.fail("Can't open " + path + ": " + err.Error())
		return
	}
	if !e.finishSaving(f) {
		return
	}
	f.rescued = b
	if sameText(b, f.Buffer) {
		if f.Modified() {
			e.info(path + " holds the same as this")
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
	e.info("Brought back " + path + " " + how)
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
	path := f.rescued.Path
	done := func(msg string) {
		e.prompt, f.rescued = nil, nil
		if e.info(msg); then != nil {
			then()
		}
	}
	e.prompt = &prompt{
		label: why + " Delete " + path + "? (y)es (n)o ",
		answer: func(k Key) {
			switch k.String() {
			case "y":
				if err := os.Remove(path); err != nil {
					done("Can't delete " + path + ": " + err.Error())
					return
				}
				done("Deleted " + path)
			case "n", "<Esc>":
				done("Kept " + path)
			}
		},
	}
}
