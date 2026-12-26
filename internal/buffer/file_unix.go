//go:build unix

package buffer

import (
	"io/fs"
	"os"
	"syscall"
)

// canReplace reports whether renaming tmp over the file at path would leave it
// equivalent: same owner and group, and no other hard links to break. It also
// copies what metadata it can onto tmp.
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
	if from, err := os.Open(path); err == nil {
		if now, err := from.Stat(); err == nil && os.SameFile(orig, now) {
			copyAttrs(from, tmp)
		}
		_ = from.Close()
	}
	return true
}
