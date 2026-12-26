package tui

import (
	"sync/atomic"
	"time"

	"github.com/gdamore/tcell/v3"
)

// lendable makes sure that nothing goes on reading from the terminal once it is
// given to another program. The library doesn't wait for the last read to end,
// and that would swallow the next thing typed.
type lendable struct {
	tcell.Tty
	reading chan struct{} // has something in it during a read
	stopped atomic.Bool
}

// Terminal returns a terminal that can be given to other programs.
func Terminal(tty tcell.Tty) tcell.Tty {
	return &lendable{Tty: tty, reading: make(chan struct{}, 1)}
}

func (t *lendable) Start() error {
	err := t.Tty.Start()
	t.stopped.Store(false)
	return err
}

func (t *lendable) Read(b []byte) (int, error) {
	t.reading <- struct{}{}
	defer func() { <-t.reading }()
	if t.stopped.Load() {
		return 0, nil
	}
	return t.Tty.Read(b)
}

// Drain has a read come back, even if nothing is typed.
func (t *lendable) Drain() error {
	t.stopped.Store(true)
	return t.Tty.Drain()
}

// Stop waits for that, though not forever.
func (t *lendable) Stop() error {
	select {
	case t.reading <- struct{}{}:
		defer func() { <-t.reading }()
	case <-time.After(patience):
	}
	return t.Tty.Stop()
}

// patience is far longer than it takes.
const patience = 300 * time.Millisecond
