// Package editor is the editor itself, minus the terminal: it takes keys and
// updates its state, and something else draws the result. That separation lets
// the tests drive it exactly as a person would, by typing.
package editor

import (
	"context"
	"io"
	"io/fs"
	"slices"
	"strings"
	"time"

	"github.com/kyleseneker/goedit/internal/buffer"
	"github.com/kyleseneker/goedit/internal/lsp"
	"github.com/kyleseneker/goedit/internal/project"
	"github.com/kyleseneker/goedit/internal/state"
	"github.com/kyleseneker/goedit/internal/text"
)

// Mode decides what a key press means.
type Mode int

const (
	Normal Mode = iota
	Insert
	Visual
	VisualLine
	VisualBlock
	Replace // which is Insert to the editor itself
)

func (m Mode) String() string {
	return [...]string{"NORMAL", "INSERT", "VISUAL", "V-LINE", "V-BLOCK", "REPLACE"}[m]
}

// Settings are the options changed with ":set".
type Settings struct {
	TabWidth       int
	ShiftWidth     int
	TextWidth      int // how wide "gq" makes text
	ExpandTab      bool
	SmartIndent    bool // indent by what the code says, not only like the line before
	Number         bool
	RelativeNumber bool
	HighlightFound bool
	Syntax         bool // color text according to its language
	Wrap           bool // continue long lines on the next row
	Servers        bool // use language servers
	Suggest        bool // suggest words while typing
	FormatOnSave   bool
	Git            bool // show how files differ from Git's copy
	Clipboard      bool // yank to and put from the system clipboard by default
	Recovery       bool // keep copies of unsaved text
	Remember       bool // go on from where the user left off the last time

	// What ":make" and ":test" run, or "" to go by what kind of project it is.
	MakeProgram, TestProgram string
}

// DefaultSettings returns the settings in effect at startup.
func DefaultSettings() Settings {
	return Settings{TabWidth: 4, ShiftWidth: 4, TextWidth: 80, SmartIndent: true, Number: true, HighlightFound: true, Syntax: true, Wrap: true, Servers: true, Suggest: true, Git: true, Recovery: true, Remember: true}
}

// Clipboard gives access to the system clipboard.
type Clipboard interface {
	Read() (string, error)
	Write(string) error
}

// Copies keeps copies of unsaved text where a later run can find them. Writing
// and dropping happen in the background.
type Copies interface {
	Write(id int, path string, data []byte) error // replaces the last one with this id
	Drop(id int)
	Find(path string) []string // the ones that nobody is using any more
}

// Editor is the complete state of the program.
type Editor struct {
	Settings

	files  []*File
	root   *pane // all the windows
	focus  *pane // the window being used
	visits int   // how many times a window became that
	mode   Mode

	width, height int // size of the area holding the windows

	pending []Key // the start of a command that isn't complete yet
	prompt  *prompt
	picker  *Picker
	picked  *Picker // the last one that was closed
	sought  string  // what was last searched for in the project
	results *Picker // the last one that a place was chosen from

	memory  state.Memory
	learned state.Memory // the part of it that is new

	maps     []mapping
	mapped   bool  // the keys come from one
	held     []Key // these may be the start of one
	holds    int   // how often there were any
	mapDelay time.Duration

	message string
	isError bool

	registers map[string]Register
	appended  strings.Builder // the register that was last added to, with room for more
	clipboard Clipboard
	// The clipboard didn't take what was last meant for it by default, and the
	// user knows.
	clipboardFails bool

	search    search
	lastSubst substitution // the last ":s"
	find      command      // the last f, F, t or T, for ";" and ","
	insert    insertion
	inserted  []Key   // what was typed in Insert mode the last time, for Ctrl-A
	detour    *detour // from typing; may be nil

	// For ".": every key since the last time the editor was idle, which
	// becomes lastChange if those keys turn out to have changed the text.
	typed        []Key
	typedView    *View
	typedVersion int
	unrepeatable bool
	lastChange   []Key
	replaying    bool
	repeatsLast  bool // "." is at work, and mustn't start itself again

	macros     map[string]macro // by the register they are in
	recording  string           // name of the macro being recorded, or ""
	recorded   []Key
	lastMacro  string
	macroDepth int
	failed     bool // a command failed, which stops a running macro

	// Whether the user asked for tabs or spaces, and for a width.
	choseTabs, choseWidth bool

	chosen map[string]lsp.Program // by language, instead of the usual server

	popup      []PopupLine
	suggest    *suggestions
	signature  *signature
	askingCall bool // an answer about the signature is on its way

	// StartServer runs a language server in a directory and returns its input
	// and output. If it is nil, there are no language servers.
	StartServer func(command []string, dir string) (io.ReadWriteCloser, error)
	// FindServer returns an error if there is no such program to run.
	FindServer func(command []string) error
	servers    []*server
	trusted    []string        // folders whose projects servers may run code from
	warned     map[string]bool // about the projects in which one could do that
	wide       []part          // the last change that was made to several files at once

	// Snapshot returns a stamp for each file in a project, and for those known
	// before that are still there, or nil if ctx ends first. It is called in the
	// background. If it is nil, language servers don't hear about files that other
	// programs change.
	Snapshot func(ctx context.Context, root string, known map[string]project.Stamp) map[string]project.Stamp
	watches  map[string]*watch // by the root of a project that has a server

	// GitCopy returns a file as Git has it, or false if it doesn't. It runs in
	// the background, and may be nil.
	GitCopy func(path string) (data []byte, ok bool)

	// Stage replaces Git's copy of a file, which has to be what it was. It is
	// there if GitCopy is.
	Stage func(path string, was, now []byte) error

	// Blame says who last changed a line of a file, and why, or nothing if that
	// isn't committed. text is what the file would hold if it were saved. It is
	// called in the background, and may be nil.
	Blame func(path string, text []byte, line int) (string, error)

	// Filter runs a command, gives it some text, and returns what it makes of
	// that. If the user stops it, the error is context.Canceled.
	Filter func(command, input string) (output string, err error)

	// Visit gives a command the terminal until the user has seen what it did.
	// input is what it reads, or nil for what is typed. A note is something to
	// tell the user before that.
	Visit    func(command string, input *string, note string) error
	lastBang string // for ":!!"

	// Redraw draws the whole screen again, in case something else has written on it.
	// It may be nil.
	Redraw func()

	// Run runs a command in a folder, and returns what it prints. If it fails, it
	// returns an error as well. It is called in the background.
	Run      func(ctx context.Context, dir, command string) (output string, err error)
	running  *run              // what is running now, or nil
	lastArgs map[string]string // what ":make" and ":test" were given, by setting

	// Copies may be nil, and then there aren't any.
	Copies    Copies
	copyDelay time.Duration
	copyIDs   int
	copyFails bool // the user knows

	// Docs holds the documentation, for ":help". It may be nil.
	Docs fs.FS

	tasks chan func() // see background
	jobs  int         // how many are still to come

	quit   bool
	gaveUp bool // the user wants whatever started goedit to know that nothing came of it
}

// New returns an editor with one empty buffer. clipboard may be nil.
func New(s Settings, clipboard Clipboard) *Editor {
	e := &Editor{
		Settings: s, clipboard: clipboard, width: 80, height: 24,
		registers: map[string]Register{},
		macros:    map[string]macro{},
		tasks:     make(chan func()),
		copyDelay: copyDelay,
		mapDelay:  mapDelay,
		lastArgs:  map[string]string{},
		warned:    map[string]bool{},
		watches:   map[string]*watch{},

		FindServer: lsp.Find,
	}
	e.reset(buffer.New(""))
	return e
}

// reset starts afresh with one window showing one file.
func (e *Editor) reset(b *buffer.Buffer) {
	f := e.newFile(b)
	e.files = []*File{f}
	e.root = &pane{view: &View{File: f}}
	e.focus = e.root
	e.arrange()
}

// View returns the window being used.
func (e *Editor) View() *View { return e.focus.view }

// Mode returns the current mode.
func (e *Editor) Mode() Mode {
	if e.mode == Insert && e.insert.over {
		return Replace
	}
	return e.mode
}

// Quitting reports whether the user has asked to leave.
func (e *Editor) Quitting() bool { return e.quit }

// GaveUp reports whether the user quit with ":cq", so that Git, for one, drops
// the commit that it asked for a message for.
func (e *Editor) GaveUp() bool { return e.gaveUp }

// Message returns the last thing the editor had to say.
func (e *Editor) Message() (msg string, isError bool) { return e.message, e.isError }

// Pending returns the unfinished command, such as "2d".
func (e *Editor) Pending() string {
	s := ""
	for _, k := range slices.Concat(e.pending, e.held) {
		s += k.String()
	}
	if e.mode == Insert {
		s += e.insert.awaits
	}
	return s
}

// Recording returns the name of the macro being recorded, or "".
func (e *Editor) Recording() string { return e.recording }

// Resize sets the size of the area holding the windows and their status bars.
func (e *Editor) Resize(width, height int) {
	e.width, e.height = max(1, width), max(1, height)
	e.arrange()
}

// HandleKey processes one key press or paste.
func (e *Editor) HandleKey(k Key) {
	e.message, e.isError, e.failed = "", false, false
	e.popup = nil
	if e.running != nil {
		e.running.left = true
	}
	if k.Ctrl && k.Text == "c" {
		if e.idle() && e.running != nil {
			e.info("Stopped " + e.running.line)
			e.stopRunning()
		} else if e.idle() {
			e.info("Type :q and press Enter to quit, or :q! to discard changes")
		}
		k = Key{Code: Esc}
	}
	v := e.View()
	version := v.Version()
	e.resolve(append(clone(e.held), k), false)
	e.followCall(e.View() == v && v.Version() != version)
	e.catchUp()
}

// catchUp follows up on anything that may have happened.
func (e *Editor) catchUp() {
	e.dropHelp()
	e.syncDisk()
	e.arrange()
	e.syncServers()
	e.syncGit()
	for _, f := range e.files {
		e.syncCopy(f)
	}
}

// idle reports whether the next key starts a new command.
func (e *Editor) idle() bool {
	return e.mode == Normal && e.prompt == nil && e.picker == nil && len(e.pending) == 0 && e.detour == nil
}

func (e *Editor) press(k Key) {
	if e.idle() && !e.replaying {
		e.typed = nil
		e.typedView, e.typedVersion = e.View(), e.View().Version()
		e.unrepeatable = false
		e.typedView.changes.touched = false
	}
	if !e.replaying {
		e.typed = append(e.typed, k)
	}
	away := e.detour != nil
	switch {
	case e.picker != nil:
		e.pickerKey(k)
	case e.prompt != nil:
		e.promptKey(k)
	case e.mode == Insert:
		e.insertKey(k)
	default:
		e.commandKey(k)
	}
	if away {
		e.endDetour()
	}
	v := e.View()
	v.clampCursor(e.mode != Normal)
	if e.idle() && !e.replaying && v == e.typedView && v.Version() != e.typedVersion {
		v.noteChange()
		if !e.unrepeatable {
			e.lastChange = e.typed
		}
	}
}

// feed processes keys as if typed, stopping if a command fails. The windows don't
// scroll along, which takes long, so keys that go by the screen see to that.
func (e *Editor) feed(keys []Key) {
	for _, k := range keys {
		if e.failed {
			return
		}
		e.press(k)
	}
}

// Warn shows a message as an error.
func (e *Editor) Warn(msg string) { e.message, e.isError = msg, true }

// Welcome shows a message to someone who starts with nothing open, unless there
// is something from a crash to mention.
func (e *Editor) Welcome(msg string) {
	e.info(msg)
	e.mentionRescued(e.View().File)
}

func (e *Editor) info(msg string) { e.message, e.isError = msg, false }

// fail reports that a command couldn't be done. The message may be empty for
// failures that are obvious, such as moving left at the start of a line.
func (e *Editor) fail(msg string) {
	e.failed = true
	if msg != "" {
		e.Warn(msg)
	}
}

func (e *Editor) selecting() bool { return e.mode >= Visual }

func (e *Editor) startVisual(m Mode) {
	if !e.selecting() {
		e.View().anchor = e.View().Cursor
	}
	e.mode = m
}

func (e *Editor) stopVisual() {
	v := e.View()
	v.last = selection{v.anchor, v.Cursor, v.want, e.mode}
	v.marks["<"], v.marks[">"] = buffer.Order(v.anchor, v.Cursor)
	e.mode = Normal
}

// selected returns the text covered by the visual selection, unless that is a
// block.
func (e *Editor) selected() span {
	v := e.View()
	from, to := buffer.Order(v.Clamp(v.anchor), v.Cursor)
	if e.mode == VisualLine {
		from.Col = 0
		return span{from, to, true}
	}
	to, _ = v.forward(to)
	return span{from, to, false}
}

// SelectedIn returns the selected byte range of line n in a window, or the one
// that a question is about. The end is one past the line's length if the line
// break is selected too.
func (e *Editor) SelectedIn(v *View, n int) (from, to int, ok bool) {
	if p := e.prompt; p != nil && p.about != nil && v == e.View() && n == p.about.from.Line {
		from = text.Snap(v.Line(n), p.about.from.Col)
		return from, max(p.about.to.Col, from+1), true
	}
	if !e.selecting() || v != e.View() {
		return 0, 0, false
	}
	if e.mode == VisualBlock {
		b := e.selectedBlock()
		p, q := b.in(v, n)
		return p.Col, q.Col, n >= b.top && n <= b.bottom && p.Col < q.Col
	}
	s := e.selected()
	if n < s.from.Line || n > s.to.Line {
		return 0, 0, false
	}
	to = len(v.Line(n)) + 1
	if !s.lines {
		if n == s.from.Line {
			from = s.from.Col
		}
		if n == s.to.Line {
			to = s.to.Col
		}
	}
	return from, to, from < to
}

// Recover saves every modified file beside the original and returns the paths
// written. It is for use when the program is about to die.
func (e *Editor) Recover() (paths []string, err error) {
	for _, f := range e.files {
		if !f.Modified() {
			continue
		}
		p, werr := f.WriteRecovery()
		if werr != nil {
			err = werr
			continue
		}
		paths = append(paths, p)
	}
	return paths, err
}

func clone(keys []Key) []Key { return slices.Clone(keys) }
