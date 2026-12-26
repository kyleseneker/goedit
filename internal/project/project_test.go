package project

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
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
			if got := Files(ctx, root); !slices.Equal(got, tt.want) {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestSearch(t *testing.T) {
	root := tree(t, map[string]string{
		"a": "one\r\ntwo one one\n", "b": "none\nlast one", "binary": "one\x00", "bom": "\ufeffa zoo\n", "edited": "a zoo\n", "huge": strings.Repeat("one\n", maxSize/4+1),
	})
	files := []string{"a", "missing", "binary", "huge", ".", "b", "bom", "edited", "new"}
	unsaved := map[string]string{"edited": "a zebra\n", "new": "zebra"}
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
		{"zoo", 10, []string{"bom:0:2-5 a zoo"}},
		{"zebra", 10, []string{"edited:0:2-7 a zebra", "new:0:0-5 zebra"}},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprint(tt.pattern, tt.limit), func(t *testing.T) {
			var got []string
			for _, h := range Search(t.Context(), root, files, unsaved, regexp.MustCompile(tt.pattern), tt.limit) {
				got = append(got, fmt.Sprintf("%s:%d:%d-%d %s", h.Path, h.Line, h.Start, h.End, h.Text))
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
	ended, cancel := context.WithCancel(t.Context())
	cancel()
	if got := Search(ended, root, files, unsaved, regexp.MustCompile("one"), 10); got != nil {
		t.Errorf("a cancelled search returned %v", got)
	}
}

func TestGitCopy(t *testing.T) {
	const pointer = "version https://git-lfs.github.com/spec/v1\noid sha256:0\n"
	odd := "b: c.txt"
	if runtime.GOOS == "windows" {
		odd = "b c.txt" // a name can't have a colon in it there
	}
	root := tree(t, map[string]string{"a.txt": "one\n", "sub/" + odd: "two\r\n", "empty": "", "big": pointer, "new.txt": "new\n"})
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git("init", "-q")
	git("config", "core.autocrlf", "false")
	git("add", "a.txt", "sub", "empty", "big")
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("a.txt", filepath.Join(root, "link")); err != nil {
		t.Skip(err)
	}
	git("add", "link")
	outside := tree(t, map[string]string{"a.txt": "one\n"})
	tests := []struct {
		path, want string
		ok         bool
	}{
		{filepath.Join(root, "a.txt"), "one\n", true},
		{filepath.Join(root, "sub", odd), "two\r\n", true},
		{filepath.Join(root, "empty"), "", true},
		{filepath.Join(root, "link"), "one\n", true},
		{filepath.Join(root, "big"), pointer, false},
		{filepath.Join(root, "new.txt"), "", false},
		{filepath.Join(root, "gone"), "", false},
		{filepath.Join(outside, "a.txt"), "", false},
	}
	for _, tt := range tests {
		got, ok := GitCopy(tt.path)
		if ok != tt.ok || ok && string(got) != tt.want {
			t.Errorf("%s: got %q, %v", tt.path, got, ok)
		}
	}
}

// repository makes a Git repository with everything in it committed.
func repository(t *testing.T, files map[string]string) (root string, git func(args ...string) string) {
	t.Helper()
	root = tree(t, files)
	git = func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=Ada", "-c", "user.email=ada@example.com", "-c", "commit.gpgsign=false"}, args...)...)
		cmd.Dir = root
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return string(out)
	}
	git("init", "-q")
	git("config", "core.autocrlf", "false")
	git("add", ".")
	git("commit", "-q", "-m", "First\n\nWith a reason.")
	return root, git
}

func TestStage(t *testing.T) {
	odd := "sub/[a]\tb: *.txt"
	if runtime.GOOS == "windows" {
		odd = "sub/[a] b.txt"
	}
	tests := []struct{ name, path, was, now, err string }{
		{"a line", "a.txt", "one\ntwo\n", "one\n2\n", ""},
		{"nothing left", "a.txt", "one\ntwo\n", "", ""},
		{"other line breaks", "crlf", "one\r\n", "1\r\n2", ""},
		{"an odd name", odd, "odd\n", "odder\n", ""},
		{"a program", "run.sh", "echo\n", "echo hi\n", ""},
		{"it was something else", "a.txt", "one\n", "1\n", "something else was staged in the meantime"},
		{"it is new", "new", "", "1\n", "the file isn't in Git, or in conflict there"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root, git := repository(t, map[string]string{"a.txt": "one\ntwo\n", "crlf": "one\r\n", odd: "odd\n", "run.sh": "echo\n"})
			git("update-index", "--chmod=+x", "run.sh")
			if err := os.WriteFile(filepath.Join(root, "new"), nil, 0o644); err != nil {
				t.Fatal(err)
			}
			modes := func() string { return regexp.MustCompile(`(?m) .*$`).ReplaceAllString(git("ls-files", "--stage"), "") }
			before := modes()
			path := filepath.Join(root, tt.path)
			err := Stage(path, []byte(tt.was), []byte(tt.now))
			if (err != nil) != (tt.err != "") || err != nil && !strings.Contains(err.Error(), tt.err) {
				t.Fatalf("got the error %v, want %q", err, tt.err)
			}
			if got, ok := GitCopy(path); err == nil && (!ok || string(got) != tt.now) {
				t.Errorf("Git has %q now, want %q", got, tt.now)
			}
			if after := modes(); after != before {
				t.Errorf("the files are\n%s, which were\n%s", after, before)
			}
		})
	}
}

// Whatever goes wrong with Git, its own words say what.
func TestStageFails(t *testing.T) {
	tests := []struct {
		name  string
		spoil func(root string) error
		err   string
	}{
		{"no repository", func(root string) error { return os.Rename(filepath.Join(root, ".git"), filepath.Join(root, "git")) }, "not a git repository"},
		{"something else is at it", func(root string) error { return os.WriteFile(filepath.Join(root, ".git", "index.lock"), nil, 0o644) }, "index.lock"},
		{"the contents are lost", func(root string) error { return os.RemoveAll(filepath.Join(root, ".git", "objects", "56")) }, ""},
		{"nowhere to put the new ones", func(root string) error {
			if err := os.RemoveAll(filepath.Join(root, ".git", "objects", "d0")); err != nil {
				return err
			}
			return os.WriteFile(filepath.Join(root, ".git", "objects", "d0"), nil, 0o644)
		}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root, _ := repository(t, map[string]string{"a.txt": "one\n"})
			if err := tt.spoil(root); err != nil {
				t.Fatal(err)
			}
			err := Stage(filepath.Join(root, "a.txt"), []byte("one\n"), []byte("1\n"))
			if err == nil || !strings.Contains(err.Error(), tt.err) || strings.Contains(err.Error(), "fatal") || strings.Contains(err.Error(), "\n") {
				t.Errorf("got the error %v, want %q", err, tt.err)
			}
		})
	}
}

func TestBlame(t *testing.T) {
	root, git := repository(t, map[string]string{"a.txt": "one\ntwo\nthree\n", "sub/b": "b\n"})
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("one\n2\nthree\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git("commit", "-q", "-a", "-m", "Second")
	git("config", "color.ui", "always")
	if err := os.WriteFile(filepath.Join(root, "new"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	first, second := `^[0-9a-f]+ by Ada, .* ago \(\d{4}-\d\d-\d\d\)\n\nFirst\n\nWith a reason.\n+$`, `^[0-9a-f]+ by Ada, .*\n\nSecond\n+$`
	tests := []struct {
		name, path, text string
		line             int
		want, err        string // patterns
	}{
		{"the first commit", "a.txt", "one\n2\nthree\n", 0, first, ""},
		{"the second", "a.txt", "one\n2\nthree\n", 1, second, ""},
		{"after lines that aren't saved", "a.txt", "new\nnewer\none\n2\nthree\n", 3, second, ""},
		{"such a line", "a.txt", "new\nnewer\none\n2\nthree\n", 1, "^$", ""},
		{"in a folder", "sub/b", "b\n", 0, first, ""},
		{"past the end", "a.txt", "", 0, "^$", "has only 0 lines"},
		{"not in Git", "new", "x\n", 0, "^$", "no such path"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Blame(filepath.Join(root, tt.path), []byte(tt.text), tt.line)
			if !regexp.MustCompile(tt.want).MatchString(got) {
				t.Errorf("got %q, want %s", got, tt.want)
			}
			if (err != nil) != (tt.err != "") || err != nil && !strings.Contains(err.Error(), tt.err) {
				t.Errorf("got the error %v, want %q", err, tt.err)
			}
		})
	}
}

func TestGitWithoutFile(t *testing.T) {
	gone := filepath.Join(t.TempDir(), "gone")
	if err := Stage(gone, nil, nil); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("staging it gave %v", err)
	}
	if _, err := Blame(gone, nil, 0); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("asking about it gave %v", err)
	}
}
