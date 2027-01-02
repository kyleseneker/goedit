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

// modified has the keys that do something else with Ctrl or Shift.
var modified = map[Key]string{
	{Code: Left, Ctrl: true}: "C-Left", {Code: Left, Shift: true}: "S-Left",
	{Code: Right, Ctrl: true}: "C-Right", {Code: Right, Shift: true}: "S-Right",
	{Code: Up, Shift: true}: "S-Up", {Code: Down, Shift: true}: "S-Down",
	{Code: Home, Ctrl: true}: "C-Home", {Code: End, Ctrl: true}: "C-End",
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
	Code  Code
	Text  string
	Ctrl  bool
	Shift bool // only with a code; for a character it is in the text
}

// Special returns a key that doesn't type a character. Without a use for Ctrl or
// Shift, it is the same as without them.
func Special(code Code, ctrl, shift bool) Key {
	for _, k := range []Key{{Code: code, Ctrl: ctrl}, {Code: code, Shift: shift}} {
		if _, ok := modified[k]; ok {
			return k
		}
	}
	return Key{Code: code}
}

// bare returns a key that doesn't type a character as it is without Ctrl or Shift.
func (k Key) bare() Key {
	if k.Code != Char {
		k.Ctrl, k.Shift = false, false
	}
	return k
}

// String gives the key in Vim's notation: "a", "<C-r>", "<Esc>".
func (k Key) String() string {
	switch {
	case k.Code == Paste:
		return "<Paste>"
	case k.Ctrl && k.Code != Char, k.Shift:
		return "<" + modified[k] + ">"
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

// keyNames are the names of keys. Vim has some besides those in codeNames, all of which it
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
	for k, name := range modified {
		all[strings.ToLower(name)] = k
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
