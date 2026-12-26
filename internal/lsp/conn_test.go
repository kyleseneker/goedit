package lsp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"slices"
	"strings"
	"testing"
)

// peer is the other end of a connection, driven by a test.
type peer struct {
	t *testing.T
	net.Conn
	r *bufio.Reader
}

func connect(t *testing.T, handle Handler) (*Conn, *peer) {
	t.Helper()
	here, there := net.Pipe()
	c := NewConn(here, handle)
	t.Cleanup(c.Close)
	return c, &peer{t, there, bufio.NewReader(there)}
}

func (p *peer) read() string {
	data, err := readFrame(p.r)
	if err != nil {
		return err.Error()
	}
	return string(data)
}

func (p *peer) write(s string) {
	_, _ = fmt.Fprintf(p, "Content-Length: %d\r\nContent-Type: x\r\n\r\n%s", len(s), s)
}

func TestCall(t *testing.T) {
	const asked = `{"jsonrpc":"2.0","id":1,"method":"add","params":[1,2]}`
	tests := []struct{ name, answer, want, err string }{
		{"result", `{"id":1,"result":"three"}`, "three", ""},
		{"id as text", `{"id":"1","result":"three"}`, "three", ""},
		{"nothing", `{"id":1}`, "", ""},
		{"null", `{"id":1,"result":null}`, "", ""},
		{"error", `{"id":1,"error":{"code":-3,"message":"can't add"}}`, "", "can't add"},
		{"wrong type", `{"id":1,"result":3}`, "", "json: cannot unmarshal number into Go value of type string"},
		{"somebody else's answer first", `{"id":7,"result":"seven"}` + "|" + `{"id":1,"result":"three"}`, "three", ""},
		{"broken", `{`, "", ErrClosed.Error()},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, p := connect(t, nil)
			go func() {
				if got := p.read(); got != asked {
					t.Errorf("the server was sent %s", got)
				}
				for s := range strings.SplitSeq(tt.answer, "|") {
					p.write(s)
				}
			}()
			var got, msg string
			if err := c.Call(t.Context(), "add", []int{1, 2}, &got); err != nil {
				msg = err.Error()
			}
			if got != tt.want || msg != tt.err {
				t.Errorf("got %q, error %q", got, msg)
			}
		})
	}
}

// Whatever a server sends, it can still answer the next question.
func TestAnsweredTwice(t *testing.T) {
	c, p := connect(t, nil)
	go func() {
		p.read()
		for range 5 {
			p.write(`{"id":1,"result":"first"}`)
		}
		p.read()
		p.write(`{"id":2,"result":"second"}`)
	}()
	for _, want := range []string{"first", "second"} {
		var got string
		if err := c.Call(t.Context(), "x", nil, &got); err != nil || got != want {
			t.Errorf("got %q (%v), want %q", got, err, want)
		}
	}
}

// A server that lags has to show that it has dealt with every change to a file
// before it hears a question.
func TestLags(t *testing.T) {
	const change, other = "textDocument/didChange", "textDocument/didOpen"
	tests := []struct {
		name      string
		lags      bool
		before    []string // each is sent, or asked if it is "ask"
		meanwhile string   // sent before the first answer
		want      []string
	}{
		{"a change", true, []string{change, "ask"}, "", []string{change, settle, "ask"}},
		{"two changes", true, []string{change, change, "ask"}, "", []string{change, change, settle, "ask"}},
		{"two questions", true, []string{change, "ask", "ask"}, "", []string{change, settle, "ask", "ask"}},
		{"another change after a question", true, []string{change, "ask", change, "ask"}, "", []string{change, settle, "ask", change, settle, "ask"}},
		{"another change meanwhile", true, []string{change, "ask"}, change, []string{change, settle, change, settle, "ask"}},
		{"something else meanwhile", true, []string{change, "ask"}, other, []string{change, settle, other, "ask"}},
		{"no change", true, []string{other, "ask"}, "", []string{other, "ask"}},
		{"a server that keeps up", false, []string{change, "ask"}, "", []string{change, "ask"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			here, there := net.Pipe()
			c := newConn(here, nil, tt.lags)
			t.Cleanup(c.Close)
			p := &peer{t, there, bufio.NewReader(there)}
			heard := make(chan []string)
			go func() {
				var all []string
				for range tt.want {
					var m message
					_ = json.Unmarshal([]byte(p.read()), &m)
					all = append(all, m.Method)
					if len(m.ID) == 0 {
						continue
					}
					if tt.meanwhile != "" {
						c.Notify(tt.meanwhile, nil)
						tt.meanwhile = ""
					}
					p.write(fmt.Sprintf(`{"id":%s,"error":{"message":"what's %s?"}}`, m.ID, m.Method))
				}
				heard <- all
			}()
			for _, method := range tt.before {
				if method != "ask" {
					c.Notify(method, nil)
				} else if err := c.Call(t.Context(), method, nil, nil); err == nil || err.Error() != "what's ask?" {
					t.Errorf("the answer is %v", err)
				}
			}
			if got := <-heard; !slices.Equal(got, tt.want) {
				t.Errorf("the server heard %q, want %q", got, tt.want)
			}
		})
	}
}

func TestLagsForever(t *testing.T) {
	here, there := net.Pipe()
	c := newConn(here, nil, true)
	p := &peer{t, there, bufio.NewReader(there)}
	go func() { p.read(); p.read(); c.Close() }()
	c.Notify("textDocument/didChange", nil)
	if err := c.Call(t.Context(), "ask", nil, nil); !errors.Is(err, ErrClosed) {
		t.Errorf("got %v", err)
	}
}

func TestCallWithoutAResult(t *testing.T) {
	c, p := connect(t, nil)
	go func() { p.read(); p.write(`{"id":1,"result":{}}`) }()
	if err := c.Call(t.Context(), "x", nil, nil); err != nil {
		t.Error(err)
	}
}

func TestCallCancelled(t *testing.T) {
	c, p := connect(t, nil)
	ctx, cancel := context.WithCancel(t.Context())
	sent := make(chan string, 2)
	go func() { sent <- p.read(); cancel(); sent <- p.read() }()
	if err := c.Call(ctx, "slow", nil, nil); !errors.Is(err, context.Canceled) {
		t.Errorf("got %v", err)
	}
	<-sent
	if got := <-sent; got != `{"jsonrpc":"2.0","method":"$/cancelRequest","params":{"id":1}}` {
		t.Errorf("the server was sent %s", got)
	}
}

func TestHandler(t *testing.T) {
	heard := make(chan string, 1)
	_, p := connect(t, func(method string, params json.RawMessage) any {
		heard <- method + string(params)
		if method == "refuse" {
			return &Error{UnknownMethod, "no"}
		}
		return []string{"ok"}
	})
	tests := []struct{ name, send, heard, answer string }{
		{"notification", `{"method":"note","params":1}`, "note1", ""},
		{"request", `{"id":5,"method":"ask","params":{}}`, "ask{}", `{"jsonrpc":"2.0","id":5,"result":["ok"]}`},
		{"request with a text id", `{"id":"a","method":"ask"}`, "ask", `{"jsonrpc":"2.0","id":"a","result":["ok"]}`},
		{"refused", `{"id":6,"method":"refuse"}`, "refuse", `{"jsonrpc":"2.0","id":6,"error":{"code":-32601,"message":"no"}}`},
	}
	for _, tt := range tests {
		p.write(tt.send)
		if got := <-heard; got != tt.heard {
			t.Errorf("%s: heard %s, want %s", tt.name, got, tt.heard)
		}
		if tt.answer == "" {
			continue
		}
		if got := p.read(); got != tt.answer {
			t.Errorf("%s: answered %s, want %s", tt.name, got, tt.answer)
		}
	}
}

func TestClosing(t *testing.T) {
	t.Run("sends what is waiting", func(t *testing.T) {
		c, p := connect(t, nil)
		c.Notify("bye", nil)
		c.Close()
		c.Close() // does no harm
		c.Notify("too late", nil)
		if got := p.read(); got != `{"jsonrpc":"2.0","method":"bye","params":null}` {
			t.Errorf("the server was sent %s", got)
		}
		if got := p.read(); got != io.EOF.Error() {
			t.Errorf("then %s", got)
		}
	})
	t.Run("by the server", func(t *testing.T) {
		c, p := connect(t, nil)
		_ = p.Close()
		c.Notify("anyone there?", nil)
		<-c.Done()
	})
}

func TestReadFrame(t *testing.T) {
	tests := []struct{ name, in, want, err string }{
		{"plain", "Content-Length: 2\r\n\r\nhi", "hi", ""},
		{"any case", "content-length:2\n\nhi", "hi", ""},
		{"cut short", "Content-Length: 9\r\n\r\nhi", "hi", "unexpected EOF"},
		{"no length", "Content-Type: x\r\n\r\nhi", "", "message of -1 bytes"},
		{"noise first", "starting\nContent-Length: 2\r\n\r\nhi", "hi", ""},
		{"a complaint", "usage: x\n", "", "usage: x"},
		{"a longer one", "usage: x\n\nhi", "", "usage: x"},
		{"one without an end", "no such option", "", "no such option"},
		{"bad length", "Content-Length: x\r\n\r\nhi", "", "invalid syntax"},
		{"huge", "Content-Length: 999999999999\r\n\r\n", "", "message of 999999999999 bytes"},
		{"nothing", "", "", "EOF"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data, err := readFrame(bufio.NewReader(strings.NewReader(tt.in)))
			if tt.err == "" && (err != nil || string(data) != tt.want) || tt.err != "" && (err == nil || !strings.Contains(err.Error(), tt.err)) {
				t.Errorf("got %q, %v", data, err)
			}
		})
	}
}

func TestEncodeOnlyTakesWhatItCan(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("a function was turned into JSON")
		}
	}()
	encode(func() {})
}

// deafStream takes nothing, and has nothing to say until it is closed.
type deafStream struct{ closed chan struct{} }

func (s deafStream) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }
func (s deafStream) Read([]byte) (int, error)  { <-s.closed; return 0, io.EOF }
func (s deafStream) Close() error              { close(s.closed); return nil }

func TestWriteFailure(t *testing.T) {
	c := NewConn(deafStream{make(chan struct{})}, nil)
	if err := c.Call(t.Context(), "x", nil, nil); !errors.Is(err, ErrClosed) {
		t.Errorf("got %v", err)
	}
}
