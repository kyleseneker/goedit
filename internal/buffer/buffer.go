// Package buffer holds the text of one file: its lines, the history needed to
// undo changes, and what is needed to write it back exactly as it was found.
//
// Every change goes through Replace. That is what makes undo complete: there
// is no other way to modify the text.
package buffer

import (
	"bytes"
	"slices"
	"strings"

	"github.com/kyleseneker/goedit/internal/diff"
	"github.com/kyleseneker/goedit/internal/gap"
	"github.com/kyleseneker/goedit/internal/text"
)

// Pos is a place in the text: a line, and a byte offset within it. An offset
// equal to the line's length is the position of its line break.
type Pos struct{ Line, Col int }

// Before reports whether p comes earlier in the text than q.
func (p Pos) Before(q Pos) bool {
	return p.Line < q.Line || p.Line == q.Line && p.Col < q.Col
}

// Order returns two positions in text order.
func Order(a, b Pos) (Pos, Pos) {
	if b.Before(a) {
		return b, a
	}
	return a, b
}

// Change says that the text between From and To was replaced by text that now
// ends at End.
type Change struct{ From, To, End Pos }

// Adjust returns where a position ends up after the change. One inside the
// text that was replaced moves to its start.
func (c Change) Adjust(p Pos) Pos {
	switch {
	case p.Before(c.From):
		return p
	case p.Before(c.To):
		return c.From
	case p.Line == c.To.Line:
		return Pos{c.End.Line, c.End.Col + p.Col - c.To.Col}
	}
	return Pos{p.Line + c.End.Line - c.To.Line, p.Col}
}

type edit struct {
	start    Pos
	old, new string
}

// change is a set of edits undone and redone as one.
type change struct {
	id     int // no two in a buffer have the same
	edits  []edit
	before Pos    // cursor position when the change began
	format format // the one that undoing or redoing it brings back
}

// format is how a file is written, so that saving preserves it.
type format struct {
	crlf      bool
	bom       bool
	noEOL     bool // the last line has no line break after it
	blankLine bool // the file was a lone line break, as opposed to empty
}

const neverSaved = -1

// Buffer is the text of one file. It always has at least one line.
type Buffer struct {
	Path string

	// OnChange is told about every edit, including those made by undo and
	// redo, just after it happens. It may be nil.
	OnChange func(Change)
	// BeforeChange is told that the text is about to change. It may save the
	// buffer, but not change it. It may be nil.
	BeforeChange func()

	lines gap.List[string]
	format
	disk stamp
	real string // where the path led by then, or "" if that isn't known

	undo, redo []change
	open       change
	depth      int // nesting of Begin calls
	savedAt    int // length of undo when last saved, or neverSaved
	version    int
	changes    int // how many there have been
}

// New returns an empty buffer that will save to path, which may be "".
func New(path string) *Buffer {
	return &Buffer{Path: path, lines: gap.Of([]string{""})}
}

// FromString returns an unnamed buffer holding s.
func FromString(s string) *Buffer {
	b := New("")
	b.decode([]byte(s))
	return b
}

// Len returns the number of lines.
func (b *Buffer) Len() int { return b.lines.Len() }

// Line returns line n without its line break.
func (b *Buffer) Line(n int) string { return b.lines.At(n) }

// Lines returns every line. They are the buffer's own, to look at before the
// next change and not to be modified.
func (b *Buffer) Lines() []string { return b.lines.All() }

// Copy returns a buffer that saves the same text to the same path, and has
// nothing to undo.
func (b *Buffer) Copy() *Buffer {
	return &Buffer{Path: b.Path, lines: gap.Of(b.lines.Copy(0, b.Len())), format: b.format}
}

// Part returns a buffer without a path that holds the lines from first up to
// end, stored in the same way.
func (b *Buffer) Part(first, end int) *Buffer {
	p := &Buffer{lines: gap.Of(b.lines.Copy(first, end)), format: b.format}
	p.noEOL = b.noEOL && end == b.Len()
	p.blankLine = b.blankLine || b.Len() > 1
	return p
}

// End returns the position after the last character.
func (b *Buffer) End() Pos {
	n := b.Len() - 1
	return Pos{n, len(b.Line(n))}
}

// Version changes whenever the text does.
func (b *Buffer) Version() int { return b.version }

// Modified reports whether the text differs from the saved file. Undoing back
// to the saved state counts as unmodified.
func (b *Buffer) Modified() bool {
	return len(b.open.edits) > 0 || len(b.undo) != b.savedAt
}

// Format describes anything unusual about how the file is stored.
func (b *Buffer) Format() string {
	var parts []string
	if b.crlf {
		parts = append(parts, "crlf")
	}
	if b.bom {
		parts = append(parts, "bom")
	}
	if b.noEOL {
		parts = append(parts, "noeol")
	}
	return strings.Join(parts, " ")
}

// LineBreak returns how many bytes a line break takes up in the file.
func (b *Buffer) LineBreak() int {
	if b.crlf {
		return len("\r\n")
	}
	return len("\n")
}

// Clamp returns the nearest valid position to p, on a character boundary.
func (b *Buffer) Clamp(p Pos) Pos {
	if p.Line < 0 {
		return Pos{}
	}
	if p.Line >= b.Len() {
		return b.End()
	}
	return Pos{p.Line, text.Snap(b.Line(p.Line), p.Col)}
}

// AtByte returns the position of byte n of the file, counting from 0. A byte order
// mark doesn't count.
func (b *Buffer) AtByte(n int) Pos {
	eol := b.LineBreak()
	for i := range b.Len() {
		size := len(b.Line(i)) + eol
		if n < size {
			return b.Clamp(Pos{i, n})
		}
		n -= size
	}
	return b.End()
}

// Slice returns the text between two positions, with "\n" for line breaks.
func (b *Buffer) Slice(from, to Pos) string {
	from, to = Order(b.Clamp(from), b.Clamp(to))
	if from.Line == to.Line {
		return b.Line(from.Line)[from.Col:to.Col]
	}
	var sb strings.Builder
	sb.WriteString(b.Line(from.Line)[from.Col:])
	for n := from.Line + 1; n < to.Line; n++ {
		sb.WriteByte('\n')
		sb.WriteString(b.Line(n))
	}
	sb.WriteByte('\n')
	sb.WriteString(b.Line(to.Line)[:to.Col])
	return sb.String()
}

// Replace swaps the text between two positions for s and returns the position
// just after the new text. It can be undone.
func (b *Buffer) Replace(from, to Pos, s string) Pos {
	from, to = Order(b.Clamp(from), b.Clamp(to))
	old := b.Slice(from, to)
	if old == s {
		return to
	}
	b.changing()
	b.Begin(from)
	defer b.Commit()
	end := b.splice(from, to, s)

	// Fold typing into one edit rather than keeping one per keystroke. That
	// copies the text so far, so start another once there is a lot of it.
	const enough = 4096
	if n := len(b.open.edits); n > 0 && old == "" {
		last := &b.open.edits[n-1]
		if last.old == "" && len(last.new) < enough && after(last.start, last.new) == from {
			last.new += s
			return end
		}
	}
	b.open.edits = append(b.open.edits, edit{from, old, s})
	return end
}

// Insert adds s at p and returns the position just after it.
func (b *Buffer) Insert(p Pos, s string) Pos { return b.Replace(p, p, s) }

// InsertLines adds whole lines so that the first becomes line number at.
func (b *Buffer) InsertLines(at int, s string) {
	if at >= b.Len() {
		b.Insert(b.End(), "\n"+s)
		return
	}
	b.Insert(Pos{at, 0}, s+"\n")
}

// DeleteLines removes lines first through last. Removing every line leaves a
// single empty one.
func (b *Buffer) DeleteLines(first, last int) {
	switch {
	case last+1 < b.Len():
		b.Replace(Pos{first, 0}, Pos{last + 1, 0}, "")
	case first > 0:
		b.Replace(Pos{first - 1, len(b.Line(first - 1))}, b.End(), "")
	default:
		b.Replace(Pos{}, b.End(), "")
	}
}

// ReplaceLines swaps the lines from first up to end for others. Either may be
// none, but not both.
func (b *Buffer) ReplaceLines(first, end int, with []string) {
	switch s := strings.Join(with, "\n"); {
	case first == end:
		b.InsertLines(first, s)
	case len(with) == 0:
		b.DeleteLines(first, end-1)
	default:
		b.Replace(Pos{first, 0}, Pos{end - 1, len(b.Line(end - 1))}, s)
	}
}

// Become takes on the text of another buffer and how that is stored, as one
// change to undo. It returns the lines that differed, which are the only ones
// it touches. cursor is where undo will return to.
func (b *Buffer) Become(other *Buffer, cursor Pos) []diff.Hunk {
	lines := other.Lines()
	hunks := diff.Lines(b.Lines(), lines)
	b.Begin(cursor)
	defer b.Commit()
	for _, h := range slices.Backward(hunks) {
		b.ReplaceLines(h.OldFrom, h.OldTo, lines[h.NewFrom:h.NewTo])
	}
	b.format = other.format
	return hunks
}

// EndLike makes the text end the way another does, with a line break or without.
func (b *Buffer) EndLike(other *Buffer) { b.noEOL = other.noEOL }

// Same reports whether two buffers would be saved as the same file.
func (b *Buffer) Same(other *Buffer) bool {
	return b.format == other.format && slices.Equal(b.Lines(), other.Lines())
}

func (b *Buffer) changing() {
	if b.BeforeChange != nil {
		b.BeforeChange()
	}
}

func (b *Buffer) splice(from, to Pos, s string) Pos {
	repl := strings.Split(s, "\n")
	n := len(repl) - 1
	end := Pos{from.Line + n, len(repl[n])}
	if n == 0 {
		end.Col += from.Col
	}
	tail := b.Line(to.Line)[to.Col:]
	repl[0] = b.Line(from.Line)[:from.Col] + repl[0]
	repl[n] += tail
	b.lines.Replace(from.Line, to.Line+1, repl...)
	b.version++
	if b.OnChange != nil {
		b.OnChange(Change{from, to, end})
	}
	return end
}

// after returns where s ends if it is placed at p.
func after(p Pos, s string) Pos {
	if n := strings.Count(s, "\n"); n > 0 {
		return Pos{p.Line + n, len(s) - strings.LastIndexByte(s, '\n') - 1}
	}
	return Pos{p.Line, p.Col + len(s)}
}

// Begin starts a change: edits up to the matching Commit are undone together.
// Calls nest, and the outermost pair wins. cursor is where undo will return to.
func (b *Buffer) Begin(cursor Pos) {
	if b.depth == 0 {
		b.open = change{before: cursor, format: b.format}
	}
	b.depth++
}

// Commit ends a change started with Begin.
func (b *Buffer) Commit() {
	if b.depth--; b.depth == 0 {
		b.record()
	}
}

// record makes what has been done since Begin something to undo.
func (b *Buffer) record() {
	if len(b.open.edits) == 0 && b.open.format == b.format {
		return
	}
	if len(b.undo) < b.savedAt {
		b.savedAt = neverSaved // the saved state was undone and is now replaced
	}
	b.changes++
	b.open.id = b.changes
	b.undo = append(b.undo, b.open)
	b.redo = nil
	b.open = change{}
}

// saved notes that the text is now what the file holds. A change that is still
// going on is split in two, so that undo can come back to exactly this.
func (b *Buffer) saved() {
	if n := len(b.open.edits); n > 0 {
		last := b.open.edits[n-1]
		b.record()
		b.open = change{before: after(last.start, last.new), format: b.format}
	}
	b.savedAt = len(b.undo)
}

// Join makes everything that Undo would revert before it gets to the change with
// the given number, or to the start, into a single change. If the text was saved
// on the way, undo still stops there.
func (b *Buffer) Join(number int) {
	first := len(b.undo)
	for first > 0 && b.undo[first-1].id > number {
		first--
	}
	if first < b.savedAt && b.savedAt <= len(b.undo) {
		b.join(first, b.savedAt)
		first++
		b.savedAt = first
	}
	b.join(first, len(b.undo))
}

// join makes one change of the ones from first up to last.
func (b *Buffer) join(first, last int) {
	if last-first < 2 {
		return
	}
	all := b.undo[first:last]
	b.changes++
	one := change{id: b.changes, before: all[0].before, format: all[0].format}
	for _, c := range all {
		one.edits = append(one.edits, c.edits...)
	}
	b.undo = slices.Replace(b.undo, first, last, one)
}

// Undoable returns a number for the change that Undo would revert, which no
// other change to the buffer has, or 0 if there is none.
func (b *Buffer) Undoable() int { return lastID(b.undo) }

// Redoable does the same for the one that Redo would bring back.
func (b *Buffer) Redoable() int { return lastID(b.redo) }

func lastID(all []change) int {
	if len(all) == 0 {
		return 0
	}
	return all[len(all)-1].id
}

// Undo reverts the latest change and returns where the cursor should go.
func (b *Buffer) Undo() (Pos, bool) {
	if len(b.undo) == 0 || b.depth > 0 {
		return Pos{}, false
	}
	b.changing()
	c := b.undo[len(b.undo)-1]
	b.undo = b.undo[:len(b.undo)-1]
	for _, e := range slices.Backward(c.edits) {
		b.splice(e.start, after(e.start, e.new), e.old)
	}
	b.format, c.format = c.format, b.format
	b.redo = append(b.redo, c)
	return b.Clamp(c.before), true
}

// Redo reapplies the latest undone change.
func (b *Buffer) Redo() (Pos, bool) {
	if len(b.redo) == 0 || b.depth > 0 {
		return Pos{}, false
	}
	b.changing()
	c := b.redo[len(b.redo)-1]
	b.redo = b.redo[:len(b.redo)-1]
	for _, e := range c.edits {
		b.splice(e.start, after(e.start, e.old), e.new)
	}
	b.format, c.format = c.format, b.format
	b.undo = append(b.undo, c)
	if len(c.edits) == 0 { // only the way it is stored changed
		return b.Clamp(c.before), true
	}
	return b.Clamp(c.edits[0].start), true
}

const bom = "\ufeff"

func (b *Buffer) decode(data []byte) {
	if rest, ok := bytes.CutPrefix(data, []byte(bom)); ok {
		b.bom, data = true, rest
	}
	// Only call it a CRLF file if every line agrees. Otherwise the stray
	// carriage returns are left in the text, where they are visible.
	if n := bytes.Count(data, []byte("\n")); n > 0 && n == bytes.Count(data, []byte("\r\n")) {
		b.crlf = true
		data = bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
	}
	s, hasEOL := strings.CutSuffix(string(data), "\n")
	b.noEOL = !hasEOL && s != ""
	b.blankLine = hasEOL && s == ""
	b.lines = gap.Of(strings.Split(s, "\n"))
}

// Bytes returns the file contents. An unmodified buffer gives back exactly the
// bytes it was loaded from. Text with nothing left in it becomes an empty file,
// not a blank line.
func (b *Buffer) Bytes() []byte {
	eol := "\n"
	if b.crlf {
		eol = "\r\n"
	}
	var out bytes.Buffer
	if b.bom {
		out.WriteString(bom)
	}
	if b.Len() == 1 && b.Line(0) == "" && !b.blankLine {
		return out.Bytes()
	}
	for i := range b.Len() {
		if i > 0 {
			out.WriteString(eol)
		}
		out.WriteString(b.Line(i))
	}
	if !b.noEOL {
		out.WriteString(eol)
	}
	return out.Bytes()
}
