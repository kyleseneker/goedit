// Package project finds the files that belong together and searches them.
package project

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
)

// Root returns the directory that a project starts in: the nearest one holding
// a Git repository, or else dir itself.
func Root(dir string) string {
	for d := dir; ; d = filepath.Dir(d) {
		if IsRoot(d) {
			return d
		}
		if d == filepath.Dir(d) {
			return dir
		}
	}
}

// IsRoot reports whether a directory holds a Git repository.
func IsRoot(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, ".git"))
	return err == nil
}

// maxFiles keeps a stray start in "/" from going on forever.
const maxFiles = 200_000

// skipped are directories full of files that nobody edits. Git usually knows
// better, so this matters only outside a repository.
var skipped = []string{"node_modules", "vendor", "target", "dist", "build", "__pycache__"}

// Files lists the files in a project, relative to its root and with forward
// slashes. In a Git repository those are the ones that aren't ignored.
func Files(ctx context.Context, root string) []string {
	// The option stops a repository from choosing a program for Git to run.
	cmd := exec.CommandContext(ctx, "git", "-c", "core.fsmonitor=false",
		"ls-files", "-z", "--cached", "--others", "--exclude-standard")
	cmd.Dir = root
	if out, err := cmd.Output(); err == nil {
		files := strings.FieldsFunc(string(out), func(r rune) bool { return r == 0 })
		slices.Sort(files)
		return slices.Compact(files)
	}
	var files []string
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		switch {
		case ctx.Err() != nil || len(files) >= maxFiles:
			return fs.SkipAll
		case path == root:
			return nil
		case d.IsDir() && (err != nil || d.Name()[0] == '.' || slices.Contains(skipped, d.Name())):
			return fs.SkipDir
		case d.Type().IsRegular():
			rel, _ := filepath.Rel(root, path) // can't fail: path is inside root
			files = append(files, filepath.ToSlash(rel))
		}
		return nil
	})
	return files
}

// GitCopy returns a file as Git has it: as it was last staged or committed. It
// returns false if Git doesn't have the file.
func GitCopy(path string) ([]byte, bool) {
	path, err := filepath.EvalSymlinks(path) // or else Git gives where a link goes
	if err != nil {
		return nil, false
	}
	// As above, nothing here may run a program that the repository chose. That
	// goes for filters too, so files kept elsewhere can't be compared.
	cmd := exec.Command("git", "-c", "core.fsmonitor=false", "cat-file", "blob", ":./"+filepath.Base(path))
	cmd.Dir = filepath.Dir(path)
	cmd.Env = append(os.Environ(), "GIT_NO_LAZY_FETCH=1") // not from the network
	data, err := cmd.Output()
	return data, err == nil && !bytes.HasPrefix(data, []byte("version https://git-lfs."))
}

// Hit is a line that matches a search.
type Hit struct {
	Path       string
	Line       int    // from 0
	Text       string // the whole line
	Start, End int    // the first match in it
}

// maxSize is the largest file worth searching.
const maxSize = 4 << 20

// Search looks for a pattern in files, which are relative to root. For those in
// unsaved, it looks in the text given there instead. It returns the first hits
// in order, up to a limit, or nil if ctx ends first.
func Search(ctx context.Context, root string, files []string, unsaved map[string]string, re *regexp.Regexp, limit int) []Hit {
	hits := make([][]Hit, len(files))
	var next, total atomic.Int64
	var wg sync.WaitGroup
	for range min(runtime.GOMAXPROCS(0), 8) {
		wg.Go(func() {
			// Files are taken in order, so by the time there are enough hits,
			// no earlier file has been left out.
			for total.Load() < int64(limit) && ctx.Err() == nil {
				i := int(next.Add(1)) - 1
				if i >= len(files) {
					return
				}
				if s, ok := unsaved[files[i]]; ok {
					hits[i] = searchText(files[i], []byte(s), re, limit)
				} else {
					hits[i] = searchFile(root, files[i], re, limit)
				}
				total.Add(int64(len(hits[i])))
			}
		})
	}
	wg.Wait()
	if ctx.Err() != nil {
		return nil
	}
	all := slices.Concat(hits...)
	return all[:min(len(all), limit)]
}

func searchFile(root, path string, re *regexp.Regexp, limit int) []Hit {
	full := filepath.Join(root, path)
	info, err := os.Stat(full)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxSize {
		return nil
	}
	data, err := os.ReadFile(full)
	if err != nil || bytes.IndexByte(data[:min(len(data), 8000)], 0) >= 0 {
		return nil
	}
	return searchText(path, bytes.TrimPrefix(data, []byte("\ufeff")), re, limit)
}

func searchText(path string, data []byte, re *regexp.Regexp, limit int) []Hit {
	var hits []Hit
	n := 0
	for line := range bytes.Lines(data) {
		line = bytes.TrimRight(line, "\r\n")
		if at := re.FindIndex(line); at != nil && len(hits) < limit {
			hits = append(hits, Hit{Path: path, Line: n, Text: string(line), Start: at[0], End: at[1]})
		}
		n++
	}
	return hits
}
