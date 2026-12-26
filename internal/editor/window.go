package editor

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	"github.com/kyleseneker/goedit/internal/buffer"
)

// pane is a rectangle of the screen. It is either a window showing a file, or
// divided into smaller panes that lie side by side or one above the other.
type pane struct {
	view   *View // nil if divided
	parent *pane
	kids   []*pane
	beside bool // the kids lie side by side
	share  int  // how much of its parent it takes, compared to its siblings; 0 for all of them if that's equal

	x, y, w, h int
}

// Window describes a window to whatever is drawing it. The bottom row belongs
// to its status bar.
type Window struct {
	View       *View
	X, Y, W, H int
	Focused    bool
}

// each calls f for every window, from top left to bottom right.
func (p *pane) each(f func(*pane)) {
	if p.view != nil {
		f(p)
	}
	for _, k := range p.kids {
		k.each(f)
	}
}

func (e *Editor) windows() []*pane {
	var all []*pane
	e.root.each(func(p *pane) { all = append(all, p) })
	return all
}

// Windows returns the windows on screen.
func (e *Editor) Windows() []Window {
	var all []Window
	for _, p := range e.windows() {
		all = append(all, Window{p.view, p.x, p.y, p.w, p.h, p == e.focus})
	}
	return all
}

// place gives a pane its rectangle and divides that among its kids. Panes side
// by side have a column between them.
func (p *pane) place(x, y, w, h int) {
	p.x, p.y, p.w, p.h = x, y, w, h
	for i, n := range p.divide() {
		if p.beside {
			p.kids[i].place(x, y, n-1, h)
			x += n
		} else {
			p.kids[i].place(x, y, w, n)
			y += n
		}
	}
}

// divide returns how much of a pane each of its kids gets. That goes by their
// shares, but none gets less than it needs if there is enough for all.
func (p *pane) divide() []int {
	sizes, shares := make([]int, len(p.kids)), make([]int, len(p.kids))
	room, all := p.size(p.beside), 0
	for i, k := range p.kids {
		shares[i] = k.share
		all += k.share
	}
	if all == 0 {
		for i := range shares {
			shares[i] = 1
		}
		all = len(shares)
	}
	enough := p.least(p.beside) <= room
	for settled := false; !settled; {
		settled = true
		before := 0
		for i, share := range shares {
			if share > 0 {
				sizes[i] = (before+share)*room/all - before*room/all
				before += share
			}
		}
		for i, k := range p.kids {
			if least := k.least(p.beside); enough && sizes[i] < least {
				// Give it that much, and divide the rest among the others.
				sizes[i], settled = least, false
				room -= least
				all -= shares[i]
				shares[i] = 0
			}
		}
	}
	return sizes
}

// even gives the kids of a pane the same space.
func (p *pane) even() {
	for _, k := range p.kids {
		k.share = 0
	}
}

// size returns how much room a pane takes in its parent, one way or the other.
func (p *pane) size(beside bool) int {
	if beside {
		return p.w + 1
	}
	return p.h
}

// least returns the smallest size that a pane may get.
func (p *pane) least(beside bool) int {
	if p.view != nil && beside {
		return minWidth + 1
	} else if p.view != nil {
		return minHeight
	}
	n := 0
	for _, k := range p.kids {
		if p.beside == beside {
			n += k.least(beside)
		} else {
			n = max(n, k.least(beside))
		}
	}
	return n
}

// resize makes the current window wider or higher, or the opposite. The ones
// after it give or get the space, then the ones before.
func (e *Editor) resize(beside bool, by int) {
	p := e.focus
	for p.parent != nil && p.parent.beside != beside {
		p = p.parent
	}
	if p.parent == nil {
		e.fail("")
		return
	}
	kids := p.parent.kids
	for _, k := range kids {
		k.share = k.size(beside)
	}
	i := slices.Index(kids, p)
	others := slices.Clone(kids[i+1:])
	for _, k := range slices.Backward(kids[:i]) {
		others = append(others, k)
	}
	was := p.share
	if by < 0 {
		n := min(-by, max(0, p.share-p.least(beside)))
		p.share -= n
		others[0].share += n
	}
	for _, k := range others {
		n := max(0, min(by, k.share-k.least(beside)))
		k.share -= n
		p.share += n
		by -= n
	}
	if p.share == was {
		e.fail("")
	}
	e.arrange()
}

// evenOut is "Ctrl-W =", which gives all the windows the same space.
func (e *Editor) evenOut() {
	var even func(*pane)
	even = func(p *pane) {
		p.even()
		for _, k := range p.kids {
			even(k)
		}
	}
	even(e.root)
	e.arrange()
}

// copy returns a copy of a pane and all that is in it.
func (p *pane) copy() *pane {
	c := *p
	c.kids = nil
	for _, k := range p.kids {
		k = k.copy()
		k.parent = &c
		c.kids = append(c.kids, k)
	}
	return &c
}

// rearrange runs f, which changes how the screen is divided. If that leaves
// too little room for a window, everything stays as it was. It reports whether
// there was room.
func (e *Editor) rearrange(f func()) bool {
	before, focus := e.root.copy(), slices.Index(e.windows(), e.focus)
	f()
	fits := e.root.least(true) <= e.width+1 && e.root.least(false) <= e.height
	if !fits {
		e.root = before
		e.focus = e.windows()[focus]
		e.fail("Not enough room")
	}
	e.arrange()
	return fits
}

// moveToEdge puts the current window along one side of the screen.
func (e *Editor) moveToEdge(beside, first bool) {
	if e.root.view != nil {
		e.fail("")
		return
	}
	e.rearrange(func() { e.attach(e.detach(e.focus), beside, first) })
}

// attach puts a window along one side of the screen, and goes to it.
func (e *Editor) attach(p *pane, beside, first bool) {
	moved := &pane{view: p.view}
	if e.root.view != nil || e.root.beside != beside {
		old := e.root
		e.root = &pane{beside: beside, kids: []*pane{old}}
		old.parent = e.root
	}
	moved.parent = e.root
	at := len(e.root.kids)
	if first {
		at = 0
	}
	e.root.kids = slices.Insert(e.root.kids, at, moved)
	e.root.even()
	e.focus = moved
}

// arrange lays out the windows and makes sure each shows its cursor.
func (e *Editor) arrange() {
	e.root.place(0, 0, e.width, e.height)
	for _, p := range e.windows() {
		v := p.view
		v.clampCursor(p == e.focus && e.mode != Normal)
		v.Gutter = e.gutterFor(v, p.w)
		v.width, v.height, v.wrap = max(1, p.w-v.Gutter), max(1, p.h-1), e.Wrap
		v.scroll(3)
	}
}

// gutterFor returns the space for line numbers, or 0 if they are off or the
// window is too narrow to spare it.
func (e *Editor) gutterFor(v *View, w int) int {
	if !e.Number && !e.RelativeNumber {
		return 0
	}
	g := max(3, len(strconv.Itoa(v.Len()))) + 1
	if w < g+10 {
		return 0
	}
	return g
}

// The smallest window worth having.
const (
	minWidth  = 5
	minHeight = 2
)

// split divides the current window, giving the new half the same view. It
// reports whether there was room.
func (e *Editor) split(beside bool) bool {
	return e.rearrange(func() { e.divideWindow(beside) })
}

func (e *Editor) divideWindow(beside bool) {
	old := e.focus
	added := &pane{view: old.view.copy()}
	parent := old.parent
	if parent == nil || parent.beside != beside {
		// Turn the window into a divided pane that holds it.
		moved := &pane{view: old.view}
		old.view, old.beside = nil, beside
		old.kids = []*pane{moved}
		moved.parent = old
		parent, old = old, moved
	}
	added.parent = parent
	parent.kids = slices.Insert(parent.kids, slices.Index(parent.kids, old), added)
	parent.even()
	e.focus = added
}

// closeWindow removes the current window. Its file stays open. It reports
// false if this is the only window.
func (e *Editor) closeWindow() bool {
	if e.root.view != nil {
		return false
	}
	v := e.detach(e.focus).view
	v.parked = v
	e.arrange()
	return true
}

// detach takes a window off the screen, goes to the one next to it, and
// returns it. It can't be the only one.
func (e *Editor) detach(p *pane) *pane {
	parent := p.parent
	i := slices.Index(parent.kids, p)
	parent.kids = slices.Delete(parent.kids, i, i+1)
	parent.even()
	next := parent.kids[min(i, len(parent.kids)-1)]
	if len(parent.kids) == 1 {
		parent.absorb(next)
		next = parent
	}
	e.focus = nil
	next.each(func(w *pane) {
		if e.focus == nil {
			e.focus = w
		}
	})
	return p
}

// absorb makes a pane take the place of its only remaining kid.
func (p *pane) absorb(kid *pane) {
	p.view, p.kids, p.beside = kid.view, kid.kids, kid.beside
	home := p
	if up := p.parent; up != nil && p.view == nil && up.beside == p.beside {
		// Divided the same way as the pane around it, so hand the kids over.
		// Otherwise they would share one space where the others each have one.
		i := slices.Index(up.kids, p)
		up.kids = slices.Replace(up.kids, i, i+1, p.kids...)
		up.even()
		home = up
	}
	for _, k := range p.kids {
		k.parent = home
	}
}

// focusOn moves to another window.
func (e *Editor) focusOn(p *pane) {
	if e.selecting() {
		e.stopVisual()
	}
	e.focus = p
}

// neighbor returns the window next to the current one, on a level with the
// cursor, or nil if there is none that way.
func (e *Editor) neighbor(direction string) *pane {
	p, v := e.focus, e.View()
	x, y := v.CursorAt()
	x, y = x+p.x+v.Gutter, y+p.y
	switch direction {
	case "h":
		x = p.x - 2
	case "l":
		x = p.x + p.w + 1
	case "k":
		y = p.y - 1
	case "j":
		y = p.y + p.h
	}
	for _, w := range e.windows() {
		if x >= w.x && x <= w.x+w.w && y >= w.y && y < w.y+w.h {
			return w
		}
	}
	return nil
}

// windowActions returns the commands that start with Ctrl-W. The second key
// works whether or not Ctrl is still held down.
func windowActions() map[string]action {
	keys := map[string]func(*Editor){
		"s": func(e *Editor) { e.split(false) },
		"v": func(e *Editor) { e.split(true) },
		"c": func(e *Editor) { e.Execute("close") },
		"q": func(e *Editor) { e.Execute("q") },
		"o": func(e *Editor) { e.Execute("only") },
		"f": (*Editor).goToFileBeside,
		"n": func(e *Editor) { e.Execute("new") },
		"w": func(e *Editor) { e.cycleWindow(1) },
		"p": func(e *Editor) { e.cycleWindow(-1) },
	}
	all := map[string]action{}
	add := func(key string, f func(*Editor)) {
		all["<C-w>"+key] = action{run: func(e *Editor, _ *View, _ command) { f(e) }}
	}
	for name, others := range map[string][]string{
		"h": {"<Left>", "<BS>"}, // terminals send Ctrl-H as Backspace
		"j": {"<Down>"}, "k": {"<Up>"}, "l": {"<Right>"},
	} {
		keys[name] = func(e *Editor) { e.moveWindow(name) }
		for _, o := range others {
			add(o, keys[name])
		}
	}
	for name, f := range keys {
		add(name, f)
		add("<C-"+name+">", f)
	}
	add("=", (*Editor).evenOut)
	add("H", func(e *Editor) { e.moveToEdge(true, true) })
	add("J", func(e *Editor) { e.moveToEdge(false, false) })
	add("K", func(e *Editor) { e.moveToEdge(false, true) })
	add("L", func(e *Editor) { e.moveToEdge(true, false) })
	// With a count, "_" and "|" ask for that many rows or columns of text.
	const most = 1 << 20
	for name, f := range map[string]func(e *Editor, v *View, c command){
		"+": func(e *Editor, _ *View, c command) { e.resize(false, c.times()) },
		"-": func(e *Editor, _ *View, c command) { e.resize(false, -c.times()) },
		">": func(e *Editor, _ *View, c command) { e.resize(true, c.times()) },
		"<": func(e *Editor, _ *View, c command) { e.resize(true, -c.times()) },
		"_": func(e *Editor, _ *View, c command) { e.resize(false, cmp.Or(c.count, most)+1-e.focus.h) },
		"|": func(e *Editor, _ *View, c command) { e.resize(true, cmp.Or(c.count, most)-e.focus.w) },
	} {
		all["<C-w>"+name] = action{run: f}
	}
	return all
}

func (e *Editor) moveWindow(direction string) {
	w := e.neighbor(direction)
	if w == nil {
		e.fail("")
		return
	}
	e.focusOn(w)
}

func (e *Editor) cycleWindow(by int) {
	all := e.windows()
	i := slices.Index(all, e.focus) + by
	e.focusOn(all[(i+len(all))%len(all)])
}

// splitCommand handles ":split" and ":vsplit", which can also open a file.
func splitCommand(beside bool) func(*Editor, *View, exCommand) {
	return func(e *Editor, _ *View, x exCommand) {
		if e.split(beside) && strings.TrimSpace(x.arg) != "" {
			edit(e, e.View(), x)
		}
	}
}

// newCommand handles ":new" and ":vnew", which open an empty file or the one
// that they name.
func newCommand(beside bool) func(*Editor, *View, exCommand) {
	return func(e *Editor, v *View, x exCommand) {
		if strings.TrimSpace(x.arg) != "" {
			splitCommand(beside)(e, v, x)
		} else if e.split(beside) {
			e.add(buffer.New(""))
		}
	}
}

func closeCommand(e *Editor, _ *View, _ exCommand) {
	if !e.closeWindow() {
		e.fail("This is the only window")
	}
}

func onlyCommand(e *Editor, _ *View, _ exCommand) {
	for _, w := range e.windows() {
		if w != e.focus {
			w.view.parked = w.view
		}
	}
	e.root = &pane{view: e.View()}
	e.focus = e.root
}
