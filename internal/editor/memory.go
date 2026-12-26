package editor

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/kyleseneker/goedit/internal/buffer"
	"github.com/kyleseneker/goedit/internal/state"
)

// Recall gives the editor what is remembered from earlier.
func (e *Editor) Recall(m state.Memory) {
	if e.Remember {
		e.memory.Add(m)
	}
}

// Learned returns what is worth remembering from this time.
func (e *Editor) Learned() state.Memory {
	e.noteWindows()
	for _, f := range e.files {
		e.noteMarks(f)
	}
	if !e.Remember {
		return state.Memory{}
	}
	return e.learned
}

// note remembers where a view is in its file, which makes that the file used
// last.
func (e *Editor) note(v *View) {
	if v.Path == "" || v.IsNew() {
		return
	}
	p := state.Place{Path: v.realPath(), Line: v.Cursor.Line, Col: v.Cursor.Col}
	// Git has a new message in the same file every time.
	if slices.Contains(strings.Split(filepath.ToSlash(p.Path), "/"), ".git") {
		return
	}
	e.memory.Visit(p)
	e.learned.Visit(p)
}

// noteWindows does so for every window, the current one last.
func (e *Editor) noteWindows() {
	for _, w := range e.windows() {
		e.note(w.view)
	}
	e.note(e.View())
}

// resume goes to where the user was in a file the last time.
func (e *Editor) resume(v *View) {
	if p, ok := e.memory.Place(v.realPath()); ok && e.Remember {
		v.arriveAt(buffer.Pos{Line: p.Line, Col: p.Col})
	}
}

// historyOf returns what has been typed at a prompt before.
func (e *Editor) historyOf(p *prompt) []string { return e.memory.History[historyName(p.label)] }

// typedAt adds to that. Only commands and searches are remembered for longer.
func (e *Editor) typedAt(p *prompt) {
	name := historyName(p.label)
	e.memory.Type(name, p.text)
	if name == ":" || name == "/" {
		e.learned.Type(name, p.text)
	}
}

// historyName is the same for searches in either direction.
func historyName(label string) string {
	if label == "?" {
		return "/"
	}
	return label
}

// pickRecent lists the files that were used last, here or anywhere else.
func (e *Editor) pickRecent() {
	e.noteWindows()
	files, now := slices.Clone(e.memory.Files), e.View().realPath()
	slices.Reverse(files)
	p := e.pick("Recent files", nil)
	p.ordered = true
	e.fetch(p, func(context.Context) []choice {
		here := realPath(".")
		home, _ := os.UserHomeDir() // or else names are longer
		var all []choice
		for _, f := range files {
			if info, err := os.Stat(f.Path); f.Path == now || err != nil || !info.Mode().IsRegular() {
				continue
			}
			c := choice{text: tidy(f.Path), path: tidy(f.Path)}
			if path, ok := inside(here, f.Path); ok {
				c.text, c.path = path, path
			} else if path, ok := inside(home, f.Path); ok {
				c.text = "~/" + path
			}
			all = append(all, c)
		}
		return all
	})
}

// inside returns the path of a file from a folder that it is in.
func inside(dir, path string) (string, bool) {
	rel, err := filepath.Rel(dir, path)
	return tidy(rel), dir != "" && err == nil && filepath.IsLocal(rel)
}
