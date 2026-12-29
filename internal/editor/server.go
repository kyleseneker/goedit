package editor

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/kyleseneker/goedit/internal/buffer"
	"github.com/kyleseneker/goedit/internal/lsp"
	"github.com/kyleseneker/goedit/internal/project"
	"github.com/kyleseneker/goedit/internal/syntax"
)

// programs are the language servers to try for each language, best first.
var programs = map[string][]lsp.Program{
	"go":   {{Command: []string{"gopls"}, Install: "go install golang.org/x/tools/gopls@latest"}},
	"rust": {{Command: []string{"rust-analyzer"}, Install: "rustup component add rust-analyzer", Runs: "It runs the project's build scripts and macros."}},
	"c":    {{Command: []string{"clangd"}, Install: "https://clangd.llvm.org/installation"}},
	"python": {
		{Command: []string{"pyright-langserver", "--stdio"}, Install: "npm install -g pyright"},
		{Command: []string{"basedpyright-langserver", "--stdio"}, Install: "pip install basedpyright"},
		{Command: []string{"pylsp"}, Install: `pip install "python-lsp-server[all]"`},
	},
	"javascript": {
		{Command: []string{"typescript-language-server", "--stdio"}, Install: "npm install -g typescript-language-server typescript@6",
			Runs: "It runs the TypeScript in the project's node_modules, if there is one."},
		{Command: []string{"tsc", "--lsp", "--stdio"}, Install: "npm install -g typescript"}, // from version 7, which the other can't use
	},
	"java": {{
		Command: []string{"jdtls"}, Install: "https://github.com/eclipse-jdtls/eclipse.jdt.ls", Runs: "It runs the project's Gradle build files.",
		Options: json.RawMessage(`{"settings":{"java":{"signatureHelp":{"enabled":true}}}}`),
	}},
	"ruby": {
		{Command: []string{"ruby-lsp"}, Install: "gem install ruby-lsp", Runs: "It runs the project's Gemfile.", Lags: true},
		{Command: []string{"solargraph", "stdio"}, Install: "gem install solargraph", Runs: "It runs the project's gemspec files."},
	},
	"lua":        {{Command: []string{"lua-language-server"}, Install: "https://luals.github.io"}},
	"shell":      {{Command: []string{"bash-language-server", "start"}, Install: "npm install -g bash-language-server"}},
	"html":       {vscode("html")},
	"css":        {vscode("css")},
	"json":       {vscode("json")},
	"yaml":       {{Command: []string{"yaml-language-server", "--stdio"}, Install: "npm install -g yaml-language-server"}},
	"toml":       {{Command: []string{"taplo", "lsp", "stdio"}, Install: "https://taplo.tamasfe.dev"}},
	"dockerfile": {{Command: []string{"docker-langserver", "--stdio"}, Install: "npm install -g dockerfile-language-server-nodejs"}},
	"markdown":   {{Command: []string{"marksman", "server"}, Install: "https://github.com/artempyanykh/marksman"}},
}

// vscode returns one of the servers that come from Visual Studio Code. They
// were written for that, and take some things about an editor for granted.
func vscode(name string) lsp.Program {
	return lsp.Program{
		Command: []string{"vscode-" + name + "-language-server", "--stdio"}, Install: "npm install -g vscode-langservers-extracted",
		Snippets: true, Options: map[string]bool{"provideFormatter": true}, Settings: struct{}{},
	}
}

// server is a language server, which may still be starting.
// programs returns the servers for a language, best first. If the user chose
// one, that is all there is.
func (e *Editor) programs(language string) []lsp.Program {
	if p, ok := e.chosen[language]; ok {
		return []lsp.Program{p}
	}
	return programs[language]
}

// chooseServer makes a program the server for a language. For one that is known,
// the arguments can be left out.
func (e *Editor) chooseServer(language string, command []string) {
	p := lsp.Program{Command: command, Runs: unknownServer}
	for _, all := range programs {
		for _, known := range all {
			if known.Name() == p.Name() {
				p = known
				if len(command) == 1 {
					command = append(command, known.Command[1:]...)
				}
			}
		}
	}
	p.Command = command
	p.Command[0] = expandHome(command[0])
	if e.chosen == nil {
		e.chosen = map[string]lsp.Program{}
	}
	e.chosen[language] = p
	e.stopServers(func(l string) bool { return l == language })
	e.info("Using " + p.Name() + " for " + language)
}

type server struct {
	*lsp.Server // nil until it is ready
	name        string
	language    string
	root        string
	doing       map[string]string // what it is busy with, by token
}

// document is what a server knows about a file.
type document struct {
	server  *server
	tried   bool // there is no need to look for a server again
	absent  absence
	open    bool // the server has been given the text
	version int
	edits   []textChange // not sent yet
	resend  bool         // send all the text instead
	stale   bool         // it's time to ask what is wrong with the file
	asking  bool         // that is being answered
}

// absence is why a file has no server, although there are some for its language.
type absence struct {
	what string // in a few words
	why  string // what the server had to say, if it was there at all
	// untrusted means that it is there, and only has to be allowed.
	untrusted bool
}

type textChange struct {
	Range *lsp.Range `json:"range,omitempty"` // nil means everything
	Text  string     `json:"text"`
}

func (s *server) ready() bool { return s != nil && s.Server != nil }

// syncServers makes sure that servers know about the files on screen, and
// about every change that isn't on disk yet.
func (e *Editor) syncServers() {
	if !e.Servers {
		e.stopAllServers()
	}
	if e.StartServer == nil || !e.Servers {
		return
	}
	for _, f := range e.files {
		if f.doc.server == nil && !f.doc.tried && f.language != nil && f.Path != "" && (e.visible(f) || f.Modified()) {
			f.doc.tried = true
			f.doc.server = e.serverFor(f)
		}
		e.sync(f)
	}
	for _, f := range e.files {
		e.askProblems(f)
	}
}

// serverFor finds the server for a file, starting one if necessary.
func (e *Editor) serverFor(f *File) *server {
	language := f.language.Name
	all := e.programs(language)
	if all == nil {
		return nil
	}
	root := f.root()
	for _, s := range e.servers {
		// Files from outside any project, such as those of a library, are
		// left to a server that is already there.
		if s.language == language && (s.root == root || !project.IsRoot(root)) {
			return s
		}
	}
	s := &server{name: all[0].Name(), language: language, root: root, doing: map[string]string{}}
	e.servers = append(e.servers, s)
	start, find := e.StartServer, e.finder(root)
	e.background(func() func() {
		name, ready, err := launch(start, find, all, root, func(method string, params json.RawMessage) any {
			return e.hear(s, method, params)
		})
		return func() { e.started(s, name, ready, err) }
	})
	return s
}

// launch starts the first of several servers that is installed and works. If
// there is none, the error is about the best one. Unless find is nil, that only
// looks for those that could run code from the project.
func launch(start func([]string, string) (io.ReadWriteCloser, error), find func([]string) error, all []lsp.Program, root string, handle lsp.Handler) (name string, ready *lsp.Server, err error) {
	err = exec.ErrNotFound
	for _, p := range all {
		s, failed := connect(start, find, p, root, handle)
		if failed == nil {
			return p.Name(), s, nil
		}
		if errors.Is(err, exec.ErrNotFound) {
			name, err = p.Name(), failed
		}
	}
	return name, nil, err
}

func connect(start func([]string, string) (io.ReadWriteCloser, error), find func([]string) error, p lsp.Program, root string, handle lsp.Handler) (*lsp.Server, error) {
	if find != nil && p.Runs != "" {
		return nil, cmp.Or(find(p.Command), error(untrusted{p.Runs}))
	}
	stream, err := start(p.Command, root)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	return lsp.Connect(ctx, stream, root, p, handle)
}

func (e *Editor) started(s *server, name string, ready *lsp.Server, err error) {
	_, chosen := e.chosen[s.language]
	var why untrusted
	switch {
	case errors.As(err, &why):
		e.distrust(s, name, why)
		return
	case errors.Is(err, exec.ErrNotFound) && chosen:
		e.loseServer(s, absence{what: name + " isn't installed", why: err.Error()})
		return
	case errors.Is(err, exec.ErrNotFound): // not having one is fine
		e.dropServer(s, absence{what: "No language server is installed for this file"})
		return
	case err != nil:
		e.loseServer(s, absence{what: name + " didn't start", why: err.Error()})
		return
	case !slices.Contains(e.servers, s): // it was stopped in the meantime
		ready.Stop()
		return
	}
	s.name, s.Server = name, ready
	e.watch(s.root) // from now on, as this is when it begins to read the project
	go func() {
		<-ready.Done()
		e.tasks <- func() { e.loseServer(s, absence{what: name + " stopped", why: ready.Err().Error()}) }
	}()
}

// loseServer deals with a server that is gone, and wasn't meant to be.
func (e *Editor) loseServer(s *server, why absence) {
	if slices.Contains(e.servers, s) {
		e.dropServer(s, why)
		e.Warn(why.what + sayMore)
	}
}

const sayMore = " (:lsp says more)"

// dropServer forgets a server and what it said.
func (e *Editor) dropServer(s *server, why absence) {
	e.servers = slices.DeleteFunc(e.servers, func(o *server) bool { return o == s })
	e.unwatch(s.root)
	for _, f := range e.files {
		if f.doc.server == s {
			f.doc, f.problems = document{tried: true, absent: why}, nil
		}
	}
}

// Close stops everything that was started, for when goedit ends. Pressing another
// key would start the language servers again.
func (e *Editor) Close() {
	if r := e.running; r != nil {
		e.stopRunning()
		<-r.done // or it might go on for longer than goedit
	}
	e.stopAllServers()
}

func (e *Editor) stopAllServers() { e.stopServers(func(string) bool { return true }) }

func (e *Editor) stopServers(of func(language string) bool) {
	for _, s := range slices.Clone(e.servers) {
		if !of(s.language) {
			continue
		}
		e.dropServer(s, absence{})
		if s.ready() {
			s.Stop()
		}
	}
	for _, f := range e.files {
		if f.language != nil && of(f.language.Name) {
			f.doc.tried = false
		}
	}
}

// serverCommand is ":lsp", which says what is running, ":lsp restart",
// ":lsp allow" and ":lsp disallow", and ":lsp python pylsp", which chooses the
// server for a language.
func serverCommand(e *Editor, v *View, x exCommand) {
	words := strings.Fields(x.arg)
	first, rest, _ := strings.Cut(x.arg, " ")
	switch s := v.doc.server; {
	case first == "allow":
		e.allow(v, strings.TrimSpace(rest))
	case x.arg == "disallow":
		e.disallow(v)
	case x.arg == "restart":
		e.stopAllServers() // the next key starts them again
		e.info("Restarting")
	case len(words) == 1:
		e.fail("Usage: :lsp, :lsp restart, :lsp allow, :lsp python pylsp")
	case len(words) > 1 && (syntax.Named(words[0]) == nil || words[0] == "text"):
		e.fail("Unknown file type: " + words[0])
	case len(words) > 1:
		e.chooseServer(words[0], words[1:])
	case s == nil && e.Servers && v.doc.absent.what != "":
		e.popup = e.explainAbsence(v.File)
	case s == nil:
		e.info(e.unserved(v.File))
	case !s.ready():
		e.info(s.name + " is starting in " + s.root)
	default:
		e.info(s.name + " is running in " + s.root)
	}
}

const noServer = "There's no language server for this kind of file"

// unserved says why a file has no server.
func (e *Editor) unserved(f *File) string {
	switch {
	case !e.Servers:
		return "Language servers are off (:set lsp)"
	case f.doc.absent.what != "":
		return f.doc.absent.what + sayMore
	default:
		return noServer
	}
}

// explainAbsence says at length why a file has no server, and what to do.
func (e *Editor) explainAbsence(f *File) []PopupLine {
	all := []PopupLine{{Text: f.doc.absent.what + "."}, {}}
	if f.doc.absent.why != "" {
		for line := range strings.SplitSeq(f.doc.absent.why, "\n") {
			all = append(all, PopupLine{Text: strings.TrimSpace(line)})
		}
		all = append(all, PopupLine{})
	}
	if f.doc.absent.untrusted {
		return append(all, PopupLine{Text: "If you trust what is in " + tidy(f.root()) + ","}, PopupLine{Text: ":lsp allow starts it."})
	}
	var install []PopupLine
	for _, p := range e.programs(f.language.Name) {
		if p.Install != "" {
			install = append(install, PopupLine{Text: "  " + p.Name() + ": " + p.Install})
		}
	}
	if install != nil {
		all = append(append(append(all, PopupLine{Text: "To install one:"}), install...), PopupLine{})
	}
	return append(all, PopupLine{Text: ":lsp restart tries again."})
}

// hear deals with what a server says of its own accord. It runs on another
// goroutine, so anything that touches the editor becomes a task.
func (e *Editor) hear(s *server, method string, params json.RawMessage) any {
	switch method {
	case "textDocument/publishDiagnostics":
		var p lsp.PublishDiagnostics
		if json.Unmarshal(params, &p) == nil {
			e.tasks <- func() { e.publish(s, p) }
		}
	case "workspace/diagnostic/refresh":
		e.tasks <- func() { e.outdate(s) }
	case "$/progress":
		var p struct {
			Token json.RawMessage
			Value struct{ Kind, Title, Message string }
		}
		if json.Unmarshal(params, &p) == nil {
			e.tasks <- func() {
				if v := p.Value; v.Kind == "end" {
					delete(s.doing, string(p.Token))
				} else if v.Title != "" {
					s.doing[string(p.Token)] = v.Title
				}
			}
		}
	case "window/showMessage":
		var p struct {
			Type    int
			Message string
		}
		if json.Unmarshal(params, &p) == nil && p.Type == 1 {
			e.tasks <- func() { e.Warn(s.name + ": " + oneLine(p.Message)) }
		}
	case "workspace/applyEdit":
		var p struct{ Edit lsp.WorkspaceEdit }
		err := json.Unmarshal(params, &p)
		if err == nil {
			done := make(chan error, 1)
			e.tasks <- func() { done <- e.applyEverywhere(e.serverEdits(s, p.Edit, e.steady())) }
			err = <-done
		}
		if err != nil {
			return map[string]any{"applied": false, "failureReason": err.Error()}
		}
		return map[string]any{"applied": true}
	case "window/workDoneProgress/create", "window/showMessageRequest", "client/registerCapability", "client/unregisterCapability":
	default:
		return &lsp.Error{Code: lsp.UnknownMethod, Message: "goedit doesn't support " + method}
	}
	return nil
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// Busy says what goes on in the background: a build or a test, or else whatever
// the language server for a file is doing.
func (e *Editor) Busy(f *File) string {
	s := f.doc.server
	if e.running != nil {
		return "running " + e.running.line
	}
	if s == nil {
		return ""
	}
	if !s.ready() {
		return s.name + " starting"
	}
	least := ""
	for _, title := range s.doing {
		if least == "" || title < least { // any will do, but always the same
			least = title
		}
	}
	return least
}

type documentID struct {
	URI     string `json:"uri"`
	Version int    `json:"version,omitempty"`
}

func (f *File) id() documentID {
	path, _ := filepath.Abs(f.Path)
	return documentID{URI: lsp.URI(path)}
}

// text returns a file's text as servers see it, in which every line has a line
// break at the end.
func (f *File) text(first, last int) string {
	return f.Slice(buffer.Pos{Line: first}, f.lineEnd(last)) + "\n"
}

func (f *File) lineEnd(n int) buffer.Pos { return buffer.Pos{Line: n, Col: len(f.Line(n))} }

// maxEdits is how many changes to describe before it is better to send the
// whole text again.
const maxEdits = 200

// edited notes a change to pass on.
func (d *document) edited(f *File, c buffer.Change) {
	if !d.open || d.resend {
		return
	}
	if len(d.edits) == maxEdits || !d.server.Incremental {
		d.edits, d.resend = nil, true
		return
	}
	// Whole lines, so that it doesn't matter how the server counts characters.
	d.edits = append(d.edits, textChange{
		Range: &lsp.Range{Start: lsp.Position{Line: c.From.Line}, End: lsp.Position{Line: c.To.Line + 1}},
		Text:  f.text(c.From.Line, c.End.Line),
	})
}

// sync passes on what has changed in a file.
func (e *Editor) sync(f *File) {
	d := &f.doc
	switch {
	case !d.server.ready():
	case !d.open:
		d.open, d.version, d.edits, d.resend, d.stale = true, 1, nil, false, true
		d.server.Notify("textDocument/didOpen", map[string]any{"textDocument": map[string]any{
			"uri": f.id().URI, "languageId": f.languageID(), "version": 1, "text": f.text(0, f.Len()-1),
		}})
	case d.resend || len(d.edits) > 0:
		changes := d.edits
		if d.resend {
			changes = []textChange{{Text: f.text(0, f.Len()-1)}}
		}
		d.version++
		if d.edits, d.resend, d.stale = nil, false, true; d.server.Related {
			e.outdate(d.server)
		}
		d.server.Notify("textDocument/didChange", map[string]any{
			"textDocument": documentID{f.id().URI, d.version}, "contentChanges": changes,
		})
	}
}

// saved follows up on a file having been written.
func (e *Editor) saved(f *File) {
	f.git.asked = false // what Git has may be different by now too
	f.settled()
	if e.sync(f); f.doc.open {
		f.doc.server.Notify("textDocument/didSave", map[string]any{"textDocument": f.id()})
	}
}

// closed tells the server that a file is no longer being edited.
func (d *document) closed(f *File) {
	if d.open {
		d.server.Notify("textDocument/didClose", map[string]any{"textDocument": f.id()})
	}
	*d = document{}
}

// languageID returns the name that servers know a file's language by.
func (f *File) languageID() string {
	base := filepath.Base(f.Path)
	if base == "go.mod" || base == "go.work" {
		return base
	}
	switch name, ext := f.language.Name, strings.ToLower(filepath.Ext(base)); {
	case name == "shell":
		return "shellscript"
	case name == "make":
		return "makefile"
	case name == "c" && ext == ".m":
		return "objective-c"
	case name == "c" && ext != ".c" && ext != ".h":
		return "cpp"
	case ext == ".ts":
		return "typescript"
	case ext == ".tsx":
		return "typescriptreact"
	case ext == ".jsx":
		return "javascriptreact"
	default:
		return name
	}
}

// offers reports whether a file has a server that can do something, and
// says so if it doesn't.
func (e *Editor) offers(f *File, capability string) bool {
	switch s := f.doc.server; {
	case s == nil:
		e.fail(e.unserved(f))
	case !s.ready():
		e.fail(s.name + " is still starting")
	case !s.Can(capability):
		e.fail(s.name + " doesn't offer that")
	default:
		return true
	}
	return false
}

// ask sends a request about a file and passes on the answer. If that isn't
// possible or goes wrong, it says so. An answer about text that has changed
// since is no use, and is dropped.
func (e *Editor) ask(f *File, capability, method string, params map[string]any, then func(json.RawMessage)) {
	if !e.offers(f, capability) {
		return
	}
	s, steady := f.doc.server, f.steady()
	e.sync(f)
	params["textDocument"] = f.id()
	e.call(s, patience, method, params, func(answer json.RawMessage, err error) {
		switch {
		case err != nil:
			e.fail(s.name + ": " + oneLine(err.Error()))
		case !steady():
			e.fail("The text changed before " + s.name + " answered")
		default:
			then(answer)
		}
	})
}

// steady returns a function that does the same as File.steady for any file. One
// that isn't open yet has the text that is on disk.
func (e *Editor) steady() func(*File) bool {
	all := map[*File]func() bool{}
	for _, f := range e.files {
		all[f] = f.steady()
	}
	return func(f *File) bool {
		if steady := all[f]; steady != nil {
			return steady()
		}
		return !f.Modified()
	}
}

// staying returns a function that reports whether the user is still at the
// same place, with nothing else begun. Going somewhere else otherwise would be
// a nasty surprise, and mixes up two files if it happens in Insert mode.
func (e *Editor) staying() func() bool {
	v, at, mode := e.View(), e.View().Cursor, e.mode
	return func() bool {
		return e.View() == v && v.Cursor == at && e.mode == mode &&
			e.prompt == nil && e.picker == nil && len(e.pending) == 0
	}
}

// patience is how long to wait for an answer. While saving it is less, as
// that matters more than what the answer is for.
const (
	patience       = 15 * time.Second
	savingPatience = 3 * time.Second
)

// call sends any request to a server.
func (e *Editor) call(s *server, limit time.Duration, method string, params any, then func(json.RawMessage, error)) {
	e.background(func() func() {
		ctx, cancel := context.WithTimeout(context.Background(), limit)
		defer cancel()
		var answer json.RawMessage
		err := s.Call(ctx, method, params, &answer)
		return func() { then(answer, err) }
	})
}

// toServer and fromServer convert between our positions and a server's.
func (s *server) toServer(f *File, p buffer.Pos) lsp.Position {
	return lsp.Position{Line: p.Line, Character: s.Encoding.Character(f.Line(p.Line), p.Col)}
}

func (s *server) fromServer(f *File, p lsp.Position) buffer.Pos {
	if p.Line >= f.Len() {
		return f.End()
	}
	line := max(0, p.Line)
	return buffer.Pos{Line: line, Col: s.Encoding.Offset(f.Line(line), p.Character)}
}
