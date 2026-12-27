package editor

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/kyleseneker/goedit/internal/project"
)

const watched = "workspace/didChangeWatchedFiles"

// watching returns an editor showing main.go, and the server for that. It looks at
// the project in the way that is given.
func watching(t *testing.T, git bool, look func(context.Context, string, map[string]project.Stamp) map[string]project.Stamp, a answers) (*Editor, *fakeServer) {
	t.Helper()
	e := library(t)
	write(t, "main.go", "package main\n")
	write(t, ".gitignore", "*.log\n")
	if git {
		if out, err := exec.Command("git", "init", "-q").CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	s := serve(t, e, a)
	e.Snapshot = look
	if err := e.Open("main.go"); err != nil {
		t.Fatal(err)
	}
	e.Do(func() {})
	settle(e)
	return e, s
}

// happened returns what a server last heard about files, as "created new.go".
func happened(t *testing.T, s *fakeServer) string {
	t.Helper()
	var p struct{ Changes []fileEvent }
	if said := s.last(watched); said != "" {
		if err := json.Unmarshal([]byte(said), &p); err != nil {
			t.Fatal(err)
		}
	}
	var all []string
	for _, c := range p.Changes {
		name, ok := strings.CutPrefix(c.URI, here(t)+"/")
		if !ok {
			t.Errorf("%s isn't in the project", c.URI)
		}
		all = append(all, []string{fileCreated: "created", fileChanged: "changed", fileDeleted: "deleted"}[c.Type]+" "+name)
	}
	return strings.Join(all, ", ")
}

// What other programs do to the files in a project.
func TestWatch(t *testing.T) {
	remove := func(t *testing.T, name string) {
		if err := os.Remove(name); err != nil {
			t.Fatal(err)
		}
	}
	tests := []struct {
		name string
		git  bool
		do   func(t *testing.T)
		want string
	}{
		{"nothing", false, func(t *testing.T) {}, ""},
		{"a new file", false, func(t *testing.T) { write(t, "new.go", "x") }, "created new.go"},
		{"one that isn't open", false, func(t *testing.T) { write(t, "a", "longer than it was") }, "changed a"},
		{"one that is", false, func(t *testing.T) { write(t, "main.go", "package other\n// x\n") }, "changed main.go"},
		{"one that went", false, func(t *testing.T) { remove(t, "b") }, "deleted b"},
		{"several", false, func(t *testing.T) { remove(t, "a"); write(t, "b", "longer"); write(t, "c d", "") }, "deleted a, changed b, created c%20d"},
		{"in a folder", true, func(t *testing.T) { write(t, "sub/new.go", "") }, "created sub/new.go"},
		{"in a folder that could be anywhere", false, func(t *testing.T) { write(t, "sub/new.go", "") }, ""},
		{"ignored", true, func(t *testing.T) { write(t, "new.log", "") }, ""},
		{"ignored from now on", true, func(t *testing.T) { write(t, ".gitignore", "*.log\na\n") }, "changed .gitignore"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, s := watching(t, tt.git, project.Snapshot, nil)
			tt.do(t)
			e.Refresh()
			settle(e)
			typeKeys(e, "x:w<Enter>") // which it hears after that
			until(t, e, "the file to be saved", func() bool { return strings.HasSuffix(s.told(), "didSave") })
			if got := happened(t, s); got != tt.want {
				t.Errorf("it heard %q, want %q", got, tt.want)
			}
		})
	}
}

// Every server for a project hears about it, though it is only looked at once.
func TestWatchForSeveral(t *testing.T) {
	looks := 0 // which is only touched while the editor waits
	e, first := watching(t, false, func(ctx context.Context, root string, known map[string]project.Stamp) map[string]project.Stamp {
		looks++
		return project.Snapshot(ctx, root, known)
	}, nil)
	second := serve(t, e, nil)
	write(t, "main.py", "x\n")
	typeKeys(e, ":e main.py<Enter>")
	settle(e)
	write(t, "new.go", "")
	looks = 0
	e.Refresh()
	settle(e)
	for _, s := range []*fakeServer{first, second} {
		until(t, e, "the news", func() bool { return s.last(watched) != "" && happened(t, s) == "created new.go" })
	}
	if looks != 1 {
		t.Errorf("it looked %d times", looks)
	}
}

// Coming back while it is still looking takes another look after that.
func TestWatchAgain(t *testing.T) {
	begun, carryOn := make(chan bool, 10), make(chan bool, 10)
	carryOn <- true
	e, s := watching(t, false, func(ctx context.Context, root string, known map[string]project.Stamp) map[string]project.Stamp {
		now := project.Snapshot(ctx, root, known)
		begun <- true
		<-carryOn
		return now
	}, nil)
	<-begun
	e.Refresh()
	<-begun
	write(t, "new.go", "")
	e.Refresh()
	e.Refresh()
	carryOn <- true
	carryOn <- true
	settle(e)
	until(t, e, "the news", func() bool { return s.last(watched) != "" })
	if got := happened(t, s); got != "created new.go" || len(begun) != 1 {
		t.Errorf("it heard %q after %d more looks", got, len(begun))
	}
}

// A project that takes too long is left alone, until the server is started again.
func TestWatchSlow(t *testing.T) {
	looks, slow := 0, true
	e, s := watching(t, false, func(ctx context.Context, root string, known map[string]project.Stamp) map[string]project.Stamp {
		if looks++; slow {
			return nil
		}
		return project.Snapshot(ctx, root, known)
	}, nil)
	slow = false
	write(t, "new.go", "")
	e.Refresh()
	settle(e)
	if looks != 1 {
		t.Errorf("it looked %d times", looks)
	}
	typeKeys(e, ":lsp restart<Enter>")
	settle(e)
	write(t, "newer.go", "")
	e.Refresh()
	settle(e)
	until(t, e, "the news", func() bool { return s.last(watched) != "" })
	if got := happened(t, s); got != "created newer.go" {
		t.Errorf("it heard %q", got)
	}
}

// Nobody is left to tell if the server has gone in the meantime.
func TestWatchInVain(t *testing.T) {
	e, s := watching(t, false, project.Snapshot, nil)
	write(t, "new.go", "")
	e.Refresh()
	typeKeys(e, ":set nolsp<Enter>")
	settle(e)
	e.Refresh()
	settle(e)
	if got := s.last(watched); got != "" || len(e.watches) != 0 {
		t.Errorf("it heard %s, and there are %d watches", got, len(e.watches))
	}
}

// What was wrong with a file may not be any more, so a server that waits to be
// asked is asked again.
func TestWatchProblems(t *testing.T) {
	e, _ := watching(t, false, project.Snapshot, answers{
		"initialize":              `{"capabilities":{"textDocumentSync":2,"diagnosticProvider":{}}}`,
		"textDocument/diagnostic": `{"items":[{"message":"undefined: helper","range":{}}]}||{"items":[]}`,
	})
	until(t, e, "the problem", func() bool { return len(e.View().problems) == 1 })
	write(t, "helper.go", "package main\n")
	e.Refresh()
	until(t, e, "it to go away", func() bool { return len(e.View().problems) == 0 })
}
