//go:build darwin || linux || windows

package terminal

import (
	"cmp"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v3/vt"
)

// process is a program running in a real terminal of the system's. What is
// written gets typed, and what is read goes on the screen. Closing it is what
// closing its window would do.
type process interface {
	io.ReadWriteCloser
	resize(w, h int) error
	kill() error
	wait() int
}

// window shows what a process draws.
type window struct {
	vt.MockTerm
	t *testing.T
	p process
	w int
	h int

	exited chan struct{}
	code   int // once it has
}

// home is a folder of a user's, with all that goedit keeps in it. It isn't a
// temporary one, as goedit keeps no copies of what is in those.
type home string

func newHome(t *testing.T) home {
	t.Helper()
	cache, err := os.UserCacheDir()
	if err == nil {
		err = os.MkdirAll(cache, 0o755)
	}
	if err != nil {
		t.Fatal(err)
	}
	dir, err := os.MkdirTemp(cache, "goedit-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return home(dir)
}

func (dir home) read(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(string(dir), name))
	if err != nil {
		t.Error(err)
	}
	return string(data)
}

// open starts a program in there.
func (dir home) open(t *testing.T, program string, args ...string) *window {
	t.Helper()
	own := []string{"TERM=xterm-256color", "XDG_CONFIG_HOME=" + string(dir), "XDG_STATE_HOME=" + string(dir), "SHELL="}
	env := slices.DeleteFunc(os.Environ(), func(s string) bool {
		return slices.ContainsFunc(own, func(o string) bool { return strings.HasPrefix(s, o[:strings.Index(o, "=")+1]) })
	})
	win := &window{t: t, w: 60, h: 12, exited: make(chan struct{})}
	var err error
	if win.p, err = start(string(dir), append(env, own...), win.w, win.h, program, args...); err != nil {
		t.Fatal(err)
	}
	win.MockTerm = vt.NewMockTerm(vt.MockOptSize{X: vt.Col(win.w), Y: vt.Row(win.h)})
	if err := win.Start(); err != nil {
		t.Fatal(err)
	}
	go func() { _, _ = io.Copy(win.MockTerm, win.p) }()
	go func() { _, _ = io.Copy(win.p, win.MockTerm) }() // what is typed, and answers about the terminal
	go func() {
		win.code = win.p.wait()
		close(win.exited)
	}()
	t.Cleanup(func() {
		_ = win.p.kill()
		<-win.exited
		_ = win.p.Close()
		_ = win.Stop()
	})
	return win
}

func (win *window) screen() string {
	var sb strings.Builder
	for y := range win.h {
		for x := range win.w {
			sb.WriteString(cmp.Or(win.GetCell(vt.Coord{X: vt.Col(x), Y: vt.Row(y)}).C, " "))
		}
		sb.WriteByte('\n')
	}
	return sb.String()
}

// see waits until some text is on the screen.
func (win *window) see(text string) {
	win.t.Helper()
	win.until("there is no "+text, func() bool { return strings.Contains(win.screen(), text) })
}

func (win *window) until(problem string, ok func() bool) {
	win.t.Helper()
	for end := time.Now().Add(20 * time.Second); !ok(); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			win.t.Fatalf("%s on the screen, which shows\n%s", problem, win.screen())
		}
	}
}

// send types something. What follows Esc has to wait, or it would be Alt.
func (win *window) send(keys string) {
	for _, part := range strings.SplitAfter(keys, "\x1b") {
		win.SendRaw([]byte(part))
		time.Sleep(150 * time.Millisecond)
	}
}

// ends waits for the program to be done.
func (win *window) ends(code int) {
	win.t.Helper()
	select {
	case <-win.exited:
		if win.code != code {
			win.t.Errorf("exit code %d, want %d", win.code, code)
		}
	case <-time.After(20 * time.Second):
		win.t.Fatalf("it is still running, and shows\n%s", win.screen())
	}
}

// toTry is the program to run. GOEDIT_TO_TRY is one to take instead of building
// it, such as a download.
func toTry(t *testing.T) string {
	t.Helper()
	if program := os.Getenv("GOEDIT_TO_TRY"); program != "" {
		return program
	}
	program := filepath.Join(t.TempDir(), "goedit.exe")
	if out, err := exec.Command("go", "build", "-o", program, "github.com/kyleseneker/goedit").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	return program
}

// The real program runs in a real terminal. GOEDIT_BEFORE is an older one that
// it is to follow on from.
func TestInTerminal(t *testing.T) {
	program := toTry(t)
	const text = "one\ntwo\nthree\n"
	tests := []struct {
		name string
		do   func(t *testing.T, dir home)
		want string // what the file holds afterwards
	}{
		{"typing", func(t *testing.T, dir home) {
			win := dir.open(t, program, "a")
			win.see("NORMAL  a")
			win.send("ié世 \x1b:wq\r")
			win.ends(0)
		}, "é世 " + text},
		{"another size", func(t *testing.T, dir home) {
			win := dir.open(t, program, "a")
			win.see("NORMAL  a")
			win.w, win.h = 40, 7
			win.SetSize(vt.Coord{X: 40, Y: 7})
			if err := win.p.resize(40, 7); err != nil {
				t.Fatal(err)
			}
			win.until("the status line isn't second to last", func() bool { return strings.HasPrefix(strings.Split(win.screen(), "\n")[5], " NORMAL  a") })
		}, text},
		{"a command", func(t *testing.T, dir home) {
			win := dir.open(t, program, "a")
			win.see("NORMAL  a")
			win.send(":!echo from the shell\r")
			win.see("Press Enter")
			win.see("from the shell")
			win.send("\r")
			win.see("NORMAL  a")
			win.send(":%!sort\r")
			win.see("3 two")
			win.send(":wq\r")
			win.ends(0)
		}, "one\nthree\ntwo\n"},
		{"killed", func(t *testing.T, dir home) {
			win := dir.open(t, program, "a")
			win.see("NORMAL  a")
			win.send("ilost \x1b")
			win.until("there is no copy, but this", func() bool {
				copies, _ := filepath.Glob(filepath.Join(string(dir), "goedit", "recovery", "*-a"))
				return len(copies) > 0
			})
			if err := win.p.kill(); err != nil {
				t.Fatal(err)
			}
			<-win.exited
			if got := dir.read(t, "a"); got != text {
				t.Errorf("the file holds %q once it was killed", got)
			}
			win = dir.open(t, program, "a")
			win.see("unsaved changes from a crash")
			win.send(":recover\r")
			win.see("lost one")
			win.send(":wq\r")
			win.see("elete")
			win.send("y")
			win.ends(0)
		}, "lost " + text},
		{"its window closed", func(t *testing.T, dir home) {
			win := dir.open(t, program, "a")
			win.see("NORMAL  a")
			win.send("inew \x1b")
			win.see("new one")
			if err := win.p.Close(); err != nil {
				t.Fatal(err)
			}
			win.ends(1)
			if got := dir.read(t, "a.goedit-save"); got != "new "+text {
				t.Errorf("the copy holds %q", got)
			}
		}, text},
		{"after an older version, and before it", func(t *testing.T, dir home) {
			before := cmp.Or(os.Getenv("GOEDIT_BEFORE"), program)
			for i, by := range []string{before, program, before} {
				win := dir.open(t, by, "a")
				win.see([]string{"1/3:1", "2/3:1", "3/3:1"}[i])
				win.send("j:q\r")
				win.ends(0)
			}
		}, text},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := newHome(t)
			if err := os.WriteFile(filepath.Join(string(dir), "a"), []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
			tt.do(t, dir)
			if got := strings.ReplaceAll(dir.read(t, "a"), "\r\n", "\n"); got != tt.want {
				t.Errorf("the file holds %q, want %q", got, tt.want)
			}
		})
	}
}
