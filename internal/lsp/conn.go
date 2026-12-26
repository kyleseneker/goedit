// Package lsp talks to language servers, the programs that understand code on
// an editor's behalf. See https://microsoft.github.io/language-server-protocol.
package lsp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"
)

// ErrClosed means that the server has gone away.
var ErrClosed = errors.New("the language server has stopped")

// Error is a server's answer to a request it couldn't carry out.
type Error struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// UnknownMethod is the code of an Error about a request that isn't supported.
const UnknownMethod = -32601

func (e *Error) Error() string { return e.Message }

type message struct {
	Version string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *Error          `json:"error,omitempty"`
}

// Handler receives what a server sends of its own accord. For a request, it
// returns the answer, which may be an *Error. It runs on the goroutine that reads from the server, so
// nothing else arrives until it returns.
type Handler func(method string, params json.RawMessage) (result any)

// Conn is a connection to a language server. Its methods may be called from
// any goroutine, and none but Call wait for the server.
type Conn struct {
	stream io.ReadWriteCloser
	handle Handler
	done   chan struct{} // closed when the connection is
	lags   bool          // the server has to be asked twice, see Program

	mu      sync.Mutex
	wake    *sync.Cond // when there is something to write, or no more will come
	queue   [][]byte
	closed  bool
	cause   error // why it closed, if it wasn't meant to
	lastID  int
	waiting map[string]chan message
	changes int // to files, that the server was told about
	settled int // how many of them it has certainly dealt with
}

// NewConn starts exchanging messages over a stream.
func NewConn(stream io.ReadWriteCloser, handle Handler) *Conn { return newConn(stream, handle, false) }

func newConn(stream io.ReadWriteCloser, handle Handler, lags bool) *Conn {
	c := &Conn{stream: stream, handle: handle, done: make(chan struct{}), lags: lags, waiting: map[string]chan message{}}
	c.wake = sync.NewCond(&c.mu)
	go c.write()
	go c.read()
	return c
}

// Done is closed once the connection is, whichever side ended it.
func (c *Conn) Done() <-chan struct{} { return c.done }

// Close ends the connection after sending what is waiting to go.
func (c *Conn) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.closed {
		c.closed = true
		close(c.done)
		c.wake.Signal()
	}
}

// Err returns why the connection ended, once it has.
func (c *Conn) Err() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cause == nil {
		return ErrClosed
	}
	return c.cause
}

// Notify sends a message that has no answer.
func (c *Conn) Notify(method string, params any) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.send(message{Method: method, Params: encode(params)})
}

// Call sends a request, waits for the answer and stores it in result, which
// may be nil. If ctx ends first, the server is told not to bother.
func (c *Conn) Call(ctx context.Context, method string, params, result any) error {
	m, err := c.ask(ctx, method, encode(params))
	switch {
	case err != nil:
		return err
	case m.Error != nil:
		return m.Error
	case result == nil || len(m.Result) == 0:
		return nil
	}
	return json.Unmarshal(m.Result, result)
}

// settle is a question that no server knows. They all have to answer it, if
// only to say so.
const settle = "goedit/settle"

func (c *Conn) ask(ctx context.Context, method string, params json.RawMessage) (message, error) {
	c.mu.Lock()
	for c.lags && c.settled < c.changes && method != settle {
		n := c.changes
		c.mu.Unlock()
		if _, err := c.ask(ctx, settle, nil); err != nil {
			return message{}, err
		}
		c.mu.Lock()
		c.settled = max(c.settled, n) // there may be more by now
	}
	c.lastID++
	id := strconv.Itoa(c.lastID)
	answer := make(chan message, 1)
	c.waiting[id] = answer
	c.send(message{ID: json.RawMessage(id), Method: method, Params: params})
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		delete(c.waiting, id)
		c.mu.Unlock()
	}()

	select {
	case m := <-answer:
		return m, nil
	case <-c.done:
		return message{}, ErrClosed
	case <-ctx.Done():
		c.Notify("$/cancelRequest", map[string]json.RawMessage{"id": json.RawMessage(id)})
		return message{}, ctx.Err()
	}
}

// encode turns a value of our own into JSON, which can't fail.
func encode(v any) json.RawMessage {
	data, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return data
}

// send puts a message in the queue. The caller holds the lock.
func (c *Conn) send(m message) {
	if c.closed {
		return
	}
	if m.Method == "textDocument/didChange" {
		c.changes++
	}
	m.Version = "2.0"
	c.queue = append(c.queue, encode(m))
	c.wake.Signal()
}

// write sends queued messages. It has a goroutine to itself because a server
// that is busy may not read for a while.
func (c *Conn) write() {
	defer func() { _ = c.stream.Close() }() // also ends read
	for {
		c.mu.Lock()
		for len(c.queue) == 0 && !c.closed {
			c.wake.Wait()
		}
		queue := c.queue
		c.queue = nil
		c.mu.Unlock()
		if len(queue) == 0 {
			return
		}
		for _, data := range queue {
			if _, err := fmt.Fprintf(c.stream, "Content-Length: %d\r\n\r\n%s", len(data), data); err != nil {
				return // read will find out why
			}
		}
	}
}

func (c *Conn) read() {
	defer c.Close()
	r := bufio.NewReader(c.stream)
	for {
		data, err := readFrame(r)
		if err != nil {
			if err != io.EOF && err != io.ErrUnexpectedEOF {
				c.mu.Lock()
				c.cause = err
				c.mu.Unlock()
			}
			return
		}
		var m message
		if json.Unmarshal(data, &m) != nil {
			return
		}
		switch {
		case m.Method == "":
			id := strings.Trim(string(m.ID), `"`)
			c.mu.Lock()
			answer := c.waiting[id]
			delete(c.waiting, id) // or a second answer would have nowhere to go
			c.mu.Unlock()
			if answer != nil {
				answer <- m
			}
		case len(m.ID) > 0:
			answer := message{ID: m.ID}
			switch result := c.handle(m.Method, m.Params).(type) {
			case *Error:
				answer.Error = result
			default:
				answer.Result = encode(result)
			}
			c.mu.Lock()
			c.send(answer)
			c.mu.Unlock()
		default:
			c.handle(m.Method, m.Params)
		}
	}
}

// maxFrame is far beyond any sensible message.
const maxFrame = 256 << 20

// readFrame reads a message. If there is only something else, such as a
// complaint about how the program was started, that is the error.
func readFrame(r *bufio.Reader) ([]byte, error) {
	size, other := -1, ""
	for {
		line, err := r.ReadString('\n')
		line = strings.TrimSpace(line)
		name, value, _ := strings.Cut(line, ":")
		if other == "" && !strings.HasPrefix(strings.ToLower(name), "content-") { // the only headers there are
			other = line
		}
		if err == io.EOF && other != "" {
			return nil, errors.New(other)
		}
		if err != nil {
			return nil, err
		}
		if line == "" {
			break
		}
		if strings.EqualFold(name, "Content-Length") {
			if size, err = strconv.Atoi(strings.TrimSpace(value)); err != nil {
				return nil, err
			}
		}
	}
	if size < 0 && other != "" {
		return nil, errors.New(other)
	}
	if size < 0 || size > maxFrame {
		return nil, fmt.Errorf("message of %d bytes", size)
	}
	data := make([]byte, size)
	_, err := io.ReadFull(r, data)
	return data, err
}
