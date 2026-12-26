package terminal

import (
	"errors"
	"fmt"

	"golang.org/x/sys/unix"
)

// unlock lets a program use a new terminal, and returns the name it goes by.
func unlock(fd int) (string, error) {
	n, err := unix.IoctlGetUint32(fd, unix.TIOCGPTN)
	return fmt.Sprintf("/dev/pts/%d", n), errors.Join(err, unix.IoctlSetPointerInt(fd, unix.TIOCSPTLCK, 0))
}
