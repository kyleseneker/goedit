package project

import (
	"context"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func folder(t *testing.T, git bool, files map[string]string) string {
	t.Helper()
	if !git {
		return tree(t, files)
	}
	root, _ := repository(t, files)
	return root
}

func TestSnapshot(t *testing.T) {
	files := map[string]string{
		"b.go": "", "a/c.go": "", "out.log": "", ".gitignore": "*.log\n",
		".goedit-123": "", "a/.goedit-4294967295": "", // what a save writes first never counts
	}
	tests := []struct {
		name  string
		git   bool
		known []string
		want  []string
	}{
		{"repository", true, nil, []string{".gitignore", "a/c.go", "b.go"}},
		{"ignored from now on", true, []string{"out.log", "b.go"}, []string{".gitignore", "a/c.go", "b.go", "out.log"}},
		{"gone", true, []string{"old.go"}, []string{".gitignore", "a/c.go", "b.go"}},
		{"a folder now", true, []string{"a"}, []string{".gitignore", "a/c.go", "b.go"}},
		{"plain directory", false, nil, []string{".gitignore", "b.go", "out.log"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := folder(t, tt.git, files)
			known := map[string]Stamp{}
			for _, name := range tt.known {
				known[name] = Stamp{}
			}
			if got := slices.Sorted(maps.Keys(Snapshot(t.Context(), root, known))); !slices.Equal(got, tt.want) {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

// What has happened to a file has to show in its stamp.
func TestStamp(t *testing.T) {
	was := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	tests := []struct {
		name string
		text string
		time time.Time
		same bool
	}{
		{"nothing", "one", was, true},
		{"longer", "three", was, false},
		{"later", "two", was.Add(time.Second), false},
		{"earlier, as from a backup", "two", was.Add(-time.Hour), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := tree(t, map[string]string{"f": "one"})
			path := filepath.Join(root, "f")
			set := func(text string, at time.Time) Stamp {
				if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
				if err := os.Chtimes(path, at, at); err != nil {
					t.Fatal(err)
				}
				return Snapshot(t.Context(), root, nil)["f"]
			}
			if before, after := set("one", was), set(tt.text, tt.time); (before == after) != tt.same {
				t.Errorf("it was %v and is %v", before, after)
			}
		})
	}
}

func TestSnapshotStopped(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	for _, git := range []bool{true, false} {
		root := folder(t, git, map[string]string{"f": ""})
		if got := Snapshot(ctx, root, map[string]Stamp{"f": {}}); got != nil {
			t.Errorf("got %v", got)
		}
	}
}
