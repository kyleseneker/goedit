package editor

import "github.com/kyleseneker/goedit/internal/text"

// habit is how code in some language is usually indented.
type habit struct {
	width int  // in spaces, or 0 for tabs
	firm  bool // it isn't a matter of taste, so settings don't change it
}

var habits = map[string]habit{
	"go":         {0, true},
	"make":       {0, true},
	"yaml":       {2, true}, // which doesn't allow tabs, but does any width
	"python":     {4, false},
	"rust":       {4, false},
	"java":       {4, false},
	"javascript": {2, false},
	"json":       {2, false},
	"html":       {2, false},
	"css":        {2, false},
	"ruby":       {2, false},
	"lua":        {2, false},
	"toml":       {2, false},
	"markdown":   {2, false},
}

// chooseIndent decides how to indent a file. What it already does comes first,
// then what the user has asked for, and then what is usual for the language.
func (e *Editor) chooseIndent(f *File) {
	f.TabWidth, f.ShiftWidth, f.ExpandTab = e.TabWidth, e.ShiftWidth, e.ExpandTab
	if f.language != nil {
		h, known := habits[f.language.Name]
		if known && (h.firm || !e.choseTabs) {
			f.ExpandTab = h.width > 0
		}
		if known && h.width > 0 && !e.choseWidth {
			f.ShiftWidth = h.width
		}
		if known && !f.ExpandTab && h.width == 0 {
			f.ShiftWidth = f.TabWidth
		}
	}
	f.detectIndent()
}

// detectIndent adopts the indentation style a file already uses.
func (f *File) detectIndent() {
	tabs, spaces, smallest := 0, 0, 0
	for i := range min(f.Len(), 2000) {
		line := f.Line(i)
		in := text.Indent(line)
		switch {
		case in == "" || len(in) == len(line):
		case in[0] == '\t':
			tabs++
		case len(in) >= 2: // a single space is usually comment alignment
			spaces++
			if smallest == 0 || len(in) < smallest {
				smallest = len(in)
			}
		}
	}
	if tabs > spaces {
		f.ExpandTab = false
		f.ShiftWidth = f.TabWidth
	} else if spaces > tabs {
		f.ExpandTab = true
		if smallest <= 8 {
			f.ShiftWidth = smallest
		}
	}
}
