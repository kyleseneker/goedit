//go:build !unix && !windows

package buffer

import (
	"io/fs"
	"os"
)

func canReplace(string, fs.FileInfo, *os.File) bool { return true }

func swap(from, to string) error { return os.Rename(from, to) }
