package tui

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/vt"

	"github.com/kyleseneker/goedit/internal/editor"
)

// These tests run the editor inside a terminal emulator: raw bytes go in, as a
// real terminal would send them, and what the user would see comes out.

// TestMain makes the terminal the same whatever the tests are run in.
func TestMain(m *testing.M) {
	for _, name := range []string{"NO_COLOR", "COLORTERM", "LINES", "COLUMNS", "TCELL_TRUECOLOR"} {
		_ = os.Unsetenv(name)
	}
	_ = os.Setenv("TERM", "xterm-256color")
	os.Exit(m.Run())
}

type terminal struct {
	vt.MockTerm
	t      *testing.T
	screen tcell.Screen
	ed     *editor.Editor
}

func newTerminal(t *testing.T, w, h int, content string) *terminal {
	t.Helper()
	mt := vt.NewMockTerm(vt.MockOptSize{X: vt.Col(w), Y: vt.Row(h)})
	return newTerminalOn(t, mt, mt, content)
}

// newTerminalOn takes what shows the screen, and how the editor gets at it.
func newTerminalOn(t *testing.T, mt vt.MockTerm, tty tcell.Tty, content string) *terminal {
	t.Helper()
	s, err := tcell.NewTerminfoScreenFromTty(tty)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Init(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Fini)
	path := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	ed := editor.New(editor.DefaultSettings(), nil)
	if err := ed.Open(path); err != nil {
		t.Fatal(err)
	}
	ed.View().Path = "f" // rather than a long temporary name
	ed.Execute("b 1")    // announces the file under that name
	return &terminal{mt, t, s, ed}
}

// row returns what is displayed on a line, without trailing blanks.
func (term *terminal) row(y int) string {
	w, _ := term.screen.Size()
	var sb strings.Builder
	for x := 0; x < w; x++ {
		c := term.GetCell(vt.Coord{X: vt.Col(x), Y: vt.Row(y)})
		if c.C == "" {
			sb.WriteByte(' ')
			continue
		}
		sb.WriteString(c.C)
		x += max(1, c.W) - 1
	}
	return strings.TrimRight(sb.String(), " ")
}

func (term *terminal) rows() []string {
	_, h := term.screen.Size()
	var out []string
	for y := range h {
		out = append(out, term.row(y))
	}
	return out
}

// eventually waits for the emulator, which runs in the background, to agree.
func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); time.Sleep(2 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Errorf("timed out waiting for %s", what)
}

func TestTypingInATerminal(t *testing.T) {
	const paste = "\x1b[200~"
	const pasteEnd = "\x1b[201~"
	tests := []struct {
		name, content, send, want string
	}{
		{"insert", "world\n", "ihello \x1b", "hello world"},
		{"accents", "\n", "ié世👩‍🚀\x1b", "é世👩‍🚀"},
		{"arrow keys", "ab\n", "\x1b[Cix\x1b", "axb"},
		{"Delete stays in Insert mode", "abc\n", "i\x1b[3~x\x1b", "xbc"},
		{"Home and End", "abc\n", "A\x1b[Hx\x1b[Fy\x1b", "xabcy"},
		{"Esc straight into a command", "abc\n", "ix\x1bx", "abc"},
		{"control keys", "abc\n", "xu\x12", "bc"},
		{"paste keeps its indentation", "\n", "i" + paste + "a {\r\n\tb\r}" + pasteEnd + "\x1b", "a {\n\tb\n}"},
		{"paste isn't commands", "abc\n", paste + "ddx" + pasteEnd, "ddxabc"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			term := newTerminal(t, 40, 10, tt.content)
			done := make(chan error, 1)
			signals := make(chan os.Signal, 1)
			go func() { done <- Run(term.screen, term.ed, signals) }()
			term.SendRaw([]byte(tt.send))
			time.Sleep(150 * time.Millisecond) // let a trailing Esc be told apart from Alt
			term.SendRaw([]byte(":q!\r"))
			select {
			case err := <-done:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("did not quit")
			}
			if got := strings.TrimSuffix(string(term.ed.View().Bytes()), "\n"); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRunEndsWithItsTerminal(t *testing.T) {
	t.Run("signal", func(t *testing.T) {
		term := newTerminal(t, 40, 10, "a\n")
		signals := make(chan os.Signal, 1)
		signals <- syscall.SIGTERM
		if err := Run(term.screen, term.ed, signals); err == nil || !strings.Contains(err.Error(), "signal") {
			t.Errorf("got %v", err)
		}
	})
	t.Run("closed", func(t *testing.T) {
		term := newTerminal(t, 40, 10, "a\n")
		events := term.screen.EventQ()
		term.screen.Fini()
		eventually(t, "the event queue to close", func() bool {
			select {
			case _, ok := <-events:
				return !ok
			default:
				return false
			}
		})
		if err := Run(term.screen, term.ed, nil); !errors.Is(err, ErrClosed) {
			t.Errorf("got %v, want ErrClosed", err)
		}
	})
	t.Run("error while catching up", func(t *testing.T) {
		term := newTerminal(t, 40, 10, "a\n")
		term.screen.EventQ() <- tcell.NewEventKey(tcell.KeyRune, "l", tcell.ModNone)
		term.screen.EventQ() <- tcell.NewEventError(errors.New("gone"))
		if err := Run(term.screen, term.ed, nil); !errors.Is(err, ErrClosed) {
			t.Errorf("got %v, want ErrClosed", err)
		}
	})
}

func TestBackgroundWork(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile("notes.txt", nil, 0o644); err != nil {
		t.Fatal(err)
	}
	term := newTerminal(t, 40, 10, "a\n")
	done := make(chan error, 1)
	go func() { done <- Run(term.screen, term.ed, nil) }()
	term.SendRaw([]byte("\x10")) // Ctrl-P
	eventually(t, "the list of files", func() bool { return strings.Contains(strings.Join(term.rows(), "\n"), "│notes.txt") })
	term.SendRaw([]byte("\r:q\r"))
	if err := <-done; err != nil || term.ed.View().Path != "notes.txt" {
		t.Errorf("ended on %q with error %v", term.ed.View().Path, err)
	}
}

// Something else may write on the screen, such as a program in the background.
func TestRedraw(t *testing.T) {
	term := newTerminal(t, 40, 10, "one\n")
	done := make(chan error, 1)
	go func() { done <- Run(term.screen, term.ed, nil) }()
	eventually(t, "the text", func() bool { return strings.HasSuffix(term.row(0), " one") })
	if _, err := term.Write([]byte("\x1b[Hjunk junk junk")); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the junk", func() bool { return strings.HasPrefix(term.row(0), "junk") })
	term.SendRaw([]byte("\x0c")) // Ctrl-L
	eventually(t, "the text again", func() bool { return strings.HasSuffix(term.row(0), " one") })
	term.SendRaw([]byte(":q\r"))
	if err := <-done; err != nil {
		t.Error(err)
	}
}

func TestResize(t *testing.T) {
	term := newTerminal(t, 40, 10, "a\n")
	done := make(chan error, 1)
	go func() { done <- Run(term.screen, term.ed, nil) }()
	term.SetSize(vt.Coord{X: 30, Y: 6})
	eventually(t, "the status bar to move", func() bool { return strings.Contains(term.row(4), "NORMAL") })
	term.SendRaw([]byte(":q\r"))
	if err := <-done; err != nil {
		t.Error(err)
	}
}

func TestHandlePaste(t *testing.T) {
	key := func(k tcell.Key, s string, mod tcell.ModMask) tcell.Event { return tcell.NewEventKey(k, s, mod) }
	tests := []struct {
		name   string
		events []tcell.Event
		want   string
	}{
		{"every kind of key", []tcell.Event{
			tcell.NewEventPaste(true),
			key(tcell.KeyRune, "a", 0), key(tcell.KeyTab, "", 0), key(tcell.KeyEnter, "", 0),
			key(tcell.KeyCtrlJ, "", tcell.ModCtrl), key(tcell.KeyCtrlA, "", tcell.ModCtrl), key(tcell.KeyUp, "", 0),
			tcell.NewEventPaste(false),
		}, "a\t\n|x"},
		{"an end without a start", []tcell.Event{tcell.NewEventPaste(false)}, "|x"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			term := newTerminal(t, 40, 10, "x\n")
			u := &ui{screen: term.screen, ed: term.ed}
			for _, ev := range tt.events {
				if err := u.handle(ev); err != nil {
					t.Fatal(err)
				}
			}
			term.ed.HandleKey(editor.Key{Text: "i"})
			term.ed.HandleKey(editor.Key{Text: "|"})
			if got := strings.TrimSuffix(string(term.ed.View().Bytes()), "\n"); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

// suspendScreen stands in for a terminal that can be suspended. The emulator
// can't be used for this, as restarting one isn't safe.
type suspendScreen struct {
	tcell.Screen
	calls []string
	err   error
}

func (s *suspendScreen) Suspend() error { s.calls = append(s.calls, "suspend"); return s.err }
func (s *suspendScreen) Resume() error  { s.calls = append(s.calls, "resume"); return nil }
func (s *suspendScreen) Sync()          { s.calls = append(s.calls, "sync") }

func TestSuspend(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want []string
	}{
		{"works", nil, []string{"suspend", "stop", "resume", "sync"}},
		{"refused by the terminal", errors.New("can't"), []string{"suspend"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := &suspendScreen{err: tt.err}
			u := &ui{screen: s, ed: editor.New(editor.DefaultSettings(), nil), stop: func() { s.calls = append(s.calls, "stop") }}
			if err := u.handle(tcell.NewEventKey(tcell.KeyCtrlZ, "", tcell.ModCtrl)); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(s.calls, tt.want) {
				t.Errorf("got %v, want %v", s.calls, tt.want)
			}
		})
	}
}

// Coming back to the terminal is a sign that Git's copy may have changed.
func TestFocus(t *testing.T) {
	term := newTerminal(t, 30, 4, "one\n")
	asked := 0
	term.ed.GitCopy = func(string) ([]byte, bool) { asked++; return nil, false }
	u := &ui{screen: term.screen, ed: term.ed}
	tests := []struct {
		focused bool
		want    int
	}{{false, 0}, {true, 1}, {false, 1}, {true, 2}}
	for _, tt := range tests {
		if err := u.handle(tcell.NewEventFocus(tt.focused)); err != nil {
			t.Fatal(err)
		}
		if tt.focused {
			for range 2 { // what Git has, and what is on disk
				term.ed.Do(<-term.ed.Tasks())
			}
		}
		if asked != tt.want {
			t.Errorf("asked %d times, want %d", asked, tt.want)
		}
	}
}
