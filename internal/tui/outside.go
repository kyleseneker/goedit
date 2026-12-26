package tui

import (
	"context"
	"slices"
	"time"

	"github.com/gdamore/tcell/v3"

	"github.com/kyleseneker/goedit/internal/editor"
)

// noticeable is how long a command runs before the user is told about it.
const noticeable = 200 * time.Millisecond

// filter runs a command that takes some text and gives back another. Ctrl-C
// stops it. Everything else that is typed meanwhile is for later.
func (u *ui) filter(line, input string) (string, error) {
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	type answer struct {
		output string
		err    error
	}
	done := make(chan answer, 1)
	go func() {
		output, err := u.send(ctx, line, input)
		done <- answer{output, err}
	}()
	events, slow := u.events, time.After(noticeable)
	for {
		select {
		case a := <-done:
			return a.output, a.err
		case <-slow:
			w, h := u.screen.Size()
			put(u.screen, 0, h-1, w, "Running "+line+" (Ctrl-C stops it)", plain)
			u.screen.Show()
		case ev := <-events:
			if k, ok := ev.(*tcell.EventKey); ok && slices.Contains(translate(k), editor.Key{Text: "c", Ctrl: true}) {
				// What was typed was for what won't happen now.
				u.ahead = slices.DeleteFunc(u.ahead, func(ev tcell.Event) bool { _, ok := ev.(*tcell.EventKey); return ok })
				stop()
				continue
			}
			if u.ahead = append(u.ahead, ev); ev == nil { // the terminal is gone
				events = nil
				stop()
			}
		case u.sent = <-u.signals:
			stop()
		}
	}
}

// visit gives a command the terminal until the user comes back.
func (u *ui) visit(line string, input *string, note string) error {
	if err := u.screen.Suspend(); err != nil {
		return err
	}
	defer func() {
		_ = u.screen.Resume()
		u.screen.Sync()
	}()
	return u.give(line, input, note)
}
