package lsp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// When started by the tests below, this program is a language server.
func TestMain(m *testing.M) {
	switch os.Getenv("GOEDIT_TEST_SERVER") {
	case "":
		os.Exit(m.Run())
	case "good":
		r := bufio.NewReader(os.Stdin)
		for {
			data, err := readFrame(r)
			if err != nil {
				os.Exit(0)
			}
			var got message
			if json.Unmarshal(data, &got) == nil && len(got.ID) > 0 {
				dir, _ := os.Getwd()
				s := fmt.Sprintf(`{"id":%s,"result":{"capabilities":{"dir":%q}}}`, got.ID, dir)
				fmt.Printf("Content-Length: %d\r\n\r\n%s", len(s), s)
			}
		}
	case "broken":
		fmt.Fprint(os.Stderr, "no such toolchain\n\n")
		os.Exit(1)
	case "crashed":
		fmt.Fprint(os.Stderr, "panic: oh no\n\n  at main\n")
		os.Exit(1)
	case "too old": // to know that it should be a server
		fmt.Print("error: unknown option '--lsp'\n\nsee --help")
		os.Exit(1)
	case "brief":
		fmt.Print("unknown option")
		os.Exit(1)
	case "deaf":
		time.Sleep(time.Minute)
	}
}

func TestStream(t *testing.T) {
	tests := []struct{ kind, err string }{
		{"good", ""}, {"broken", "no such toolchain"}, {"crashed", "panic: oh no\n\n  at main"},
		{"too old", "error: unknown option '--lsp'"}, {"brief", "unknown option"}, {"deaf", "context deadline exceeded"},
	}
	for _, tt := range tests {
		t.Run(tt.kind, func(t *testing.T) {
			t.Setenv("GOEDIT_TEST_SERVER", tt.kind)
			dir := t.TempDir()
			stream, err := Stream([]string{os.Args[0]}, dir)
			if err != nil {
				t.Fatal(err)
			}
			// Windows can't remove the directory while something runs in there.
			t.Cleanup(func() {
				_, _ = io.ReadAll(stream) // ends when the program does
				if stream.(*process).cmd.ProcessState == nil {
					t.Error("it is still running")
				}
			})
			wait := 10 * time.Second
			if tt.kind == "deaf" {
				wait = 50 * time.Millisecond
			}
			ctx, cancel := context.WithTimeout(t.Context(), wait)
			defer cancel()
			s, err := Connect(ctx, stream, dir, Program{}, nil)
			if tt.err != "" {
				if err == nil || err.Error() != tt.err {
					t.Errorf("got error %v, want %s", err, tt.err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if where := string(s.can["dir"]); !strings.Contains(where, filepath.Base(dir)) {
				t.Errorf("it runs in %s, want %s", where, dir)
			}
			s.Stop()
			<-s.Done()
		})
	}
	if _, err := Stream([]string{"no-such-program"}, "."); err == nil {
		t.Error("a program that doesn't exist was started")
	}
}

func TestProcessThatWontStop(t *testing.T) {
	t.Setenv("GOEDIT_TEST_SERVER", "deaf")
	stream, err := Stream([]string{os.Args[0]}, ".")
	if err != nil {
		t.Fatal(err)
	}
	if err := stream.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadAll(stream); err != nil { // ends when the program does
		t.Error(err)
	}
}

func TestCapabilities(t *testing.T) {
	tests := []struct {
		name, capabilities string
		want               string
	}{
		{"none", `{}`, "utf-16 false [] [] hover false resolve false related false"},
		{"short forms", `{"textDocumentSync":2,"hoverProvider":true}`, "utf-16 true [] [] hover true resolve false related false"},
		{"long forms", `{"positionEncoding":"utf-8","textDocumentSync":{"change":2},"hoverProvider":{},"completionProvider":{"triggerCharacters":["."],"resolveProvider":true},"diagnosticProvider":{"interFileDependencies":true},"signatureHelpProvider":{"triggerCharacters":["("]}}`,
			"utf-8 true [.] [(] hover true resolve true related true"},
		{"refusals", `{"textDocumentSync":1,"hoverProvider":false,"completionProvider":null,"diagnosticProvider":true}`,
			"utf-16 false [] [] hover false resolve false related false"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			here, there := net.Pipe()
			go func() {
				p := &peer{t, there, bufio.NewReader(there)}
				p.read()
				p.write(`{"id":1,"result":{"capabilities":` + tt.capabilities + `}}`)
				_, _ = io.Copy(io.Discard, there)
			}()
			s, err := Connect(t.Context(), here, "/x", Program{}, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Stop()
			got := fmt.Sprintf("%s %v %v %v hover %v resolve %v related %v", s.Encoding, s.Incremental, s.Triggers, s.Calls,
				s.Can("hoverProvider"), s.CanResolve("completionProvider"), s.Related)
			if got != tt.want {
				t.Errorf("got %s, want %s", got, tt.want)
			}
		})
	}
}

func TestIntroduction(t *testing.T) {
	tests := []struct {
		name    string
		program Program
		want    []string
	}{
		{"usual", Program{}, []string{`"rootUri":"file:///x"`, `"snippetSupport":false`, `"initializationOptions":null`}},
		{"particular", Program{Snippets: true, Options: map[string]int{"a": 1}}, []string{`"snippetSupport":true`, `"initializationOptions":{"a":1}`}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			here, there := net.Pipe()
			said := make(chan string, 1)
			go func() {
				p := &peer{t, there, bufio.NewReader(there)}
				said <- p.read()
				_ = there.Close()
			}()
			_, _ = Connect(t.Context(), here, "/x", tt.program, nil)
			got := <-said
			for _, want := range tt.want {
				if !strings.Contains(got, want) {
					t.Errorf("it said %s, without %s", got, want)
				}
			}
		})
	}
}

func TestComplaint(t *testing.T) {
	lines := func(from, to int) string {
		var all []string
		for i := from; i <= to; i++ {
			all = append(all, fmt.Sprintf("line %d", i))
		}
		return strings.Join(all, "\n")
	}
	tests := []struct {
		name    string
		written []string
		want    string
	}{
		{"nothing", nil, ""},
		{"blank", []string{"\n", " \n"}, ""},
		{"a line", []string{"no ", "way\n"}, "no way"},
		{"eight lines", []string{lines(1, 8), "\n"}, lines(1, 8)},
		{"nine lines", []string{lines(1, 9)}, lines(1, 4) + "\n…\n" + lines(7, 9)},
		{"a great many", []string{lines(1, 5000), "\n", lines(5001, 9999)}, lines(1, 4) + "\n…\n" + lines(9997, 9999)},
		{"one long line", []string{strings.Repeat("a", 5000), strings.Repeat("b", 5000)}, strings.Repeat("a", 2000) + "\n…\n" + strings.Repeat("b", 2000)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var c complaint
			for _, s := range tt.written {
				if n, err := c.Write([]byte(s)); n != len(s) || err != nil {
					t.Fatal(n, err)
				}
			}
			if got := c.String(); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

// Settings are answered without bothering the editor.
func TestSettings(t *testing.T) {
	tests := []struct {
		name     string
		settings any
		asked    string // method and parameters
		want     string // the answer
	}{
		{"none", nil, `"method":"workspace/configuration","params":{"items":[{},{}]}`, `[null,null]`},
		{"empty", struct{}{}, `"method":"workspace/configuration","params":{"items":[{"section":"css"}]}`, `[{}]`},
		{"nonsense", nil, `"method":"workspace/configuration","params":3`, `[]`},
		{"something else", nil, `"method":"other"`, `"the editor's"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			here, there := net.Pipe()
			p := &peer{t, there, bufio.NewReader(there)}
			go func() {
				p.read()
				p.write(`{"id":1,"result":{"capabilities":{}}}`)
			}()
			s, err := Connect(t.Context(), here, "/x", Program{Settings: tt.settings}, func(string, json.RawMessage) any { return "the editor's" })
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			p.read() // "initialized"
			p.write(`{"id":7,` + tt.asked + `}`)
			if got := p.read(); !strings.Contains(got, `"result":`+tt.want) {
				t.Errorf("answered %s, want %s", got, tt.want)
			}
		})
	}
}

func TestErr(t *testing.T) {
	here, there := net.Pipe()
	go func() {
		p := &peer{t, there, bufio.NewReader(there)}
		p.read()
		_ = there.Close()
	}()
	if _, err := Connect(t.Context(), here, "/x", Program{}, nil); err != ErrClosed {
		t.Errorf("got %v", err)
	}
}

func TestFind(t *testing.T) {
	tests := []struct {
		name string
		want error
	}{
		{os.Args[0], nil},
		{"goedit-no-such-program", exec.ErrNotFound},
	}
	for _, tt := range tests {
		if err := Find([]string{tt.name, "--stdio"}); !errors.Is(err, tt.want) {
			t.Errorf("%s: got %v, want %v", tt.name, err, tt.want)
		}
	}
}

func TestProgramName(t *testing.T) {
	for _, command := range []string{"pylsp", "/opt/bin/pylsp"} {
		if got := (Program{Command: []string{command, "-v"}}).Name(); got != "pylsp" {
			t.Errorf("%s is called %q", command, got)
		}
	}
}

func TestURI(t *testing.T) {
	tests := []struct{ path, uri string }{
		{"/a/b.go", "file:///a/b.go"},
		{"/a b/é#?.go", "file:///a%20b/%C3%A9%23%3F.go"},
		{"C:/a", "file:///C:/a"},
	}
	for _, tt := range tests {
		if got := URI(tt.path); got != tt.uri {
			t.Errorf("URI(%q) = %s, want %s", tt.path, got, tt.uri)
		}
		if got, err := Path(tt.uri); got != filepath.FromSlash(tt.path) || err != nil {
			t.Errorf("Path(%s) = %q, %v; want %q", tt.uri, got, err, filepath.FromSlash(tt.path))
		}
	}
	for _, uri := range []string{"untitled:x", "file://%zz", ":"} {
		if got, err := Path(uri); err == nil {
			t.Errorf("Path(%s) = %q", uri, got)
		}
	}
}
