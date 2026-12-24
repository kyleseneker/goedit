package project

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// tree creates files, given as path and contents, in a new directory.
func tree(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, s := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestRoot(t *testing.T) {
	root := tree(t, map[string]string{"repo/.git/HEAD": "", "repo/a/b/c": "", "other/d/e": ""})
	tests := []struct{ dir, want string }{
		{"repo", "repo"},
		{"repo/a/b", "repo"},
		{"other/d", "other/d"},
	}
	for _, tt := range tests {
		if got := Root(filepath.Join(root, tt.dir)); got != filepath.Join(root, tt.want) {
			t.Errorf("Root(%q) = %q, want %q", tt.dir, got, tt.want)
		}
	}
}

func TestFiles(t *testing.T) {
	files := map[string]string{
		"b.go": "", "a/c.go": "", ".hidden/x": "", ".dotfile": "", "node_modules/m.js": "", "out.log": "", ".gitignore": "*.log\n",
	}
	tests := []struct {
		name  string
		git   bool
		ended bool
		want  []string
	}{
		{"repository", true, false, []string{".dotfile", ".gitignore", ".hidden/x", "a/c.go", "b.go", "node_modules/m.js"}},
		{"plain directory", false, false, []string{".dotfile", ".gitignore", "a/c.go", "b.go", "out.log"}},
		{"cancelled", false, true, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := tree(t, files)
			t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(root))
			if tt.git {
				if out, err := exec.Command("git", "init", "-q", root).CombinedOutput(); err != nil {
					t.Fatalf("%v: %s", err, out)
				}
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if tt.ended {
				cancel()
			}
			got := Files(ctx, root)
			for i := range got {
				got[i] = filepath.ToSlash(got[i])
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestSearch(t *testing.T) {
	root := tree(t, map[string]string{
		"a": "one\r\ntwo one one\n", "b": "none\nlast one", "binary": "one\x00", "huge": strings.Repeat("one\n", maxSize/4+1),
	})
	files := []string{"a", "missing", "binary", "huge", ".", "b"}
	tests := []struct {
		pattern string
		limit   int
		want    []string
	}{
		{"one", 10, []string{"a:0:0-3 one", "a:1:4-7 two one one", "b:0:1-4 none", "b:1:5-8 last one"}},
		{"^one$", 10, []string{"a:0:0-3 one"}},
		{"one", 1, []string{"a:0:0-3 one"}},
		{"one", 3, []string{"a:0:0-3 one", "a:1:4-7 two one one", "b:0:1-4 none"}},
		{"zzz", 10, nil},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprint(tt.pattern, tt.limit), func(t *testing.T) {
			var got []string
			for _, h := range Search(t.Context(), root, files, regexp.MustCompile(tt.pattern), tt.limit) {
				got = append(got, fmt.Sprintf("%s:%d:%d-%d %s", h.Path, h.Line, h.Start, h.End, h.Text))
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
	ended, cancel := context.WithCancel(t.Context())
	cancel()
	if got := Search(ended, root, files, regexp.MustCompile("one"), 10); got != nil {
		t.Errorf("a cancelled search returned %v", got)
	}
}
