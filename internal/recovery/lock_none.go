//go:build !(darwin || dragonfly || freebsd || illumos || linux || netbsd || openbsd || windows)

package recovery

import "os"

// lock does nothing here, so every other run of goedit seems to be over.
func lock(*os.File, bool) bool { return true }
