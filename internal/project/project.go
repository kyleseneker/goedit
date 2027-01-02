// Package project finds the files that belong together and searches them.
package project

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/kyleseneker/goedit/internal/buffer"
	"github.com/kyleseneker/goedit/internal/diff"
	"github.com/kyleseneker/goedit/internal/regex"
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
// slashes. In a Git repository those are the ones that aren't ignored. It leaves
// out the file that a save writes first, wherever that is.
func Files(ctx context.Context, root string) []string {
	if out, err := command(ctx, root, "ls-files", "-z", "--cached", "--others", "--exclude-standard").Output(); err == nil {
		files := strings.FieldsFunc(string(out), func(r rune) bool { return r == 0 })
		files = slices.DeleteFunc(files, temporary)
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
		case d.Type().IsRegular() && !temporary(d.Name()):
			rel, _ := filepath.Rel(root, path) // can't fail: path is inside root
			files = append(files, filepath.ToSlash(rel))
		}
		return nil
	})
	return files
}

// temporary reports whether a path, with forward slashes, is that of a file that
// a save writes first and then puts in the place of the real one. It is gone a
// moment later, and choosing it from a list would open a new file by its name.
func temporary(path string) bool {
	return buffer.IsTemp(path[strings.LastIndexByte(path, '/')+1:])
}

// GitCopy returns a file as Git has it: as it was last staged or committed. It
// returns false if Git doesn't have the file.
func GitCopy(path string) ([]byte, bool) {
	path, err := filepath.EvalSymlinks(path) // or else Git gives where a link goes
	if err != nil {
		return nil, false
	}
	// Filters could be anything too, so files kept elsewhere can't be compared.
	data, err := git(filepath.Dir(path), nil, "cat-file", "blob", ":./"+filepath.Base(path))
	return data, err == nil && !bytes.HasPrefix(data, []byte("version https://git-lfs."))
}

// Stage replaces a file as Git has it, for the next commit. That has to be what
// it was, so that nothing staged by others in the meantime gets lost.
func Stage(path string, was, now []byte) error {
	path, err := filepath.EvalSymlinks(path)
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	entry, err := git(dir, nil, "ls-files", "--stage", "--full-name", "-z", "--", filepath.Base(path))
	if err != nil {
		return err
	}
	// It is the mode, the name of the contents, 0, a tab, and the path.
	about, name, _ := strings.Cut(strings.TrimSuffix(string(entry), "\x00"), "\t")
	fields := strings.Fields(about)
	if len(fields) != 3 || fields[2] != "0" {
		return errors.New("the file isn't in Git, or in conflict there")
	}
	has, err := git(dir, nil, "cat-file", "blob", fields[1])
	if err != nil {
		return err
	}
	if !bytes.Equal(has, was) {
		return errors.New("something else was staged in the meantime")
	}
	id, err := git(dir, now, "hash-object", "-w", "--stdin")
	if err != nil {
		return err
	}
	entry = fmt.Appendf(nil, "%s %s 0\t%s\x00", fields[0], bytes.TrimSpace(id), name)
	_, err = git(dir, entry, "update-index", "-z", "--index-info")
	return err
}

// Blame returns who last changed a line of a file, counted from 0, and the
// message of that commit. It returns "" if the line isn't committed. text is what
// the file holds, saved or not.
func Blame(path string, text []byte, line int) (string, error) {
	path, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	dir, name := filepath.Dir(path), filepath.Base(path)
	was, err := git(dir, nil, "cat-file", "blob", "HEAD:./"+name)
	if err != nil {
		return "", err
	}
	// Git could work out where the line was, but would put the text through a
	// filter first, which the repository chooses.
	line, ok := before(lines(was), lines(text), line)
	if !ok {
		return "", nil
	}
	at := strconv.Itoa(line + 1)
	out, err := git(dir, nil, "blame", "--porcelain", "--no-textconv", "-L", at+","+at, "HEAD", "--", name)
	if err != nil {
		return "", err
	}
	commit, _, _ := strings.Cut(string(out), " ")
	out, err = git(dir, nil, "show", "-s", "--no-color", "--no-show-signature", "--date=short", "--format=%h by %an, %ar (%ad)%n%n%B", commit)
	return string(out), err
}

// before returns where a line of the new text was in the old one, or false if it
// wasn't there.
func before(old, new []string, line int) (int, bool) {
	was := line
	for _, h := range diff.Lines(old, new) {
		if line < h.NewFrom {
			break
		}
		if line < h.NewTo {
			return 0, false
		}
		was = line - h.NewTo + h.OldTo
	}
	return was, line < len(new)
}

func lines(data []byte) []string {
	var all []string
	for line := range bytes.Lines(data) {
		all = append(all, string(bytes.TrimRight(line, "\r\n")))
	}
	return all
}

// git runs Git, and returns what it prints. If it fails, the error is what it says
// about that.
func git(dir string, input []byte, args ...string) ([]byte, error) {
	cmd := command(context.Background(), dir, args...)
	cmd.Stdin = bytes.NewReader(input)
	out, err := cmd.Output()
	var failed *exec.ExitError
	if errors.As(err, &failed) && len(failed.Stderr) > 0 {
		first, _, _ := strings.Cut(string(failed.Stderr), "\n")
		err = errors.New(strings.TrimPrefix(first, "fatal: "))
	}
	return out, err
}

// command returns one for Git to run in a folder. Anyone may have made the
// repository, so nothing it says there gets to choose a program to run. Reading
// a file that's missing would run one too, to fetch it.
func command(ctx context.Context, dir string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "git", append([]string{
		"--literal-pathspecs",
		"-c", "core.fsmonitor=false",
		"-c", "core.hooksPath=/dev/null",
		"-c", "safe.bareRepository=explicit", // or else any folder in a project can pass for a repository
	}, args...)...)
	cmd.Dir = dir
	cmd.Env = append(cmd.Environ(), "GIT_NO_LAZY_FETCH=1", "GIT_ALLOW_PROTOCOL=none")
	return cmd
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
//
// It leaves out links. What they lead to is either in the project under its own
// name, or not in it, and nothing says so when someone replaces what was found.
func Search(ctx context.Context, root string, files []string, unsaved map[string]string, re *regex.Regex, limit int) []Hit {
	dir, err := os.OpenRoot(root)
	if err != nil {
		return nil
	}
	defer func() { _ = dir.Close() }()
	hits := make([][]Hit, len(files))
	folders := together(files)
	var next, total atomic.Int64
	var wg sync.WaitGroup
	for range min(runtime.GOMAXPROCS(0), 8) {
		wg.Go(func() {
			// These are taken in order and always finished, so by the time there
			// are enough hits, no earlier file has been left out.
			for total.Load() < int64(limit) && ctx.Err() == nil {
				i := int(next.Add(1)) - 1
				if i >= len(folders) {
					return
				}
				from, to := folders[i].from, folders[i].to
				// Getting to a file opens each folder on the way, which can take longer
				// than reading it. This does so once for all of them.
				in, err := dir.OpenRoot(filepath.Dir(files[from]))
				for i := from; i < to && ctx.Err() == nil; i++ {
					if s, ok := unsaved[files[i]]; ok {
						hits[i] = searchText(files[i], s, re, limit)
					} else if err == nil {
						hits[i] = searchFile(in, files[i], re, limit)
					}
					total.Add(int64(len(hits[i])))
				}
				if err == nil {
					_ = in.Close()
				}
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

// some are files that are next to each other in a list.
type some struct{ from, to int }

// maxTogether limits how many files are searched without looking at whether there
// are enough hits, and leaves something for others to do in a large folder.
const maxTogether = 16

// together divides files into those in the same folder.
func together(files []string) []some {
	var all []some
	last := ""
	for i, f := range files {
		folder := f[:strings.LastIndexByte(f, '/')+1]
		if n := len(all) - 1; n >= 0 && folder == last && i-all[n].from < maxTogether {
			all[n].to = i + 1
		} else {
			all = append(all, some{i, i + 1})
		}
		last = folder
	}
	return all
}

func searchFile(folder *os.Root, path string, re *regex.Regex, limit int) []Hit {
	name := filepath.Base(path)
	info, err := folder.Lstat(name)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxSize {
		return nil
	}
	data, err := folder.ReadFile(name)
	if err != nil || bytes.IndexByte(data[:min(len(data), 8000)], 0) >= 0 {
		return nil
	}
	return searchText(path, strings.TrimPrefix(string(data), "\ufeff"), re, limit)
}

func searchText(path, s string, re *regex.Regex, limit int) []Hit {
	var hits []Hit
	n := 0
	for line := range strings.Lines(s) {
		line = strings.TrimRight(line, "\r\n")
		if at := re.FindStringIndex(line); at != nil && len(hits) < limit {
			// A copy of the line, as the line itself would keep the whole file in memory.
			hits = append(hits, Hit{Path: path, Line: n, Text: strings.Clone(line), Start: at[0], End: at[1]})
		}
		n++
	}
	return hits
}
