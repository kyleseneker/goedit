package editor

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode"

	"github.com/kyleseneker/goedit/internal/syntax"
)

// setting is something that ":set" shows and changes. It is either switched on and
// off or given a value.
type setting struct {
	// show returns what it is, written as ":set" takes it. name is the one that the
	// user has for it.
	show func(e *Editor, v *View, name string) string
	turn func(e *Editor, v *View, on bool)                  // nil if it has a value
	give func(e *Editor, v *View, name, value string) error // nil if it hasn't
	then func(e *Editor, v *View)                           // follows up on either; may be nil

	command bool // the value is a command, with spaces in it
}

// settings maps every name a setting answers to.
var settings map[string]setting

func init() {
	add := func(s setting, names ...string) {
		for _, n := range names {
			settings[n] = s
		}
	}
	settings = map[string]setting{}
	add(flag(func(e *Editor, _ *View) *bool { return &e.Number }), "number", "nu")
	add(flag(func(e *Editor, _ *View) *bool { return &e.RelativeNumber }), "relativenumber", "rnu")
	add(flag(func(e *Editor, _ *View) *bool { return &e.Wrap }), "wrap")
	add(flag(func(e *Editor, _ *View) *bool { return &e.HighlightFound }), "hlsearch", "hls")
	add(flag(func(e *Editor, _ *View) *bool { return &e.Syntax }), "syntax", "syn")
	add(flag(func(e *Editor, _ *View) *bool { return &e.Clipboard }), "clipboard", "cb")
	add(flag(func(e *Editor, _ *View) *bool { return &e.SmartIndent }), "smartindent", "si")
	add(flag(func(e *Editor, _ *View) *bool { return &e.Recovery }), "recovery")
	add(flag(func(e *Editor, _ *View) *bool { return &e.Remember }), "remember")
	add(flag(func(e *Editor, _ *View) *bool { return &e.Git }), "git")
	add(flag(func(e *Editor, _ *View) *bool { return &e.Servers }), "lsp")
	add(flag(func(e *Editor, _ *View) *bool { return &e.Suggest }), "suggest")
	add(flag(func(e *Editor, _ *View) *bool { return &e.FormatOnSave }), "formatonsave", "fos")
	add(number(1000, func(e *Editor, _ *View) *int { return &e.TextWidth }), "textwidth", "tw")
	add(program(func(e *Editor, _ *View) *string { return &e.MakeProgram }), "makeprg", "mp")
	add(program(func(e *Editor, _ *View) *string { return &e.TestProgram }), "testprg")
	add(setting{show: showLanguage, give: giveLanguage}, "filetype", "ft")

	// Indentation belongs to each file, so these are about the current one. What they
	// are changed to goes for files opened later as well.
	tabs := flag(func(_ *Editor, v *View) *bool { return &v.ExpandTab })
	tabs.then = func(e *Editor, v *View) { e.ExpandTab, e.choseTabs = v.ExpandTab, true }
	add(tabs, "expandtab", "et")
	tab := number(32, func(_ *Editor, v *View) *int { return &v.TabWidth })
	tab.then = func(e *Editor, v *View) { e.TabWidth = v.TabWidth }
	add(tab, "tabstop", "ts")
	step := number(32, func(_ *Editor, v *View) *int { return &v.ShiftWidth })
	step.then = func(e *Editor, v *View) { e.ShiftWidth, e.choseWidth = v.ShiftWidth, true }
	add(step, "shiftwidth", "sw")
}

// flag returns a setting that is on or off. at says where that is kept.
func flag(at func(*Editor, *View) *bool) setting {
	return setting{
		show: func(e *Editor, v *View, name string) string {
			if *at(e, v) {
				return name
			}
			return "no" + name
		},
		turn: func(e *Editor, v *View, on bool) { *at(e, v) = on },
	}
}

// number returns a setting that is a number from 1 up to most.
func number(most int, at func(*Editor, *View) *int) setting {
	return setting{
		show: func(e *Editor, v *View, name string) string { return name + "=" + itoa(*at(e, v)) },
		give: func(e *Editor, v *View, name, value string) error {
			n, err := strconv.Atoi(value)
			if err != nil || n < 1 || n > most {
				return fmt.Errorf("%s must be a number from 1 to %d", name, most)
			}
			*at(e, v) = n
			return nil
		},
	}
}

// program returns a setting that is a command. Vim wants a backslash before the
// spaces in there.
func program(at func(*Editor, *View) *string) setting {
	return setting{
		show: func(e *Editor, v *View, name string) string { return name + "=" + *at(e, v) },
		give: func(e *Editor, v *View, _, value string) error {
			*at(e, v) = strings.ReplaceAll(strings.TrimSpace(value), `\ `, " ")
			return nil
		},
		command: true,
	}
}

func showLanguage(_ *Editor, v *View, name string) string {
	if v.language == nil {
		return name + "=text"
	}
	return name + "=" + v.language.Name
}

func giveLanguage(e *Editor, v *View, _, value string) error {
	l := syntax.Named(value)
	if l == nil {
		return errors.New("Unknown file type: " + value)
	}
	v.setLanguage(l)
	e.chooseIndent(v.File)
	return nil
}

// set handles ":set name", ":set noname", ":set name=value" and ":set name?".
func set(e *Editor, v *View, x exCommand) {
	if x.arg == "" {
		e.fail("Usage: :set number, :set nonumber, :set tabstop=8")
		return
	}
	for _, arg := range splitSettings(x.arg) {
		if !e.setOne(v, arg) {
			return
		}
	}
}

// splitSettings returns the settings in a line. The value of one that is a command
// goes on to the end.
func splitSettings(line string) (all []string) {
	for line = strings.TrimSpace(line); line != ""; line = strings.TrimSpace(line) {
		name, _, ok := strings.Cut(line, "=")
		if ok && settings[strings.TrimSpace(name)].command {
			return append(all, line)
		}
		i := strings.IndexFunc(line, unicode.IsSpace)
		if i < 0 {
			i = len(line)
		}
		all, line = append(all, line[:i]), line[i:]
	}
	return all
}

// setOne shows or changes a setting, and reports whether there is such a thing.
func (e *Editor) setOne(v *View, arg string) bool {
	name, value, hasValue := strings.Cut(arg, "=")
	name, asked := strings.CutSuffix(strings.TrimSpace(name), "?")
	s, known := settings[name]
	on := true
	if rest, ok := strings.CutPrefix(name, "no"); ok && !known && !asked && settings[rest].turn != nil {
		s, known, on = settings[rest], true, false
	}
	switch {
	case !known, hasValue && (asked || s.give == nil):
		e.fail("Unknown setting: " + strings.TrimSuffix(arg, "?"))
		return false
	case hasValue:
		if err := s.give(e, v, name, value); err != nil {
			e.fail(err.Error())
			return false
		}
	case asked || s.turn == nil:
		e.info(s.show(e, v, name))
		return true
	default:
		s.turn(e, v, on)
	}
	if s.then != nil {
		s.then(e, v)
	}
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
	note := func(ok bool) {
		if !ok && first == nil {
			first = fmt.Errorf("line %d: %s", n, e.message)
		}
	}
	run := func(line string) {
		e.failed = false
		e.execute(strings.TrimSpace(line))
		note(!e.failed)
	}
	for line := range strings.Lines(config) {
		n++
		if words := strings.Fields(line); len(words) > 0 && mapCommands[words[0]].modes != "" {
			run(line)
			e.picker = nil // a list of them is of no use yet
			continue
		}
		line, _, _ = strings.Cut(line, "#")
		line = strings.TrimSpace(line)
		words := strings.Fields(line)
		if len(words) > 1 && words[0] == "lsp" && (words[1] == "allow" || syntax.Named(words[1]) != nil) { // on its own it's a setting
			run(line)
			continue
		}
		if len(words) > 1 && words[0] == "set" {
			line = strings.TrimSpace(line[len("set"):])
		}
		for _, arg := range splitSettings(line) {
			note(e.setOne(e.View(), arg))
		}
	}
	return first
}
