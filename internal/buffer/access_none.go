//go:build unix && !darwin

package buffer

import "os"

// keepAccess has nothing to do. Linux keeps access lists in extended attributes,
// and has no way to set when a file was created.
func keepAccess(*os.File, *os.File) bool { return true }
