//go:build darwin || dragonfly || freebsd || illumos || linux || netbsd || openbsd

package recovery

import (
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

// lock locks a file until it is closed, alone or along with others. It reports
// false if someone else's lock is in the way, but not if this disk has no locks.
func lock(f *os.File, alone bool) bool {
	how := unix.LOCK_SH
	if alone {
		how = unix.LOCK_EX
	}
	return !errors.Is(unix.Flock(int(f.Fd()), how|unix.LOCK_NB), unix.EWOULDBLOCK)
}
