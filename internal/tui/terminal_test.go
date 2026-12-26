package tui

import (
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gdamore/tcell/v3"
)

// slowTty is a terminal where nobody types. A read comes back some time after it
// was drained.
type slowTty struct {
	tcell.Tty
	takes   time.Duration
	drained atomic.Bool
	reads   atomic.Int32
	during  atomic.Bool // it was stopped during a read
	inside  atomic.Bool
}

func (s *slowTty) Start() error { s.drained.Store(false); return errors.New("started") }
func (s *slowTty) Drain() error { s.drained.Store(true); return errors.New("drained") }

func (s *slowTty) Read([]byte) (int, error) {
	s.reads.Add(1)
	s.inside.Store(true)
	defer s.inside.Store(false)
	for !s.drained.Load() {
		time.Sleep(time.Millisecond)
	}
	time.Sleep(s.takes)
	return 0, errors.New("read")
}

func (s *slowTty) Stop() error {
	s.during.Store(s.inside.Load())
	return errors.New("stopped")
}

func TestTerminal(t *testing.T) {
	tests := []struct {
		name   string
		takes  time.Duration
		during bool
	}{
		{"a read that comes back", 0, false},
		{"one that takes longer", patience / 10, false},
		{"one that takes forever", 2 * patience, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := &slowTty{takes: tt.takes}
			tty := Terminal(s)
			is := func(want string, err error) {
				t.Helper()
				if err == nil || err.Error() != want {
					t.Errorf("got %v, want %s", err, want)
				}
			}
			is("started", tty.Start())
			done := make(chan error)
			go func() {
				_, err := tty.Read(nil)
				done <- err
			}()
			for !s.inside.Load() {
				time.Sleep(time.Millisecond)
			}
			is("drained", tty.Drain())
			is("stopped", tty.Stop())
			if s.during.Load() != tt.during {
				t.Errorf("stopped during a read: %v, want %v", !tt.during, tt.during)
			}
			is("read", <-done)

			// One that comes too late is for whoever has the terminal now.
			if n, err := tty.Read(nil); n != 0 || err != nil || s.reads.Load() != 1 {
				t.Errorf("a late read gave %d, %v, as number %d", n, err, s.reads.Load())
			}
			is("started", tty.Start())
			s.drained.Store(true)
			_, err := tty.Read(nil)
			is("read", err)
		})
	}
}
