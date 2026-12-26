package editor

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/kyleseneker/goedit/internal/project"
	"github.com/kyleseneker/goedit/internal/shell"
)

// tool builds and tests one kind of project, which shows from a file in there.
type tool struct {
	file, build, test string
	all               string // what to work on if the user doesn't say
	before            string // what has to come before what the user adds
}

// tools are in the order in which goedit looks for them.
var tools = []tool{
	{file: "Makefile", build: "make"},
	{file: "go.mod", build: "go vet", test: "go test", all: "./..."},
	{file: "Cargo.toml", build: "cargo build", test: "cargo test"},
	{file: "package.json", build: "npm run build", test: "npm test", before: "-- "},
	{file: "pyproject.toml", test: "pytest"},
	{file: "pytest.ini", test: "pytest"},
	{file: "setup.py", test: "pytest"},
	{file: "pom.xml", build: "mvn -q compile", test: "mvn -q test"},
	{file: "gradlew", build: shell.Here + "gradlew build", test: shell.Here + "gradlew test"},
	{file: "Makefile", test: "make test"},
}

// run is a command going on in the background.
type run struct {
	line string
	stop context.CancelFunc
	done chan struct{} // closed once it is over
	left bool          // the user is doing something else meanwhile
}

// build is ":make" and ":test", which list what a command has to say about the
// project.
func (e *Editor) build(args string) {
	e.runTool("build", "makeprg", e.MakeProgram, args, func(t tool) string { return t.build })
}

func (e *Editor) test(args string) {
	e.runTool("test", "testprg", e.TestProgram, args, func(t tool) string { return t.test })
}

func (e *Editor) runTool(what, setting, line, args string, of func(tool) string) {
	e.lastArgs[setting] = args
	dir := "."
	if line == "" {
		t, in := e.toolFor(of)
		if in == "" {
			e.fail("Can't tell how to " + what + " this project (:set " + setting + "=... says how)")
			return
		}
		line, dir = of(t), in
		if args == "" {
			args = t.all
		} else {
			args = t.before + args
		}
	}
	e.start(dir, strings.TrimSpace(line+" "+args))
}

// toolFor finds the tool for the project that the current file is in, or else for
// the one that goedit was started in, and the folder to use it in.
func (e *Editor) toolFor(of func(tool) string) (t tool, dir string) {
	here, _ := os.Getwd()
	from := []string{here}
	if v := e.View(); v.Path != "" {
		from = []string{filepath.Dir(v.realPath()), here}
	}
	for _, dir := range from {
		for top := project.Root(dir); ; dir = filepath.Dir(dir) {
			for _, t := range tools {
				if _, err := os.Stat(filepath.Join(dir, t.file)); err == nil && of(t) != "" {
					return t, dir
				}
			}
			if dir == top {
				break
			}
		}
	}
	return tool{}, ""
}

// start runs a command in the background, in place of the one that is running.
func (e *Editor) start(dir, line string) {
	name := e.View().Path
	if name != "" && dir != "." {
		name, _ = filepath.Rel(dir, e.View().realPath())
	}
	command, ok := e.fillIn(name, line)
	if !ok {
		return
	}
	if e.Run == nil {
		e.fail(cantRun)
		return
	}
	e.stopRunning()
	ctx, stop := context.WithCancel(context.Background())
	r := &run{line: line, stop: stop, done: make(chan struct{})}
	if here, _ := os.Getwd(); dir != "." && realPath(here) != realPath(dir) {
		r.line += " in " + short(dir)
	}
	e.running = r
	e.info("Running " + r.line + e.notSaved())
	work, top := e.Run, root()
	e.background(func() func() {
		defer stop()
		s, err := work(ctx, dir, command)
		close(r.done)
		o := output{dir: dir, top: top, files: sync.OnceValue(func() []string { return project.Files(ctx, top) })}
		all := o.read(s)
		return func() {
			if e.running == r { // or else it was stopped
				e.running = nil
				e.ended(r, all, err)
			}
		}
	})
}

// notSaved warns that a command doesn't get to see everything.
func (e *Editor) notSaved() string {
	var names []string
	for _, f := range e.files {
		if f.Path != "" && f.Modified() {
			names = append(names, f.Name())
		}
	}
	switch len(names) {
	case 0:
		return ""
	case 1:
		return " (" + names[0] + " isn't saved)"
	}
	return " (" + itoa(len(names)) + " files aren't saved)"
}

func (e *Editor) stopRunning() {
	if e.running != nil {
		e.running.stop()
		e.running = nil
	}
}

// ended tells the user how it went. If they have only been waiting for that, it
// shows them what went wrong.
func (e *Editor) ended(r *run, all []choice, err error) {
	says := r.line + " is done"
	if err != nil {
		says = r.line + " failed"
	}
	p := newPicker(says, all)
	p.places, p.ordered, p.fresh = true, true, true
	p.chosen = max(0, slices.IndexFunc(all, func(c choice) bool { return !c.plain }))
	e.picked, e.results = p, p
	e.Refresh() // it may have changed some files

	n := 0
	for _, c := range all {
		if !c.plain {
			n++
		}
	}
	switch {
	case len(all) == 0 && err != nil:
		says += ": " + err.Error()
	case err != nil && !r.left && e.idle():
		e.info("")
		e.picker = p
		return
	case n > 0:
		says += ". ]q goes through " + plural(n, "place") + ", Space ' shows everything"
	case len(all) > 0:
		says += " (Space ' shows what it said)"
	}
	if err != nil {
		e.Warn(says)
	} else {
		e.info(says)
	}
}
