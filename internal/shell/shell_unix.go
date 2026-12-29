//go:build unix

package shell

import (
	"bytes"
	"cmp"
	"context"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"syscall"
)

func command(ctx context.Context, line string) *exec.Cmd {
	return exec.CommandContext(ctx, cmp.Or(os.Getenv("SHELL"), "/bin/sh"), "-c", line)
}

// apart keeps a command and what it starts together, so that all of it can be
// stopped, and away from the terminal. If it wants to ask for a password there, it
// fails instead of waiting forever.
func apart(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
}

// native gives text the line breaks that commands expect here.
func native(text string) string { return text }

// fromKeys are the signals that keys send.
var fromKeys = []os.Signal{syscall.SIGINT, syscall.SIGQUIT}

// Where the terminal is, for reading and for writing.
var keyboard, screen = "/dev/tty", "/dev/tty"

// Here comes before the name of a program that is in the current folder.
const Here = "./"

// plain is what no shell reads anything into. That doesn't go for "=", as zsh takes
// "=ls" for where ls is.
var plain = regexp.MustCompile(`^[\w@+:,./-]+$`)

// Quote returns a file's name in the form that the shell takes for just that,
// whatever is in it. That depends on what comes before it in the line, which may
// have left a quote open. If there is no telling what the shell would make of the
// name there, it returns false.
func Quote(name, before string) (string, bool) {
	if strings.HasPrefix(name, "-") {
		name = "./" + name // or else it would be an option
	}
	if plain.MatchString(name) {
		return name, true
	}
	q, ticks, ok := left(before)
	if !ok || ticks && strings.ContainsAny(name, "`\\\"") {
		return "", false
	}
	special := []string{"'", `'\''`, `\`, `'\\'`} // in fish, a backslash counts between quotes too
	if strings.HasSuffix(os.Getenv("SHELL"), "csh") {
		special = append(special, "!", `'\!'`, "\n", "\\\n")
	}
	return q + "'" + strings.NewReplacer(special...).Replace(name) + "'" + q, true
}

// spans are what shells read by other rules, in which quotes may not count.
var spans = []struct{ from, to string }{{"$((", "))"}, {"${", "}"}, {"$[", "]"}, {"((", "))"}}

// left returns the quote that a line leaves open, or "". Within "$(" or backticks,
// quotes start anew. Between backticks, some characters mean something whatever
// quotes they are in, so ticks says whether it is there. If what comes next isn't
// clear, or not the same in every shell, ok is false.
func left(line string) (quote string, ticks, ok bool) {
	fish := strings.HasSuffix(os.Getenv("SHELL"), "fish") // where backticks are nothing special
	var open []byte                                       // what each thing that hasn't ended began with
	in := func() byte { return append([]byte{0}, open...)[len(open)] }
	for i := 0; i < len(line); i++ {
		c, rest := line[i], line[i:]
		tick := bytes.LastIndexByte(open, '`')
		if in() == '\'' {
			switch {
			case c == '\'':
				open = open[:len(open)-1]
			case c == '\\' && fish:
				i++
			case c == '`' && tick >= 0:
				return "", false, false
			}
			continue
		}
		quoted := in() == '"'
		if n, plain := span(rest, quoted); n > 0 {
			if !plain {
				return "", false, false
			}
			i += n - 1
			continue
		}
		first := i == 0 || strings.IndexByte(" \t\n;&|(`", line[i-1]) >= 0 // in a word
		switch {
		case c == '\\':
			if i++; tick >= 0 && strings.HasPrefix(rest, "\\`") { // more of them, within these
				return "", false, false
			}
		case c == '`' && !fish && tick >= 0:
			open = open[:tick]
		case c == '`' && !fish, c == '"' && !quoted:
			open = append(open, c)
		case strings.HasPrefix(rest, "$("):
			open = append(open, '(')
			i++
		case c == '"':
			open = open[:len(open)-1]
		case quoted:
		case strings.HasPrefix(rest, "$'"), c == '#' && first, strings.HasPrefix(rest, "case ") && first && in() == '(':
			return "", false, false
		case c == '\'', c == '(':
			open = append(open, c)
		case c == ')' && in() == '(':
			open = open[:len(open)-1]
		}
	}
	if q := in(); q == '\'' || q == '"' {
		quote = string(q)
	}
	return quote, bytes.IndexByte(open, '`') >= 0, true
}

// span returns how long the one is that a line starts with, or 0 if there is none.
// It isn't plain if it has no end, or anything in it that may be a quote.
func span(line string, quoted bool) (n int, plain bool) {
	for _, s := range spans {
		if !strings.HasPrefix(line, s.from) || quoted && s.from[0] != '$' {
			continue
		}
		in, _, ended := strings.Cut(line[len(s.from):], s.to)
		return len(s.from) + len(in) + len(s.to), ended && !strings.ContainsAny(in, "'\"`\\(")
	}
	return 0, false
}

// OnlyFromPath is for Windows, where a program could be in the current folder.
func OnlyFromPath() {}
