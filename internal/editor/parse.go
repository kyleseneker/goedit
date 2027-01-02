package editor

import "strings"

// command is one complete Normal or Visual mode command. For "2d3w" that is
// the operator "d", the motion "w", and a count of 6.
type command struct {
	reg   string
	count int // 0 if none was given
	op    string
	force string // "v", "V", or "<C-v>" before the motion, for what it should take
	name  string // a motion, text object or action
	arg   string // the character that commands like f and r wait for
}

// times returns the count, or 1 if none was given.
func (c command) times() int { return max(1, c.count) }

type parsed int

const (
	complete parsed = iota
	incomplete
	invalid
)

// wholeLines is the motion of a doubled operator such as "dd".
const wholeLines = "lines"

// maxCount keeps a slip of the keyboard from tying up the editor. What only picks
// out a line is quick however far down it is, so that goes up to maxLine.
const (
	maxCount = 99_999
	maxLine  = 999_999_999
)

// picksLine lists the commands whose count picks out a line, or how many of them.
var picksLine = map[string]bool{
	"G": true, "gg": true, wholeLines: true, "j": true, "k": true, "<Down>": true, "<Up>": true, "+": true, "-": true,
	"<Enter>": true, "_": true, "<C-End>": true,
	"zt": true, "zz": true, "zb": true, "z<Enter>": true, "z.": true, "z-": true, "z+": true, "z^": true,
}

// takesArg lists the commands completed by one more character. "i" and "a"
// are here for text objects, where they never start Insert mode.
func takesArg(name string) bool {
	return len(name) == 1 && strings.Contains("fFtTrm`'q@", name) || name == "g`" || name == "g'"
}

// parse reads a command from the keys typed so far. It runs again from the
// start on every key, which keeps the state of a half-typed command down to
// the list of keys.
func parse(keys []Key, visual bool) (command, parsed) {
	c, st := read(keys, visual)
	if !picksLine[c.name] {
		c.count = min(c.count, maxCount)
	}
	return c, st
}

func read(keys []Key, visual bool) (command, parsed) {
	c := command{}
	p := parser{keys: keys}
	for p.peek() == `"` {
		p.next()
		if p.done() {
			return c, incomplete
		}
		c.reg = p.next()
	}
	c.count = p.count()
	name, st := p.name()
	if st != complete {
		return c, st
	}
	if _, ok := operators[name]; ok {
		c.op = name
		if visual {
			return c, complete
		}
		for more := true; more; {
			if n := p.count(); n > 0 {
				c.count = min(c.times()*n, maxLine)
			}
			switch p.peek() {
			case "v", "V", "<C-v>":
				c.force = p.next()
			case "<C-q>": // for terminals that paste with Ctrl-V
				p.next()
				c.force = "<C-v>"
			default:
				more = false
			}
		}
		if name, st = p.name(); st != complete {
			return c, st
		}
		// "dd", and both "guu" and "gugu".
		if name == c.op || name == c.op[len(c.op)-1:] {
			c.name = wholeLines
			return c, complete
		}
	}
	c.name = name
	object := (c.op != "" || visual) && (name == "i" || name == "a")
	if object || takesArg(name) {
		if p.done() {
			return c, incomplete
		}
		k := p.keys[p.i]
		switch {
		case k.isChar():
			c.arg = k.Text
		case k.Code == Enter:
			c.arg = "\n"
		case k.Code == Tab:
			c.arg = "\t"
		default:
			return c, invalid
		}
	}
	_, isMotion := motions[name]
	_, isAction := actions[name]
	aMatch := name == "gn" || name == "gN"
	if object || aMatch || isMotion || name == "/" || name == "?" || c.op == "" && isAction {
		return c, complete
	}
	return c, invalid
}

// sameAs has the keys that are only other names for a command.
var sameAs = map[string]string{
	"<S-Left>": "b", "<C-Left>": "B", "<S-Right>": "w", "<C-Right>": "W",
	"<S-Up>": "<C-b>", "<S-Down>": "<C-f>", "<C-Home>": "gg",
}

type parser struct {
	keys []Key
	i    int
}

func (p *parser) done() bool { return p.i >= len(p.keys) }

func (p *parser) peek() string {
	if p.done() {
		return ""
	}
	return p.keys[p.i].String()
}

func (p *parser) next() string {
	s := p.peek()
	p.i++
	return s
}

func (p *parser) count() int {
	n := 0
	for !p.done() && p.keys[p.i].isDigit() && (n > 0 || p.peek() != "0") {
		n = min(n*10+int(p.next()[0]-'0'), maxLine)
	}
	return n
}

// name reads a command name, which is one key or, after g, z, Z, [, ], Space
// or Ctrl-W, two.
func (p *parser) name() (string, parsed) {
	if p.done() {
		return "", incomplete
	}
	s := p.next()
	if same, ok := sameAs[s]; ok {
		return same, complete
	}
	switch s {
	case "g", "z", "Z", "[", "]", " ", "<C-w>":
		if p.done() {
			return s, incomplete
		}
		s += p.next()
	}
	return s, complete
}
