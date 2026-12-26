package syntax

import "slices"

// Highlighter colors a file, remembering enough to avoid rereading it from the
// top each time.
type Highlighter struct {
	lang *Language
	line func(int) string

	// states[n] is the state at the start of line n. It covers as much of the
	// file as has been needed so far.
	states []State
	// Lines from stale up to fresh have changed since they were read.
	stale, fresh int
}

// NewHighlighter colors a file in the given language. line returns a line's
// text.
func NewHighlighter(lang *Language, line func(int) string) *Highlighter {
	return &Highlighter{lang: lang, line: line, states: []State{{}}}
}

// Edited says that lines from through to were replaced by from through end.
func (h *Highlighter) Edited(from, to, end int) {
	if from+1 >= len(h.states) {
		return // not read yet
	}
	to = min(to, len(h.states)-2)
	end = max(end, from)
	if from != to || from != end {
		h.states = slices.Replace(h.states, from+1, to+1, make([]State, end-from)...)
	}
	if h.stale == h.fresh {
		h.stale, h.fresh = from, end+1
		return
	}
	if h.fresh > to {
		h.fresh += end - to
	}
	h.stale, h.fresh = min(h.stale, from), max(h.fresh, end+1)
}

// maxCatchUp limits how far ahead a change is followed at once. A new "/*" can
// affect every line after it, but only those on screen matter yet.
const maxCatchUp = 2000

func (h *Highlighter) catchUp() {
	n := h.stale
	for ; n+1 < len(h.states) && h.stale < h.fresh; n++ {
		if n >= h.fresh+maxCatchUp {
			h.states = h.states[:n+1]
			break
		}
		_, st := h.lang.Line(h.line(n), h.states[n])
		if n+1 >= h.fresh && st == h.states[n+1] {
			break // everything from here on is as it was
		}
		h.states[n+1] = st
	}
	h.stale, h.fresh = 0, 0
}

// Line returns the colored parts of line n.
func (h *Highlighter) Line(n int) []Span {
	h.catchUp()
	for len(h.states) <= n {
		last := len(h.states) - 1
		_, st := h.lang.Line(h.line(last), h.states[last])
		h.states = append(h.states, st)
	}
	spans, _ := h.lang.Line(h.line(n), h.states[n])
	return spans
}

// Inside reports whether line n starts in a comment or a string that an earlier
// line began.
func (h *Highlighter) Inside(n int) (comment, str bool) {
	h.Line(n)
	in := h.states[n].in
	return in == inComment, in == inString
}
