package main

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/vt"

	"github.com/kyleseneker/goedit/internal/clipboard"
	"github.com/kyleseneker/goedit/internal/editor"
)

func TestParseArgs(t *testing.T) {
	tests := []struct {
		args    string
		files   []string
		command string
		err     string
	}{
		{"", nil, "", ""},
		{"a b", []string{"a", "b"}, "", ""},
		{"+12 a", []string{"a"}, "12", ""},
		{"a +", []string{"a"}, "$", ""},
		{"+x", []string{"+x"}, "", ""},
		{"-", []string{"-"}, "", ""},
		{"-- -x +3", []string{"-x", "+3"}, "", ""},
		{"-x", nil, "", "unknown option -x"},
	}
	for _, tt := range tests {
		t.Run(tt.args, func(t *testing.T) {
			o, err := parseArgs(strings.Fields(tt.args))
			msg := ""
			if err != nil {
				msg = err.Error()
			}
			if msg != tt.err || !slices.Equal(o.files, tt.files) || o.command != tt.command {
				t.Errorf("got %+v, error %q", o, msg)
			}
		})
	}
}

// session runs the program in an emulated terminal, typing the given input.
type session struct {
	args     string
	send     string
	config   string
	state    string // where goedit keeps its copies, if it matters
	signal   bool   // send SIGTERM instead of waiting for the program to quit
	open     func() (tcell.Screen, error)
	code     int
	out, err string // text expected in the output
}

func (s session) run(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir) // never the real ones
	t.Setenv("XDG_STATE_HOME", cmp.Or(s.state, dir))
	if s.config != "" {
		if err := os.Mkdir(filepath.Join(dir, "goedit"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "goedit", "config"), []byte(s.config), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var stdout, stderr bytes.Buffer
	signals := make(chan os.Signal, 1)
	open := s.open
	if open == nil {
		open = func() (tcell.Screen, error) {
			mt := vt.NewMockTerm()
			screen, err := tcell.NewTerminfoScreenFromTty(mt)
			go func() {
				time.Sleep(50 * time.Millisecond)
				for _, part := range strings.SplitAfter(s.send, "\x1b") {
					mt.SendRaw([]byte(part))
					time.Sleep(100 * time.Millisecond) // so Esc isn't taken for Alt
				}
				if s.signal {
					signals <- syscall.SIGTERM
				}
			}()
			return screen, err
		}
	}
	if code := run(strings.Fields(s.args), &stdout, &stderr, open, signals); code != s.code {
		t.Errorf("exit code %d, want %d", code, s.code)
	}
	if !strings.Contains(stdout.String(), s.out) || s.out == "" && stdout.Len() > 0 {
		t.Errorf("printed %q, want %q", stdout.String(), s.out)
	}
	if !strings.Contains(stderr.String(), s.err) || s.err == "" && stderr.Len() > 0 {
		t.Errorf("printed %q as an error, want %q", stderr.String(), s.err)
	}
}

type panickyScreen struct{ tcell.Screen }

func (panickyScreen) Size() (int, int) { panic("kaboom") }

type uninitializable struct{ tcell.Screen }

func (uninitializable) Init() error { return errors.New("no such device") }

func TestRun(t *testing.T) {
	mock := func() tcell.Screen {
		s, err := tcell.NewTerminfoScreenFromTty(vt.NewMockTerm())
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	tests := []struct {
		name string
		session
		file, want string // a file and what it should hold afterwards
	}{
		{"help", session{args: "--help", out: "Usage: goedit"}, "", ""},
		{"version", session{args: "--version", out: "goedit "}, "", ""},
		{"bad option", session{args: "--zap", code: 2, err: "unknown option --zap"}, "", ""},
		{"directory", session{args: "sub", send: "\x1b" + ":e deep\rx:wq\r"}, "deep", "ne\n"},
		{"directory among files", session{args: "a sub", send: "\x1b" + "x:wq\r"}, "a", "ne\ntwo\n"},
		{"impossible name", session{args: "a\x00", code: 1, err: "can't open a?: "}, "", ""},
		{"edit and save", session{args: "a", send: "ihi \x1b:wq\r"}, "a", "hi one\ntwo\n"},
		{"give up", session{args: "a", send: "x:cq\r", code: 1}, "a", "one\ntwo\n"},
		{"start on a line", session{args: "+2 a", send: "x:wq\r"}, "a", "one\nwo\n"},
		{"first of several files", session{args: "a b", send: "x:wq\r"}, "a", "ne\ntwo\n"},
		{"new file", session{args: "c", send: "ihi\x1b:wq\r"}, "c", "hi\n"},
		{"configured", session{args: "a", config: "zap\nexpandtab sw=2 ts=2", send: "i\t\x1b:wq\r"}, "a", "  one\ntwo\n"},
		{"help inside", session{send: ":h text objects\r\ryy:q\rPjdd:w c\r:q\r"}, "c", "## Text Objects\n"},
		{"signal", session{args: "a", send: "x", signal: true, code: 1, err: "unsaved changes are in a.goedit-save"}, "a.goedit-save", "ne\ntwo\n"},
		{"signal with nothing unsaved", session{args: "a", signal: true, code: 1, err: "stopped by signal"}, "a", "one\ntwo\n"},
		{"no terminal", session{code: 1, err: "can't use this terminal: not a tty", open: func() (tcell.Screen, error) {
			return nil, errors.New("not a tty")
		}}, "", ""},
		{"unusable terminal", session{code: 1, err: "no such device", open: func() (tcell.Screen, error) {
			return uninitializable{mock()}, nil
		}}, "", ""},
		{"crash", session{args: "a", code: 1, err: "crashed: kaboom", open: func() (tcell.Screen, error) {
			return panickyScreen{mock()}, nil
		}}, "a", "one\ntwo\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			if err := os.Mkdir("sub", 0o755); err != nil {
				t.Fatal(err)
			}
			for name, s := range map[string]string{"a": "one\ntwo\n", "b": "bee\n", "sub/deep": "one\n"} {
				if err := os.WriteFile(name, []byte(s), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			tt.run(t)
			if tt.file == "" {
				return
			}
			if got, err := os.ReadFile(tt.file); err != nil || string(got) != tt.want {
				t.Errorf("%s holds %q (%v), want %q", tt.file, got, err, tt.want)
			}
		})
	}
}

// The tutorial promises a certain file at the end. This types what it says to,
// in the order it says it.
func TestTutorial(t *testing.T) {
	const esc, enter = "\x1b", "\r"
	steps := []struct{ says, send string }{
		{"`G`", "G"}, {"`o`", "o"}, {"`coffee`", "coffee"}, {"`Esc`", esc},
		{"`/bred`", "/bred"}, {"`Enter`", enter}, {"`cw`", "cw"}, {"`bread`", "bread"}, {"`Esc`", esc},
		{"`5G`", "5G"}, {"`dd`", "dd"}, {"`u`", "u"}, {"`Ctrl-R`", "\x12"},
		{"`f(`", "f("}, {"`ci(`", "ci("}, {"`rye`", "rye"}, {"`Esc`", esc},
		{"`3G`", "3G"}, {"`Ctrl-V`", "\x16"}, {"`G`", "G"}, {"`I`", "I"}, {"a dash and a space", "- "}, {"`Esc`", esc},
		{"`:%s/pears/plums/`", ":%s/pears/plums/"}, {"`Enter`", enter},
		{"`:w`", ":w"}, {"`Enter`", enter}, {"`:q`", ":q"}, {"`Enter`", enter},
	}
	data, err := os.ReadFile(filepath.Join("docs", "tutorial.md"))
	if err != nil {
		t.Fatal(err)
	}
	rest := strings.ReplaceAll(string(data), "\r\n", "\n") // Git may have checked it out like that
	next := func(end string) string {
		t.Helper()
		before, after, ok := strings.Cut(rest, end)
		if !ok {
			t.Fatalf("the tutorial doesn't go on to say %q", end)
		}
		rest = after
		return before
	}
	next("<<'LIST'\n")
	before := next("LIST\n")
	send := ""
	for _, step := range steps {
		next(step.says)
		send += step.send
	}
	next("```text\n")
	want := next("```")

	t.Chdir(t.TempDir())
	if err := os.WriteFile("shopping.txt", []byte(before), 0o644); err != nil {
		t.Fatal(err)
	}
	session{args: "shopping.txt", send: send}.run(t)
	if got, err := os.ReadFile("shopping.txt"); err != nil || string(got) != want {
		t.Errorf("the file holds\n%s(%v), want\n%s", got, err, want)
	}
	session{args: "shopping.txt", send: "ggx:wq\r"}.run(t) // it opens again
	if got, err := os.ReadFile("shopping.txt"); err != nil || string(got) != want[1:] {
		t.Errorf("opened again, the file holds\n%s(%v)", got, err)
	}
}

func TestConfigure(t *testing.T) {
	const good, bad = "expandtab\n", "expandtab\nzap\n"
	tests := []struct {
		name  string
		files map[string]string
		env   string // XDG_CONFIG_HOME
		home  string
		want  bool // whether expandtab was set
		err   string
	}{
		{"none", nil, "", "home", false, ""},
		{"in the home directory", map[string]string{"home/.config/goedit/config": good}, "", "home", true, ""},
		{"moved elsewhere", map[string]string{"xdg/goedit/config": good}, "xdg", "home", true, ""},
		{"elsewhere wins", map[string]string{"home/.config/goedit/config": good}, "xdg", "home", false, ""},
		{"mistake", map[string]string{"xdg/goedit/config": bad}, "xdg", "home", true, "line 2: Unknown setting: zap"},
		{"unreadable", map[string]string{"xdg/goedit/config/x": ""}, "xdg", "home", false, "read "},
		{"no home directory", nil, "", "", false, "not defined"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			t.Setenv("XDG_CONFIG_HOME", tt.env)
			t.Setenv("HOME", tt.home)
			t.Setenv("USERPROFILE", tt.home) // the same on Windows
			for name, s := range tt.files {
				if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(name, []byte(s), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			ed, msg := editor.New(editor.DefaultSettings(), nil), ""
			if err := configure(ed); err != nil {
				msg = err.Error()
			}
			if ed.ExpandTab != tt.want || !strings.Contains(msg, tt.err) || tt.err == "" && msg != "" {
				t.Errorf("expandtab is %v, error %q", ed.ExpandTab, msg)
			}
		})
	}
}

// inTerminal has the next screens open one for the test.
func inTerminal(t *testing.T, tty tcell.Tty, err error) {
	usual := openTerminal
	t.Cleanup(func() { openTerminal = usual })
	openTerminal = func() (tcell.Tty, error) { return tty, err }
}

func TestNewScreen(t *testing.T) {
	inTerminal(t, vt.NewMockTerm(), nil)
	s, err := newScreen()
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Init(); err != nil {
		t.Fatal(err)
	}
	if w, h := s.Size(); w != 80 || h != 24 {
		t.Errorf("it is %d by %d", w, h)
	}
	s.Fini()
	missing := errors.New("no such device")
	inTerminal(t, nil, missing)
	if s, err := newScreen(); s != nil || !errors.Is(err, missing) {
		t.Errorf("got %v, %v", s, err)
	}
}

// Accents get to the terminal and back whatever the locale is.
func TestLocales(t *testing.T) {
	for _, locale := range []string{"", "C", "POSIX", "C.UTF-8", "en_US", "en_US.UTF-8", "de_DE.ISO8859-15@euro", "xx.nonsense"} {
		t.Run(locale, func(t *testing.T) {
			t.Setenv("LC_ALL", locale)
			t.Setenv("LC_CTYPE", "")
			t.Setenv("LANG", "")
			term := vt.NewMockTerm()
			inTerminal(t, term, nil)
			s, err := newScreen()
			if err != nil {
				t.Fatal(err)
			}
			if err := s.Init(); err != nil {
				t.Fatal(err)
			}
			defer s.Fini()
			s.Put(0, 0, "é", tcell.StyleDefault)
			s.Show()
			if got := term.GetCell(vt.Coord{}).C; got != "é" {
				t.Errorf("the terminal shows %q", got)
			}
			term.SendRaw([]byte("ñ"))
			for {
				select {
				case ev := <-s.EventQ():
					if k, ok := ev.(*tcell.EventKey); ok {
						if k.Str() != "ñ" {
							t.Errorf("got %q from the keyboard", k.Str())
						}
						return
					}
				case <-time.After(5 * time.Second):
					t.Fatal("nothing came from the keyboard")
				}
			}
		})
	}
}

// The name of a file can hold anything.
func TestSay(t *testing.T) {
	tests := []struct{ name, want string }{
		{"a.txt", "can't open a.txt\n"},
		{"é 世", "can't open é 世\n"},
		{"a\x1b]52;c;eA==\x07\r", "can't open a?]52;c;eA==??\n"},
		{"a\u009b2J\xff", "can't open a?2J\ufffd\n"},
		{"main.go:1\n\tmain.go:2", "can't open main.go:1\n\tmain.go:2\n"},
	}
	for _, tt := range tests {
		var out strings.Builder
		if say(&out, "can't open %s\n", tt.name); out.String() != tt.want {
			t.Errorf("%q gave %q, want %q", tt.name, out.String(), tt.want)
		}
	}
}

func TestRescueReportsFailure(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")
	for _, v := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(v, missing)
	}
	session{
		args: filepath.Join(missing, "f"), send: "ix", signal: true,
		code: 1, err: "could not be rescued",
	}.run(t)
}

// A copy that was left by a goedit that was killed, maybe one of another
// version, so its name is spelled out here.
func TestRecoverOwnCopy(t *testing.T) {
	tests := []struct {
		name, send, want string
		left             bool // whether the copy is still there
	}{
		{"not looked at", ":q\r", "one\n", true},
		{"brought back", ":recover\r:wq\ry", "lost\n", false},
		{"brought back and kept", ":recover\r:wq\rn", "lost\n", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			t.Chdir(dir)
			state := t.TempDir()
			sum := sha256.Sum256([]byte(filepath.Join(dir, "a")))
			left := filepath.Join(state, "goedit", "recovery", fmt.Sprintf("%x-123-1-a", sum[:8]))
			if err := os.MkdirAll(filepath.Dir(left), 0o700); err != nil {
				t.Fatal(err)
			}
			for name, s := range map[string]string{"a": "one\n", left: "lost\n"} {
				if err := os.WriteFile(name, []byte(s), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			session{args: "a", send: tt.send, state: state}.run(t)
			if got, err := os.ReadFile("a"); err != nil || string(got) != tt.want {
				t.Errorf("the file holds %q (%v), want %q", got, err, tt.want)
			}
			if _, err := os.Stat(left); (err == nil) != tt.left {
				t.Errorf("the copy: %v", err)
			}
		})
	}
}

// What goedit remembers was written by an earlier one, maybe of another version.
func TestRememberedPlace(t *testing.T) {
	tests := []struct {
		name, config, want string
	}{
		{"remembered", "", "one\nto\n"},
		{"not wanted", "noremember", "ne\ntwo\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			t.Chdir(dir)
			state := t.TempDir()
			memory := filepath.Join(state, "goedit", "memory.json")
			if err := os.Mkdir(filepath.Dir(memory), 0o700); err != nil {
				t.Fatal(err)
			}
			before := fmt.Sprintf(`{"files": [{"path": %q, "line": 1, "col": 1}], "history": {":": ["earlier"]}}`, filepath.Join(dir, "a"))
			for name, s := range map[string]string{"a": "one\ntwo\n", memory: before} {
				if err := os.WriteFile(name, []byte(s), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			session{args: "a", send: "x:wq\r", config: tt.config, state: state}.run(t)
			if got, err := os.ReadFile("a"); err != nil || string(got) != tt.want {
				t.Errorf("the file holds %q (%v), want %q", got, err, tt.want)
			}
			after, err := os.ReadFile(memory)
			if err != nil || !strings.Contains(string(after), "earlier") || strings.Contains(string(after), `"wq"`) != (tt.config == "") {
				t.Errorf("now it remembers %s (%v)", after, err)
			}
		})
	}
}

func TestRememberFails(t *testing.T) {
	file := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	session{send: ":q\r", state: file, err: "goedit: can't remember where you were: "}.run(t)
}

func TestSystemClipboard(t *testing.T) {
	if got := systemClipboard(nil); got != nil {
		t.Error("a missing clipboard must compare equal to nil")
	}
	if got := systemClipboard(&clipboard.Clipboard{}); got == nil {
		t.Error("a real clipboard was lost")
	}
}

func TestVersion(t *testing.T) {
	tests := []struct {
		info *debug.BuildInfo
		ok   bool
		want string
	}{
		{nil, false, "(unknown version)"},
		{&debug.BuildInfo{}, true, "(unknown version)"},
		{&debug.BuildInfo{Main: debug.Module{Version: "v1.2.3"}}, true, "v1.2.3"},
	}
	for _, tt := range tests {
		if got := version(tt.info, tt.ok); got != tt.want {
			t.Errorf("got %q, want %q", got, tt.want)
		}
	}
}
