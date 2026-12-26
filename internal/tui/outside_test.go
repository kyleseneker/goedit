package tui

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/kyleseneker/goedit/internal/editor"
)

// The command in these tests goes on until it is let go or stopped.
func TestFilter(t *testing.T) {
	const running = "Running upper (Ctrl-C stops it)"
	tests := []struct {
		name  string
		while func(term *terminal, letGo func(), signals chan<- os.Signal)
		shown string // on the screen in the end
		want  string
		err   string
	}{
		{"at once", func(_ *terminal, letGo func(), _ chan<- os.Signal) {
			letGo()
		}, "  1 ONE", "ONE\ntwo\n", ""},
		{"slow", func(term *terminal, letGo func(), _ chan<- os.Signal) {
			eventually(t, "word of it", func() bool { return term.row(5) == running })
			letGo()
		}, "  1 ONE", "ONE\ntwo\n", ""},
		{"keys typed meanwhile", func(term *terminal, letGo func(), _ chan<- os.Signal) {
			term.SendRaw([]byte("jx"))
			eventually(t, "word of it", func() bool { return term.row(5) == running })
			letGo()
		}, "  2 wo", "ONE\nwo\n", ""},
		{"stopped", func(term *terminal, _ func(), _ chan<- os.Signal) {
			term.SendRaw([]byte("jx\x03"))
		}, "Stopped, and nothing was changed", "one\ntwo\n", ""},
		{"stopped by a signal", func(_ *terminal, _ func(), signals chan<- os.Signal) {
			signals <- syscall.SIGTERM
		}, "", "one\ntwo\n", "stopped by signal: terminated"},
		{"the terminal is gone", func(term *terminal, _ func(), _ chan<- os.Signal) {
			term.screen.Fini()
		}, "", "one\ntwo\n", ErrClosed.Error()},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			term := newTerminal(t, 40, 6, "one\ntwo\n")
			signals := make(chan os.Signal, 1)
			started, enough := make(chan struct{}), make(chan struct{})
			u := &ui{screen: term.screen, ed: term.ed, signals: signals}
			u.send = func(ctx context.Context, _, input string) (string, error) {
				close(started)
				select {
				case <-enough:
					return strings.ToUpper(input), nil
				case <-ctx.Done():
					return "", ctx.Err()
				}
			}
			term.ed.Filter = u.filter
			done := make(chan error, 1)
			go func() { done <- u.run() }()
			term.SendRaw([]byte("!!upper\r"))
			<-started
			tt.while(term, func() { close(enough) }, signals)
			if tt.shown != "" {
				eventually(t, tt.shown, func() bool { return slices.Contains(term.rows(), tt.shown) })
				term.SendRaw([]byte(":q!\r"))
			}
			select {
			case err := <-done:
				if (err != nil) != (tt.err != "") || err != nil && err.Error() != tt.err {
					t.Errorf("got the error %v, want %q", err, tt.err)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("did not quit")
			}
			if got := string(term.ed.View().Bytes()); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestVisit(t *testing.T) {
	refused, failed := errors.New("can't"), errors.New("exit status 1")
	tests := []struct {
		name          string
		suspend, give error
		want          []string
		err           error
	}{
		{"works", nil, nil, []string{"suspend", "make b\nnote", "resume", "sync"}, nil},
		{"fails", nil, failed, []string{"suspend", "make b\nnote", "resume", "sync"}, failed},
		{"refused by the terminal", refused, nil, []string{"suspend"}, refused},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := &suspendScreen{err: tt.suspend}
			u := &ui{screen: s, ed: editor.New(editor.DefaultSettings(), nil)}
			u.give = func(line string, input *string, note string) error {
				s.calls = append(s.calls, line+" "+*input+note)
				return tt.give
			}
			input := "b\n"
			if err := u.visit("make", &input, "note"); !errors.Is(err, tt.err) {
				t.Errorf("got %v, want %v", err, tt.err)
			}
			if !slices.Equal(s.calls, tt.want) {
				t.Errorf("got %q, want %q", s.calls, tt.want)
			}
		})
	}
}

// Run is where the editor gets to know how to do all that.
func TestRunsCommands(t *testing.T) {
	term := newTerminal(t, 40, 6, "b\na\n")
	done := make(chan error, 1)
	go func() { done <- Run(term.screen, term.ed, nil) }()
	term.SendRaw([]byte(":%!sort\r"))
	eventually(t, "the lines in order", func() bool { return strings.HasSuffix(term.row(0), " a") })
	term.SendRaw([]byte(":q!\r"))
	if err := <-done; err != nil || term.ed.Visit == nil {
		t.Errorf("got %v", err)
	}
}
