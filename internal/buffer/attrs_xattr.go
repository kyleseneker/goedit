//go:build darwin || linux

package buffer

import (
	"os"
	"strings"

	"golang.org/x/sys/unix"
)

// copyAttrs copies extended attributes, such as Finder tags. It does what it
// can: some attributes belong to the system and can't be set.
func copyAttrs(from, to *os.File) {
	in, out := int(from.Fd()), int(to.Fd())
	names := make([]byte, 64<<10)
	n, err := unix.Flistxattr(in, names)
	if err != nil {
		return
	}
	for name := range strings.SplitSeq(string(names[:n]), "\x00") {
		if name == "" {
			continue
		}
		size, _ := unix.Fgetxattr(in, name, nil)
		val := make([]byte, max(0, size))
		if n, err := unix.Fgetxattr(in, name, val); err == nil {
			_ = unix.Fsetxattr(out, name, val[:min(n, len(val))], 0)
		}
	}
}
