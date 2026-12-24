//go:build darwin || linux

package buffer

import (
	"strings"

	"golang.org/x/sys/unix"
)

// copyAttrs copies extended attributes, such as Finder tags. It does what it
// can: some attributes belong to the system and can't be set.
func copyAttrs(from, to string) {
	names := make([]byte, 64<<10)
	n, err := unix.Listxattr(from, names)
	if err != nil {
		return
	}
	for name := range strings.SplitSeq(string(names[:n]), "\x00") {
		if name == "" {
			continue
		}
		size, err := unix.Getxattr(from, name, nil)
		if err != nil {
			continue
		}
		val := make([]byte, size)
		if size, err = unix.Getxattr(from, name, val); err == nil {
			_ = unix.Setxattr(to, name, val[:size], 0)
		}
	}
}
