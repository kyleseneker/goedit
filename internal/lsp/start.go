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
	"slices"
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
	Calls       []string // characters that begin a call or its next argument

	can map[string]json.RawMessage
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
	Command  []string
	Install  string // a command that does that, or a page that says how
	Runs     string // what it runs that comes with a project, if it does
	Snippets bool   // it only has suggestions for those who can take snippets
	Options  any    // what it needs to hear at the start
	// Settings is the answer when it asks what the user has set, whatever it
	// asks about. Most take null to mean nothing, but some fall over.
	Settings any
	// Lags is for a server that answers from before a change to a file if it is
	// asked right after. It gets a question of no importance in between.
	Lags bool
}

// Name returns what to call the program.
func (p Program) Name() string { return filepath.Base(p.Command[0]) }

// Find returns an error if there is no such program to run.
func Find(command []string) error {
	_, err := exec.LookPath(command[0])
	return err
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
	complaint      complaint
	wait           sync.Once
}

func (p *process) Read(b []byte) (int, error) {
	n, err := p.out.Read(b)
	if err != nil {
		p.wait.Do(func() { _ = p.cmd.Wait() })
		if s := p.complaint.String(); s != "" {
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

// complaint keeps the beginning and the end of what is written to it. Which of
// them says what went wrong depends on the language a program is written in.
type complaint struct {
	mu         sync.Mutex
	start, end []byte
	cut        bool // there was more in between
}

func (c *complaint) Write(b []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	const most = 2000
	n := min(len(b), most-len(c.start))
	c.start, c.end = append(c.start, b[:n]...), append(c.end, b[n:]...)
	if n := len(c.end) - most; n > 0 {
		c.end, c.cut = c.end[n:], true
	}
	return len(b), nil
}

// String returns the first few lines and the last few.
func (c *complaint) String() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	between := ""
	if c.cut {
		between = "\n…\n"
	}
	lines := strings.Split(strings.TrimSpace(string(c.start)+between+string(c.end)), "\n")
	if n := len(lines); n > 8 {
		lines = slices.Concat(lines[:4], []string{"…"}, lines[n-3:])
	}
	return strings.Join(lines, "\n")
}

// Connect introduces the editor to the server at the other end of a stream.
// What the server says of its own accord goes to handle, but for questions
// about settings.
func Connect(ctx context.Context, stream io.ReadWriteCloser, root string, p Program, handle Handler) (*Server, error) {
	s := &Server{Conn: newConn(stream, p.configure(handle), p.Lags), Encoding: UTF16}
	var hello struct {
		Capabilities map[string]json.RawMessage `json:"capabilities"`
	}
	err := s.Call(ctx, "initialize", map[string]any{
		"processId":             os.Getpid(),
		"clientInfo":            map[string]string{"name": "goedit"},
		"rootUri":               URI(root),
		"workspaceFolders":      []map[string]string{{"uri": URI(root), "name": filepath.Base(root)}},
		"capabilities":          capabilities(p.Snippets),
		"initializationOptions": p.Options,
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
	var calls struct{ TriggerCharacters []string }
	if json.Unmarshal(can["signatureHelpProvider"], &calls) == nil {
		s.Calls = calls.TriggerCharacters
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

// capabilities tells a server what goedit makes use of. Snippets are kept to
// those that insist: others send plain text, which is less to type over.
func capabilities(snippets bool) map[string]any {
	return map[string]any{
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
			"signatureHelp": map[string]any{"signatureInformation": map[string]any{
				"parameterInformation": map[string]any{"labelOffsetSupport": true}, "activeParameterSupport": true,
			}},
			"documentSymbol": map[string]any{"hierarchicalDocumentSymbolSupport": true},
			"completion": map[string]any{"completionItem": map[string]any{
				"snippetSupport": snippets, "resolveSupport": map[string]any{"properties": []string{"additionalTextEdits"}},
			}},
			"codeAction": map[string]any{
				"codeActionLiteralSupport": map[string]any{"codeActionKind": map[string]any{"valueSet": []string{""}}},
				"dataSupport":              true, "disabledSupport": true,
				"resolveSupport": map[string]any{"properties": []string{"edit"}},
			},
		},
	}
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
