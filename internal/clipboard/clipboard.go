//go:build !windows

// Package clipboard reads and writes the system clipboard. But for Windows, that
// goes through whichever command-line tool there is.
package clipboard

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

type tool struct {
	read, write []string
}

// Clipboard is the system clipboard.
type Clipboard struct {
	tool  tool
	limit time.Duration
}

// patience is how long a tool may take. It gets the text from the program that it
// was copied in, which may hang, or be on another computer. All of goedit waits.
const patience = 5 * time.Second

// New finds a clipboard tool. It returns nil if there is none, as on a server
// reached over SSH.
func New() *Clipboard {
	return find(candidates(runtime.GOOS, os.Getenv), exec.LookPath)
}

func candidates(goos string, env func(string) string) []tool {
	if goos == "darwin" {
		return []tool{{[]string{"pbpaste"}, []string{"pbcopy"}}}
	}
	var tools []tool
	if env("WAYLAND_DISPLAY") != "" {
		tools = append(tools, tool{[]string{"wl-paste", "--no-newline"}, []string{"wl-copy"}})
	}
	if env("DISPLAY") != "" {
		tools = append(tools,
			tool{[]string{"xclip", "-selection", "clipboard", "-out"}, []string{"xclip", "-selection", "clipboard", "-in"}},
			tool{[]string{"xsel", "--clipboard", "--output"}, []string{"xsel", "--clipboard", "--input"}},
		)
	}
	return tools
}

func find(tools []tool, lookPath func(string) (string, error)) *Clipboard {
	for _, t := range tools {
		_, errRead := lookPath(t.read[0])
		_, errWrite := lookPath(t.write[0])
		if errRead == nil && errWrite == nil {
			return &Clipboard{t, patience}
		}
	}
	return nil
}

// Read returns the clipboard's text.
func (c *Clipboard) Read() (s string, err error) {
	err = c.use(c.tool.read, func(cmd *exec.Cmd) error {
		out, err := cmd.Output()
		s = string(out)
		return err
	})
	return s, err
}

// Write replaces the clipboard's text.
func (c *Clipboard) Write(s string) error {
	return c.use(c.tool.write, func(cmd *exec.Cmd) error {
		cmd.Stdin = strings.NewReader(s)
		return cmd.Run() // without its output, as some stay around to hand out the text
	})
}

// use runs a tool, and stops it if that takes too long.
func (c *Clipboard) use(command []string, run func(*exec.Cmd) error) error {
	ctx, cancel := context.WithTimeout(context.Background(), c.limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, command[0], command[1:]...)
	cmd.WaitDelay = c.limit / 5 // for anything it has started
	err := run(cmd)
	switch {
	case err == nil:
		return nil
	case ctx.Err() != nil || errors.Is(err, exec.ErrWaitDelay):
		return errors.New(command[0] + " took too long")
	}
	return errors.New(command[0] + " failed: " + err.Error())
}
