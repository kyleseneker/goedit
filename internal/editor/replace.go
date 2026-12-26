package editor

import (
	"context"
	"errors"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/kyleseneker/goedit/internal/buffer"
	"github.com/kyleseneker/goedit/internal/project"
	"github.com/kyleseneker/goedit/internal/text"
)

// maxReplaced is in how many lines something can be replaced at once.
const maxReplaced = 20_000

// replaceEverywhere asks what to replace in the whole project, and with what. It
// starts from what was last searched for in there, or else in a file.
func (e *Editor) replaceEverywhere() {
	old := e.sought
	if old == "" && e.search.re != nil {
		old = strings.TrimPrefix(e.search.re.String(), "(?i)")
	}
	e.prompt = &prompt{label: "Replace in the project: ", text: old, cursor: len(old), submit: func(pattern string) {
		if pattern == "" {
			return
		}
		re, err := compile(pattern)
		if err != nil {
			e.fail("Invalid pattern: " + pattern)
			return
		}
		e.prompt = &prompt{label: "Replace it with: ", submit: func(repl string) {
			e.findToReplace("Replace "+pattern+" with "+repl, re, repl)
		}}
	}}
}

// findToReplace looks for the files that something is in, and proposes to replace
// it there.
func (e *Editor) findToReplace(title string, re *regexp.Regexp, repl string) {
	dir, steady := root(), e.steady()
	unsaved, added := e.unsaved(dir)
	e.info("Searching the project")
	e.background(func() func() {
		names := project.Files(context.Background(), dir)
		names = append(slices.DeleteFunc(added, func(s string) bool { return slices.Contains(names, s) }), names...)
		hits := project.Search(context.Background(), dir, names, unsaved, re, maxReplaced+1)
		var paths []string
		seen := map[string]bool{} // by way of a symlink, a file can come up twice
		for i, h := range hits {
			if i > 0 && hits[i-1].Path == h.Path {
				continue
			}
			path := tidy(filepath.Join(dir, h.Path))
			if real := realPath(path); !seen[real] {
				seen[real] = true
				paths = append(paths, path)
			}
		}
		var loaded []*buffer.Buffer
		var bad error
		if len(hits) <= maxReplaced {
			loaded, bad = loadAll(paths)
		}
		return func() {
			switch {
			case len(hits) == 0:
				e.fail("Not found: " + strings.TrimPrefix(re.String(), "(?i)"))
				return
			case len(hits) > maxReplaced:
				e.fail("That's in more than " + itoa(maxReplaced) + " lines, which is too many to replace at once")
				return
			case bad != nil:
				e.fail(bad.Error())
				return
			}
			var files []*File
			for _, b := range loaded {
				f := e.opened(b.Path)
				if f == nil {
					f = e.newFile(b)
				}
				if !slices.Contains(files, f) { // which it may if capitals make no difference
					files = append(files, f)
				}
			}
			e.info("")
			e.propose(title, func() ([]*target, error) { return e.rehearseReplacing(files, re, repl, steady) }, func() {})
		}
	})
}

func loadAll(paths []string) (all []*buffer.Buffer, err error) {
	for _, path := range paths {
		b, err := buffer.Load(path)
		if err != nil {
			return nil, err
		}
		all = append(all, b)
	}
	return all, nil
}

// rehearseReplacing tries it out on copies of the files, as long as they are what
// they were when they were searched.
func (e *Editor) rehearseReplacing(files []*File, re *regexp.Regexp, repl string, steady func(*File) bool) ([]*target, error) {
	var all []*target
	for _, f := range files {
		if !steady(f) || !slices.Contains(e.files, f) && f.CheckDisk() != nil {
			return nil, errors.New(f.Name() + " has changed in the meantime, so nothing was replaced")
		}
		t, _ := rehearse(f, func(to *File) error { // which always works
			e.swapAll(to, replacements(to, re, repl))
			return nil
		})
		if len(t.made) > 0 {
			all = append(all, t)
		}
	}
	return all, nil
}

// replacements returns the changes that replace every match in a file.
func replacements(f *File, re *regexp.Regexp, repl string) []swap {
	var all []swap
	for n, line := range f.Lines() {
		first := len(all)
		whole := true // characters, that is
		var sb strings.Builder
		at := 0
		for _, m := range re.FindAllStringSubmatchIndex(line, -1) {
			with := expand(repl, line, m)
			sb.WriteString(line[at:m[0]] + with)
			at = m[1]
			whole = whole && text.Snap(line, m[0]) == m[0] && text.Snap(line, m[1]) == m[1]
			if with != line[m[0]:m[1]] {
				all = append(all, swap{buffer.Pos{Line: n, Col: m[0]}, buffer.Pos{Line: n, Col: m[1]}, with})
			}
		}
		if len(all) > first && !whole { // a position can't be in the middle of one
			sb.WriteString(line[at:])
			all = append(all[:first], swap{buffer.Pos{Line: n}, f.lineEnd(n), sb.String()})
		}
	}
	return all
}
