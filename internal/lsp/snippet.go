package lsp

import "strings"

// ParseSnippet reads text that has places to fill in, such as "color: $1;". It
// returns what goes before the first of them, where the cursor belongs, and
// what goes after it.
//
// A place may hold an example. That stays if there is only one, as in
// "${1:false}". Otherwise it would have to be deleted from each before typing,
// as in "rgb(${1:red}, ${2:green}, ${3:blue})".
func ParseSnippet(s string) (before, after string) {
	p := &snippet{rest: s}
	parts := p.parts(false)
	first, several := 0, false
	eachPlace(parts, func(n int) {
		several = several || first > 0 && n > 0 && n != first
		if n > 0 && (first == 0 || n < first) {
			first = n
		}
	})
	var sb strings.Builder
	at := -1
	var write func([]part)
	write = func(parts []part) {
		for _, p := range parts {
			sb.WriteString(p.text)
			if !p.place || !several {
				write(p.in)
			}
			if p.place && p.number == first && at < 0 {
				at = sb.Len()
			}
		}
	}
	write(parts)
	out := sb.String()
	if at < 0 {
		at = len(out)
	}
	return out[:at], out[at:]
}

// part is a piece of a snippet: some text, or something with parts inside.
type part struct {
	text   string
	place  bool // to fill in
	number int  // of the place. They are gone through in order, with 0 last.
	in     []part
}

func eachPlace(parts []part, visit func(number int)) {
	for _, p := range parts {
		if p.place {
			visit(p.number)
		}
		eachPlace(p.in, visit)
	}
}

type snippet struct {
	rest  string
	depth int // of the place that is being read
}

// maxDepth is how deep places may be inside of others. No real snippet comes near
// it, and one that went on and on would use up all memory for the stack.
const maxDepth = 100

// parts reads up to the end or, inside of something, the "}" that closes it.
func (p *snippet) parts(inside bool) (all []part) {
	for p.rest != "" {
		switch c := p.rest[0]; {
		case c == '}' && inside:
			p.rest = p.rest[1:]
			return all
		case c == '$':
			p.rest = p.rest[1:]
			all = append(all, p.dollar())
		case c == '\\' && len(p.rest) > 1 && strings.IndexByte(`$}\`, p.rest[1]) >= 0:
			all = append(all, part{text: p.rest[1:2]})
			p.rest = p.rest[2:]
		default:
			n := 1 + strings.IndexAny(p.rest[1:], `$}\`)
			if n == 0 {
				n = len(p.rest)
			}
			all = append(all, part{text: p.rest[:n]})
			p.rest = p.rest[n:]
		}
	}
	return all
}

// dollar reads what comes after a "$".
func (p *snippet) dollar() part {
	if p.depth == maxDepth {
		return part{text: "$"}
	}
	p.depth++
	defer func() { p.depth-- }()
	braces := strings.HasPrefix(p.rest, "{")
	p.rest = strings.TrimPrefix(p.rest, "{")
	end := 0
	for end < len(p.rest) && isNamed(p.rest[end]) && (isDigit(p.rest[end]) || !isDigit(p.rest[0])) {
		end++
	}
	name := p.rest[:end]
	p.rest = p.rest[end:]
	if name == "" { // it stands for itself
		if braces {
			return part{text: "${"}
		}
		return part{text: "$"}
	}
	out := part{place: isDigit(name[0])}
	for _, c := range name {
		if out.place {
			out.number = min(out.number*10+int(c-'0'), 1000)
		}
	}
	switch {
	case !braces:
	case strings.HasPrefix(p.rest, ":"):
		p.rest = p.rest[1:]
		out.in = p.parts(true)
	default: // a choice, a change to make to it, or nothing
		inside := p.rest
		p.parts(true)
		inside = inside[:len(inside)-len(p.rest)]
		if choices, ok := strings.CutPrefix(inside, "|"); ok {
			first, _, _ := strings.Cut(strings.TrimSuffix(choices, "|}"), ",")
			out.in = []part{{text: first}}
		}
	}
	return out
}

func isDigit(c byte) bool { return '0' <= c && c <= '9' }

func isNamed(c byte) bool {
	return isDigit(c) || c == '_' || 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z'
}
