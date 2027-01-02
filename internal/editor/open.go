package editor

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/kyleseneker/goedit/internal/buffer"
)

// switchBack is Ctrl-^, which goes to the file that this window showed before.
func switchBack(e *Editor, v *View, _ command) {
	if !e.hasBefore(v) {
		return
	}
	v.addJump()
	e.showFile(v.before)
	e.info(e.View().describe())
}

// switchBackBeside is "Ctrl-W ^", which shows that file in a new window.
func switchBackBeside(e *Editor, v *View, c command) {
	if e.hasBefore(v) && e.splitInto(false, c) {
		switchBack(e, e.View(), command{})
	}
}

// hasBefore reports whether there is a file to go back to, and fails if there isn't.
func (e *Editor) hasBefore(v *View) bool {
	if v.before == v.File || !slices.Contains(e.files, v.before) {
		e.fail("There's no file to go back to")
		return false
	}
	return true
}

// goToFile is "gf", which opens the file whose name is under the cursor or
// selected.
func goToFile(e *Editor, v *View, _ command) {
	if path, p, ok := e.fileNamed(v); ok {
		e.openAt(path, p)
	}
}

// goToFileBeside does so in a new window.
func (e *Editor) goToFileBeside() {
	if path, p, ok := e.fileNamed(e.View()); ok && e.split(false) {
		e.openAt(path, p)
	}
}

func (e *Editor) openAt(path string, p buffer.Pos) {
	if info, err := os.Stat(path); err == nil && info.IsDir() {
		e.pickFile(path)
		return
	}
	e.goTo(path, p)
}

var (
	fileName = regexp.MustCompile("[^\\s\"'`<>()\\[\\]{}|;,*?]+")
	// lineAfter is a place in a file, as compilers write it.
	lineAfter = regexp.MustCompile(`^(.+?):(\d{1,9})(?::(\d{1,9}))?\D*$`)
	// nameBeforeStop has a name before the marks that a sentence may end in. In
	// "a/.." they are part of it.
	nameBeforeStop = regexp.MustCompile(`^(.*[^./\\:!])[.:!]+$`)
)

// fileNamed finds a file that the text under the cursor, or else further along
// the line, may be the name of. That is only so if there is such a file.
func (e *Editor) fileNamed(v *View) (path string, p buffer.Pos, ok bool) {
	name := ""
	if e.selecting() {
		s := e.selected()
		e.stopVisual()
		name = strings.TrimSpace(v.contents(s).Text)
	} else {
		for _, at := range fileName.FindAllStringIndex(v.line(), -1) {
			if at[1] > v.Cursor.Col {
				name = v.line()[at[0]:at[1]]
				break
			}
		}
	}
	if name == "" {
		e.fail("No file name under the cursor")
		return "", p, false
	}
	type try struct {
		name string
		p    buffer.Pos
	}
	var tries []try
	if m := nameBeforeStop.FindStringSubmatch(name); m != nil {
		tries = append(tries, try{name: m[1]}) // first, as "a." opens the file "a" on Windows
	}
	tries = append(tries, try{name: name})
	if m := lineAfter.FindStringSubmatch(name); m != nil {
		line, _ := strconv.Atoi(m[2])
		col, _ := strconv.Atoi(m[3])
		tries = append(tries, try{m[1], buffer.Pos{Line: max(0, line-1), Col: max(0, col-1)}})
	}
	page, _, _ := strings.Cut(name, "#") // as in a link to part of a page
	tries = append(tries, try{name: page}, try{name: name[strings.LastIndexByte(name, '=')+1:]})
	for _, t := range tries {
		if path := v.findFile(t.name); path != "" {
			return path, t.p, true
		}
	}
	e.fail("No such file: " + name)
	return "", p, false
}

// findFile looks for a file from the folder that this one is in, then from the
// current one, and then from the top of the project. The end of its name may be
// left out if it is the same as this one's.
func (f *File) findFile(name string) string {
	if name = expandHome(name); name == "" {
		return ""
	}
	dirs := []string{filepath.Dir(f.Path), "", root()}
	if filepath.IsAbs(name) {
		dirs = []string{""}
	}
	for _, name := range []string{name, name + filepath.Ext(f.Path)} {
		for _, dir := range dirs {
			path := filepath.Join(dir, name)
			if _, err := os.Stat(path); err == nil {
				return short(path)
			}
		}
	}
	return ""
}
