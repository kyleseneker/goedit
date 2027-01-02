//go:build darwin || linux

package terminal

import (
	"bytes"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// editor is one to compare goedit with. Keys that aren't here are the same in
// all of them.
type editor struct {
	name    string
	esc     string // one that can't be taken for the start of Alt and the next key
	replace string // changes fox to cat on every line, and leaves one cursor
}

const colonReplace = ":%s/fox/cat/g\r"

var editors = map[string]editor{
	"goedit": {"goedit", "\x1b", colonReplace},
	"vim":    {"Vim", "\x1b", colonReplace},
	"nvim":   {"Neovim", "\x1b", colonReplace},
	"hx":     {"Helix", "\x1b[27u", "%sfox\rccat\x1b[27u,"},
}

// What an editor asks the terminal as it starts, and what a real one would say
// at once. Left without an answer, some of them wait for a second or two.
var answers = []struct {
	question *regexp.Regexp
	answer   string
}{
	{regexp.MustCompile(`^\x1b\[0?c`), "\x1b[?62;22c"},
	{regexp.MustCompile(`^\x1b\[>0?c`), "\x1b[>1;10;0c"},
	{regexp.MustCompile(`^\x1b\[>0?q`), "\x1bP>|test 1.0\x1b\\"},
	{regexp.MustCompile(`^\x1b\[5n`), "\x1b[0n"},
	{regexp.MustCompile(`^\x1b\[6n`), "\x1b[1;1R"},
	{regexp.MustCompile(`^\x1b\[18t`), "\x1b[8;40;120t"},
	{regexp.MustCompile(`^\x1b\[\?(\d+)\$p`), "\x1b[?$1;0$$y"},
	{regexp.MustCompile(`^\x1b\](1[01]);\?(?:\x07|\x1b\\)`), "\x1b]$1;rgb:2020/2020/2020\x1b\\"},
	{regexp.MustCompile(`^\x1bP\$q[^\x1b]*\x1b\\`), "\x1bP0$$r\x1b\\"},
	{regexp.MustCompile(`^\x1bP\+q[^\x1b]*\x1b\\`), "\x1bP0+r\x1b\\"},
}

// answer says what the terminal would to all that was asked, in the same order.
func answer(out []byte) []byte {
	var all []byte
	for i := bytes.IndexByte(out, '\x1b'); i >= 0 && i < len(out); i++ {
		for _, a := range answers {
			if m := a.question.FindSubmatchIndex(out[i:]); m != nil {
				all = a.question.Expand(all, []byte(a.answer), out[i:], m)
			}
		}
	}
	return all
}

func TestAnswer(t *testing.T) {
	tests := []struct{ asked, want string }{
		{"no question \x1b[1mat all", ""},
		{"\x1b[c", "\x1b[?62;22c"},
		{"\x1b[?2026$p and \x1b[5n", "\x1b[?2026;0$y\x1b[0n"},
		{"\x1b]11;?\x07\x1b]10;?\x1b\\", "\x1b]11;rgb:2020/2020/2020\x1b\\\x1b]10;rgb:2020/2020/2020\x1b\\"},
		{"\x1bP$qm\x1b\\\x1b[>c", "\x1bP0$r\x1b\\\x1b[>1;10;0c"},
	}
	for _, tt := range tests {
		if got := string(answer([]byte(tt.asked))); got != tt.want {
			t.Errorf("%q gets %q, want %q", tt.asked, got, tt.want)
		}
	}
}

// running is an editor in a terminal where only the time counts. What it draws
// isn't put on a screen, as that would take time too.
type running struct {
	t      *testing.T
	p      process
	editor editor
	chunks chan chunk // closed once it has quit
	began  time.Time
}

type chunk struct {
	at   time.Time
	data []byte
}

func run(t *testing.T, dir, program string, ed editor, file string) *running {
	t.Helper()
	// Each has a home of its own, or it might go back to its last place in the file.
	home, err := os.MkdirTemp(dir, "home-")
	if err != nil {
		t.Fatal(err)
	}
	// Without the rest of PATH there is no language server to start.
	env := []string{
		"TERM=xterm-256color", "PATH=/usr/bin:/bin", "LANG=en_US.UTF-8",
		"HOME=" + home, "XDG_CONFIG_HOME=" + home, "XDG_STATE_HOME=" + home, "XDG_CACHE_HOME=" + home, "XDG_DATA_HOME=" + home,
	}
	r := &running{t: t, editor: ed, chunks: make(chan chunk, 1<<16), began: time.Now()}
	if r.p, err = start(dir, env, 120, 40, program, file); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { // which only matters if it's still there
		_ = r.p.kill()
		_ = r.p.wait()
		_ = r.p.Close()
	})
	go func() {
		defer close(r.chunks)
		for {
			data := make([]byte, 1<<16)
			n, err := r.p.Read(data)
			if n > 0 {
				r.chunks <- chunk{time.Now(), data[:n]}
				if a := answer(data[:n]); a != nil {
					_, _ = r.p.Write(a)
				}
			}
			if err != nil {
				return
			}
		}
	}()
	return r
}

func (r *running) send(keys string) time.Time {
	r.t.Helper()
	now := time.Now()
	if _, err := io.WriteString(r.p, keys); err != nil {
		r.t.Fatalf("%s: %v", r.editor.name, err)
	}
	return now
}

// shows says how long after a moment a character was first drawn. Nothing but
// what is waited for may hold it.
func (r *running) shows(mark string, since time.Time) time.Duration {
	r.t.Helper()
	var end []byte // of what came before, as a character can be split
	for timeout := time.After(time.Minute); ; {
		select {
		case c, ok := <-r.chunks:
			if !ok {
				r.t.Fatalf("%s quit before showing %s", r.editor.name, mark)
			}
			if end = append(end, c.data...); bytes.Contains(end, []byte(mark)) {
				return c.at.Sub(since)
			}
			end = bytes.Clone(end[max(len(end)-len(mark), 0):])
		case <-timeout:
			r.t.Fatalf("%s didn't show %s in a minute", r.editor.name, mark)
		}
	}
}

// settle waits until nothing has been drawn for a while.
func (r *running) settle(quiet time.Duration) {
	for {
		select {
		case _, ok := <-r.chunks:
			if !ok {
				return
			}
		case <-time.After(quiet):
			return
		}
	}
}

// memory is what the editor and the processes it started hold, in MB. Neovim is
// two of them.
func (r *running) memory() float64 {
	r.t.Helper()
	out, err := exec.Command("ps", "-axo", "pid=,ppid=,rss=").Output()
	if err != nil {
		r.t.Fatal(err)
	}
	size, children := map[int]int{}, map[int][]int{}
	for line := range strings.Lines(string(out)) {
		var pid, parent, kb int
		if _, err := fmt.Sscan(line, &pid, &parent, &kb); err != nil {
			r.t.Fatal(err)
		}
		size[pid] = kb
		children[parent] = append(children[parent], pid)
	}
	sum := 0
	for left := []int{r.p.(*unixProcess).cmd.Process.Pid}; len(left) > 0; left = left[1:] {
		sum += size[left[0]]
		left = append(left, children[left[0]]...)
	}
	return float64(sum) * 1024 / 1e6
}

func (r *running) quit() {
	r.send(r.editor.esc)
	r.settle(100 * time.Millisecond)
	r.send(":q!\r")
	quitting := time.AfterFunc(20*time.Second, func() { _ = r.p.kill() })
	for range r.chunks { // until it has
	}
	if r.p.wait(); !quitting.Stop() {
		r.t.Errorf("%s had to be killed", r.editor.name)
	}
	_ = r.p.Close()
}

const (
	opened = "§" // in the first line
	found  = "Ω" // in the last one
	edited = "¶" // typed after replacing
	typed  = "αβγδεζηθικλμνξοπρστυφχψ"
)

// speedFiles writes a small Go file and a text of a million lines.
func speedFiles(t *testing.T, dir string) (small, big string) {
	t.Helper()
	var code, text bytes.Buffer
	code.WriteString("// " + opened + "\npackage small\n")
	for i := range 200 {
		fmt.Fprintf(&code, "\n// add%d adds.\nfunc add%[1]d(a, b int) int {\n\treturn a + b + %[1]d\n}\n", i)
	}
	text.WriteString(opened + "\n")
	for i := range 1_000_000 {
		fmt.Fprintf(&text, "%07d the quick brown fox jumps over the lazy dog, again\n", i)
	}
	text.WriteString("needle " + found + "\n")
	small, big = filepath.Join(dir, "small.go"), filepath.Join(dir, "big.txt")
	for name, data := range map[string][]byte{small: code.Bytes(), big: text.Bytes()} {
		if err := os.WriteFile(name, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return small, big
}

var speedRows = []struct{ name, unit string }{
	{"Open a Go file of 1,000 lines", "ms"},
	{"Open a text of a million lines", "ms"},
	{"Show a letter typed in the middle of it", "ms"},
	{"Find a word in its last line", "ms"},
	{"Replace a word in every line", "ms"},
	{"Memory with the Go file open", "MB"},
	{"Memory with the million lines open", "MB"},
}

// GOEDIT_SPEED names editors to compare goedit with, such as vim,nvim,hx. The
// table it prints is the one in docs/speed.md. Nothing else should be running.
func TestSpeed(t *testing.T) {
	names := os.Getenv("GOEDIT_SPEED")
	if names == "" {
		t.Skip("GOEDIT_SPEED names no editors")
	}
	programs := map[string]string{"goedit": toTry(t)}
	order := []string{"goedit"}
	for name := range strings.SplitSeq(names, ",") {
		if _, ok := editors[name]; !ok {
			t.Fatalf("%s isn't one of %v", name, slices.Sorted(maps.Keys(editors)))
		}
		path, err := exec.LookPath(name)
		if err != nil {
			t.Fatal(err)
		}
		programs[name] = path
		order = append(order, name)
	}
	dir := string(newHome(t))
	small, big := speedFiles(t, dir)
	ms := func(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }
	results := map[string][][]float64{}
	for _, name := range order {
		results[name] = make([][]float64, len(speedRows))
	}
	// They take turns, so that something slowing the computer down for a while
	// slows them all. The first round only gets the files into memory.
	const smallRounds, bigRounds = 11, 4
	for round := range smallRounds {
		for _, name := range order {
			got := make([][]float64, len(speedRows))
			r := run(t, dir, programs[name], editors[name], small)
			got[0] = append(got[0], ms(r.shows(opened, r.began)))
			r.settle(100 * time.Millisecond)
			if round < bigRounds {
				time.Sleep(500 * time.Millisecond) // goedit has Git look at the file, which isn't to count
				got[5] = append(got[5], r.memory())
			}
			r.quit()
			if round < bigRounds {
				r = run(t, dir, programs[name], editors[name], big)
				got[1] = append(got[1], ms(r.shows(opened, r.began)))
				r.settle(500 * time.Millisecond)
				got[6] = append(got[6], r.memory())
				r.send("500000GA")
				r.settle(200 * time.Millisecond)
				for _, c := range typed {
					got[2] = append(got[2], ms(r.shows(string(c), r.send(string(c)))))
					r.settle(20 * time.Millisecond)
				}
				r.send(r.editor.esc)
				r.settle(200 * time.Millisecond)
				got[3] = append(got[3], ms(r.shows(found, r.send("/needle\r"))))
				r.settle(200 * time.Millisecond)
				got[4] = append(got[4], ms(r.shows(edited, r.send(r.editor.replace+"A"+edited))))
				r.quit()
			}
			if round > 0 {
				for i := range got {
					results[name][i] = append(results[name][i], got[i]...)
				}
			}
		}
	}
	var table strings.Builder
	table.WriteString("| |")
	for _, name := range order {
		table.WriteString(" " + editors[name].name + " |")
	}
	table.WriteString("\n|---|" + strings.Repeat("---|", len(order)) + "\n")
	for i, row := range speedRows {
		table.WriteString("| " + row.name + " |")
		for _, name := range order {
			all := slices.Sorted(slices.Values(results[name][i]))
			t.Logf("%-40s %-7s %s to %s", row.name, editors[name].name, amount(all[0], row.unit), amount(all[len(all)-1], row.unit))
			table.WriteString(" " + amount(all[len(all)/2], row.unit) + " |")
		}
		table.WriteString("\n")
	}
	t.Logf("the middle of all rounds:\n%s", table.String())
}

// amount leaves out digits that change from one time to the next.
func amount(n float64, unit string) string {
	if unit == "ms" && n >= 1000 {
		n, unit = n/1000, "s"
	}
	digits := 0
	if n < 10 {
		digits = 1
	}
	return strconv.FormatFloat(n, 'f', digits, 64) + " " + unit
}
