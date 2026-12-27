// Goedit is a modal text editor for the terminal.
package main

import (
	"embed"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"strings"
	"syscall"
	"unicode"

	"github.com/gdamore/tcell/v3"

	"github.com/kyleseneker/goedit/internal/clipboard"
	"github.com/kyleseneker/goedit/internal/editor"
	"github.com/kyleseneker/goedit/internal/lsp"
	"github.com/kyleseneker/goedit/internal/project"
	"github.com/kyleseneker/goedit/internal/shell"
	"github.com/kyleseneker/goedit/internal/state"
	"github.com/kyleseneker/goedit/internal/tui"
)

//go:embed docs/*.md
var docs embed.FS

const usage = `Usage: goedit [+line] [file ...]
       goedit folder

  +line        start on this line, or on the last one with just "+"
  --           treat everything after this as a file name
  -h, --help   show this help
  --version    show the version

Settings are read from ~/.config/goedit/config. Each line is one that :set
would take, such as "relativenumber" or "tabstop=8", or maps keys, such as
"imap jk <Esc>".

Inside the editor, press i to type and Esc to stop. Then :w saves and :q quits.
:help finds the key or command for anything else.
`

func main() {
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGHUP, syscall.SIGTERM)
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr, newScreen, signals))
}

// newScreen opens the terminal. It takes UTF-8, as all of them do now, even if the
// locale says otherwise: that is often "C" on servers and in containers, and
// accents that someone types would be dropped.
func newScreen() (tcell.Screen, error) {
	names := []string{"US-ASCII"}
	for _, v := range []string{"LC_ALL", "LC_CTYPE", "LANG"} { // such as "de_DE.ISO8859-15@euro"
		locale, _, _ := strings.Cut(os.Getenv(v), "@")
		_, name, _ := strings.Cut(locale, ".")
		names = append(names, name)
	}
	for _, name := range names {
		tcell.RegisterEncoding(name, tcell.GetEncoding("UTF-8"))
	}
	tty, err := openTerminal()
	if err != nil {
		return nil, err
	}
	return tcell.NewTerminfoScreenFromTty(tui.Terminal(tty))
}

var openTerminal = tcell.NewDevTty

type options struct {
	files   []string
	command string // to run once the files are open
	help    bool
	version bool
}

func parseArgs(args []string) (options, error) {
	var o options
	for i, a := range args {
		switch {
		case a == "--":
			o.files = append(o.files, args[i+1:]...)
			return o, nil
		case a == "-h" || a == "--help":
			o.help = true
		case a == "--version":
			o.version = true
		case a == "+":
			o.command = "$"
		case len(a) > 1 && a[0] == '+' && strings.Trim(a[1:], "0123456789") == "":
			o.command = a[1:]
		case len(a) > 1 && a[0] == '-':
			return o, fmt.Errorf("unknown option %s", a)
		default:
			o.files = append(o.files, a)
		}
	}
	return o, nil
}

// run is the whole program. It returns the exit code.
func run(args []string, stdout, stderr io.Writer, open func() (tcell.Screen, error), signals <-chan os.Signal) int {
	o, err := parseArgs(args)
	switch {
	case err != nil:
		say(stderr, "goedit: %v\n\n%s", err, usage)
		return 2
	case o.help:
		say(stdout, "%s", usage)
		return 0
	case o.version:
		say(stdout, "goedit %s\n", version(debug.ReadBuildInfo()))
		return 0
	}

	shell.OnlyFromPath()
	ed := editor.New(editor.DefaultSettings(), systemClipboard(clipboard.New()))
	ed.StartServer = lsp.Stream
	ed.GitCopy, ed.Stage, ed.Blame = project.GitCopy, project.Stage, project.Blame
	ed.Snapshot = project.Snapshot
	ed.Run = shell.Run
	ed.Docs, _ = fs.Sub(docs, "docs") // which can't fail for a name like that
	defer ed.Close()
	dir, _ := userDir("XDG_STATE_HOME", ".local/state") // or else it is "", for nowhere
	store := state.New(dir)
	ed.Copies = store
	defer store.Close()
	misconfigured := configure(ed)
	ed.Recall(store.Recall())
	if len(o.files) == 1 && os.Chdir(o.files[0]) == nil {
		o.files[0] = "." // so that everything else is about the project in there
	}
	for _, f := range o.files {
		if err := ed.Open(f); err != nil {
			say(stderr, "goedit: can't open %s: %v\n", f, err)
			return 1
		}
	}
	if len(o.files) > 1 {
		ed.Show(0)
	}
	if len(o.files) == 0 {
		ed.Welcome("Type :help for help, or :q to quit")
	}
	if o.command != "" {
		ed.Execute(o.command)
	}
	if misconfigured != nil {
		ed.Warn("Config file: " + misconfigured.Error())
	}

	screen, err := open()
	if err == nil {
		err = screen.Init()
	}
	if err != nil {
		say(stderr, "goedit: can't use this terminal: %v\n", err)
		return 1
	}
	code := 0
	if err := edit(screen, ed, signals); err != nil {
		say(stderr, "goedit: %v\n", err)
		if !rescue(ed, stderr) {
			store.Leave() // which is better than nothing
		}
		code = 1
	} else if ed.GaveUp() {
		code = 1
	}
	if err := store.Remember(ed.Learned()); err != nil {
		say(stderr, "goedit: can't remember where you were: %v\n", err)
	}
	return code
}

// userDir returns goedit's folder in the one that a variable names, or in the
// usual one if it isn't set.
func userDir(variable, usual string) (string, error) {
	dir := os.Getenv(variable)
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		dir = filepath.Join(home, usual)
	}
	return filepath.Abs(filepath.Join(dir, "goedit"))
}

// configure applies the user's configuration file, if there is one.
func configure(ed *editor.Editor) error {
	dir, err := userDir("XDG_CONFIG_HOME", ".config")
	if err != nil {
		return err
	}
	config, err := os.ReadFile(filepath.Join(dir, "config"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return ed.Configure(string(config))
}

// edit runs the editor and always gives the terminal back in working order. A
// crash comes back as an error, so that unsaved work can still be rescued.
func edit(s tcell.Screen, ed *editor.Editor, signals <-chan os.Signal) (err error) {
	defer func() {
		r := recover()
		s.Fini()
		if r != nil {
			err = fmt.Errorf("crashed: %v\n\n%s", r, debug.Stack())
		}
	}()
	return tui.Run(s, ed, signals)
}

// rescue saves unsaved work beside the original files. It reports whether all
// of it is safe.
func rescue(ed *editor.Editor, stderr io.Writer) bool {
	paths, err := ed.Recover()
	for _, p := range paths {
		say(stderr, "goedit: unsaved changes are in %s\n", p)
	}
	if err != nil {
		say(stderr, "goedit: some changes could not be rescued: %v\n", err)
	}
	return err == nil
}

// systemClipboard avoids handing the editor a nil pointer that doesn't look
// like nil once it is inside an interface.
func systemClipboard(c *clipboard.Clipboard) editor.Clipboard {
	if c == nil {
		return nil
	}
	return c
}

// say prints a message. If even that fails, there is nobody left to tell. The name
// of a file can hold anything, so what would have an effect on the terminal is
// left out.
func say(w io.Writer, format string, args ...any) {
	_, _ = io.WriteString(w, strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' || unicode.IsPrint(r) {
			return r
		}
		return '?'
	}, fmt.Sprintf(format, args...)))
}

func version(info *debug.BuildInfo, ok bool) string {
	if !ok || info.Main.Version == "" {
		return "(unknown version)"
	}
	return info.Main.Version
}
