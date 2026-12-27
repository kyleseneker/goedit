package editor

import (
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/kyleseneker/goedit/internal/state"
)

// Some language servers run code that comes with a project, which mustn't happen
// just because the user looks at a file in there.
func TestTrust(t *testing.T) {
	const (
		rust  = "rust-analyzer could run this project's code"
		hint  = " (:lsp allow starts it)"
		allow = ":lsp allow<Enter>"
		some  = "rust-analyzer gopls typescript-language-server"
	)
	tests := []struct {
		name, config string
		installed    string
		keys         string // typed after opening mine/x.rs; "$" is the folder that everything is in
		ran          string // the programs that were started, in turn
		message      string // the start of it, and "" for that of a file that was opened
	}{
		{"not yet", "", some, "", "", rust + hint},
		{"said only once", "", some, ":e mine/y.rs<Enter>", "", `"mine/y.rs"`},
		{"said for each project", "", some, ":e other/x.rs<Enter>", "", rust + hint},
		{"asked for", "", some, "gd", "", rust + " (:lsp says more)"},
		{"not installed", "", "gopls", "", "", `"mine/x.rs"`},
		{"not installed, and asked for", "", "gopls", "gd", "", "No language server is installed for this file"},
		{"one that runs nothing", "", some, ":e mine/x.go<Enter>", "gopls", `"mine/x.go"`},
		{"another in its place", "", "typescript-language-server tsc", ":e mine/x.ts<Enter>", "tsc", `"mine/x.ts"`},
		{"one that nobody knows", "lsp sql sqls", "sqls", ":e mine/x.sql<Enter>", "", "sqls could run this project's code" + hint},
		{"known by its name", "lsp rust ~/bin/rust-analyzer", "~/bin/rust-analyzer", "", "", rust + hint},
		{"turned off", "nolsp", some, ":lsp<Enter>", "", "Language servers are off"},

		{"allowed", "", some, allow, "rust-analyzer", "Language servers may run code from $/mine"},
		{"allowed, for another file", "", some, allow + ":e mine/y.rs<Enter>:lsp<Enter>", "rust-analyzer", "rust-analyzer is running in "},
		{"allowed, for another language", "", some, allow + ":e mine/x.ts<Enter>", "rust-analyzer typescript-language-server", `"mine/x.ts"`},
		{"allowed, but not for another project", "", some, allow + ":e other/x.rs<Enter>", "rust-analyzer", rust + hint},
		{"allowed, but not for one inside", "", some, allow + ":e mine/vendor/x.rs<Enter>", "rust-analyzer", rust + hint},
		{"allowed, with a better one now", "", "typescript-language-server tsc", ":e mine/x.ts<Enter>" + allow, "tsc typescript-language-server", "Language servers may"},
		{"allowed, without a file", "", some, ":enew<Enter>" + allow, "", "No file name"},

		{"a folder", "lsp allow $", some, ":e other/x.rs<Enter>", "rust-analyzer rust-analyzer", `"other/x.rs"`},
		{"a project", "lsp allow $/mine # my own", some, ":e other/x.rs<Enter>", "rust-analyzer", rust + hint},
		{"part of a name", "lsp allow $/min", some, "", "", rust + hint},
		{"a folder that isn't there", "lsp allow $/nowhere", some, "", "", rust + hint},
		{"a folder at home", "lsp allow ~", some, "", "rust-analyzer", `"mine/x.rs"`},
		{"a folder, typed", "", some, ":lsp allow $<Enter>", "rust-analyzer", "Language servers may run code from $"},

		{"taken back", "", some, allow + ":lsp disallow<Enter>", "rust-analyzer", "Language servers don't run code from $/mine any more"},
		{"taken back, for another file", "", some, allow + ":lsp disallow<Enter>:e mine/y.rs<Enter>", "rust-analyzer", `"mine/y.rs"`},
		{"taken back, and asked for", "", some, allow + ":lsp disallow<Enter>gd", "rust-analyzer", rust + " (:lsp says more)"},
		{"taken back, but not the folder", "lsp allow $", some, ":lsp disallow<Enter>", "rust-analyzer", "It's in $, where you allowed everything"},
		{"taken back, without a file", "", some, ":enew<Enter>:lsp disallow<Enter>", "", "No file name"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := workspace(t)
			top := tidy(realPath("."))
			t.Setenv("HOME", top)
			t.Setenv("USERPROFILE", top)
			for _, name := range []string{"mine/.git", "other/.git", "mine/vendor/.git"} {
				if err := os.MkdirAll(name, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			serve(t, e, nil)
			e.trusted = nil
			exists := func(command []string) error {
				if !slices.ContainsFunc(strings.Fields(tt.installed), func(s string) bool { return expandHome(s) == command[0] }) {
					return exec.ErrNotFound
				}
				return nil
			}
			var ran []string
			start := e.StartServer
			e.FindServer = exists
			e.StartServer = func(command []string, dir string) (io.ReadWriteCloser, error) {
				if err := exists(command); err != nil {
					return nil, err
				}
				ran = append(ran, command[0])
				return start(command, dir)
			}
			if err := e.Configure(strings.ReplaceAll(tt.config, "$", top)); err != nil {
				t.Fatal(err)
			}
			typeSlowly(e, ":e mine/x.rs<Enter>")
			typeSlowly(e, strings.ReplaceAll(tt.keys, "$", top))
			if got := strings.Join(ran, " "); got != tt.ran {
				t.Errorf("%q ran, want %q", got, tt.ran)
			}
			if msg, _ := e.Message(); !strings.HasPrefix(strings.ReplaceAll(msg, top, "$"), tt.message) {
				t.Errorf("got message %q, want %q", msg, tt.message)
			}
		})
	}
}

// What was allowed goes for the next time as well, unless nothing is remembered.
func TestTrustRemembered(t *testing.T) {
	tests := []struct {
		name, keys string
		before     bool // whether it was allowed the last time
		want       bool // whether it is the next time
	}{
		{"nothing", "", false, false},
		{"still", "", true, true},
		{"from now on", ":lsp allow<Enter>", false, true},
		{"no longer", ":lsp disallow<Enter>", true, false},
		{"only a folder", ":lsp allow .<Enter>", false, false},
		{"off the record", ":set noremember<Enter>:lsp allow<Enter>", false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var m state.Memory
			e := workspace(t)
			if tt.before {
				m.Allow(realPath("."), true)
			}
			e.Recall(m)
			typeSlowly(e, ":e a<Enter>"+tt.keys)
			m.Add(e.Learned())
			next := New(DefaultSettings(), nil)
			next.Recall(m)
			if got := next.trusts(realPath(".")); got != tt.want {
				t.Errorf("trusted the next time: %v, want %v", got, tt.want)
			}
		})
	}
}

func TestExplainDistrust(t *testing.T) {
	e := workspace(t)
	serve(t, e, nil)
	e.trusted, e.FindServer = nil, func([]string) error { return nil }
	typeSlowly(e, ":e x.rb<Enter>:lsp<Enter>")
	var got []string
	for _, l := range e.Popup() {
		got = append(got, l.Text)
	}
	want := "ruby-lsp could run this project's code.||It runs the project's Gemfile.||If you trust what is in " + tidy(fullPath(".")) + ",|:lsp allow starts it."
	if s := strings.Join(got, "|"); s != want {
		t.Errorf("got %q, want %q", s, want)
	}
}
