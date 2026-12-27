package editor

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/kyleseneker/goedit/internal/syntax"
)

// flags are the settings that are on or off, by every name they answer to.
// Indentation belongs to each file, so it is changed for the current file as
// well as for files opened later.
func (e *Editor) flag(name string) *bool {
	switch name {
	case "number", "nu":
		return &e.Number
	case "relativenumber", "rnu":
		return &e.RelativeNumber
	case "hlsearch", "hls":
		return &e.HighlightFound
	case "lsp":
		return &e.Servers
	case "suggest":
		return &e.Suggest
	case "git":
		return &e.Git
	case "formatonsave", "fos":
		return &e.FormatOnSave
	case "wrap":
		return &e.Wrap
	case "syntax", "syn":
		return &e.Syntax
	case "clipboard", "cb":
		return &e.Clipboard
	case "expandtab", "et":
		return &e.ExpandTab
	case "smartindent", "si":
		return &e.SmartIndent
	case "recovery":
		return &e.Recovery
	case "remember":
		return &e.Remember
	}
	return nil
}

func (e *Editor) number(name string) *int {
	switch name {
	case "tabstop", "ts":
		return &e.TabWidth
	case "shiftwidth", "sw":
		return &e.ShiftWidth
	case "textwidth", "tw":
		return &e.TextWidth
	}
	return nil
}

// set handles ":set name", ":set noname", ":set name=value" and ":set name?".
func set(e *Editor, v *View, x exCommand) {
	if x.arg == "" {
		e.fail("Usage: :set number, :set nonumber, :set tabstop=8")
		return
	}
	if e.setProgram(x.arg) {
		return
	}
	for _, arg := range strings.Fields(x.arg) {
		if !e.setOne(v, arg) {
			return
		}
	}
}

// program returns the setting of that name if it holds a command.
func (e *Editor) program(name string) *string {
	switch name {
	case "makeprg", "mp":
		return &e.MakeProgram
	case "testprg":
		return &e.TestProgram
	}
	return nil
}

// setProgram handles "name=value" for those, and reports whether it was that. The
// value has spaces in it, which Vim wants a backslash before.
func (e *Editor) setProgram(arg string) bool {
	name, value, _ := strings.Cut(arg, "=")
	p := e.program(strings.TrimSpace(name))
	if p == nil || name == arg {
		return false
	}
	*p = strings.ReplaceAll(strings.TrimSpace(value), `\ `, " ")
	return true
}

// Configure applies a configuration file. Each line holds settings, written as
// they are for ":set", or a command that maps keys or is about language servers.
// "#" starts a comment, but not after a mapping, which may be about that key. A
// line with a mistake doesn't stop the others; the first mistake is returned.
func (e *Editor) Configure(config string) error {
	defer e.info("")
	var first error
	n := 0
	run := func(line string) {
		e.failed = false
		if e.execute(strings.TrimSpace(line)); e.failed && first == nil {
			first = fmt.Errorf("line %d: %s", n, e.message)
		}
	}
	for line := range strings.Lines(config) {
		n++
		if words := strings.Fields(line); len(words) > 0 && mapCommands[words[0]].modes != "" {
			run(line)
			e.picker = nil // a list of them is of no use yet
			continue
		}
		line, _, _ = strings.Cut(line, "#")
		args := strings.Fields(line)
		if len(args) > 1 && args[0] == "lsp" && (args[1] == "allow" || syntax.Named(args[1]) != nil) { // on its own it's a setting
			run(line)
			continue
		}
		if len(args) > 1 && args[0] == "set" {
			args = args[1:]
		}
		if e.setProgram(strings.Join(args, " ")) {
			continue
		}
		for _, arg := range args {
			if !e.setOne(e.View(), arg) && first == nil {
				msg, _ := e.Message()
				first = fmt.Errorf("line %d: %s", n, msg)
			}
		}
	}
	return first
}

func (e *Editor) setOne(v *View, arg string) bool {
	if name, ok := strings.CutSuffix(arg, "?"); ok {
		return e.showSetting(v, name)
	}
	name, value, hasValue := strings.Cut(arg, "=")
	if isFileType(name) {
		if !hasValue {
			return e.showSetting(v, name)
		}
		l := syntax.Named(value)
		if l == nil {
			e.fail("Unknown file type: " + value)
			return false
		}
		v.setLanguage(l)
		e.chooseIndent(v.File)
		return true
	}
	if n := e.number(name); n != nil {
		width, err := strconv.Atoi(value)
		most := 32
		if n == &e.TextWidth {
			most = 1000
		}
		if !hasValue {
			return e.showSetting(v, name)
		}
		if err != nil || width < 1 || width > most {
			e.fail(fmt.Sprintf("%s must be a number from 1 to %d", name, most))
			return false
		}
		*n = width
		switch n {
		case &e.TabWidth:
			v.TabWidth = width
		case &e.ShiftWidth:
			v.ShiftWidth, e.choseWidth = width, true
		}
		return true
	}
	if e.program(name) != nil {
		return e.showSetting(v, name)
	}
	on := true
	f := e.flag(name)
	if f == nil {
		if rest, ok := strings.CutPrefix(name, "no"); ok {
			f, on = e.flag(rest), false
		}
	}
	if f == nil || hasValue {
		e.fail("Unknown setting: " + arg)
		return false
	}
	*f = on
	if f == &e.ExpandTab {
		v.ExpandTab, e.choseTabs = on, true
	}
	return true
}

func isFileType(name string) bool { return name == "filetype" || name == "ft" }

func (e *Editor) showSetting(v *View, name string) bool {
	if isFileType(name) {
		l := v.language
		if l == nil {
			l = syntax.Named("text")
		}
		e.info(name + "=" + l.Name)
		return true
	}
	if n := e.number(name); n != nil {
		width := *n
		switch n { // these can differ from file to file
		case &e.TabWidth:
			width = v.TabWidth
		case &e.ShiftWidth:
			width = v.ShiftWidth
		}
		e.info(name + "=" + strconv.Itoa(width))
		return true
	}
	if p := e.program(name); p != nil {
		e.info(name + "=" + *p)
		return true
	}
	f := e.flag(name)
	if f == nil {
		e.fail("Unknown setting: " + name)
		return false
	}
	on := *f
	if f == &e.ExpandTab {
		on = v.ExpandTab
	}
	if !on {
		name = "no" + name
	}
	e.info(name)
	return true
}
