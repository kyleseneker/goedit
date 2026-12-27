package editor

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kyleseneker/goedit/internal/buffer"
	"github.com/kyleseneker/goedit/internal/lsp"
	"github.com/kyleseneker/goedit/internal/project"
	"github.com/kyleseneker/goedit/internal/syntax"
)

// answers are what a fake server says to each method, as JSON in which $DIR
// stands for the address of the current directory. Several answers separated
// by "||" are given in turn, and one that begins with "!" is an error.
type answers map[string]string

// everything is the start of a conversation with a server that can do it all.
const everything = `{"capabilities": {
	"positionEncoding": "utf-8", "textDocumentSync": 2, "hoverProvider": true, "definitionProvider": true,
	"declarationProvider": {}, "typeDefinitionProvider": true, "implementationProvider": true,
	"referencesProvider": true, "documentSymbolProvider": true, "workspaceSymbolProvider": true,
	"renameProvider": true, "documentFormattingProvider": true,
	"codeActionProvider": {"resolveProvider": true},
	"completionProvider": {"triggerCharacters": ["."], "resolveProvider": true}
}}`

// fakeServer is a language server that keeps its own copy of each file, from
// nothing but what it is told.
type fakeServer struct {
	*lsp.Conn
	t       *testing.T
	command []string
	answers answers

	mu    sync.Mutex
	texts map[string]string // by file name
	heard []string          // everything but the start, in order
}

func (s *fakeServer) handle(method string, params json.RawMessage) any {
	s.mu.Lock()
	defer s.mu.Unlock()
	if method != "initialize" && method != "initialized" {
		s.heard = append(s.heard, method+" "+string(params))
	}
	var p struct {
		TextDocument struct {
			URI, Text string
		}
		ContentChanges []struct {
			Range *lsp.Range
			Text  string
		}
	}
	if err := json.Unmarshal(params, &p); err != nil {
		s.t.Errorf("%s came with %s: %v", method, params, err)
	}
	name := p.TextDocument.URI[strings.LastIndexByte(p.TextDocument.URI, '/')+1:]
	switch method {
	case "textDocument/didOpen":
		s.texts[name] = p.TextDocument.Text
	case "textDocument/didClose":
		delete(s.texts, name)
	case "textDocument/didChange":
		for _, c := range p.ContentChanges {
			if c.Range == nil {
				s.texts[name] = c.Text
				continue
			}
			from, to := s.offset(name, c.Range.Start), s.offset(name, c.Range.End)
			s.texts[name] = s.texts[name][:from] + c.Text + s.texts[name][to:]
		}
	}
	answer, rest, more := strings.Cut(s.answers[method], "||")
	if more {
		s.answers[method] = rest
	}
	if msg, ok := strings.CutPrefix(answer, "!"); ok {
		return &lsp.Error{Message: msg}
	}
	if answer == "" {
		return nil
	}
	return json.RawMessage(strings.ReplaceAll(answer, "$DIR", here(s.t)))
}

// offset only deals with whole lines, which is all that the editor sends.
func (s *fakeServer) offset(name string, p lsp.Position) int {
	lines := strings.SplitAfter(s.texts[name], "\n")
	if p.Character != 0 || p.Line >= len(lines) {
		s.t.Errorf("%s has no place %+v", name, p)
		return 0
	}
	return len(strings.Join(lines[:p.Line], ""))
}

// told returns the methods heard so far.
func (s *fakeServer) told() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var all []string
	for _, h := range s.heard {
		method, _, _ := strings.Cut(h, " ")
		all = append(all, strings.TrimPrefix(method, "textDocument/"))
	}
	return strings.Join(all, " ")
}

func (s *fakeServer) text(name string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.texts[name]
}

// last returns what came with the latest use of a method.
func (s *fakeServer) last(method string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, h := range slices.Backward(s.heard) {
		if params, ok := strings.CutPrefix(h, method+" "); ok {
			return params
		}
	}
	return ""
}

func here(t *testing.T) string {
	t.Helper()
	dir, err := filepath.Abs(".")
	if err != nil {
		t.Fatal(err)
	}
	return lsp.URI(dir)
}

// serve makes a fake server the only one there is, whatever the language. The
// project is trusted.
func serve(t *testing.T, e *Editor, a answers) *fakeServer {
	t.Helper()
	s := &fakeServer{t: t, answers: a, texts: map[string]string{}}
	if s.answers["initialize"] == "" {
		if s.answers == nil {
			s.answers = answers{}
		}
		s.answers["initialize"] = everything
	}
	e.StartServer = func(command []string, dir string) (io.ReadWriteCloser, error) {
		client, server := net.Pipe()
		s.command = command
		s.Conn = lsp.NewConn(server, s.handle)
		return client, nil
	}
	e.trusted = []string{realPath(".")}
	t.Cleanup(e.Close)
	return s
}

// coding returns an editor showing main.go with a server that is ready.
func coding(t *testing.T, marked string, a answers) (*Editor, *fakeServer) {
	t.Helper()
	e := library(t)
	before, after, ok := strings.Cut(marked, "|")
	if !ok {
		before, after = "", marked
	}
	write(t, "main.go", before+after)
	s := serve(t, e, a)
	if err := e.Open("main.go"); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(before, "\n")
	e.View().moveTo(buffer.Pos{Line: len(lines) - 1, Col: len(lines[len(lines)-1])})
	e.Do(func() {})
	settle(e)
	return e, s
}

// until carries out tasks until something is so.
func until(t *testing.T, e *Editor, what string, ok func() bool) {
	t.Helper()
	within(t, e, 5*time.Second, what, ok)
}

func within(t *testing.T, e *Editor, limit time.Duration, what string, ok func() bool) {
	t.Helper()
	deadline, tick := time.After(limit), time.NewTicker(time.Millisecond)
	defer tick.Stop()
	for !ok() {
		select {
		case task := <-e.Tasks():
			e.Do(task)
		case <-tick.C:
		case <-deadline:
			t.Fatalf("waited in vain for %s", what)
		}
	}
}

// Whatever is typed, the server's copy of the text has to stay the same as
// the one on screen.
func TestServerText(t *testing.T) {
	const byLines, whole = `{"capabilities":{"textDocumentSync":{"change":2}}}`, `{"capabilities":{"textDocumentSync":1}}`
	const text = "one (two) é\n\n\tthree \"four\"\n  five 世界\n\nlast"
	tests := []struct{ name, hello, keys string }{
		{"typing", byLines, "ihello<Enter>there<Esc>"},
		{"deleting lines", byLines, "ddGddggdG"},
		{"joining", byLines, "JJJ"},
		{"the end", byLines, "Goafter<Esc>kdduu"},
		{"undo and redo", byLines, "dwjddpuuu<C-r><C-r>"},
		{"everywhere", byLines, ":%s/e/E<BS>EE/g<Enter>u"},
		{"a macro", byLines, "qaA!<Esc>jq3@a"},
		{"a block", byLines, "<C-v>jjIx<Esc>"},
		{"wide characters", byLines, "3jxxxxP"},
		{"all at once", whole, "ihello<Enter><Esc>ddu"},
		{"reading it again", byLines, "x:e!<Enter>x"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, s := coding(t, text, answers{"initialize": tt.hello})
			for i, k := range ParseKeys(tt.keys) {
				e.HandleKey(k)
				want := e.View().text(0, e.View().Len()-1)
				until(t, e, fmt.Sprintf("the text after key %d, %v:\n%q\nThe server has\n%q", i+1, k, want, s.text("main.go")),
					func() bool { return s.text("main.go") == want })
			}
		})
	}
}

// More changes at once than it is worth listing go as the whole text.
func TestManyChanges(t *testing.T) {
	e, s := coding(t, strings.Repeat("a\n", maxEdits+1), nil)
	typeKeys(e, ":%s/a/b<Enter>")
	until(t, e, "the changes", func() bool { return s.text("main.go") == strings.Repeat("b\n", maxEdits+1) })
	if got := s.last("textDocument/didChange"); strings.Contains(got, "range") {
		t.Errorf("it was sent %.200s", got)
	}
}

// What a server is told about files, in order.
func TestServerFiles(t *testing.T) {
	tests := []struct{ name, keys, want string }{
		{"opened", "", "didOpen"},
		{"moving changes nothing", "llhh", "didOpen"},
		{"changed", "x", "didOpen didChange"},
		{"saved", "x:w<Enter>", "didOpen didChange didSave"},
		{"all saved", "x:wa<Enter>", "didOpen didChange didSave"},
		{"a copy saved", "x:w copy.go<Enter>", "didOpen didChange"},
		{"another", ":e other.go<Enter>", "didOpen didOpen"},
		{"not its language", ":e a<Enter>", "didOpen"},
		{"closed", ":bd<Enter>", "didOpen didClose"},
		{"in another language", ":set ft=rust<Enter>", "didOpen didClose didOpen"},
		{"in the same language", ":set ft=go<Enter>", "didOpen"},
		{"without colors", ":set ft=text<Enter>", "didOpen didClose"},
		{"under another name", "x:sav b.go<Enter>", "didOpen didChange didClose didOpen"},
		{"under another language's name", ":sav b.py<Enter>", "didOpen didClose didOpen"},
		{"under a name that says nothing", ":sav b.txt<Enter>", "didOpen didClose"},
		{"given a name", ":enew<Enter>ipackage x<Esc>:w new.go<Enter>", "didOpen didOpen"},
		{"in two windows", "<C-w>sx", "didOpen didChange"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, s := coding(t, "package main\n", nil)
			typeSlowly(e, tt.keys)
			// Something that is certain to come after the rest.
			f := e.files[0]
			for _, other := range e.files {
				if other.doc.server.ready() {
					f = other
				}
			}
			if !f.doc.server.ready() {
				until(t, e, tt.want, func() bool { return s.told() == tt.want })
				return
			}
			e.call(f.doc.server, patience, "last", map[string]any{}, func(json.RawMessage, error) {})
			settle(e)
			if got := strings.TrimSuffix(s.told(), " last"); got != tt.want {
				t.Errorf("it was told %s, want %s", got, tt.want)
			}
		})
	}
}

func TestLaunch(t *testing.T) {
	const starting = " didn't start (:lsp says more)"
	denied := map[string]string{"rust-analyzer": "permission denied"}
	tests := []struct {
		name, file string
		installed  string            // the programs there are
		fails      map[string]string // what starting some of those does
		hello      string            // what each says when it has started, in turn
		message    string            // the start of it, which is empty if all is well
		says       string            // what ":lsp" says after that, or part of it
	}{
		{"go", "x.go", "gopls", nil, "", "", "gopls is running in "},
		{"best of several", "x.py", "pylsp pyright-langserver", nil, "", "", "pyright-langserver is running in "},
		{"second choice", "x.py", "pylsp", nil, "", "", "pylsp is running in "},
		{"none installed", "x.rs", "gopls", nil, "", "",
			"No language server is installed for this file.||To install one:|  rust-analyzer: rustup component add rust-analyzer||:lsp restart tries again."},
		{"none of several", "x.rb", "gopls", nil, "", "", "|  ruby-lsp: gem install ruby-lsp|  solargraph: gem install solargraph|"},
		{"none known", "x.sql", "gopls", nil, "", "", noServer},
		{"no language", "x", "gopls", nil, "", "", noServer},
		{"can't run", "x.rs", "rust-analyzer", denied, "", "rust-analyzer" + starting,
			"rust-analyzer didn't start.||permission denied||To install one:|"},
		{"refuses", "x.rs", "rust-analyzer", nil, "!wrong version\n  of rust", "rust-analyzer" + starting, "|wrong version|of rust|"},
		{"another instead", "x.ts", "typescript-language-server tsc", nil, "!no tsserver.js||" + everything, "", "tsc is running in "},
		{"neither works", "x.ts", "typescript-language-server tsc", nil, "!no tsserver.js||!too old", "typescript-language-server" + starting, "|no tsserver.js|"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := workspace(t)
			serve(t, e, answers{"initialize": tt.hello})
			start := e.StartServer
			e.StartServer = func(command []string, dir string) (io.ReadWriteCloser, error) {
				if !slices.Contains(strings.Fields(tt.installed), command[0]) {
					return nil, &exec.Error{Name: "x", Err: exec.ErrNotFound}
				}
				if why := tt.fails[command[0]]; why != "" {
					return nil, errors.New(why)
				}
				return start(command, dir)
			}
			if err := e.Open(tt.file); err != nil {
				t.Fatal(err)
			}
			e.info("")
			e.Do(func() {})
			settle(e)
			if msg, _ := e.Message(); msg != tt.message {
				t.Errorf("got message %q, want %q", msg, tt.message)
			}
			typeKeys(e, ":lsp<Enter>")
			got, _ := e.Message()
			for i, l := range e.Popup() {
				if i > 0 {
					got += "|"
				}
				got += l.Text
			}
			if !strings.Contains(got, tt.says) {
				t.Errorf(":lsp says %q, want %q", got, tt.says)
			}
		})
	}
}

// The config file or ":lsp" can name another server.
func TestChooseServer(t *testing.T) {
	tests := []struct {
		name, config string
		file, keys   string
		installed    string // the programs there are
		command      string // the last one that ran
		says         string // what ":lsp" says, or the start of it
	}{
		{"unknown", "lsp python ruff server", "x.py", "", "ruff pylsp", "ruff server", "ruff is running in "},
		{"known", "lsp python basedpyright-langserver", "x.py", "", "pyright-langserver basedpyright-langserver",
			"basedpyright-langserver --stdio", "basedpyright-langserver is running in "},
		{"known, with other arguments", "lsp shell bash-language-server start --debug", "x.sh", "", "bash-language-server",
			"bash-language-server start --debug", "bash-language-server is running in "},
		{"somewhere else", "lsp python ~/bin/pyright-langserver", "x.py", "", "/home/me/bin/pyright-langserver",
			"/home/me/bin/pyright-langserver --stdio", "pyright-langserver is running in "},
		{"for a language without one", "lsp sql sqls # for work", "x.sql", "", "sqls", "sqls", "sqls is running in "},
		{"for another language", "lsp python ruff server", "x.go", "", "gopls ruff", "gopls", "gopls is running in "},
		{"the last one counts", "lsp python ruff server\nlsp python pylsp", "x.py", "", "ruff pylsp", "pylsp", "pylsp is running in "},
		{"not installed", "lsp python ruff server", "x.py", "", "pylsp", "",
			"ruff isn't installed.||exec: \"ruff\": not found||:lsp restart tries again."},
		{"known and not installed", "lsp python pylsp", "x.py", "", "pyright-langserver", "",
			"pylsp isn't installed.||exec: \"pylsp\": not found||To install one:|  pylsp: pip install \"python-lsp-server[all]\"||:lsp restart tries again."},
		{"instead of a running one", "", "x.py", ":lsp python ruff server<Enter>", "pylsp ruff", "ruff server", "ruff is running in "},
		{"instead of a missing one", "", "x.py", ":lsp python ruff server<Enter>", "ruff", "ruff server", "ruff is running in "},
		{"while they are off", "nolsp", "x.py", ":lsp python ruff server<Enter>", "ruff", "", "Language servers are off (:set lsp)"},
		{"while another runs", "", "x.go", ":lsp python ruff server<Enter>", "gopls ruff", "gopls", "gopls is running in "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := workspace(t)
			t.Setenv("HOME", "/home/me")
			t.Setenv("USERPROFILE", "/home/me")
			s := serve(t, e, nil)
			start := e.StartServer
			e.StartServer = func(command []string, dir string) (io.ReadWriteCloser, error) {
				if !slices.Contains(strings.Fields(tt.installed), command[0]) {
					return nil, &exec.Error{Name: command[0], Err: exec.ErrNotFound}
				}
				return start(command, dir)
			}
			if err := e.Configure(tt.config); err != nil {
				t.Fatal(err)
			}
			if err := e.Open(tt.file); err != nil {
				t.Fatal(err)
			}
			e.Do(func() {})
			settle(e)
			typeSlowly(e, tt.keys+":lsp<Enter>")
			got, _ := e.Message()
			var lines []string
			for _, l := range e.Popup() {
				lines = append(lines, l.Text)
			}
			got = strings.ReplaceAll(got+strings.Join(lines, "|"), exec.ErrNotFound.Error(), "not found") // it depends on the system
			if !strings.HasPrefix(got, tt.says) {
				t.Errorf(":lsp says %q, want %q", got, tt.says)
			}
			if got := strings.Join(s.command, " "); got != tt.command {
				t.Errorf("%q was run, want %q", got, tt.command)
			}
		})
	}
}

// What goedit knows about a server also goes for one that was chosen.
func TestChosenPrograms(t *testing.T) {
	e := open(t, "")
	tests := []struct {
		language, command string
		want              lsp.Program
	}{
		{"ruby", "/opt/bin/ruby-lsp", lsp.Program{Command: []string{"/opt/bin/ruby-lsp"}, Install: "gem install ruby-lsp", Runs: programs["ruby"][0].Runs, Lags: true}},
		{"html", "vscode-html-language-server", vscode("html")},
		{"python", "ruff server", lsp.Program{Command: []string{"ruff", "server"}, Runs: unknownServer}},
	}
	for _, tt := range tests {
		e.Execute("lsp " + tt.language + " " + tt.command)
		if got := e.programs(tt.language); len(got) != 1 || !reflect.DeepEqual(got[0], tt.want) {
			t.Errorf("%s: got %+v, want %+v", tt.command, got, tt.want)
		}
	}
	if got := programs["ruby"][0].Command[0]; got != "ruby-lsp" {
		t.Errorf("the usual one is now %s", got)
	}
}

// Without a server, whatever needs one says what to do about that.
func TestUnserved(t *testing.T) {
	tests := []struct{ name, file, keys, want string }{
		{"not installed", "x.rs", "gd", "No language server is installed for this file (:lsp says more)"},
		{"none known", "x.sql", "gd", noServer},
		{"turned off", "x.rs", ":set nolsp<Enter>gd", "Language servers are off (:set lsp)"},
		{"turned off, and asked", "x.rs", ":set nolsp<Enter>:lsp<Enter>", "Language servers are off (:set lsp)"},
		{"other language", "x.rs", ":set ft=sql<Enter>gd", noServer},
		{"no language", "x.rs", ":set ft=text<Enter>:lsp<Enter>", noServer},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := workspace(t)
			e.StartServer = func([]string, string) (io.ReadWriteCloser, error) { return nil, exec.ErrNotFound }
			e.FindServer = func([]string) error { return exec.ErrNotFound }
			if err := e.Open(tt.file); err != nil {
				t.Fatal(err)
			}
			e.Do(func() {})
			settle(e)
			typeSlowly(e, tt.keys)
			if msg, _ := e.Message(); msg != tt.want {
				t.Errorf("got %q, want %q", msg, tt.want)
			}
		})
	}
}

// Files in one project share a server. Those outside any project, such as a
// library's, go to one that is there already.
func TestSharedServers(t *testing.T) {
	e := workspace(t)
	for _, name := range []string{"one/.git", "two/.git", "loose/x"} {
		write(t, name, "")
	}
	serve(t, e, nil)
	tests := []struct {
		path  string
		total int
	}{
		{"one/a.go", 1}, {"one/b.go", 1}, {"two/a.go", 2}, {"loose/a.go", 2}, {"loose/a.py", 3},
	}
	for _, tt := range tests {
		typeSlowly(e, ":e "+tt.path+"<Enter>")
		if got := len(e.servers); got != tt.total || !e.View().doc.server.ready() {
			t.Errorf("%s: %d servers, want %d", tt.path, got, tt.total)
		}
	}
}

func TestServerCommand(t *testing.T) {
	e := library(t)
	write(t, "main.go", "package main\n")
	s := serve(t, e, nil)
	if err := e.Open("main.go"); err != nil {
		t.Fatal(err)
	}
	e.Do(func() {})
	says := func(want string) {
		t.Helper()
		if msg, _ := e.Message(); !strings.HasPrefix(msg, want) {
			t.Errorf("got %q, want %q", msg, want)
		}
	}
	typeKeys(e, ":lsp<Enter>")
	says("gopls is starting in ")
	if got := e.Busy(open(t, "").View().File); got != "" {
		t.Errorf("without a server, busy with %q", got)
	}
	if got := e.Busy(e.View().File); got != "gopls starting" {
		t.Errorf("busy with %q", got)
	}
	typeKeys(e, "gd")
	says("gopls is still starting")
	settle(e)
	typeKeys(e, ":lsp zap<Enter>")
	says("Usage: ")
	typeKeys(e, ":lsp zap zapper<Enter>")
	says("Unknown file type: zap")
	typeKeys(e, ":lsp text zapper<Enter>")
	says("Unknown file type: text")
	typeKeys(e, ":lsp python zapper<Enter>")
	says("Using zapper for python")
	typeKeys(e, ":lsp restart<Enter>")
	says("Restarting")
	settle(e)
	// The old one may take longer to go than the new one to start.
	until(t, e, "the new one", func() bool { return strings.Count(s.told(), "didOpen") == 2 && strings.Contains(s.told(), "exit") })
	typeKeys(e, ":lsp<Enter>")
	says("gopls is running in ")
	typeKeys(e, ":set nolsp<Enter>:lsp<Enter>")
	says("Language servers are off (:set lsp)")
	typeKeys(e, ":set lsp<Enter>")
	settle(e)
	typeKeys(e, ":lsp<Enter>")
	says("gopls is running in ")
}

// One that is stopped before it was ready has to go all the same.
func TestStoppedWhileStarting(t *testing.T) {
	e := library(t)
	write(t, "main.go", "package main\n")
	s := serve(t, e, nil)
	if err := e.Open("main.go"); err != nil {
		t.Fatal(err)
	}
	e.Do(func() {})
	typeKeys(e, ":set nolsp<Enter>")
	settle(e)
	until(t, e, "the end", func() bool { return s.told() == "shutdown $/cancelRequest exit" })
}

func TestServerCrash(t *testing.T) {
	e, s := coding(t, "package main\n", nil)
	s.Notify("textDocument/publishDiagnostics", json.RawMessage(`{"uri":"`+here(t)+`/main.go","diagnostics":[{"message":"bad"}]}`))
	until(t, e, "a problem", func() bool { return len(e.View().problems) == 1 })
	s.Close()
	until(t, e, "the end", func() bool { return !e.View().doc.server.ready() })
	if msg, _ := e.Message(); msg != "gopls stopped (:lsp says more)" {
		t.Errorf("got message %q", msg)
	}
	typeKeys(e, ":lsp<Enter>")
	if got := e.Popup(); len(got) < 3 || got[0].Text != "gopls stopped." || got[2].Text != lsp.ErrClosed.Error() {
		t.Errorf(":lsp says %+v", got)
	}
	if len(e.View().problems) > 0 {
		t.Error("its problems are still there")
	}
	typeSlowly(e, "x")
	typeKeys(e, "x")
	if e.jobs > 0 {
		t.Error("it was started again unasked")
	}
}

// The fake server only does what we think servers do. This tries out the ones
// named in GOEDIT_SERVERS, which have to be installed.
func TestRealServers(t *testing.T) {
	type step struct {
		keys, then string // what is typed, and what comes of it
		ok         func(e *Editor) bool
	}
	says := func(want string) func(*Editor) bool {
		return func(e *Editor) bool { msg, _ := e.Message(); return strings.Contains(msg, want) }
	}
	problem := func(want string) func(*Editor) bool {
		return func(e *Editor) bool {
			return slices.ContainsFunc(e.View().problems, func(p Problem) bool { return strings.Contains(p.Message, want) })
		}
	}
	fine := func(e *Editor) bool { return len(e.View().problems) == 0 }
	listed := func(want string) func(*Editor) bool {
		return func(e *Editor) bool { p := e.Picker(); return p != nil && strings.Contains(list(p), want) }
	}
	on := func(want string) func(*Editor) bool {
		return func(e *Editor) bool { return strings.HasPrefix(e.View().line(), want) }
	}
	holds := func(want string) func(*Editor) bool {
		return func(e *Editor) bool { return string(e.View().Bytes()) == want+"\n" }
	}
	suggests := func(want string) func(*Editor) bool {
		return func(e *Editor) bool { return slices.Contains(strings.Fields(offered(e)), want) }
	}
	takes := func(want string) func(*Editor) bool {
		return func(e *Editor) bool { s, from, to := e.Signature(); return strings.Contains(s[from:to], want) }
	}
	explains := func(want string) func(*Editor) bool {
		return func(e *Editor) bool {
			return slices.ContainsFunc(e.Popup(), func(l PopupLine) bool { return strings.Contains(l.Text, want) })
		}
	}
	// Some answer before they have read everything, and know more a moment later.
	asking := func(keys string, ok func(*Editor) bool) func(*Editor) bool {
		return func(e *Editor) bool {
			if !ok(e) && e.jobs == 0 {
				time.Sleep(50 * time.Millisecond)
				typeKeys(e, keys)
			}
			return ok(e)
		}
	}
	python := map[string]string{
		"a.py": "def greet(name: str) -> str:\n    \"\"\"greet says hello.\"\"\"\n    return \"hello \" + name\n\n\nprint(greet(\"you\"), missing)\n",
		"b.py": "from a import greet\n\nother = greet(\"b\")\n",
	}
	pythonSteps := []step{
		{"", "a problem", problem(`"missing" is not defined`)},
		{":%s/, missing//<Enter>", "it to go away", fine},
		{"GfgK", "an explanation", explains("greet says hello")},
		{"<Esc>gd", "the definition", on("def greet")},
		{" r<C-u>welcome<Enter>", "a look at the new name", listed(`other = welcome("b")`)},
		{"<Enter>", "the new name", says("in 2 files")},
		{"Gowel", "a suggestion", suggests("welcome")},
		{"<Tab>(", "what it takes", takes("name: str")},
		{"<Esc>u s", "the names", listed("welcome  function")},
		{"<Esc>:wa<Enter>", "all to be saved", says("2 files saved")},
	}
	pythonAfter := map[string]string{
		"a.py": "def welcome(name: str) -> str:\n    \"\"\"greet says hello.\"\"\"\n    return \"hello \" + name\n\n\nprint(welcome(\"you\"))\n",
		"b.py": "from a import welcome\n\nother = welcome(\"b\")\n",
	}
	typescript := map[string]string{
		"tsconfig.json": `{"compilerOptions":{"module":"esnext","moduleResolution":"bundler","strict":true}}`,
		"a.ts":          "/** greet says hello. */\nexport function greet(name: string) {\n      return \"hello \" + name;\n}\n\nif (missing) {\n  greet(\"you\");\n}\n",
		"b.ts":          "import { greet } from \"./a\";\nexport const other = greet(\"b\");\n",
	}
	typescriptSteps := []step{
		{"", "a problem", problem("Cannot find name 'missing'")},
		{":%s/missing/true/<Enter>", "it to go away", fine},
		{"7G0fgK", "an explanation", explains("greet says hello")},
		{"<Esc>gd", "the definition", on("export function greet")},
		{" r<C-u>welcome<Enter>", "a look at the new name", listed(`other = welcome("b")`)},
		{"<Enter>", "the new name", says("in 2 files")},
		{"Gowelcome(", "what it takes", takes("name: string")},
		{`"x").toUpp`, "a suggestion", suggests("toUpperCase")},
		{"<Tab>();<Esc> =", "a tidy file", holds("/** greet says hello. */\nexport function welcome(name: string) {\n  return \"hello \" + name;\n}\n\nif (true) {\n  welcome(\"you\");\n}\nwelcome(\"x\").toUpperCase();")},
		{":wa<Enter>", "all to be saved", says("2 files saved")},
	}
	typescriptAfter := map[string]string{"b.ts": "import { welcome } from \"./a\";\nexport const other = welcome(\"b\");\n"}
	tests := []struct {
		server string
		files  map[string]string // the first to open is main
		main   string
		steps  []step
		want   map[string]string
	}{
		{"gopls", map[string]string{
			"go.mod":  "module x\n\ngo 1.24\n",
			"main.go": "package main\n\nimport \"fmt\"\n\n// greet says hello.\nfunc greet(name string) string {\n      return \"hello \" + name\n}\n\nfunc main() {\n\tfmt.Println(greet(\"you\"), missing)\n}\n",
			"b.go":    "package main\n\nvar other = greet(\"b\")\n",
		}, "main.go", []step{
			{"", "a problem", problem("undefined: missing")},
			{":!c.go package main; var missing = 1<Enter>", "another file to put it right", fine},
			{":!c.go package main<Enter>", "it to come back", problem("undefined: missing")},
			{":%s/, missing//<Enter>", "it to go away", fine},
			{`/greet\(<Enter>K`, "an explanation", explains("greet says hello")},
			{"<Esc>gd", "the definition", on("func greet")},
			{"wgr", "where it's used", listed("b.go:3")},
			{"<Esc> r<C-u>bye<Enter>", "a look at the new name", listed("func bye(name string)")},
			{"<Esc>", "it to be dropped", says("Nothing was changed")},
			{" r<C-u>bye<Enter>", "a look at it again", listed("var other = bye")},
			{"<Enter>", "the new name", says("in 2 files")},
			{" u", "the old name", says("Took it back in 2 files")},
			{"cwwelcome<Esc>u r<C-u>welcome<Enter>", "a look at another", listed("Println(welcome(")},
			{"<Enter>", "the other name", says("in 2 files")},
			{"11Gowelcome(", "what it takes", takes("name string")},
			{"<Esc>u:set formatonsave<Enter>:w<Enter>", "it to be saved", says(`"main.go" saved, 12 lines`)},
			{":wa<Enter>", "the other to be saved", says("1 file saved")},
		}, map[string]string{
			"main.go": "package main\n\nimport \"fmt\"\n\n// welcome says hello.\nfunc welcome(name string) string {\n\treturn \"hello \" + name\n}\n\nfunc main() {\n\tfmt.Println(welcome(\"you\"))\n}\n",
			"b.go":    "package main\n\nvar other = welcome(\"b\")\n",
		}},
		{"clangd", map[string]string{
			"a.c": "int add(int a, int b) { return a + b; }\nint main(void) { return add(1, 2) }\n",
		}, "a.c", []step{
			{"", "a problem", problem("xpected ';'")},
			{"]d a", "a way to fix it", func(e *Editor) bool { return e.Picker() != nil }},
			{"<Enter>", "it to be fixed", fine},
			{"gg/add<Enter>ngd", "the definition", on("int add")},
			{" r<C-u>sum<Enter>", "a new name", says("Changed 2 places")},
			{"2Gf{asum(1,", "what it takes next", takes("int b")},
			{"<Esc>u", "nothing to be wrong", fine},
			{":w<Enter>", "it to be saved", says("saved")},
		}, map[string]string{
			"a.c": "int sum(int a, int b) { return a + b; }\nint main(void) { return sum(1, 2); }\n",
		}},
		{"pyright-langserver", python, "a.py", pythonSteps, pythonAfter},
		{"basedpyright-langserver", python, "a.py", pythonSteps, pythonAfter},
		{"pylsp", python, "a.py", []step{
			{"", "a problem", problem("undefined name 'missing'")},
			{":%s/, missing//<Enter>", "it to go away", fine},
			{"GfgK", "an explanation", explains("greet says hello")},
			{"<Esc>gd", "the definition", on("def greet")},
			{" r<C-u>welcome<Enter>", "a look at the new name", listed(`other = welcome("b")`)},
			{"<Enter>", "the new name", says("in 2 files")},
			{"Gowel", "a suggestion", suggests("welcome(name)")},
			{"come(", "what it takes", takes("name")},
			{"<Esc>u s", "the names", listed("welcome  function")},
			{"<Esc>:wa<Enter>", "all to be saved", says("2 files saved")},
		}, pythonAfter},
		{"typescript-language-server", typescript, "a.ts", typescriptSteps, typescriptAfter},
		{"tsc", typescript, "a.ts", typescriptSteps, typescriptAfter},
		{"vscode-css-language-server", map[string]string{"a.css": "p {\n  color red;\n  margin :0;\n}\n"}, "a.css", []step{
			{"", "a problem", problem("colon expected")},
			{"jccbackground-c", "a property", suggests("background-color")},
			{"<Tab>", "its values", func(e *Editor) bool { return offered(e) != "" }},
			{"re", "fewer of them", suggests("red")},
			{"d<Esc>:s/;*$/;/<Enter>", "the problem to go away", fine}, // the property may have come with a ";"
			{" =", "a tidy file", holds("p {\n  background-color: red;\n  margin: 0;\n}")},
			{":w<Enter>", "it to be saved", says("saved")},
		}, nil},
		{"vscode-html-language-server", map[string]string{"a.html": "<div>\n<p>hi</p>\n\n</div>\n"}, "a.html", []step{
			{"jlK", "an explanation", explains("represents a paragraph")},
			{"<Esc>jcc<a hre", "an attribute", suggests("href")},
			{"<Tab>x<Esc>A>y</", "the end of it", suggests("/a")},
			{"<Tab><Esc>", "all of it", holds("<div>\n<p>hi</p>\n<a href=\"x\">y</a>\n</div>")},
			{" =", "a tidy file", holds("<div>\n  <p>hi</p>\n  <a href=\"x\">y</a>\n</div>")},
		}, nil},
		{"vscode-json-language-server", map[string]string{"a.json": "{\"a\":1 \"b\":[2]}\n"}, "a.json", []step{
			{"", "a problem", problem("xpected comma")},
			{":s/1 /1, /<Enter>", "it to go away", fine},
			{" =", "a tidy file", holds("{\n  \"a\": 1,\n  \"b\": [\n    2\n  ]\n}")},
			{" s", "the names", listed("a  number")},
		}, nil},
		{"bash-language-server", map[string]string{
			"a.sh": "#!/bin/bash\n# greet says hello.\ngreet() {\n      echo hello $1\n}\n\ngreet you\n",
		}, "a.sh", []step{
			{"", "a problem from shellcheck", problem("Double quote")},
			{":4s/hello.*/\"hello $1\"/<Enter>", "it to go away", fine},
			{"GK", "an explanation", explains("greet says hello")},
			{"<Esc>gd", "the definition", on("greet()")},
			{" r<C-u>welcome<Enter>", "a new name", says("Changed 2 places")},
			{":set sw=2 et<Enter> =", "a tidy file, from shfmt", holds("#!/bin/bash\n# greet says hello.\nwelcome() {\n  echo \"hello $1\"\n}\n\nwelcome you")},
		}, nil},
		{"yaml-language-server", map[string]string{"a.yaml": "a: [1\nb:\n  - x\n"}, "a.yaml", []step{
			{"", "a problem", func(e *Editor) bool { return len(e.View().problems) > 0 }},
			{"A,   2]<Esc>", "it to go away", fine},
			{" =", "a tidy file", holds("a: [1, 2]\nb:\n  - x")},
			{" s", "the names", listed("b  array")},
		}, nil},
		{"taplo", map[string]string{"a.toml": "[a]\nb = = 1\nc = [1,2]\n"}, "a.toml", []step{
			{"", "a problem", problem("expected value")},
			{":2s/= =/=/<Enter>", "it to go away", fine},
			{" =", "a tidy file", holds("[a]\nb = 1\nc = [1, 2]")},
			{" s", "the names", listed("b  number")},
		}, nil},
		{"docker-langserver", map[string]string{"Dockerfile": "FROM alpine\nNOPE x\n"}, "Dockerfile", []step{
			{"", "a problem", problem("nknown instruction")},
			{"jcwCOP", "a suggestion", suggests("COPY")},
			{"Y<Esc>A y<Esc>", "it to go away", fine},
			{"ggK", "an explanation", explains("baseImage")},
		}, nil},
		{"marksman", map[string]string{"a.md": "# One\n\nSee [[#nosuch]] or [two](#two).\n\n## Two\n\ntext\n"}, "a.md", []step{
			{"", "a problem", problem("nosuch")},
			{":3s/nosuch/Two/<Enter>", "it to go away", fine},
			{"3G/two\\)<Enter>gd", "the heading", on("## Two")},
			{" s", "the headings", listed("Two")},
		}, nil},
		{"jdtls", map[string]string{
			"Main.java": "/** Main greets. */\npublic class Main {\n    /** greet says hello. */\n    static String greet(String name) {\n          return \"hello \" + name;\n    }\n\n    public static void main(String[] args) {\n        System.out.println(greet(\"you\") + missing);\n    }\n}\n",
		}, "Main.java", []step{
			{"", "a problem", problem("missing cannot be resolved")},
			{":%s/ . missing//<Enter>", "it to go away", fine},
			{"9G0fgK", "an explanation", explains("greet says hello")},
			{"<Esc>gd", "the definition", on("    static String greet")},
			{" r<C-u>welcome<Enter>", "a new name", says("Changed 2 places")},
			{" =", "a tidy file", func(e *Editor) bool {
				return strings.Contains(string(e.View().Bytes()), "\n        return \"hello \" + name;")
			}},
			{"9Gowel", "a suggestion", suggests("welcome(String")},
			{"come(", "what it takes", takes("String name")},
		}, nil},
		{"ruby-lsp", map[string]string{
			"a.rb": "# Greeter greets.\nclass Greeter\n  def greet(name)\n    \"hello #{name}\"\n  end\nend\n\nputs Greeter.new.greet(\"you\"\n",
		}, "a.rb", []step{
			{"", "a problem", problem("expected")},
			{"GA)<Esc>", "it to go away", fine},
			{"0fGK", "an explanation", asking("K", explains("Greeter greets"))},
			{"<Esc>gd", "the definition", on("class Greeter")},
			{" s", "the names", listed("greet  method")},
			{"<Esc>Goputs Greeter.new.gr", "a suggestion", suggests("greet")}, // what it takes only comes after a ")"
		}, nil},
		{"solargraph", map[string]string{
			"a.rb": "# Greeter greets.\nclass Greeter\n  # greet says hello.\n  def greet(name)\n    \"hello #{name}\"\n  end\nend\n\nputs Greeter.new.greet(\"you\")\n",
		}, "a.rb", []step{
			{"GfGK", "an explanation", asking("K", explains("Greeter greets"))},
			{"<Esc>gd", "the definition", on("class Greeter")},
			{" s", "the names", listed("greet  method")},
			{"<Esc>Goputs Greeter.new.gr", "a suggestion", suggests("greet")}, // what it takes only comes after a ")"
		}, nil},
		{"lua-language-server", map[string]string{
			"a.lua": "--- greet says hello.\nlocal function greet(name)\n      return \"hello \" .. name\nend\n\nprint(greet(\"you\"), missing)\n",
		}, "a.lua", []step{
			{"", "a problem", problem("Undefined global `missing`")},
			{":%s/, missing//<Enter>", "it to go away", fine},
			{"GfgK", "an explanation", explains("greet says hello")},
			{"<Esc>gd", "the definition", on("local function greet")},
			{" r<C-u>welcome<Enter>", "a new name", says("Changed 2 places")},
			{":set sw=2<Enter> =", "a tidy file", holds("--- greet says hello.\nlocal function welcome(name)\n  return \"hello \" .. name\nend\n\nprint(welcome(\"you\"))")},
			{"Gowel", "a suggestion", suggests("welcome(name)")},
			{"come(", "what it takes", takes("name")},
		}, nil},
		{"rust-analyzer", map[string]string{
			"Cargo.toml":  "[package]\nname = \"x\"\nversion = \"0.1.0\"\nedition = \"2021\"\n",
			"src/main.rs": "/// greet says hello.\nfn greet(name: &str) -> String {\n        format!(\"hello {name}\")\n}\n\nfn main() {\n    println!(\"{}\", greet(1));\n}\n",
		}, "src/main.rs", []step{
			{"", "a problem", problem("expected &str, found i32")},
			{`:7s/1/"you"/<Enter>:w<Enter>`, "it to go away", fine}, // cargo only looks at what is saved
			{"7GfgK", "an explanation", explains("greet says hello")},
			{"<Esc>gd", "the definition", on("fn greet")},
			{" r<C-u>welcome<Enter>", "a new name", says("Changed 2 places")},
			{" =", "a tidy file", holds("/// greet says hello.\nfn welcome(name: &str) -> String {\n    format!(\"hello {name}\")\n}\n\nfn main() {\n    println!(\"{}\", welcome(\"you\"));\n}")},
			{"7Gowel", "a suggestion", suggests("welcome")},
			{"come(", "what it takes", takes("name: &str")},
		}, nil},
	}
	wanted := strings.Split(os.Getenv("GOEDIT_SERVERS"), ",")
	for _, tt := range tests {
		t.Run(tt.server, func(t *testing.T) {
			if !slices.Contains(wanted, tt.server) {
				t.Skip("not in GOEDIT_SERVERS")
			}
			e := workspace(t)
			for name, s := range tt.files {
				write(t, name, s)
			}
			e.StartServer = func(command []string, dir string) (io.ReadWriteCloser, error) {
				if command[0] != tt.server { // there may be another for the language
					return nil, exec.ErrNotFound
				}
				return lsp.Stream(command, dir)
			}
			e.Snapshot = project.Snapshot
			e.Visit = func(command string, _ *string, _ string) error { // the only one there is writes a file
				name, text, _ := strings.Cut(command, " ")
				write(t, name, text+"\n")
				return nil
			}
			e.Execute("lsp allow .")
			t.Cleanup(e.Close)
			t.Cleanup(func() {
				if msg, _ := e.Message(); t.Failed() {
					t.Logf("the message is %q and the text\n%s", msg, marked(e))
				}
			})
			if err := e.Open(tt.main); err != nil {
				t.Fatal(err)
			}
			e.Do(func() {})
			within(t, e, time.Minute, tt.server, func() bool {
				if why := e.View().doc.absent; why.what != "" {
					t.Fatalf("%s: %s", why.what, why.why)
				}
				return e.View().doc.server.ready()
			})
			// None of them may mind hearing about files, whether it asked to or not.
			until(t, e, "a look at the project", func() bool { return e.jobs == 0 })
			typeKeys(e, ":!notes.txt hello<Enter>")
			write(t, tt.main, tt.files[tt.main])
			e.Refresh()
			limit := time.Minute // as it may have a lot to read
			for _, s := range tt.steps {
				typeKeys(e, s.keys)
				within(t, e, limit, s.then, func() bool { return s.ok(e) })
				limit = 30 * time.Second // CI's machines can be slow
			}
			for name, want := range tt.want {
				if got := contents(t, name); got != want {
					t.Errorf("%s holds\n%s\nwant\n%s", name, got, want)
				}
			}
		})
	}
}

// What a server says or asks of its own accord.
func TestHear(t *testing.T) {
	e, s := coding(t, "package main\n", nil)
	busy := func(want string) func() bool { return func() bool { return e.Busy(e.View().File) == want } }
	says := func(want string) func() bool { return func() bool { msg, _ := e.Message(); return msg == want } }
	notes := []struct {
		method, params string
		then           func() bool
	}{
		{"$/progress", `{"token":1,"value":{"kind":"begin","title":"Loading"}}`, busy("Loading")},
		{"$/progress", `{"token":"b","value":{"kind":"begin","title":"Checking"}}`, busy("Checking")},
		{"$/progress", `{"token":"b","value":{"kind":"report","message":"1/2"}}`, busy("Checking")},
		{"$/progress", `{"token":"b","value":{"kind":"end"}}`, busy("Loading")},
		{"$/progress", `{"token":1,"value":{"kind":"end"}}`, busy("")},
		{"window/showMessage", `{"type":3,"message":"hello"}`, busy("")},
		{"window/showMessage", `{"type":1,"message":"no\nmodule"}`, says("gopls: no module")},
		{"window/logMessage", `{"type":1,"message":"psst"}`, says("gopls: no module")},
	}
	for _, tt := range notes {
		s.Notify(tt.method, json.RawMessage(tt.params))
		until(t, e, tt.params, tt.then)
	}

	questions := []struct{ method, params, answer, err string }{
		{"workspace/configuration", `{"items":[{},{}]}`, "[null,null]", ""},
		{"window/workDoneProgress/create", `{"token":1}`, "null", ""},
		{"window/showDocument", `{}`, "", "goedit doesn't support window/showDocument"},
		{"workspace/applyEdit", `{"edit":{"changes":{"$DIR/main.go":[{"range":{"start":{"line":0,"character":0},"end":{"line":0,"character":7}},"newText":"PACKAGE"}]}}}`, `{"applied":true}`, ""},
		{"workspace/applyEdit", `{"edit":{"documentChanges":[{"textDocument":{"uri":"$DIR/main.go","version":1},"edits":[]}]}}`,
			`{"applied":false,"failureReason":"main.go isn't as gopls last saw it, so nothing was changed"}`, ""},
		{"workspace/applyEdit", `{"edit":{"documentChanges":[{"kind":"create"}]}}`, `{"applied":false,"failureReason":"this would create files, which isn't supported"}`, ""},
		{"workspace/applyEdit", `{"edit":{"documentChanges":1}}`,
			`{"applied":false,"failureReason":"json: cannot unmarshal number`, ""},
	}
	for _, tt := range questions {
		done := make(chan string)
		go func() {
			var answer json.RawMessage
			err := s.Call(t.Context(), tt.method, json.RawMessage(strings.ReplaceAll(tt.params, "$DIR", here(t))), &answer)
			if err != nil {
				answer = json.RawMessage(err.Error())
			}
			done <- string(answer)
		}()
		var got string
		until(t, e, tt.method, func() bool {
			select {
			case got = <-done:
				return true
			default:
				return false
			}
		})
		if !strings.HasPrefix(got, tt.answer+tt.err) {
			t.Errorf("%s: answered %s, want %s", tt.method, got, tt.answer+tt.err)
		}
	}
	if got := e.View().Line(0); got != "PACKAGE main" {
		t.Errorf("the line became %q", got)
	}
}

// An answer that comes too late, or not at all, must do no harm.
func TestAsk(t *testing.T) {
	const there = `{"uri":"$DIR/main.go","range":{"start":{"line":1,"character":0},"end":{"line":1,"character":1}}}`
	tests := []struct {
		name string
		a    answers
		keys string // typed before the answer comes
		want string
		text string
	}{
		{"found", answers{"textDocument/definition": there}, "gd", "", "one\n|two\n"},
		{"refused", answers{"textDocument/definition": "!no such\nthing"}, "gd", "gopls: no such thing", "|one\ntwo\n"},
		{"not offered", answers{"initialize": `{"capabilities":{}}`}, "gd", "gopls doesn't offer that", "|one\ntwo\n"},
		{"changed", answers{"textDocument/definition": there}, "gdx", "The text changed before gopls answered", "|ne\ntwo\n"},
		{"moved", answers{"textDocument/definition": there}, "gdl", "", "o|ne\ntwo\n"},
		{"typing", answers{"textDocument/definition": there}, "gdi", "", "|one\ntwo\n"},
		{"in the middle of a command", answers{"textDocument/definition": there}, "gd2", "", "|one\ntwo\n"},
		{"in a prompt", answers{"textDocument/definition": there}, "gd:", "", "|one\ntwo\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, _ := coding(t, "one\ntwo\n", tt.a)
			typeKeys(e, tt.keys)
			settle(e)
			if msg, _ := e.Message(); msg != tt.want {
				t.Errorf("got message %q, want %q", msg, tt.want)
			}
			if got := marked(e); got+"\n" != tt.text {
				t.Errorf("got %q, want %q", got, tt.text)
			}
		})
	}
}

func TestLanguageID(t *testing.T) {
	tests := []struct{ path, language, want string }{
		{"a.go", "go", "go"}, {"go.mod", "go", "go.mod"}, {"x/go.work", "go", "go.work"},
		{"a.sh", "shell", "shellscript"}, {"Makefile", "make", "makefile"},
		{"a.c", "c", "c"}, {"a.h", "c", "c"}, {"a.CC", "c", "cpp"}, {"a.m", "c", "objective-c"},
		{"a.js", "javascript", "javascript"}, {"a.ts", "javascript", "typescript"},
		{"a.tsx", "javascript", "typescriptreact"}, {"a.jsx", "javascript", "javascriptreact"},
	}
	for _, tt := range tests {
		f := open(t, "").View().File
		f.Path, f.language = tt.path, syntax.Named(tt.language)
		if got := f.languageID(); got != tt.want {
			t.Errorf("%s: got %s, want %s", tt.path, got, tt.want)
		}
	}
}
