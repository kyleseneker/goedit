//go:build !unix

package recovery

import "io/fs"

func owner(fs.FileInfo) int { return 0 }
