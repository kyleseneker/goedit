//go:build !unix

package state

import (
	"io/fs"
	"os"
)

// owner can't tell, so everything is the user's.
func owner(fs.FileInfo) int { return os.Geteuid() }
