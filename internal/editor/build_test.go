package editor

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// makeProject makes a file for each of the names, in a repository, and opens one
// of them.
func makeProject(t *testing.T, names, opened string) *Editor {
	t.Helper()
	t.Chdir(t.TempDir())
	for _, name := range append(strings.Fields(names), ".git/HEAD") {
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte("one\ntwo\nthree\nfour\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	e := New(DefaultSettings(), nil)
	e.Resize(60, 10)
	if opened != "" {
		e.Execute("e " + opened)
	}
	return e
}

func TestTools(t *testing.T) {
	const noBuild = "Can't tell how to build this project (:set makeprg=... says how)"
	const noTest = "Can't tell how to test this project (:set testprg=... says how)"
	tests := []struct{ name, files, opened, keys, want string }{ // want is the folder and the command, or a message
		{"Go", "go.mod a.go", "a.go", ":test<Enter>", ". go test ./..."},
		{"Go, building", "go.mod a.go", "a.go", ":make<Enter>", ". go vet ./..."},
		{"what to test", "go.mod a.go", "a.go", ":test ./x -run A<Enter>", ". go test ./x -run A"},
		{"from the menu", "go.mod a.go", "a.go", " t", ". go test ./..."},
		{"the same tests again", "go.mod a.go", "a.go", ":test ./x<Enter> t", ". go test ./x"},
		{"all of them again", "go.mod a.go", "a.go", ":test ./x<Enter>:test<Enter> t", ". go test ./..."},
		{"building from the menu", "go.mod a.go", "a.go", ":make ./x<Enter>:test<Enter> m", ". go vet ./x"},
		{"make comes first", "go.mod Makefile a.go", "a.go", ":make x<Enter>", ". make x"},
		{"but not for tests", "go.mod Makefile a.go", "a.go", ":test<Enter>", ". go test ./..."},
		{"only make", "Makefile a.c", "a.c", ":test<Enter>", ". make test"},
		{"JavaScript", "package.json a.js", "a.js", ":test<Enter>", ". npm test"},
		{"JavaScript, some of it", "package.json a.js", "a.js", ":test -t x<Enter>", ". npm test -- -t x"},
		{"Python", "pyproject.toml a.py", "a.py", ":test<Enter>", ". pytest"},
		{"nothing to build", "pyproject.toml a.py", "a.py", ":make<Enter>", noBuild},
		{"nothing to go by", "a.txt", "a.txt", ":test<Enter>", noTest},

		{"the project around the file", "go.mod sub/Cargo.toml sub/src/a.rs", "sub/src/a.rs", ":test<Enter>", "sub cargo test"},
		{"the one above it", "go.mod sub/a.go", "sub/a.go", ":test<Enter>", ". go test ./..."},
		{"no file", "go.mod", "", ":test<Enter>", ". go test ./..."},
		{"a file from elsewhere", "go.mod", filepath.Join(os.TempDir(), "goedit-nowhere", "a.go"), ":test<Enter>", ". go test ./..."},

		{"a setting", "go.mod a.go", "a.go", ":set testprg=go test -race ./...<Enter>:test<Enter>", ". go test -race ./..."},
		{"a setting as in Vim", "go.mod a.go", "a.go", `:set makeprg=go\ build\ -v<Enter>:make x<Enter>`, ". go build -v x"},
		{"a setting taken back", "go.mod a.go", "a.go", ":set mp=x<Enter>:set mp=<Enter>:make<Enter>", ". go vet ./..."},
		{"this file", "go.mod sub/a.go", "sub/a.go", ":set testprg=t<Enter>:test %:h<Enter>", ". t sub"},
		{"this file from its project", "sub/go.mod sub/x/a.go", "sub/x/a.go", ":test %<Enter>", "sub go test x/a.go"},
		{"no name to give it", "go.mod", "", ":test %<Enter>", `This file has no name to put in place of % (\% is an ordinary one)`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := makeProject(t, tt.files, tt.opened)
			got := ""
			e.Run = func(_ context.Context, dir, line string) (string, error) {
				got = short(realPath(dir)) + " " + filepath.ToSlash(line)
				return "", nil
			}
			typeSlowly(e, tt.keys)
			if msg, isError := e.Message(); isError {
				got = msg
			}
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRunMessages(t *testing.T) {
	failed := errors.New("exit status 1")
	tests := []struct {
		name, keys string
		out        string
		err        error
		then       string // typed while it runs
		want       string
	}{
		{"nothing to say", ":make<Enter>", "", nil, "", "go vet ./... is done"},
		{"something to read", ":make<Enter>", "well done\n", nil, "", "go vet ./... is done (Space ' shows what it said)"},
		{"warnings", ":make<Enter>", "a.go:2: hm\n", nil, "", "go vet ./... is done. ]q goes through 1 place, Space ' shows everything"},
		{"fails without a word", ":make<Enter>", "", failed, "", "go vet ./... failed: exit status 1"},
		{"fails", ":make<Enter>", "a.go:2: no\n", failed, "", "> a.go:2: no"},
		{"fails, but nowhere", ":make<Enter>", "no\nno, no\n", failed, "", "> no\n  no, no"},
		{"the first place is chosen", ":make<Enter>", "# x\na.go:2: no\nb.go:3: no\n", failed, "", "  # x\n> a.go:2: no\n  b.go:3: no"},
		{"fails while the user goes on", ":make<Enter>", "a.go:2: no\nb.go:3: no\n", failed, "j", "go vet ./... failed. ]q goes through 2 places, Space ' shows everything"},
		{"fails while the user types", ":make<Enter>", "no\n", failed, "ix", "go vet ./... failed (Space ' shows what it said)"},
		{"stopped", ":make<Enter>", "", nil, "<C-c>", "Stopped go vet ./..."},
		{"not stopped by leaving Insert mode", ":make<Enter>", "", nil, "ix<C-c>", "go vet ./... is done"},
		{"another one", ":make<Enter>", "", nil, ":make x<Enter>", "go vet x is done"},
		{"without language servers", ":set nolsp<Enter>:make<Enter>", "", nil, "", "go vet ./... is done"},
		{"while turning them off", ":make<Enter>", "", nil, ":set nolsp<Enter>", "go vet ./... is done"},
		{"while starting them again", ":make<Enter>", "", nil, ":lsp restart<Enter>", "go vet ./... is done"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := makeProject(t, "go.mod a.go b.go", "a.go")
			enough := make(chan struct{})
			e.Run = func(ctx context.Context, _, _ string) (string, error) {
				select {
				case <-enough:
					return tt.out, tt.err
				case <-ctx.Done():
					return "half", ctx.Err()
				}
			}
			settle(e)
			typeKeys(e, tt.keys)
			if msg, _ := e.Message(); msg != "Running go vet ./..." {
				t.Errorf("at first it says %q", msg)
			}
			if busy := e.Busy(e.View().File); busy != "running go vet ./..." {
				t.Errorf("it is busy with %q", busy)
			}
			typeKeys(e, tt.then)
			close(enough)
			settle(e)
			got, _ := e.Message()
			if p := e.Picker(); p != nil {
				got += list(p)
			}
			if got != tt.want {
				t.Errorf("in the end there is\n%s\nwant\n%s", got, tt.want)
			}
			if busy := e.Busy(e.View().File); busy != "" {
				t.Errorf("it is still busy with %q", busy)
			}
		})
	}
}

func TestGoingThroughFailures(t *testing.T) {
	const out = "FAIL\n--- one\na.go:2: x\nhm\nb.go:3:2: y\n--- three\n  --> b.go:4:1\nend\n"
	tests := []struct{ name, keys, want string }{ // keys are typed once the list is there
		{"the first is chosen", "<Enter>", "a.go:2:1 "},
		{"next", "<Enter>]q", "b.go:3:2 2 of 3: b.go:3:2: y"},
		{"what is wrong is on the line before", "<Enter>2]q", "b.go:4:1 3 of 3: --- three"},
		{"round to the start", "<Enter>3]q", "a.go:2:1 1 of 3: a.go:2: x"},
		{"round to the end", "<Enter>[q", "b.go:4:1 3 of 3: --- three"},
		{"without the list", "<Esc>]q", "a.go:2:1 1 of 3: a.go:2: x"},
		{"without the list, twice", "<Esc>]q]q", "b.go:3:2 2 of 3: b.go:3:2: y"},
		{"without the list, a few at once", "<Esc>2]q", "b.go:3:2 2 of 3: b.go:3:2: y"},
		{"without the list, from the end", "<Esc>[q", "b.go:4:1 3 of 3: --- three"},
		{"a line to read", "<Up><Enter>", "a.go:1:1 list"},
		{"after looking at such a line", "<Down><Esc>]q", "b.go:3:2 2 of 3: b.go:3:2: y"},
		{"after a change", "<Enter>Onew<Esc>]q[q", "a.go:3:1 1 of 3: a.go:2: x"},
		{"narrowed down", "three<Esc>]q", "a.go:1:1 No results to go through"},
		{"back to the list", "<Enter> '", "a.go:2:1 list"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := makeProject(t, "go.mod a.go b.go", "a.go")
			e.Run = func(context.Context, string, string) (string, error) { return out, errors.New("exit status 1") }
			typeSlowly(e, ":test<Enter>")
			typeSlowly(e, tt.keys)
			v := e.View()
			msg, _ := e.Message()
			if e.Picker() != nil {
				msg = "list"
			}
			if got := v.Path + ":" + itoa(v.Cursor.Line+1) + ":" + itoa(v.Cursor.Col+1) + " " + msg; got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRunWarnsOfUnsavedFiles(t *testing.T) {
	tests := []struct{ keys, want string }{
		{"", "Running go vet ./..."},
		{"x", "Running go vet ./... (a.go isn't saved)"},
		{"x:e b.go<Enter>x", "Running go vet ./... (2 files aren't saved)"},
		{"x:w<Enter>:enew<Enter>ix<Esc>", "Running go vet ./..."},
	}
	for _, tt := range tests {
		e := makeProject(t, "go.mod a.go b.go", "a.go")
		e.Run = func(context.Context, string, string) (string, error) { return "", nil }
		typeSlowly(e, tt.keys)
		typeKeys(e, ":make<Enter>")
		if msg, _ := e.Message(); msg != tt.want {
			t.Errorf("after %q it says %q, want %q", tt.keys, msg, tt.want)
		}
		settle(e)
	}
}

func TestRunElsewhere(t *testing.T) {
	e := makeProject(t, "sub/go.mod sub/a.go", "sub/a.go")
	e.Run = func(context.Context, string, string) (string, error) { return "a.go:2: x", errors.New("exit status 1") }
	typeSlowly(e, ":test<Enter>")
	if title := e.Picker().Title; title != "go test ./... in sub failed" {
		t.Errorf("the title is %q", title)
	}
	typeKeys(e, "<Enter>")
	if v := e.View(); v.Path != "sub/a.go" || v.Cursor.Line != 1 {
		t.Errorf("it went to %s:%d", v.Path, v.Cursor.Line+1)
	}
}

// What the command has written is read again.
func TestRunChangesFiles(t *testing.T) {
	e := makeProject(t, "go.mod a.go", "a.go")
	e.Run = func(context.Context, string, string) (string, error) { write(t, "a.go", "formatted\n"); return "", nil }
	typeSlowly(e, ":make<Enter>")
	if got := string(e.View().Bytes()); got != "formatted\n" {
		t.Errorf("the text is %q", got)
	}
}

// Nothing goes on once the editor is closed.
func TestCloseStopsRun(t *testing.T) {
	e := makeProject(t, "go.mod a.go", "a.go")
	stopped := false
	e.Run = func(ctx context.Context, _, _ string) (string, error) {
		<-ctx.Done()
		stopped = true
		return "", ctx.Err()
	}
	typeKeys(e, ":test<Enter>")
	if e.Close(); !stopped {
		t.Error("it is still running")
	}
	settle(e)
}

func TestNothingToRunToolsWith(t *testing.T) {
	e := makeProject(t, "go.mod", "")
	typeKeys(e, ":test<Enter>")
	if msg, isError := e.Message(); msg != cantRun || !isError {
		t.Errorf("it says %q", msg)
	}
}
