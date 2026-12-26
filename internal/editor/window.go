package editor

import (
	"slices"
	"strconv"
	"strings"
)

// pane is a rectangle of the screen. It is either a window showing a file, or
// divided into smaller panes that lie side by side or one above the other.
type pane struct {
	view   *View // nil if divided
	parent *pane
	kids   []*pane
	beside bool // the kids lie side by side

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

// place gives a pane its rectangle and divides it evenly among its kids. Panes
// side by side have a column between them.
func (p *pane) place(x, y, w, h int) {
	p.x, p.y, p.w, p.h = x, y, w, h
	n := len(p.kids)
	for i, k := range p.kids {
		if p.beside {
			from, to := i*(w+1)/n, (i+1)*(w+1)/n
			k.place(x+from, y, to-from-1, h)
		} else {
			from, to := i*h/n, (i+1)*h/n
			k.place(x, y+from, w, to-from)
		}
	}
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
	old := e.focus
	if beside && (old.w-1)/2 < minWidth || !beside && old.h/2 < minHeight {
		e.fail("Not enough room")
		return false
	}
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
	e.focus = added
	e.arrange()
	return true
}

// closeWindow removes the current window. Its file stays open. It reports
// false if this is the only window.
func (e *Editor) closeWindow() bool {
	p := e.focus
	parent := p.parent
	if parent == nil {
		return false
	}
	p.view.parked = p.view
	i := slices.Index(parent.kids, p)
	parent.kids = slices.Delete(parent.kids, i, i+1)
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
	e.arrange()
	return true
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
