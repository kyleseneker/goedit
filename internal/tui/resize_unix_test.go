//go:build unix

package tui

import (
	"strings"
	"sync/atomic"
	"syscall"
	"testing"

	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/vt"
)

// lateTerminal has the size that the system knows, whatever the terminal says.
type lateTerminal struct {
	vt.MockTerm
	size  atomic.Pointer[tcell.WindowSize]
	asked atomic.Int32 // how many times
}

func (l *lateTerminal) WindowSize() (tcell.WindowSize, error) {
	l.asked.Add(1)
	return *l.size.Load(), nil
}

func TestSizeSignals(t *testing.T) {
	tests := []struct {
		name string
		w, h int
	}{
		{"smaller", 30, 6},
		{"larger", 50, 14},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			late := &lateTerminal{MockTerm: vt.NewMockTerm(vt.MockOptSize{X: 40, Y: 10})}
			late.size.Store(&tcell.WindowSize{Width: 40, Height: 10})
			term := newTerminalOn(t, late, late, "text\n")
			done := make(chan error, 1)
			go func() { done <- Run(term.screen, term.ed, nil) }()
			eventually(t, "the text", func() bool { return strings.Contains(term.row(0), "text") })
			before := late.asked.Load()
			term.SetSize(vt.Coord{X: vt.Col(tt.w), Y: vt.Row(tt.h)}) // which sends a report
			// It asks once because of that, and once more when it draws.
			eventually(t, "the report to arrive", func() bool { return late.asked.Load() >= before+2 })
			late.size.Store(&tcell.WindowSize{Width: tt.w, Height: tt.h})
			if err := syscall.Kill(syscall.Getpid(), syscall.SIGWINCH); err != nil {
				t.Fatal(err)
			}
			eventually(t, "the status bar to move", func() bool { return strings.Contains(term.row(tt.h-2), "NORMAL") })
			term.SendRaw([]byte(":q\r"))
			if err := <-done; err != nil {
				t.Error(err)
			}
		})
	}
}
