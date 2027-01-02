package tui

import (
	"github.com/gdamore/tcell/v3"

	"github.com/kyleseneker/goedit/internal/editor"
)

var special = map[tcell.Key]editor.Code{
	tcell.KeyEsc:       editor.Esc,
	tcell.KeyEnter:     editor.Enter,
	tcell.KeyTab:       editor.Tab,
	tcell.KeyBackspace: editor.Backspace,
	tcell.KeyDelete:    editor.Delete,
	tcell.KeyUp:        editor.Up,
	tcell.KeyDown:      editor.Down,
	tcell.KeyLeft:      editor.Left,
	tcell.KeyRight:     editor.Right,
	tcell.KeyHome:      editor.Home,
	tcell.KeyEnd:       editor.End,
	tcell.KeyPgUp:      editor.PageUp,
	tcell.KeyPgDn:      editor.PageDown,
}

// ctrlAliases are the combinations that older terminals can't tell apart from
// a key of their own, so newer ones are made to agree.
var ctrlAliases = map[string]editor.Code{
	"i": editor.Tab, "m": editor.Enter, "[": editor.Esc,
}

// translate turns a terminal key event into editor keys. Keys that mean
// nothing to the editor give none.
func translate(ev *tcell.EventKey) []editor.Key {
	if !ev.Pressed() {
		return nil
	}
	k, ctrl := ev.Key(), ev.Modifiers()&tcell.ModCtrl != 0
	if code, ok := special[k]; ok {
		return []editor.Key{editor.Special(code, ctrl, ev.Modifiers()&tcell.ModShift != 0)}
	}
	s := ev.Str()
	switch {
	case k >= tcell.KeyCtrlA && k <= tcell.KeyCtrlZ:
		s, ctrl = string(rune('a'+k-tcell.KeyCtrlA)), true
	case k != tcell.KeyRune || s == "":
		return nil
	}
	key := editor.Key{Text: s, Ctrl: ctrl}
	if code, ok := ctrlAliases[s]; ok && ctrl {
		key = editor.Key{Code: code}
	}
	// Alt+x and Esc followed quickly by x look the same to a terminal, and in
	// a modal editor the second is far more likely.
	if ev.Modifiers()&tcell.ModAlt != 0 {
		return []editor.Key{{Code: editor.Esc}, key}
	}
	return []editor.Key{key}
}
