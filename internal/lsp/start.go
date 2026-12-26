package lsp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Server is a language server that has said what it can do.
type Server struct {
	*Conn
	Encoding    Encoding
	Incremental bool     // it accepts changes to part of a file
	Related     bool     // a change to one file can put another right or wrong
	Triggers    []string // characters after which it has suggestions

	can     map[string]json.RawMessage
	failure *failure
}

// Err returns why the connection ended, if it wasn't meant to.
func (s *Server) Err() error {
	s.failure.mu.Lock()
	defer s.failure.mu.Unlock()
	if s.failure.err == nil {
		return ErrClosed
	}
	return s.failure.err
}

// Can reports whether the server has a capability, such as "hoverProvider".
func (s *Server) Can(capability string) bool {
	v := string(s.can[capability])
	return v != "" && v != "false" && v != "null"
}

// CanResolve reports whether the server gives out answers of some kind in
// part, with the rest to be asked for.
func (s *Server) CanResolve(capability string) bool {
	var options struct{ ResolveProvider bool }
	return json.Unmarshal(s.can[capability], &options) == nil && options.ResolveProvider
}

// Program is a language server that can be started.
type Program struct {
	Command []string
	// Settings is the answer when it asks what the user has set, whatever it
	// asks about. Most take null to mean nothing, but some fall over.
	Settings any
}

// Stream runs a program, and returns a stream to its input and from its output.
// Closing the stream ends the program. If the program fails, reading returns
// what it had to say about that.
func Stream(command []string, dir string) (io.ReadWriteCloser, error) {
	cmd := exec.Command(command[0], command[1:]...)
	cmd.Dir = dir
	p := &process{cmd: cmd}
	cmd.Stderr = &p.complaint
	// These fail only if the pipes were already set up.
	p.WriteCloser, _ = cmd.StdinPipe()
	p.out, _ = cmd.StdoutPipe()
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return p, nil
}

type process struct {
	io.WriteCloser // the program's input
	out            io.Reader
	cmd            *exec.Cmd
	complaint      tail
	wait           sync.Once
}

func (p *process) Read(b []byte) (int, error) {
	n, err := p.out.Read(b)
	if err != nil {
		p.wait.Do(func() { _ = p.cmd.Wait() })
		if s := p.complaint.last(); s != "" {
			err = errors.New(s)
		}
	}
	return n, err
}

// Close lets the program finish by itself, but not for long.
func (p *process) Close() error {
	time.AfterFunc(time.Second, func() { _ = p.cmd.Process.Kill() })
	return p.WriteCloser.Close()
}

// tail keeps the end of what is written to it.
type tail struct {
	mu   sync.Mutex
	data []byte
}

func (t *tail) Write(b []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.data = append(t.data, b...)
	t.data = t.data[max(0, len(t.data)-2000):]
	return len(b), nil
}

// last returns the last line that says something.
func (t *tail) last() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	lines := strings.Split(strings.TrimSpace(string(t.data)), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}

// Connect introduces the editor to the server at the other end of a stream.
// What the server says of its own accord goes to handle, but for questions
// about settings.
func Connect(ctx context.Context, stream io.ReadWriteCloser, root string, p Program, handle Handler) (*Server, error) {
	seen := &failure{ReadWriteCloser: stream}
	s := &Server{Conn: NewConn(seen, p.configure(handle)), Encoding: UTF16, failure: seen}
	var hello struct {
		Capabilities map[string]json.RawMessage `json:"capabilities"`
	}
	err := s.Call(ctx, "initialize", map[string]any{
		"processId":        os.Getpid(),
		"clientInfo":       map[string]string{"name": "goedit"},
		"rootUri":          URI(root),
		"workspaceFolders": []map[string]string{{"uri": URI(root), "name": filepath.Base(root)}},
		"capabilities":     clientCapabilities,
	}, &hello)
	if err != nil {
		s.Close()
		if errors.Is(err, ErrClosed) {
			err = s.Err()
		}
		return nil, err
	}
	s.can = hello.Capabilities
	s.read(hello.Capabilities)
	s.Notify("initialized", struct{}{})
	return s, nil
}

// configure adds the answers about settings to a handler.
func (p Program) configure(handle Handler) Handler {
	return func(method string, params json.RawMessage) any {
		if method != "workspace/configuration" {
			return handle(method, params)
		}
		var asked struct{ Items []json.RawMessage }
		_ = json.Unmarshal(params, &asked)
		all := make([]any, len(asked.Items))
		for i := range all {
			all[i] = p.Settings
		}
		return all
	}
}

// failure remembers why a stream could no longer be read.
type failure struct {
	io.ReadWriteCloser
	mu  sync.Mutex
	err error
}

func (f *failure) Read(b []byte) (int, error) {
	n, err := f.ReadWriteCloser.Read(b)
	if err != nil && !errors.Is(err, io.EOF) {
		f.mu.Lock()
		f.err = err
		f.mu.Unlock()
	}
	return n, err
}

// read picks out the capabilities that come up often.
func (s *Server) read(can map[string]json.RawMessage) {
	if json.Unmarshal(can["positionEncoding"], &s.Encoding) != nil {
		s.Encoding = UTF16
	}
	var kind int
	var sync struct{ Change int }
	if json.Unmarshal(can["textDocumentSync"], &kind) != nil && json.Unmarshal(can["textDocumentSync"], &sync) == nil {
		kind = sync.Change
	}
	s.Incremental = kind == 2
	var problems struct{ InterFileDependencies bool }
	s.Related = json.Unmarshal(can["diagnosticProvider"], &problems) == nil && problems.InterFileDependencies
	var completion struct{ TriggerCharacters []string }
	if json.Unmarshal(can["completionProvider"], &completion) == nil {
		s.Triggers = completion.TriggerCharacters
	}
}

// Stop asks the server to finish.
func (s *Server) Stop() {
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // there is nothing to wait for
	_ = s.Call(ctx, "shutdown", nil, nil)
	s.Notify("exit", nil)
	s.Close()
}

// clientCapabilities tells servers what goedit makes use of.
var clientCapabilities = map[string]any{
	"general": map[string]any{"positionEncodings": []Encoding{UTF8, UTF16}},
	"workspace": map[string]any{
		"applyEdit": true, "configuration": true, "workspaceFolders": true,
		"workspaceEdit": map[string]any{"documentChanges": true},
		"diagnostics":   map[string]any{"refreshSupport": true},
	},
	"window": map[string]any{"workDoneProgress": true},
	"textDocument": map[string]any{
		"synchronization":    map[string]any{"didSave": true},
		"publishDiagnostics": map[string]any{"codeDescriptionSupport": false},
		"diagnostic":         map[string]any{"relatedDocumentSupport": false},
		"hover":              map[string]any{"contentFormat": []string{"markdown", "plaintext"}},
		"definition":         map[string]any{"linkSupport": true},
		"documentSymbol":     map[string]any{"hierarchicalDocumentSymbolSupport": true},
		"completion": map[string]any{"completionItem": map[string]any{
			"snippetSupport": false, "resolveSupport": map[string]any{"properties": []string{"additionalTextEdits"}},
		}},
		"codeAction": map[string]any{
			"codeActionLiteralSupport": map[string]any{"codeActionKind": map[string]any{"valueSet": []string{""}}},
			"dataSupport":              true, "disabledSupport": true,
			"resolveSupport": map[string]any{"properties": []string{"edit"}},
		},
	},
}

// URI returns the address of a file or directory.
func URI(path string) string {
	path = filepath.ToSlash(path)
	if !strings.HasPrefix(path, "/") {
		path = "/" + path // a Windows drive
	}
	return (&url.URL{Scheme: "file", Path: path}).String()
}

// Path returns the file that an address refers to.
func Path(uri string) (string, error) {
	u, err := url.Parse(uri)
	if err != nil {
		return "", err
	}
	if u.Scheme != "file" {
		return "", fmt.Errorf("%s isn't a file", uri)
	}
	path := u.Path
	if len(path) > 2 && path[0] == '/' && path[2] == ':' {
		path = path[1:]
	}
	return filepath.FromSlash(path), nil
}
