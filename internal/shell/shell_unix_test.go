//go:build unix

package shell

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Whatever a file is called, the shell gets just that.
func TestQuote(t *testing.T) {
	tests := []struct{ name, want string }{ // csh needs more
		{"a.txt", "a.txt"},
		{"/tmp/a-b_c/d+e,f@g:h.go", "/tmp/a-b_c/d+e,f@g:h.go"},
		{"=ls", "'=ls'"}, // or else zsh puts in where the program is
		{"=1", "'=1'"},   // which means something to tcsh
		{"a=b", "'a=b'"},
		{"a b", "'a b'"},
		{"it's", `'it'\''s'`},
		{"$HOME", "'$HOME'"},
		{"a;rm -rf b", "'a;rm -rf b'"},
		{"`x`", "'`x`'"},
		{"*", "'*'"},
		{"~x", "'~x'"},
		{"-n", "./-n"},
		{"- n", "'./- n'"},
		{"é\n", "'é\n'"},
		{"a\ntouch b\n", "'a\ntouch b\n'"},
		{`x\'; touch a; #'`, `'x'\\''\''; touch a; #'\'''`},
		{`\`, `''\\''`},
		{"a!b!!", "'a!b!!'"},
		{"a$(touch b) c", "'a$(touch b) c'"},
		{"a`;touch b;`", "'a`;touch b;`'"},
		{`a"b" c`, `'a"b" c'`},
	}
	for _, name := range []string{"sh", "bash", "zsh", "dash", "ksh", "tcsh", "csh", "fish"} {
		path, err := exec.LookPath(name)
		if err != nil {
			continue
		}
		t.Run(name, func(t *testing.T) {
			t.Setenv("SHELL", path)
			for _, tt := range tests {
				got, _ := Quote(tt.name, "x ")
				if got != tt.want && !strings.HasSuffix(name, "csh") {
					t.Errorf("%q became %s, want %s", tt.name, got, tt.want)
				}
				around := [][2]string{{"", ""}, {"'", "'"}, {`"`, `"`}}
				if !strings.HasSuffix(name, "csh") { // which has no "$("
					around = append(around, [2]string{`"$(printf %s `, `)"`}, [2]string{`"$(printf %s "$(printf %s "`, `")")"`})
				}
				if name != "fish" && !strings.HasSuffix(name, "csh") {
					around = append(around, [2]string{"\"`printf %s ", "`\""}, [2]string{"\"`printf %s '", "'`\""})
				}
				for _, a := range around {
					line := "printf %s " + a[0]
					quoted, ok := Quote(tt.name, line)
					if !ok && strings.Contains(a[0], "`") && strings.ContainsAny(tt.name, "`\\\"") {
						continue
					}
					line += quoted + a[1]
					want := tt.name
					if strings.Contains(a[0], "printf") {
						want = strings.TrimRight(want, "\n") // as the shell does
					}
					out, err := Filter(t.Context(), line, "")
					if err != nil || !ok || strings.TrimPrefix(out, "./") != want {
						t.Errorf("it takes %s for %q (%v), want %q", line, out, err, want)
					}
				}
			}
		})
	}
}

func TestLeft(t *testing.T) {
	const unclear = "unclear"
	tests := []struct{ line, want string }{
		{"", ""},
		{"a b", ""},
		{"a 'b", "'"},
		{`a "b`, `"`},
		{`'a' "b"`, ""},
		{`'a"b'`, ""},
		{`"it's`, `"`},
		{`it\'s`, ""},
		{`"a\"`, `"`},
		{`'a\'`, ""},
		{`a\`, ""},

		{`"$(a `, ""},
		{`"$(a "b`, `"`},
		{`"$(a 'b`, "'"},
		{`"$(a) `, `"`},
		{`"$(a "b") `, `"`},
		{`"$(a (b) `, ""},
		{`"$(a (b)) `, `"`},
		{`"\$(a `, `"`},
		{`"(a `, `"`},
		{`"((a `, `"`},
		{`(a) "b`, `"`},
		{`a) "b`, `"`},

		{"`a ", "` "},
		{"`a \"b", "` \""},
		{"`a` ", ""},
		{"\"`a ", "` "},
		{"\"`a` ", `"`},
		{"\"`a \"b` ", `"`}, // it ends there, whatever is open
		{"'`a ", "'"},
		{"\\`a ", ""},
		{"`a 'b` ", unclear},
		{"`a \\`b ", unclear},

		{"a ${b} ", ""},
		{`"${b} `, `"`},
		{`"$((1 + 2)) `, `"`},
		{`"$[1 + 2] `, `"`},
		{"((1)) ", ""},
		{`"${a:-'}" '} `, unclear},
		{"${a", unclear},
		{"$((a", unclear},
		{"((a", unclear},
		{"$'a", unclear},
		{"a # b", unclear},
		{"a#b ", ""},
		{`"# `, `"`},
		{`"$(case a in b) c `, unclear},
		{"grep case ", ""},
	}
	t.Setenv("SHELL", "/bin/sh")
	for _, tt := range tests {
		got, ticks, ok := left(tt.line)
		if ticks {
			got = "` " + got
		}
		if !ok {
			got = unclear
		}
		if got != tt.want {
			t.Errorf("%s leaves %q open, want %q", tt.line, got, tt.want)
		}
	}
	t.Setenv("SHELL", "/bin/fish")
	for _, tt := range []struct{ line, want string }{{"\"`a ", `"`}, {`'a\'b `, "'"}} {
		if got, ticks, ok := left(tt.line); got != tt.want || ticks || !ok {
			t.Errorf("in fish, %s leaves %q open, want %q", tt.line, got, tt.want)
		}
	}
}

// Where it isn't clear what quotes do, only a name that needs none will do.
func TestCantQuote(t *testing.T) {
	tests := []struct {
		name, before string
		want         bool
	}{
		{"a.txt", "echo $((", true},
		{"a b", "echo $((", false},
		{"a b", "echo `", true},
		{"a`b", "echo `", false},
		{`a\b`, "echo `", false},
		{`a"b`, "echo `", false},
	}
	for _, tt := range tests {
		if got, ok := Quote(tt.name, tt.before); ok != tt.want {
			t.Errorf("%s after %s gave %s, %v", tt.name, tt.before, got, ok)
		}
	}
}

// Stopping a command stops what it has started as well.
func TestStopAll(t *testing.T) {
	alive := filepath.Join(t.TempDir(), "alive")
	ctx, stop := context.WithCancel(t.Context())
	time.AfterFunc(200*time.Millisecond, stop)
	quoted, _ := Quote(alive, "")
	if _, err := Filter(ctx, "(sleep 1; touch "+quoted+") & wait", ""); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	time.Sleep(1200 * time.Millisecond)
	if _, err := os.Stat(alive); err == nil {
		t.Error("what it had started went on")
	}
}

// Ctrl-C is for the command that has the terminal, and goedit carries on.
func TestCtrlC(t *testing.T) {
	shown := at(t, "\n")
	if err := Visit("kill -INT $PPID; kill -QUIT $PPID; echo hi", nil, ""); err != nil {
		t.Error(err)
	}
	if !strings.Contains(shown(), "\nhi\n") {
		t.Errorf("it showed %q", shown())
	}
}
