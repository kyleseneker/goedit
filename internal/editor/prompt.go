package editor

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/kyleseneker/goedit/internal/regex"
	"github.com/kyleseneker/goedit/internal/shell"
	"github.com/kyleseneker/goedit/internal/text"
)

// prompt is a line of input at the bottom of the screen.
type prompt struct {
	label  string
	text   string
	cursor int
	naming bool // the next key is the name of a register, after Ctrl-R

	change func(string) // called as the text changes; may be nil
	submit func(string)
	cancel func() // may be nil

	answer func(Key) // takes every key instead, for a question; may be nil
	about  *span     // what the question is about

	preview *regex.Regex // matches to highlight while typing a search

	past  int    // how far back in history we are; 0 is the line being typed
	draft string // the line being typed, kept while looking at history
}

// Prompt returns the prompt's label and text and the cursor's byte offset in
// the text. ok is false if there is no prompt.
func (e *Editor) Prompt() (label, text string, cursor int, ok bool) {
	if e.prompt == nil {
		return "", "", 0, false
	}
	return e.prompt.label, e.prompt.text, e.prompt.cursor, true
}

func (e *Editor) promptKey(k Key) {
	p := e.prompt
	if p.answer != nil {
		p.answer(k)
		return
	}
	before := p.text
	if e.typeInto(p, k) {
		if p.text != before && p.change != nil {
			p.change(p.text)
		}
		return
	}
	switch k.String() {
	case "<C-p>":
		k = Key{Code: Up}
	case "<C-n>":
		k = Key{Code: Down}
	case "<C-j>":
		k = Key{Code: Enter}
	}
	switch k.Code {
	case Esc:
		e.closePrompt()
		if p.cancel != nil {
			p.cancel()
		}
		return
	case Enter:
		e.closePrompt()
		if p.text != "" && !e.mapped {
			e.typedAt(p)
		}
		p.submit(p.text)
		return
	case Up:
		p.recall(e.historyOf(p), p.past+1)
	case Down:
		p.recall(e.historyOf(p), p.past-1)
	case Tab:
		if p.label == ":" {
			p.completePath()
		}
	default:
		if k.Code == Backspace && p.text == "" {
			e.promptKey(Key{Code: Esc})
			return
		}
		p.edit(k)
	}
	if p.text != before && p.change != nil {
		p.change(p.text)
	}
}

// typeInto takes care of Ctrl-R in a line of input, and of the key after it: the
// name of a register whose text to put in, or Ctrl-W for the word under the
// cursor. It reports whether the key was either.
func (e *Editor) typeInto(p *prompt, k Key) bool {
	if !p.naming {
		p.naming = k.String() == "<C-r>"
		return p.naming
	}
	p.naming = false
	switch k.String() {
	case "<C-w>":
		word, _ := e.View().wordHere()
		p.insert(word)
	case "<C-r>", "<C-o>": // in Vim, these put it in as it is, which goedit always does
		p.naming = true
	default:
		if k.isChar() {
			r, _ := e.recall(k.Text)
			p.insert(strings.ReplaceAll(r.Text, "\n", " "))
		}
	}
	return true
}

// closePrompt also ends Visual mode, which a ":" prompt leaves on so that the
// selection stays visible.
func (e *Editor) closePrompt() {
	if e.prompt.label == ":" && e.selecting() {
		e.stopVisual()
	}
	e.prompt = nil
}

// edit carries out a key that changes the line or moves within it.
func (p *prompt) edit(k Key) {
	switch k.Code {
	case Char:
		if k.Ctrl {
			p.ctrl(k.Text)
		} else {
			p.insert(k.Text)
		}
	case Paste:
		p.insert(strings.ReplaceAll(normalizeBreaks(k.Text), "\n", " "))
	case Backspace:
		p.eraseTo(text.Prev(p.text, p.cursor))
	case Delete:
		p.text = p.text[:p.cursor] + p.text[text.Next(p.text, p.cursor):]
	case Left:
		if p.cursor = text.Prev(p.text, p.cursor); k != k.bare() {
			p.cursor = strings.LastIndexByte(p.text[:p.cursor], ' ') + 1
		}
	case Right:
		if p.cursor = text.Next(p.text, p.cursor); k != k.bare() {
			rest, _, _ := strings.Cut(p.text[p.cursor:], " ")
			p.cursor += len(rest)
		}
	case Home:
		p.cursor = 0
	case End:
		p.cursor = len(p.text)
	}
}

func (p *prompt) insert(s string) {
	p.text = p.text[:p.cursor] + s + p.text[p.cursor:]
	p.cursor += len(s)
}

func (p *prompt) eraseTo(i int) {
	p.text = p.text[:i] + p.text[p.cursor:]
	p.cursor = i
}

func (p *prompt) ctrl(key string) {
	switch key {
	case "b":
		p.cursor = 0
	case "e":
		p.cursor = len(p.text)
	case "h":
		p.eraseTo(text.Prev(p.text, p.cursor))
	case "u":
		p.eraseTo(0)
	case "w":
		before := strings.TrimRight(p.text[:p.cursor], " ")
		p.eraseTo(strings.LastIndexAny(before, " /") + 1)
	}
}

func (p *prompt) recall(history []string, past int) {
	if past < 0 || past > len(history) {
		return
	}
	if p.past == 0 {
		p.draft = p.text
	}
	p.past = past
	p.text = p.draft
	if past > 0 {
		p.text = history[len(history)-past]
	}
	p.cursor = len(p.text)
}

// toShell matches lines with a part that goes to the shell.
var toShell = regexp.MustCompile(`^([^a-z!]|'[a-z])*(!|(r|read|w|write) +!|(mak|make|test)!? )`)

// completePath extends the file name before the cursor as far as the files
// that exist agree on.
func (p *prompt) completePath() {
	before := p.text[:p.cursor]
	i := strings.IndexByte(before, ' ') + 1
	if i == 0 {
		return // still typing the command itself
	}
	dir, base := filepath.Split(before[i:])
	entries, err := os.ReadDir(filepath.Clean(expandHome(dir) + "."))
	if err != nil {
		return
	}
	best, found, outside := "", false, toShell.MatchString(before)
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, base) || base == "" && name[0] == '.' {
			continue
		}
		if quoted, _ := shell.Quote(name, ""); outside && quoted != name {
			continue // it would mean something else there
		}
		if entry.IsDir() {
			name += "/"
		}
		if !found {
			best, found = name, true
		}
		for !strings.HasPrefix(name, best) {
			best = best[:text.Last(best)]
		}
	}
	if len(best) > len(base) {
		p.insert(best[len(base):])
	}
}

func expandHome(path string) string {
	rest, ok := strings.CutPrefix(path, "~")
	if !ok || rest != "" && !os.IsPathSeparator(rest[0]) {
		return path
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return path
	}
	return home + rest
}
