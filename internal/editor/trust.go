package editor

import (
	"path/filepath"
	"slices"

	"github.com/kyleseneker/goedit/internal/project"
)

// untrusted is the error for a server that wasn't started, because it could run
// code from a project that the user hasn't allowed that for.
type untrusted struct{ runs string }

func (u untrusted) Error() string { return u.runs }

// unknownServer is what there is to say about a server that the user came up
// with.
const unknownServer = "goedit doesn't know what it runs."

// root returns the folder of the project that a file is in.
func (f *File) root() string {
	path, _ := filepath.Abs(f.Path)
	return project.Root(filepath.Dir(path))
}

// trusts reports whether language servers may run code from a project, given by
// its real path.
func (e *Editor) trusts(root string) bool {
	return e.memory.Allowed[root] || e.trustedWith(root) != ""
}

// trustedWith returns the folder that a project is trusted with, or "".
func (e *Editor) trustedWith(root string) string {
	i := slices.IndexFunc(e.trusted, func(dir string) bool {
		_, ok := inside(dir, root)
		return ok
	})
	if i < 0 {
		return ""
	}
	return e.trusted[i]
}

// finder returns what a server has to be looked for with, rather than started,
// if it could run code from a project that isn't trusted. Otherwise it is nil.
func (e *Editor) finder(root string) func([]string) error {
	if e.trusts(realPath(root)) {
		return nil
	}
	return e.FindServer
}

// distrust deals with a server that wasn't started for that reason.
func (e *Editor) distrust(s *server, name string, why untrusted) {
	what := name + " could run this project's code"
	e.dropServer(s, absence{what: what, why: why.Error(), untrusted: true})
	// Once is enough, however many files are opened.
	if root := realPath(s.root); !e.warned[root] {
		e.warned[root] = true
		e.Warn(what + " (:lsp allow starts it)")
	}
}

// allow is ":lsp allow", for the project that the file is in, which is
// remembered. With a folder, it goes for all projects in there until the user
// quits, as that is meant for the config file.
func (e *Editor) allow(v *View, dir string) {
	switch {
	case dir != "":
		dir = realPath(expandHome(dir))
		e.trusted = append(e.trusted, dir)
	case v.Path == "":
		e.fail("No file name")
		return
	default:
		dir = realPath(v.root())
		e.memory.Allow(dir, true)
		e.learned.Allow(dir, true)
	}
	e.stopServers(func(string) bool { return true }) // another may be better
	e.info("Language servers may run code from " + tidy(dir))
}

// disallow is ":lsp disallow", which takes that back.
func (e *Editor) disallow(v *View) {
	if v.Path == "" {
		e.fail("No file name")
		return
	}
	dir := realPath(v.root())
	if with := e.trustedWith(dir); with != "" {
		e.fail("It's in " + tidy(with) + ", where you allowed everything")
		return
	}
	e.memory.Allow(dir, false)
	e.learned.Allow(dir, false)
	e.warned[dir] = true
	e.stopServers(func(string) bool { return true })
	e.info("Language servers don't run code from " + tidy(dir) + " any more")
}
