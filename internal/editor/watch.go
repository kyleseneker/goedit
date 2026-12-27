package editor

import (
	"cmp"
	"context"
	"path/filepath"
	"slices"
	"time"

	"github.com/kyleseneker/goedit/internal/lsp"
	"github.com/kyleseneker/goedit/internal/project"
)

// Language servers read the files of a project that aren't open by themselves,
// and most leave it to the editor to say when one has changed.

// watch is what was last seen of a project that has a language server.
type watch struct {
	seen    map[string]project.Stamp // nil until the first look is over
	looking bool
	again   bool // it may have changed since that began
	slow    bool // it takes too long to be worth it
}

// lookLimit is how long it may take to look at a project. It happens each time
// that the user comes back.
const lookLimit = 10 * time.Second

// watchFiles looks for what other programs have changed in every project.
func (e *Editor) watchFiles() {
	for root := range e.watches {
		e.watch(root)
	}
}

// watch looks for what has changed in a project, in the background, and tells its
// servers. The first time, there is nothing to compare it with yet.
func (e *Editor) watch(root string) {
	if e.Snapshot == nil {
		return
	}
	w := e.watches[root]
	if w == nil {
		w = &watch{}
		e.watches[root] = w
	}
	if w.looking || w.slow {
		w.again = true
		return
	}
	w.looking, w.again = true, false
	look, seen := e.Snapshot, w.seen
	e.background(func() func() {
		ctx, cancel := context.WithTimeout(context.Background(), lookLimit)
		defer cancel()
		now := look(ctx, root, seen)
		news := compareFiles(root, seen, now)
		return func() {
			w.looking = false
			if e.watches[root] != w { // the servers are gone
				return
			}
			if now == nil {
				w.slow = true
				return
			}
			w.seen = now
			e.tellServers(root, news)
			if w.again {
				e.watch(root)
			}
		}
	})
}

// unwatch forgets about a project once it has no servers any more.
func (e *Editor) unwatch(root string) {
	if !slices.ContainsFunc(e.servers, func(s *server) bool { return s.root == root }) {
		delete(e.watches, root)
	}
}

// tellServers passes on what has changed in a project.
func (e *Editor) tellServers(root string, news []fileEvent) {
	if len(news) == 0 {
		return
	}
	for _, s := range e.servers {
		if s.root == root && s.ready() {
			s.Notify("workspace/didChangeWatchedFiles", map[string]any{"changes": news})
			e.outdate(s)
		}
	}
}

// fileEvent is something that happened to a file, in the terms of the protocol.
type fileEvent struct {
	URI  string `json:"uri"`
	Type int    `json:"type"`
}

const (
	fileCreated = iota + 1
	fileChanged
	fileDeleted
)

// compareFiles returns what happened between two looks at a project, or nothing
// if one of them is missing.
func compareFiles(root string, was, now map[string]project.Stamp) []fileEvent {
	if was == nil || now == nil {
		return nil
	}
	var all []fileEvent
	add := func(name string, kind int) {
		all = append(all, fileEvent{lsp.URI(filepath.Join(root, name)), kind})
	}
	for name, stamp := range now {
		if old, ok := was[name]; !ok {
			add(name, fileCreated)
		} else if old != stamp {
			add(name, fileChanged)
		}
	}
	for name := range was {
		if _, ok := now[name]; !ok {
			add(name, fileDeleted)
		}
	}
	slices.SortFunc(all, func(a, b fileEvent) int { return cmp.Compare(a.URI, b.URI) })
	return all
}
