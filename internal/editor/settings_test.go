package editor

import "testing"

func TestSettings(t *testing.T) {
	tests := []struct {
		arg     string
		message string
		isError bool
		check   func(*Editor) bool // nil if only the message matters
	}{
		{"nonumber", "", false, func(e *Editor) bool { return !e.Number }},
		{"nonu number", "", false, func(e *Editor) bool { return e.Number }},
		{"rnu", "", false, func(e *Editor) bool { return e.RelativeNumber }},
		{"nohls", "", false, func(e *Editor) bool { return !e.HighlightFound }},
		{"nosyntax", "", false, func(e *Editor) bool { return !e.Syntax }},
		{"ft=go", "", false, func(e *Editor) bool { return e.View().language.Name == "go" }},
		{"clipboard", "", false, func(e *Editor) bool { return e.Clipboard }},
		{"expandtab", "", false, func(e *Editor) bool { return e.ExpandTab && e.View().ExpandTab }},
		{"ts=8", "", false, func(e *Editor) bool { return e.TabWidth == 8 && e.View().TabWidth == 8 }},
		{"sw=2", "", false, func(e *Editor) bool { return e.ShiftWidth == 2 && e.View().ShiftWidth == 2 }},

		{"nu?", "nu", false, nil},
		{"rnu?", "nornu", false, nil},
		{"et?", "noet", false, nil},
		{"ts?", "ts=4", false, nil},
		{"shiftwidth", "shiftwidth=4", false, nil},
		{"filetype", "filetype=text", false, nil},
		{"filetype=sql ft?", "ft=sql", false, nil},

		{"", "Usage: :set number, :set nonumber, :set tabstop=8", true, nil},
		{"zap", "Unknown setting: zap", true, nil},
		{"nozap", "Unknown setting: nozap", true, nil},
		{"zap?", "Unknown setting: zap", true, nil},
		{"number=3", "Unknown setting: number=3", true, nil},
		{"ts=0", "ts must be a number from 1 to 32", true, nil},
		{"ts=99", "ts must be a number from 1 to 32", true, nil},
		{"ts=x", "ts must be a number from 1 to 32", true, nil},
		{"ft=zap", "Unknown file type: zap", true, nil},
		{"zap nonumber", "Unknown setting: zap", true, func(e *Editor) bool { return e.Number }},
	}
	for _, tt := range tests {
		t.Run(tt.arg, func(t *testing.T) {
			e := open(t, "a")
			e.Number = true
			typeKeys(e, ":set "+tt.arg+"<Enter>")
			msg, isError := e.Message()
			if isError != tt.isError || msg != tt.message {
				t.Errorf("got message %q (error %v), want %q", msg, isError, tt.message)
			}
			if tt.check != nil && !tt.check(e) {
				t.Errorf("settings became %+v", e.Settings)
			}
		})
	}
}

// Settings changed before opening a file apply to it.
func TestSettingsCarryOver(t *testing.T) {
	e := workspace(t)
	typeKeys(e, ":set ts=2 sw=2 et<Enter>:e a<Enter>i<Tab><Esc>")
	if got := e.View().Line(0); got != "  aaa" {
		t.Errorf("got %q", got)
	}
}
