package project

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/kyleseneker/goedit/internal/regex"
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

// A save writes a file of its own first, which then takes the place of the real
// one. A list made at that moment must not have it: it is gone before anyone can
// choose it, and opening it then would start a new file by its name.
func TestFilesLeavesOutSaves(t *testing.T) {
	tests := []struct {
		name, file string
		want       bool
	}{
		{"a save", ".goedit-123", false},
		{"a save in a folder", "a/b/.goedit-4294967295", false},
		{"another file", "a/b/c.go", true},
		{"a rescue copy", "c.go.goedit-save", true},
		{"a later rescue copy", "c.go.goedit-save.1", true},
		{"a file of the user's", ".goedit-notes", true},
		{"a file of the user's in a folder", "a/.goedit-12.bak", true},
		{"no digits", ".goedit-", true},
		{"not at the start", "a/c.goedit-12", true},
	}
	files := map[string]string{}
	for _, tt := range tests {
		files[tt.file] = ""
	}
	for _, git := range []bool{true, false} {
		root := tree(t, files)
		t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(root))
		if git {
			if out, err := exec.Command("git", "init", "-q", root).CombinedOutput(); err != nil {
				t.Fatalf("%v: %s", err, out)
			}
		}
		got := Files(t.Context(), root)
		for _, tt := range tests {
			t.Run(fmt.Sprintf("%s, with Git: %v", tt.name, git), func(t *testing.T) {
				if slices.Contains(got, tt.file) != tt.want {
					t.Errorf("%q listed: %v, want %v, in %q", tt.file, !tt.want, tt.want, got)
				}
			})
		}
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
			for _, h := range Search(t.Context(), root, files, unsaved, regex.MustCompile(tt.pattern), tt.limit) {
				got = append(got, fmt.Sprintf("%s:%d:%d-%d %s", h.Path, h.Line, h.Start, h.End, h.Text))
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
	ended, cancel := context.WithCancel(t.Context())
	cancel()
	if got := Search(ended, root, files, unsaved, regex.MustCompile("one"), 10); got != nil {
		t.Errorf("a cancelled search returned %v", got)
	}
	if got := Search(t.Context(), filepath.Join(root, "gone"), files, unsaved, regex.MustCompile("one"), 10); got != nil {
		t.Errorf("a search of a missing folder returned %v", got)
	}
}

// Files must be searched in the order given, wherever they are, and none before the
// last hit may be missing.
func TestSearchInFolders(t *testing.T) {
	texts, unsaved := map[string]string{}, map[string]string{"new/folder/a": "one\n", "a/x3": "one\none\n"}
	var files, want []string
	for _, folder := range []string{"", "a/", "a/b/c/", "d/"} {
		for i := range 2*maxTogether + 5 {
			name := fmt.Sprintf("%sx%d", folder, i)
			texts[name] = []string{"one\n", "two\n", "one\ntwo\none\n"}[i%3]
			files = append(files, name)
		}
	}
	files = append(files, "gone/a", "new/folder/a", "a/x1", "d/x0") // also out of order
	for _, f := range files {
		text, ok := unsaved[f]
		if !ok {
			text = texts[f]
		}
		for n, line := range strings.Split(text, "\n") {
			if line == "one" {
				want = append(want, fmt.Sprintf("%s:%d", f, n))
			}
		}
	}
	root := tree(t, texts)
	for _, limit := range []int{0, 1, 2, 30, maxTogether, 70, len(want) - 1, len(want), len(want) + 1} {
		var got []string
		for _, h := range Search(t.Context(), root, files, unsaved, regex.MustCompile("one"), limit) {
			got = append(got, fmt.Sprintf("%s:%d", h.Path, h.Line))
		}
		if want := want[:min(limit, len(want))]; !slices.Equal(got, want) {
			t.Fatalf("with a limit of %d: got %q, want %q", limit, got, want)
		}
	}
}

func BenchmarkSearch(b *testing.B) {
	root := b.TempDir()
	var files []string
	for i := range 2000 {
		name := fmt.Sprintf("src/main/folder%d/file%d", i/10, i)
		files = append(files, name)
		if err := os.MkdirAll(filepath.Join(root, filepath.Dir(name)), 0o755); err != nil {
			b.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name), []byte("some text\n"), 0o644); err != nil {
			b.Fatal(err)
		}
	}
	re := regex.MustCompile("needle")
	for b.Loop() {
		Search(b.Context(), root, files, nil, re, 10)
	}
}

func TestTogether(t *testing.T) {
	large := make([]string, maxTogether+1)
	for i := range large {
		large[i] = fmt.Sprintf("a/%d", i)
	}
	tests := []struct {
		name  string
		files []string
		want  []some
	}{
		{"none", nil, nil},
		{"at the top", []string{"a", "b"}, []some{{0, 2}}},
		{"in folders", []string{"a", "b/a", "b/b", "c/a"}, []some{{0, 1}, {1, 3}, {3, 4}}},
		{"in a folder inside", []string{"a/a", "a/b/a", "a/c"}, []some{{0, 1}, {1, 2}, {2, 3}}},
		{"too many", large, []some{{0, maxTogether}, {maxTogether, maxTogether + 1}}},
	}
	for _, tt := range tests {
		if got := together(tt.files); !slices.Equal(got, tt.want) {
			t.Errorf("%s: got %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestSearchLeavesOutLinks(t *testing.T) {
	outside := tree(t, map[string]string{"private": "one\n"})
	root := tree(t, map[string]string{"a": "one\n"})
	for name, to := range map[string]string{"file": filepath.Join(outside, "private"), "folder": outside, "inside": "a"} {
		if err := os.Symlink(to, filepath.Join(root, name)); err != nil {
			t.Skip(err) // it takes extra privileges on Windows
		}
	}
	files := []string{"a", "file", "folder/private", "inside", "../" + filepath.Base(outside) + "/private"}
	got := Search(t.Context(), root, files, nil, regex.MustCompile("one"), 10)
	if len(got) != 1 || got[0].Path != "a" {
		t.Errorf("found %v, want only the one in a", got)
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
			modes := func() string { return regex.MustCompile(`(?m) .*$`).ReplaceAllString(git("ls-files", "--stage"), "") }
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
		{"after lines that are gone", "a.txt", "2\r\nthree\r\n", 0, second, ""},
		{"after a changed line", "a.txt", "1\n2\nthree\n", 1, second, ""},
		{"before a changed line", "a.txt", "one\n2\n3\n", 0, first, ""},
		{"past the end", "a.txt", "", 0, "^$", ""},
		{"not in Git", "new", "x\n", 0, "^$", "not in 'HEAD'"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Blame(filepath.Join(root, tt.path), []byte(tt.text), tt.line)
			if !regex.MustCompile(tt.want).MatchString(got) {
				t.Errorf("got %q, want %s", got, tt.want)
			}
			if (err != nil) != (tt.err != "") || err != nil && !strings.Contains(err.Error(), tt.err) {
				t.Errorf("got the error %v, want %q", err, tt.err)
			}
		})
	}
}

// Whatever a repository says, it doesn't get to run anything. One can come with
// its own settings, or have another hidden in what looks like a folder.
func TestHostileRepository(t *testing.T) {
	for _, hidden := range []bool{false, true} {
		t.Run(fmt.Sprintf("hidden %v", hidden), func(t *testing.T) {
			root, git := repository(t, map[string]string{"a.txt": "one\ntwo\n", "sub/.gitignore": "*.log\n", "sub/b": "b\n", ".gitattributes": "*.txt filter=evil diff=evil\n"})
			marks := t.TempDir()
			run := func(name string) string { return "echo >'" + filepath.ToSlash(marks) + "/" + name + "'; cat" }
			for name, value := range map[string]string{
				"core.fsmonitor": run("fsmonitor"), "core.sshCommand": run("ssh"), "filter.evil.clean": run("clean"),
				"filter.evil.smudge": run("smudge"), "diff.evil.textconv": run("textconv"), "diff.external": run("diff"),
				"log.showSignature": "true", "gpg.program": run("gpg"), "core.pager": run("pager"),
				"core.repositoryFormatVersion": "1", "extensions.partialClone": "origin", "remote.origin.url": "ssh://x/y", "remote.origin.promisor": "true",
			} {
				git("config", name, value)
			}
			if err := os.WriteFile(filepath.Join(root, ".git", "hooks", "post-index-change"), []byte("#!/bin/sh\n"+run("hook")+"\n"), 0o755); err != nil {
				t.Fatal(err)
			}
			// Git wants to fetch this one, to know whether to leave out the new file.
			if err := os.WriteFile(filepath.Join(root, "sub", "new"), nil, 0o644); err != nil {
				t.Fatal(err)
			}
			id := strings.TrimSpace(git("-c", "core.fsmonitor=false", "rev-parse", ":sub/.gitignore"))
			git("-c", "core.fsmonitor=false", "-c", "core.hooksPath=/dev/null", "update-index", "--skip-worktree", "sub/.gitignore")
			if err := errors.Join(os.Remove(filepath.Join(root, "sub", ".gitignore")), os.Remove(filepath.Join(root, ".git", "objects", id[:2], id[2:]))); err != nil {
				t.Fatal(err)
			}
			if hidden {
				git("config", "core.bare", "false")
				git("config", "core.worktree", ".")
				inside, err := os.ReadDir(filepath.Join(root, ".git"))
				if err != nil {
					t.Fatal(err)
				}
				for _, f := range inside {
					if err := os.Rename(filepath.Join(root, ".git", f.Name()), filepath.Join(root, f.Name())); err != nil {
						t.Fatal(err)
					}
				}
				if err := os.Remove(filepath.Join(root, ".git")); err != nil {
					t.Fatal(err)
				}
			}
			ran := func() []string {
				all, _ := filepath.Glob(filepath.Join(marks, "*"))
				for _, name := range all {
					_ = os.Remove(name)
				}
				return all
			}
			ran() // for the steps so far
			path := filepath.Join(root, "a.txt")
			files := Files(t.Context(), root)
			if !slices.Contains(files, "a.txt") {
				t.Errorf("the files are %q", files)
			}
			_, known := GitCopy(path)
			by, blameErr := Blame(path, []byte("one\ntwo\n"), 0)
			stageErr := Stage(path, []byte("one\ntwo\n"), []byte("one\n2\n"))
			if works := known && by != "" && blameErr == nil && stageErr == nil; works == hidden {
				t.Errorf("Git has it: %v, by %q (%v), staging it: %v", known, by, blameErr, stageErr)
			}
			if all := ran(); len(all) > 0 {
				t.Errorf("it ran %q", all)
			}
		})
	}
}

func TestBlameWithoutHistory(t *testing.T) {
	root, git := repository(t, map[string]string{"a.txt": "one\n", "b.txt": ""})
	first := strings.TrimSpace(git("rev-parse", "HEAD^{tree}"))
	git("rm", "-q", "b.txt")
	git("commit", "-q", "-m", "Second")
	if err := os.Remove(filepath.Join(root, ".git", "objects", first[:2], first[2:])); err != nil {
		t.Fatal(err)
	}
	if got, err := Blame(filepath.Join(root, "a.txt"), []byte("one\n"), 0); err == nil {
		t.Errorf("got %q", got)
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
