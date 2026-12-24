//go:build unix

package tui

import (
	"os"
	"os/signal"
	"syscall"
	"time"
)

// stopProcess does what Ctrl-Z normally does, and returns once the process has
// been continued with "fg".
func stopProcess() {
	stopWith(func() { _ = syscall.Kill(0, syscall.SIGTSTP) })
}

func stopWith(stop func()) {
	cont := make(chan os.Signal, 1)
	signal.Notify(cont, syscall.SIGCONT)
	defer signal.Stop(cont)
	stop()
	select {
	case <-cont:
	case <-time.After(200 * time.Millisecond):
		// The system ignores the request if no shell could resume us.
	}
}
