//go:build unix

package tui

import (
	"syscall"
	"testing"
	"time"
)

func TestStopWith(t *testing.T) {
	tests := []struct {
		name string
		stop func()
		fast bool // returns as soon as the process is continued
	}{
		{"continued", func() { _ = syscall.Kill(syscall.Getpid(), syscall.SIGCONT) }, true},
		{"request ignored", func() {}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			start := time.Now()
			stopWith(tt.stop)
			if fast := time.Since(start) < 150*time.Millisecond; fast != tt.fast {
				t.Errorf("took %v", time.Since(start))
			}
		})
	}
}
