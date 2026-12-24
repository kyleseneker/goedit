//go:build !unix

package buffer

import (
	"io/fs"
	"os"
)

func canReplace(string, fs.FileInfo, *os.File) bool { return true }
