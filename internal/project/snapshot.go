package project

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
)

// Stamp tells whether a file has changed, without reading it.
type Stamp struct{ time, size int64 }

func stamp(info fs.FileInfo) Stamp { return Stamp{info.ModTime().UnixNano(), info.Size()} }

// Snapshot returns a stamp for each file in a project, by its path as Files gives
// it, or nil if ctx ends first. Outside a Git repository, that is only the files
// in the folder itself: it could be anywhere, and hold all that someone has.
//
// Files that are known already are looked for too. One that Git ignores from now
// on is still there.
func Snapshot(ctx context.Context, root string, known map[string]Stamp) map[string]Stamp {
	var names []string
	if IsRoot(root) {
		names = Files(ctx, root)
	} else {
		entries, _ := os.ReadDir(root) // or as many as could be read
		for _, d := range entries {
			if !temporary(d.Name()) { // as Files leaves them out
				names = append(names, d.Name())
			}
		}
	}
	for name := range known {
		names = append(names, name)
	}
	all := make(map[string]Stamp, len(names))
	for _, name := range names {
		if ctx.Err() != nil {
			return nil
		}
		if _, ok := all[name]; ok {
			continue
		}
		if info, err := os.Lstat(filepath.Join(root, name)); err == nil && !info.IsDir() {
			all[name] = stamp(info)
		}
	}
	return all
}
