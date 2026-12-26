package terminal

import (
	"errors"
	"fmt"

	"golang.org/x/sys/unix"
)

// unlock lets a program use a new terminal, and returns the name it goes by.
func unlock(fd int) (string, error) {
	var stat unix.Stat_t
	err := errors.Join(unix.IoctlSetInt(fd, unix.TIOCPTYGRANT, 0), unix.IoctlSetInt(fd, unix.TIOCPTYUNLK, 0), unix.Fstat(fd, &stat))
	return fmt.Sprintf("/dev/ttys%03d", unix.Minor(uint64(stat.Rdev))), err
}
