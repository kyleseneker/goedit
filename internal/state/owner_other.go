//go:build !unix

package state

import "io/fs"

func owner(fs.FileInfo) int { return 0 }
