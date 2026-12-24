package editor

import (
	"strings"

	"github.com/kyleseneker/goedit/internal/text"
)

// Code identifies a key that doesn't type a character.
type Code int

const (
	Char  Code = iota // an ordinary character, held in Key.Text
	Paste             // pasted text, held in Key.Text
	Esc
	Enter
	Tab
	Backspace
	Delete
	Up
	Down
	Left
	Right
	Home
	End
	PageUp
	PageDown
)

var codeNames = map[string]Code{
	"Esc": Esc, "Enter": Enter, "Tab": Tab, "BS": Backspace, "Del": Delete,
	"Up": Up, "Down": Down, "Left": Left, "Right": Right,
	"Home": Home, "End": End, "PageUp": PageUp, "PageDown": PageDown,
}

var namesByCode = func() map[Code]string {
	m := make(map[Code]string)
	for name, c := range codeNames {
		m[c] = name
	}
	return m
}()

// Key is one key press, or one paste.
type Key struct {
	Code Code
	Text string
	Ctrl bool
}

// String gives the key in Vim's notation: "a", "<C-r>", "<Esc>".
func (k Key) String() string {
	switch {
	case k.Code == Paste:
		return "<Paste>"
	case k.Code != Char:
		return "<" + namesByCode[k.Code] + ">"
	case k.Ctrl:
		return "<C-" + k.Text + ">"
	}
	return k.Text
}

func (k Key) isChar() bool { return k.Code == Char && !k.Ctrl }

func (k Key) isDigit() bool {
	return k.isChar() && len(k.Text) == 1 && k.Text[0] >= '0' && k.Text[0] <= '9'
}

// ParseKeys turns Vim notation into keys. A "<" that doesn't start a known key
// name stands for itself.
func ParseKeys(s string) []Key {
	var keys []Key
	for i := 0; i < len(s); {
		if s[i] == '<' {
			if name, _, ok := strings.Cut(s[i+1:], ">"); ok {
				if c, known := codeNames[name]; known {
					keys = append(keys, Key{Code: c})
					i += len(name) + 2
					continue
				}
				if ch, isCtrl := strings.CutPrefix(name, "C-"); isCtrl && ch != "" {
					keys = append(keys, Key{Text: ch, Ctrl: true})
					i += len(name) + 2
					continue
				}
			}
		}
		n := text.Next(s, i)
		keys = append(keys, Key{Text: s[i:n]})
		i = n
	}
	return keys
}
