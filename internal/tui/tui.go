// Package tui connects the editor to the terminal.
package tui

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/gdamore/tcell/v3"

	"github.com/kyleseneker/goedit/internal/editor"
)

// ErrClosed means the terminal went away.
var ErrClosed = errors.New("terminal closed")

type ui struct {
	screen tcell.Screen
	ed     *editor.Editor
	paste  *strings.Builder // non-nil during a paste
	stop   func()           // stops the process until it is resumed
}

// Run shows the editor until the user quits, which returns nil, or until the
// terminal closes or a signal arrives. The screen must be initialized, and
// restoring it is up to the caller.
func Run(s tcell.Screen, e *editor.Editor, signals <-chan os.Signal) error {
	s.EnablePaste()
	s.EnableFocus()
	u := &ui{screen: s, ed: e, stop: stopProcess}
	return u.run(signals)
}

func (u *ui) run(signals <-chan os.Signal) error {
	events := u.screen.EventQ()
	u.ed.Do(func() {}) // gets language servers going without waiting for a key
	for !u.ed.Quitting() {
		draw(u.screen, u.ed)
		u.screen.Show()
		select {
		case ev := <-events:
			if err := u.handle(ev); err != nil {
				return err
			}
		case task := <-u.ed.Tasks():
			u.ed.Do(task)
		case sig := <-signals:
			return fmt.Errorf("stopped by signal: %v", sig)
		}
		// Deal with everything that has arrived before drawing again, so that
		// held-down keys never get ahead of the screen.
		for more := true; more && !u.ed.Quitting(); {
			select {
			case ev := <-events:
				if err := u.handle(ev); err != nil {
					return err
				}
			default:
				more = false
			}
		}
	}
	return nil
}

func (u *ui) handle(ev tcell.Event) error {
	switch ev := ev.(type) {
	case nil:
		return ErrClosed
	case *tcell.EventError:
		return fmt.Errorf("%w: %v", ErrClosed, ev)
	case *tcell.EventResize:
		u.screen.Sync()
	case *tcell.EventFocus:
		if ev.Focused {
			u.ed.Refresh()
		}
	case *tcell.EventPaste:
		if ev.Start() {
			u.paste = &strings.Builder{}
		} else if u.paste != nil {
			u.ed.HandleKey(editor.Key{Code: editor.Paste, Text: u.paste.String()})
			u.paste = nil
		}
	case *tcell.EventKey:
		for _, k := range translate(ev) {
			u.key(k)
		}
	}
	return nil
}

func (u *ui) key(k editor.Key) {
	switch {
	case u.paste != nil:
		switch k.Code {
		case editor.Char:
			if !k.Ctrl {
				u.paste.WriteString(k.Text)
			} else if k.Text == "j" {
				u.paste.WriteByte('\n')
			}
		case editor.Enter:
			// Left as it came: the editor turns "\r", "\n" and the pair of them
			// into one line break each.
			u.paste.WriteByte('\r')
		case editor.Tab:
			u.paste.WriteByte('\t')
		}
	case k.Ctrl && k.Text == "z":
		u.suspend()
	default:
		u.ed.HandleKey(k)
	}
}

// suspend hands the terminal back to the shell until the user returns.
func (u *ui) suspend() {
	if u.screen.Suspend() != nil {
		return
	}
	u.stop()
	_ = u.screen.Resume()
	u.screen.Sync()
	u.ed.Refresh()
}
