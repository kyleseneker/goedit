//go:build unix

package buffer

import (
	"io/fs"
	"os"
	"syscall"
)

// canReplace reports whether renaming tmp over the file at path would leave it
// equivalent: same owner, group, and access list, and no other hard links to
// break. It also copies what metadata it can onto tmp.
func canReplace(path string, orig fs.FileInfo, tmp *os.File) bool {
	fi, err := tmp.Stat()
	if err != nil {
		return false
	}
	o, ok1 := orig.Sys().(*syscall.Stat_t)
	n, ok2 := fi.Sys().(*syscall.Stat_t)
	if !ok1 || !ok2 || o.Nlink != 1 {
		return false
	}
	if (o.Uid != n.Uid || o.Gid != n.Gid) && tmp.Chown(int(o.Uid), int(o.Gid)) != nil {
		return false
	}
	from, err := os.Open(path)
	if err != nil {
		return true
	}
	defer func() { _ = from.Close() }()
	if now, err := from.Stat(); err != nil || !os.SameFile(orig, now) {
		return true // which comes up again before it is replaced
	}
	copyAttrs(from, tmp)
	return keepAccess(from, tmp)
}

func swap(from, to string) error { return os.Rename(from, to) }
