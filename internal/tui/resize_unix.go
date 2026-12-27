//go:build unix

package tui

import (
	"os"
	"os/signal"
	"syscall"
)

// sizeSignals returns a channel that gets something whenever the system has
// another size for the terminal, and what ends that.
//
// The library only listens for this if the terminal doesn't send reports of its
// own. But such a report can be here before the system knows the size, and
// nothing would come after it.
func sizeSignals() (<-chan os.Signal, func()) {
	c := make(chan os.Signal, 1)
	signal.Notify(c, syscall.SIGWINCH)
	return c, func() { signal.Stop(c) }
}
