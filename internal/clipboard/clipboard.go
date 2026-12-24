// Package clipboard reads and writes the system clipboard through whichever
// command-line tool the platform provides.
package clipboard

import (
	"errors"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

type tool struct {
	read, write []string
}

// Clipboard is the system clipboard.
type Clipboard struct{ tool tool }

// New finds a clipboard tool. It returns nil if there is none, as on a server
// reached over SSH.
func New() *Clipboard {
	return find(candidates(runtime.GOOS, os.Getenv), exec.LookPath)
}

func candidates(goos string, env func(string) string) []tool {
	switch goos {
	case "darwin":
		return []tool{{[]string{"pbpaste"}, []string{"pbcopy"}}}
	case "windows":
		return []tool{{
			[]string{"powershell.exe", "-NoProfile", "-Command", "Get-Clipboard -Raw"},
			[]string{"clip.exe"},
		}}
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
			return &Clipboard{t}
		}
	}
	return nil
}

// Read returns the clipboard's text.
func (c *Clipboard) Read() (string, error) {
	out, err := exec.Command(c.tool.read[0], c.tool.read[1:]...).Output()
	return string(out), explain(c.tool.read[0], err)
}

// Write replaces the clipboard's text.
func (c *Clipboard) Write(s string) error {
	cmd := exec.Command(c.tool.write[0], c.tool.write[1:]...)
	cmd.Stdin = strings.NewReader(s)
	return explain(c.tool.write[0], cmd.Run())
}

func explain(name string, err error) error {
	if err == nil {
		return nil
	}
	return errors.New(name + " failed: " + err.Error())
}
