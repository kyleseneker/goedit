package tui

import (
	"testing"

	"github.com/gdamore/tcell/v3"
)

func TestTranslate(t *testing.T) {
	tests := []struct {
		name string
		ev   *tcell.EventKey
		want string // in Vim notation; "" for no key at all
	}{
		{"letter", tcell.NewEventKey(tcell.KeyRune, "a", 0), "a"},
		{"accent", tcell.NewEventKey(tcell.KeyRune, "é", 0), "é"},
		{"space", tcell.NewEventKey(tcell.KeyRune, " ", 0), " "},
		{"arrow", tcell.NewEventKey(tcell.KeyUp, "", 0), "<Up>"},
		{"arrow with Shift", tcell.NewEventKey(tcell.KeyUp, "", tcell.ModShift), "<S-Up>"},
		{"arrow with Ctrl", tcell.NewEventKey(tcell.KeyLeft, "", tcell.ModCtrl), "<C-Left>"},
		{"arrow with both", tcell.NewEventKey(tcell.KeyRight, "", tcell.ModCtrl|tcell.ModShift), "<C-Right>"},
		{"arrow with Ctrl, which does nothing", tcell.NewEventKey(tcell.KeyUp, "", tcell.ModCtrl), "<Up>"},
		{"Backspace with Shift", tcell.NewEventKey(tcell.KeyBackspace, "", tcell.ModShift), "<BS>"},
		{"Escape", tcell.NewEventKey(tcell.KeyEsc, "", 0), "<Esc>"},
		{"Backspace", tcell.NewEventKey(tcell.KeyBackspace, "", 0), "<BS>"},
		{"other Backspace", tcell.NewEventKey(tcell.KeyBackspace2, "", 0), "<BS>"},
		{"Ctrl letter", tcell.NewEventKey(tcell.KeyCtrlR, "", tcell.ModCtrl), "<C-r>"},
		{"Ctrl letter, newer style", tcell.NewEventKeyEx(tcell.KeyRune, "r", tcell.ModCtrl, true, 0, 1), "<C-r>"},
		{"Ctrl-I is Tab", tcell.NewEventKey(tcell.KeyCtrlI, "", tcell.ModCtrl), "<Tab>"},
		{"Ctrl-[ is Escape", tcell.NewEventKey(tcell.KeyRune, "[", tcell.ModCtrl), "<Esc>"},
		{"Ctrl-^", tcell.NewEventKey(tcell.KeyRune, "^", tcell.ModCtrl), "<C-^>"},
		{"Ctrl-]", tcell.NewEventKey(tcell.KeyRune, "]", tcell.ModCtrl), "<C-]>"},
		{"Ctrl-6, newer style", tcell.NewEventKeyEx(tcell.KeyRune, "6", tcell.ModCtrl, true, 0, 1), "<C-6>"},
		{"Alt letter is Escape first", tcell.NewEventKey(tcell.KeyRune, "j", tcell.ModAlt), "<Esc>j"},
		{"function key", tcell.NewEventKey(tcell.KeyF1, "", 0), ""},
		{"release", tcell.NewEventKeyEx(tcell.KeyRune, "a", 0, false, 0, 1), ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ""
			for _, k := range translate(tt.ev) {
				got += k.String()
			}
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}
