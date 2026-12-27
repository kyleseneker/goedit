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
		{"nowrap", "", false, func(e *Editor) bool { return !e.Wrap }},
		{"nolsp", "", false, func(e *Editor) bool { return !e.Servers }},
		{"nosuggest", "", false, func(e *Editor) bool { return !e.Suggest }},
		{"fos", "", false, func(e *Editor) bool { return e.FormatOnSave }},
		{"ft=go", "", false, func(e *Editor) bool { return e.View().language.Name == "go" }},
		{"clipboard", "", false, func(e *Editor) bool { return e.Clipboard }},
		{"nosmartindent", "", false, func(e *Editor) bool { return !e.SmartIndent }},
		{"noremember", "", false, func(e *Editor) bool { return !e.Remember }},
		{"norecovery", "", false, func(e *Editor) bool { return !e.Recovery }},
		{"expandtab", "", false, func(e *Editor) bool { return e.ExpandTab && e.View().ExpandTab }},
		{"ts=8", "", false, func(e *Editor) bool { return e.TabWidth == 8 && e.View().TabWidth == 8 }},
		{"sw=2", "", false, func(e *Editor) bool { return e.ShiftWidth == 2 && e.View().ShiftWidth == 2 }},
		{"tw=100", "", false, func(e *Editor) bool { return e.TextWidth == 100 && e.ShiftWidth == 4 }},

		{"makeprg=make -j8 all", "", false, func(e *Editor) bool { return e.MakeProgram == "make -j8 all" }},
		{`mp=make\ -j8`, "", false, func(e *Editor) bool { return e.MakeProgram == "make -j8" }},
		{"testprg=x nonumber", "", false, func(e *Editor) bool { return e.TestProgram == "x nonumber" && e.Number }},
		{"nonumber ts=8 makeprg=go test ./...", "", false, func(e *Editor) bool { return !e.Number && e.TabWidth == 8 && e.MakeProgram == "go test ./..." }},
		{"nonumber mp = make -j8", "", false, func(e *Editor) bool { return !e.Number && e.MakeProgram == "make -j8" }},
		{"makeprg nonumber", "makeprg=", false, func(e *Editor) bool { return !e.Number }},

		{"nu?", "nu", false, nil},
		{"makeprg", "makeprg=", false, nil},
		{"testprg?", "testprg=", false, nil},
		{"rnu?", "nornu", false, nil},
		{"et?", "noet", false, nil},
		{"ts?", "ts=4", false, nil},
		{"shiftwidth", "shiftwidth=4", false, nil},
		{"textwidth?", "textwidth=80", false, nil},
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
		{"tw=0", "tw must be a number from 1 to 1000", true, nil},
		{"tw=1001", "tw must be a number from 1 to 1000", true, nil},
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

func TestConfigure(t *testing.T) {
	usual := DefaultSettings()
	with := func(change func(*Settings)) Settings { s := usual; change(&s); return s }
	tests := []struct {
		name, config string
		want         Settings
		err          string
	}{
		{"empty", "", usual, ""},
		{"comments and blank lines", "# number\n\n  \n#", usual, ""},
		{"one a line", "nonumber\ntabstop=8\n", with(func(s *Settings) { s.Number = false; s.TabWidth = 8 }), ""},
		{"several on a line", "et sw=2 # as I like it", with(func(s *Settings) { s.ExpandTab = true; s.ShiftWidth = 2 }), ""},
		{"written as commands", "set et\n  set nohls", with(func(s *Settings) { s.ExpandTab = true; s.HighlightFound = false }), ""},
		{"Windows line endings", "et\r\nsw=2\r\n", with(func(s *Settings) { s.ExpandTab = true; s.ShiftWidth = 2 }), ""},
		{"mistakes don't stop the rest", "et\nzap\nts=0 sw=2", with(func(s *Settings) { s.ExpandTab = true; s.ShiftWidth = 2 }), "line 2: Unknown setting: zap"},
		{"commands", "makeprg=make -j8 all # fast\nset testprg=go test\n", with(func(s *Settings) { s.MakeProgram, s.TestProgram = "make -j8 all", "go test" }), ""},
		{"a command after other settings", "et makeprg=make -j8 all\nset sw=2 testprg=go test", with(func(s *Settings) {
			s.ExpandTab, s.ShiftWidth, s.MakeProgram, s.TestProgram = true, 2, "make -j8 all", "go test"
		}), ""},
		{"set alone", "set", usual, "line 1: Unknown setting: set"},
		{"mappings", "nmap Y y$\net", with(func(s *Settings) { s.ExpandTab = true }), ""},
		{"mistakes in mappings", "et\nnmap <F5> x\nnmap <F6> x", with(func(s *Settings) { s.ExpandTab = true }), "line 2: Can't map <F5>"},
		{"half a mapping", "nmap Y", usual, "line 1: Y isn't mapped"},
		{"mappings to list", "nmap Y y$\nnmap", usual, ""},
		{"language servers", "lsp python ruff server # quick\nnolsp", with(func(s *Settings) { s.Servers = false }), ""},
		{"the setting of that name", "nolsp\nlsp et", with(func(s *Settings) { s.ExpandTab = true }), ""},
		{"half a language server", "et\nlsp python", with(func(s *Settings) { s.ExpandTab = true }), "line 2: Usage: :lsp, :lsp restart, :lsp allow, :lsp python pylsp"},
		{"projects to trust", "lsp allow ~/code\net", with(func(s *Settings) { s.ExpandTab = true }), ""},
		{"no project to trust", "lsp allow", usual, "line 1: No file name"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, got := New(usual, nil), ""
			if err := e.Configure(tt.config); err != nil {
				got = err.Error()
			}
			if got != tt.err || e.Settings != tt.want {
				t.Errorf("got %+v and error %q", e.Settings, got)
			}
			if msg, _ := e.Message(); msg != "" || e.Picker() != nil {
				t.Errorf("left the message %q, or a list", msg)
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
