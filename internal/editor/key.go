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

// The names of keys that Vim has besides those in codeNames, all of which it
// takes in capitals or not.
var keyNames = func() map[string]Key {
	all := map[string]Key{
		"cr": {Code: Enter}, "return": {Code: Enter}, "backspace": {Code: Backspace}, "delete": {Code: Delete},
		"space": {Text: " "}, "leader": {Text: " "}, "lt": {Text: "<"}, "bar": {Text: "|"},
		"c-i": {Code: Tab}, "c-m": {Code: Enter}, "c-[": {Code: Esc}, // which a terminal can't tell apart
	}
	for name, code := range codeNames {
		all[strings.ToLower(name)] = Key{Code: code}
	}
	return all
}()

// ParseKeys turns Vim notation into keys. A "<" that doesn't start a known key
// name stands for itself.
func ParseKeys(s string) []Key {
	var keys []Key
	for s != "" {
		k, n := readKey(s)
		keys, s = append(keys, k), s[n:]
	}
	return keys
}

// readKey returns the key that s starts with, and how much of s that is.
func readKey(s string) (Key, int) {
	if s[0] == '<' {
		name, rest, ok := strings.Cut(s[1:], ">")
		lower, n := strings.ToLower(name), len(s)-len(rest)
		if k, known := keyNames[lower]; known && ok {
			return k, n
		}
		if ch, ctrl := strings.CutPrefix(lower, "c-"); ctrl && ok && ch != "" && text.Next(ch, 0) == len(ch) {
			return Key{Text: ch, Ctrl: true}, n
		}
	}
	n := text.Next(s, 0)
	return Key{Text: s[:n]}, n
}
