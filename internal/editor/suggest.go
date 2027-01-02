package editor

import (
	"cmp"
	"encoding/json"
	"slices"
	"strings"

	"github.com/kyleseneker/goedit/internal/buffer"
	"github.com/kyleseneker/goedit/internal/fuzzy"
	"github.com/kyleseneker/goedit/internal/lsp"
	"github.com/kyleseneker/goedit/internal/text"
)

// suggestions are ways to finish the word being typed.
type suggestions struct {
	file    *File
	word    buffer.Pos // where the word begins
	start   buffer.Pos // where what they replace begins, which may be before that
	server  *server    // nil for words from the open files
	waiting bool       // for the server's answer
	partial bool       // the server has others for longer words

	all    []lsp.Completion
	found  []int // positions in all, best first
	chosen int   // position in found
	moved  bool  // the user picked one out, so Enter takes it
}

// Suggestion is one way to finish the word being typed.
type Suggestion struct {
	Text, Detail string
	Chosen       bool // Enter would take it
}

// Suggestions returns up to n suggestions around the chosen one, and how many
// display columns of the word are before the cursor.
func (e *Editor) Suggestions(n int) (all []Suggestion, back int) {
	g := e.suggest
	if g == nil || len(g.found) == 0 {
		return nil, 0
	}
	if _, ok := e.typedSince(g); !ok { // something else changed the text
		return nil, 0
	}
	top := max(0, g.chosen-n+1)
	for i := top; i < min(top+n, len(g.found)); i++ {
		c := g.all[g.found[i]]
		all = append(all, Suggestion{c.Label, oneLine(cmp.Or(c.Detail, c.KindName())), g.moved && i == g.chosen})
	}
	v := e.View()
	return all, v.CursorColumn() - text.Column(v.line(), g.start.Col, v.TabWidth)
}

// suggestKey handles keys that work the list of suggestions, and reports
// whether k was one.
func (e *Editor) suggestKey(k Key) bool {
	g := e.suggest
	key := k.bare().String()
	if g != nil {
		if _, ok := e.typedSince(g); !ok {
			e.suggest, g = nil, nil
		}
	}
	if g == nil || len(g.found) == 0 {
		if key != "<C-n>" && key != "<C-p>" || e.repeating() {
			return false
		}
		e.unrecord()
		e.startSuggesting(true)
		return true
	}
	move := func(by int) {
		if g.moved || by < 0 { // the first press picks out the one on top
			g.chosen = (g.chosen + by + len(g.found)) % len(g.found)
		}
		g.moved = true
	}
	switch {
	case key == "<C-n>", key == "<Down>":
		e.unrecord()
		move(1)
	case key == "<C-p>", key == "<Up>":
		e.unrecord()
		move(-1)
	case key == "<C-e>":
		e.unrecord()
		e.suggest = nil
	case key == "<Tab>", key == "<C-y>", key == "<Enter>" && g.moved:
		e.unrecord()
		e.accept()
	default:
		return false
	}
	return true
}

// unrecord takes back the last key from what "." and macros will repeat. By
// then there won't be a list of suggestions for it to act on.
func (e *Editor) unrecord() {
	e.typed = e.typed[:len(e.typed)-1]
	if e.recording != "" {
		e.recorded = e.recorded[:len(e.recorded)-1]
	}
}

// suggestAfter keeps suggestions up to date with a key that was just typed.
func (e *Editor) suggestAfter(k Key) {
	v := e.View()
	g := e.suggest
	if g != nil {
		typed, ok := e.typedSince(g)
		switch {
		case !ok || typed == "" || !k.isChar() && k.Code != Backspace:
			e.suggest = nil
		case g.waiting:
			return
		default:
			if g.narrow(typed); !g.partial {
				return
			}
		}
	}
	last := buffer.Pos{Line: v.Cursor.Line, Col: text.Prev(v.line(), v.Cursor.Col)}
	switch {
	case !k.isChar() || !e.Suggest || e.repeating():
		e.suggest = nil
	case v.classAt(last, false) == text.Word, v.doc.server.ready() && slices.Contains(v.doc.server.Triggers, k.Text):
		e.startSuggesting(false)
	default:
		e.suggest = nil
	}
}

// repeating reports whether keys come from "." or a macro.
func (e *Editor) repeating() bool { return e.replaying || e.macroDepth > 0 }

// typedSince returns what has been typed of the word that suggestions are for,
// or false if the cursor has left it.
func (e *Editor) typedSince(g *suggestions) (string, bool) {
	v := e.View()
	if e.mode != Insert || v.File != g.file || v.Cursor.Line != g.word.Line || v.Cursor.Col < g.word.Col {
		return "", false
	}
	return v.Slice(g.start, v.Cursor), !strings.ContainsFunc(v.Slice(g.word, v.Cursor), func(r rune) bool { return text.ClassOf(string(r), 0, false) != text.Word })
}

// startSuggesting looks for ways to finish the word at the cursor. Unless that
// was asked for, words from the open files aren't offered.
func (e *Editor) startSuggesting(asked bool) {
	v := e.View()
	s := v.doc.server
	able := s.ready() && s.Can("completionProvider")
	if !able && !asked {
		e.suggest = nil
		return
	}
	start := v.Cursor
	for start.Col > 0 {
		before := buffer.Pos{Line: start.Line, Col: text.Prev(v.line(), start.Col)}
		if v.classAt(before, false) != text.Word {
			break
		}
		start = before
	}
	if !able {
		e.suggest = &suggestions{file: v.File, word: start, start: start, all: e.words(v, start)}
		e.suggest.narrow(v.Slice(start, v.Cursor))
		e.suggest.moved = true
		return
	}
	g := &suggestions{file: v.File, word: start, start: start, server: s, waiting: true}
	if old := e.suggest; old != nil && old.word == start {
		g.all, g.found, g.start = old.all, old.found, old.start // to look at in the meantime
	}
	e.suggest = g
	e.sync(v.File)
	at, params := v.Cursor, s.place(v)
	params["textDocument"] = v.id()
	e.call(s, patience, "textDocument/completion", params, func(answer json.RawMessage, err error) {
		if e.suggest != g {
			return
		}
		g.waiting = false
		_, ok := e.typedSince(g)
		if err == nil && ok {
			g.all, g.partial, err = lsp.ParseCompletions(answer)
		}
		if err != nil || !ok {
			e.suggest = nil
			return
		}
		if g.partial && v.Cursor != at {
			e.startSuggesting(asked) // more was typed in the meantime
			return
		}
		g.start = g.replaced()
		if g.narrow(v.Slice(g.start, v.Cursor)); len(g.found) == 0 {
			g.start = g.word
			g.narrow(v.Slice(g.start, v.Cursor))
		}
		g.moved = asked
	})
}

// replaced returns where what the suggestions replace begins, if they agree.
// To a server, a word may have more in it than letters, such as "align-items".
func (g *suggestions) replaced() buffer.Pos {
	start := g.word
	for i, c := range g.all {
		if c.Edit == nil {
			return g.word
		}
		p := g.server.fromServer(g.file, c.Edit.Range.Start)
		if p.Line != g.word.Line || g.word.Before(p) || i > 0 && p != start {
			return g.word
		}
		start = p
	}
	return start
}

// narrow keeps the suggestions that fit what has been typed. Those that begin
// with that come first.
func (g *suggestions) narrow(typed string) {
	name := func(i int) string { return cmp.Or(g.all[i].Filter, g.all[i].Label) }
	g.found = fuzzy.Filter(typed, len(g.all), false, name)
	begins := func(i int) bool { return strings.HasPrefix(strings.ToLower(name(i)), strings.ToLower(typed)) }
	slices.SortStableFunc(g.found, func(a, b int) int { return falseFirst(!begins(a), !begins(b)) })
	g.chosen, g.moved = 0, false
	if len(g.found) == 1 {
		if before, after := g.all[g.found[0]].Text(); before+after == typed {
			g.found = nil // it is all there already
		}
	}
}

// words suggests the words in the open files, nearest first.
func (e *Editor) words(v *View, at buffer.Pos) []lsp.Completion {
	seen := map[string]bool{}
	var all []lsp.Completion
	collect := func(f *File, n int) {
		line := f.Line(n)
		for i := 0; i < len(line); {
			j := i
			for j < len(line) && text.ClassOf(line, j, false) == text.Word {
				j = text.Next(line, j)
			}
			typing := f == v.File && at == buffer.Pos{Line: n, Col: i}
			if w := line[i:j]; j-i > 2 && !seen[w] && !typing {
				seen[w] = true
				all = append(all, lsp.Completion{Label: w})
			}
			i = max(j, text.Next(line, i))
		}
	}
	const reach = 5000 // lines either way
	for d := range reach {
		for _, n := range []int{at.Line - d, at.Line + d} {
			if n >= 0 && n < v.Len() {
				collect(v.File, n)
			}
		}
	}
	for _, f := range e.files {
		for n := range min(f.Len(), reach) {
			if f != v.File {
				collect(f, n)
			}
		}
	}
	return all
}

// fit returns what a suggestion puts in place of the word. One of several lines
// comes as if it were at the left edge, with a tab for each step.
func (v *View) fit(c lsp.Completion) (before, after string) {
	before, after = c.Text()
	if c.Format != 2 {
		return before, after
	}
	step := "\t"
	if v.ExpandTab {
		step = strings.Repeat(" ", v.ShiftWidth)
	}
	lines := strings.NewReplacer("\n", "\n"+text.Indent(v.line()), "\t", step)
	return lines.Replace(before), lines.Replace(after)
}

// accept finishes the word with the chosen suggestion.
func (e *Editor) accept() {
	v, g := e.View(), e.suggest
	c := g.all[g.found[g.chosen]]
	e.suggest = nil
	start := g.start
	if c.Edit != nil { // it may begin earlier, such as at a "."
		if p := g.server.fromServer(v.File, c.Edit.Range.Start); p.Line == start.Line && p.Col <= v.Cursor.Col {
			start = p
		}
	}
	// Repeating this with "." or a macro should type the same word again
	// without looking anything up, so it is recorded as doing just that.
	var keys []Key
	for p := v.Cursor; start.Before(p); p.Col = text.Prev(v.line(), p.Col) {
		keys = append(keys, Key{Code: Backspace})
	}
	before, after := v.fit(c)
	keys = append(keys, Key{Code: Paste, Text: before + after})
	for i := 0; i < len(after); i = text.Next(after, i) {
		keys = append(keys, Key{Code: Left})
	}
	e.typed = append(e.typed, keys...)
	if e.recording != "" {
		e.recorded = append(e.recorded, keys...)
	}
	e.insert.keys = append(e.insert.keys, keys...)
	v.moveTo(v.Replace(start, v.Cursor, before))
	if after != "" {
		v.Insert(v.Cursor, after)
	}

	if len(c.More) > 0 {
		e.applyMore(g, c.More)
	} else if g.server != nil && g.server.CanResolve("completionProvider") {
		// The user is probably typing by the time this comes. That is fine as
		// long as the changes are all to what comes before that, and it is
		// still the same.
		f, steady := v.File, v.steady()
		end, at := v.Cursor, g.server.toServer(f, start)
		before := f.Slice(buffer.Pos{}, end)
		after := func(t lsp.TextEdit) bool { return at.Before(t.Range.End) }
		e.call(g.server, patience, "completionItem/resolve", c.Raw, func(answer json.RawMessage, err error) {
			full, parseErr := lsp.ParseCompletion(answer)
			switch {
			case err != nil || parseErr != nil || len(full.More) == 0:
			case !steady() && (f.Slice(buffer.Pos{}, end) != before || slices.ContainsFunc(full.More, after)):
				e.fail("The text changed before " + g.server.name + " answered")
			default:
				e.applyMore(g, full.More)
			}
		})
	}
	if c.Leads() && e.Suggest {
		e.startSuggesting(false)
	}
}

// applyMore makes the changes that go with a suggestion, such as an import.
func (e *Editor) applyMore(g *suggestions, edits []lsp.TextEdit) {
	if err := e.applyEdits(g.server, g.file, edits); err != nil {
		e.fail(g.server.name + ": " + err.Error())
	}
}
