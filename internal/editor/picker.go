package editor

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/kyleseneker/goedit/internal/buffer"
	"github.com/kyleseneker/goedit/internal/fuzzy"
	"github.com/kyleseneker/goedit/internal/project"
	"github.com/kyleseneker/goedit/internal/regex"
	"github.com/kyleseneker/goedit/internal/text"
)

// Picker is a list to choose from by typing part of what you want.
type Picker struct {
	Title string
	input prompt

	all    []choice
	found  []int // positions in all, best first
	chosen int   // position in found
	top    int   // the first one shown

	// search, if set, gets the choices anew each time the text changes,
	// instead of narrowing down the ones there are.
	search func(query string)
	cancel context.CancelFunc // stops the work going on in the background
	busy   bool
	again  func() // starts that work over
	eager  string // the key that chooses the first one as soon as it is there

	preview *File // the last file loaded for a preview

	// accept, if set, makes this a list to agree to as a whole. The choices are
	// only there to look at, and nothing can be typed. note says what it does.
	accept func()
	note   string

	ordered bool // matches that are equally good stay in order, or else the shortest comes first

	places bool                // the choices are places, to go through one by one with ]q
	fresh  bool                // none of them was gone to yet
	in     map[*File]*placeSet // the ones in a file, once it changes; ask at where one is
}

// choice is something to choose in a picker.
type choice struct {
	text string
	at   []int  // what to pick out in the text, if not what was typed
	run  func() // what choosing it does, or nil to go to the place below

	apart bool   // it goes in a window of its own
	plain bool   // it is only there to read
	about string // what to say about the place, if not the text

	show     *File  // what to show beside the list, or nil to go by path
	path     string // a file to show beside the list; may be ""
	from, to buffer.Pos
	placed   bool // from and to mean something
}

func (c *choice) isIn(f *File) bool {
	if c.show != nil {
		return c.show == f
	}
	return samePath(c.path, f.Path)
}

// pick opens a picker.
func (e *Editor) pick(title string, all []choice) *Picker {
	e.picker = newPicker(title, all)
	return e.picker
}

func newPicker(title string, all []choice) *Picker {
	p := &Picker{Title: title, all: all, cancel: func() {}}
	p.filter()
	return p
}

// pickPlace opens a picker of places, which can be gone through afterwards
// without opening it again.
func (e *Editor) pickPlace(title string, all []choice) *Picker {
	p := e.pick(title, all)
	p.places = true
	return p
}

func (p *Picker) filter() {
	p.found = fuzzy.Filter(p.query(), len(p.all), !p.ordered, func(i int) string { return p.all[i].text })
	p.chosen, p.top = 0, 0
}

// query returns what the choices have to match.
func (p *Picker) query() string {
	if p.search != nil || p.accept != nil {
		return ""
	}
	return p.input.text
}

// Input returns the text typed so far and the cursor's byte offset in it.
func (p *Picker) Input() (s string, cursor int) { return p.input.text, p.input.cursor }

// Note returns what to show in place of the text, if none can be typed.
func (p *Picker) Note() string { return p.note }

// Count returns how many choices match, out of how many, and whether more may
// be on their way.
func (p *Picker) Count() (found, all int, busy bool) { return len(p.found), len(p.all), p.busy }

// PickerRow is a line of a picker's list, with the offsets of characters to pick out.
type PickerRow struct {
	Text   string
	At     []int
	Chosen bool
}

// Rows returns the part of the list to show in the given height.
func (p *Picker) Rows(height int) []PickerRow {
	p.top = max(min(p.top, p.chosen), p.chosen-height+1, 0)
	var rows []PickerRow
	for i := p.top; i < min(p.top+height, len(p.found)); i++ {
		c := p.all[p.found[i]]
		if c.at == nil {
			_, c.at, _ = fuzzy.Match(p.query(), c.text)
		}
		rows = append(rows, PickerRow{c.text, c.at, i == p.chosen})
	}
	return rows
}

// Picker returns the list being shown, or nil.
func (e *Editor) Picker() *Picker { return e.picker }

func (e *Editor) pickerKey(k Key) {
	p := e.picker
	p.eager = ""
	before := p.input.text
	if p.accept == nil && e.typeInto(&p.input, k) {
		p.typed(before)
		return
	}
	switch key := k.bare().String(); key {
	case "<Esc>":
		e.closePicker()
	case "<Enter>", "<C-v>", "<C-s>":
		if p.accept != nil {
			if key == "<Enter>" {
				e.picker = nil
				p.accept()
			}
			return
		}
		if p.busy && p.chosen == 0 { // what is there now, if anything, isn't what was asked for
			p.eager = key
			return
		}
		if p.chosen < len(p.found) && p.all[p.found[p.chosen]].plain {
			return
		}
		e.closePicker()
		if p.chosen < len(p.found) {
			if p.places {
				e.results, p.fresh = p, false
			}
			e.choose(p.at(p.chosen), key)
		}
	case "<Up>", "<C-p>", "<C-k>":
		p.move(-1)
	case "<Down>", "<C-n>", "<C-j>", "<Tab>":
		p.move(1)
	case "<PageUp>", "<C-b>":
		p.move(-10)
	case "<PageDown>", "<C-f>":
		p.move(10)
	default:
		if p.accept != nil {
			return
		}
		p.input.edit(k)
		p.typed(before)
	}
}

// typed follows up on what may have changed the text.
func (p *Picker) typed(before string) {
	switch {
	case p.input.text == before:
	case p.search != nil:
		p.search(p.input.text)
	default:
		p.filter()
	}
}

// move goes up or down the list, and from one end round to the other.
func (p *Picker) move(by int) {
	last := len(p.found) - 1
	switch to := p.chosen + by; {
	case by == 1 && to > last:
		p.chosen = 0
	case by == -1 && to < 0:
		p.chosen = max(0, last)
	default:
		p.chosen = max(0, min(to, last))
	}
}

func (e *Editor) closePicker() {
	if e.picker.accept != nil { // it won't be true for long
		e.picker = nil
		e.info("Nothing was changed")
		return
	}
	e.picker.cancel()
	e.picked, e.picker = e.picker, nil
}

func (e *Editor) pickAgain() {
	if e.picked == nil {
		e.fail("No list to go back to")
		return
	}
	e.picker = e.picked
	if e.picker.busy { // it was closed before it had everything
		e.picker.again()
	}
}

// nextResult goes to the next or previous place in the last list that one was
// chosen from, and round again at the ends.
func nextResult(dir int) func(*Editor, *View, command) {
	return func(e *Editor, _ *View, c command) {
		var places []int // positions in what was found
		p := e.results
		if p != nil {
			for i, at := range p.found {
				if !p.all[at].plain {
					places = append(places, i)
				}
			}
		}
		n := len(places)
		if n == 0 {
			e.fail("No results to go through")
			return
		}
		at, on := slices.BinarySearch(places, p.chosen)
		if dir > 0 && (p.fresh || !on) {
			at-- // so that the next one is the first to come
		}
		at = ((at+dir*c.times())%n + n) % n
		p.chosen, p.fresh = places[at], false
		to := p.at(p.chosen)
		opened := e.opened(to.path) != nil
		e.choose(to, "<Enter>")
		if !e.failed && (opened || len(e.rescues(e.View().File)) == 0) { // or else there is something more important to say
			e.info(fmt.Sprintf("%d of %d: %s", at+1, n, strings.TrimSpace(cmp.Or(to.about, to.text))))
		}
	}
}

// lists returns every list that is still of use, each of them once.
func (e *Editor) lists() []*Picker {
	var all []*Picker
	for _, p := range []*Picker{e.results, e.picked, e.picker} {
		if p != nil && !slices.Contains(all, p) {
			all = append(all, p)
		}
	}
	return all
}

// changed keeps the places in a file pointing at the same text.
func (p *Picker) changed(f *File, c buffer.Change) {
	if !p.places {
		return
	}
	s := p.in[f]
	if s == nil {
		var in []*choice
		for i := range p.all {
			if one := &p.all[i]; one.placed && one.isIn(f) {
				in = append(in, one)
			}
		}
		if s = newPlaceSet(in); p.in == nil {
			p.in = map[*File]*placeSet{}
		}
		p.in[f] = s
	}
	s.changed(c)
}

// at returns the nth choice that was found, with its place where it is by now.
func (p *Picker) at(n int) choice {
	for _, s := range p.in {
		s.settle()
	}
	return p.all[p.found[n]]
}

// fill gives a picker other choices.
func (p *Picker) fill(all []choice) {
	p.all, p.in = all, nil
	p.filter()
}

// choose acts on a choice, in a new window if that is what key asks for.
func (e *Editor) choose(c choice, key string) {
	if key == "<Enter>" && c.apart {
		e.splitForHelp()
	} else if key != "<Enter>" && !e.split(key == "<C-v>") {
		return
	}
	switch {
	case c.run != nil:
		c.run()
	case c.show != nil:
		e.leaveFor(func() bool { return e.goIntoFile(c.show, c.from) })
	case c.placed:
		e.goTo(c.path, c.from)
	default:
		e.View().addJump()
		if err := e.Open(c.path); err != nil {
			e.fail("Can't open " + c.path + ": " + err.Error())
		}
	}
}

// root returns the project's directory, relative to the current one.
func root() string {
	here, _ := os.Getwd() // if this fails, "" serves as well
	rel, _ := filepath.Rel(here, project.Root(here))
	return rel
}

// fetch fills a picker with choices found in the background, replacing any
// that are still being looked for.
func (e *Editor) fetch(p *Picker, find func(context.Context) []choice) {
	p.cancel()
	ctx, cancel := context.WithCancel(context.Background())
	p.cancel, p.busy = cancel, true
	p.again = func() { e.fetch(p, find) }
	e.background(func() func() {
		all := find(ctx)
		return func() {
			if ctx.Err() != nil {
				return
			}
			cancel()
			e.arrived(p, all)
		}
	})
}

// arrived gives a picker the choices that it was waiting for.
func (e *Editor) arrived(p *Picker, all []choice) {
	p.busy = false
	p.fill(all)
	key := p.eager
	if p.eager = ""; key != "" && p == e.picker && len(p.found) > 0 {
		e.pickerKey(ParseKeys(key)[0])
	}
}

// titled names a list after the directory that it is about.
func titled(what, dir string) string {
	full, _ := filepath.Abs(dir)
	return what + " in " + filepath.Base(full)
}

func (e *Editor) pickFile(dir string) {
	e.fetch(e.pick(titled("Files", dir), nil), func(ctx context.Context) []choice {
		var all []choice
		for _, path := range project.Files(ctx, dir) {
			all = append(all, choice{text: path, path: tidy(filepath.Join(dir, path))})
		}
		return all
	})
}

func (e *Editor) pickOpenFile() {
	var all []choice
	for _, f := range e.files {
		s := f.Name()
		if f.Modified() {
			s += " +"
		}
		all = append(all, choice{text: s, path: f.Path, run: func() {
			if slices.Contains(e.files, f) { // not if it was closed since
				e.View().addJump()
				e.showFile(f)
			}
		}})
	}
	e.pick("Open files", all)
}

// unsaved returns the text of the files in a directory that have changes to
// save, under their paths in there. Those that aren't on disk at all yet are in
// added as well.
func (e *Editor) unsaved(dir string) (texts map[string]string, added []string) {
	texts, dir = map[string]string{}, realPath(dir)
	for _, f := range e.files {
		if f.Path == "" || !f.Modified() {
			continue
		}
		path, err := filepath.Rel(dir, f.realPath())
		if err != nil || !filepath.IsLocal(path) {
			continue
		}
		path = filepath.ToSlash(path)
		texts[path] = f.Slice(buffer.Pos{}, f.lineEnd(f.Len()-1))
		if f.IsNew() {
			added = append(added, path)
		}
	}
	return texts, added
}

// maxHits is more lines than anyone would read through.
const maxHits = 2000

// pickText searches the project as the pattern is typed.
func (e *Editor) pickText(pattern string) {
	dir := root()
	files := sync.OnceValue(func() []string { return project.Files(context.Background(), dir) })
	p := e.pickPlace(titled("Search", dir), nil)
	p.search = func(s string) {
		if s == "" {
			p.cancel()
			p.busy = false
			p.fill(nil)
			return
		}
		e.sought = s
		re, err := compile(s)
		if err != nil { // probably not finished yet
			valid := string([]rune(s)) // in which a byte that isn't UTF-8 matches any other such byte
			re = regex.MustCompile(regexp.QuoteMeta(valid))
		}
		unsaved, added := e.unsaved(dir)
		e.fetch(p, func(ctx context.Context) []choice {
			var all []choice
			names := files()
			added = slices.DeleteFunc(added, func(s string) bool { return slices.Contains(names, s) })
			for _, h := range project.Search(ctx, dir, append(added, names...), unsaved, re, maxHits) {
				c := found(h.Path, h.Line, h.Text, span{from: buffer.Pos{Line: h.Line, Col: h.Start}, to: buffer.Pos{Line: h.Line, Col: h.End}})
				c.path = tidy(filepath.Join(dir, h.Path))
				all = append(all, c)
			}
			return all
		})
	}
	if pattern != "" {
		p.input.insert(pattern)
		p.search(pattern)
	}
}

// maxShown is how much of a line is kept to show. Some files are a single one.
const maxShown = 2000

// found returns a choice for something in a line of a file, which it picks out.
func found(name string, n int, line string, s span) choice {
	if len(line) > maxShown {
		line = strings.ToValidUTF8(line[:maxShown], "")
	}
	where := fmt.Sprintf("%s:%d: ", name, n+1)
	shift, end := len(where)-len(text.Indent(line)), len(line)
	if s.to.Line == n {
		end = min(end, s.to.Col)
	}
	at := []int{}
	for i := max(s.from.Col+shift, len(where)); i < end+shift; i++ {
		at = append(at, i)
	}
	return choice{text: where + strings.TrimSpace(line), at: at, placed: true, from: s.from, to: s.to}
}

func (e *Editor) pickWord() {
	pattern, _ := e.View().wordPattern()
	if pattern == "" {
		e.fail(noWord)
		return
	}
	e.pickText(pattern)
}

// maxPreview is the largest file worth loading just for a look.
const maxPreview = 1 << 20

// Preview returns the file that goes with the current choice, set up for a
// window of the given size, and the range to point out in it. It returns nil
// if there is nothing to show.
func (e *Editor) Preview(width, height int) (v *View, from, to buffer.Pos) {
	p := e.picker
	if p.chosen >= len(p.found) {
		return nil, from, to
	}
	c := p.at(p.chosen)
	f := c.show
	if f == nil {
		f = e.previewOf(c.path)
	}
	if f == nil {
		return nil, from, to
	}
	v = &View{File: f, width: width, height: height, wrap: c.apart}
	if c.placed {
		v.moveTo(c.from)
		v.cursorAtRow(height / 2)
	}
	return v, c.from, c.to
}

func (e *Editor) previewOf(path string) *File {
	if path == "" {
		return nil
	}
	if f := e.opened(path); f != nil {
		return f
	}
	if f := e.picker.preview; f != nil && f.Path == path {
		return f
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxPreview {
		return nil
	}
	b, err := buffer.Load(path)
	if err != nil || bytes.IndexByte(b.Bytes(), 0) >= 0 {
		return nil
	}
	e.picker.preview = e.newFile(b)
	return e.picker.preview
}
