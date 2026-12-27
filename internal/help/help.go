// Package help turns the documentation, which is written for a browser, into
// pages to read in a terminal and topics to find in them.
package help

import (
	"html"
	"io/fs"
	"regexp"
	"strings"

	"github.com/kyleseneker/goedit/internal/text"
)

// Page is a page of the documentation.
type Page struct {
	Title  string
	Lines  []string
	Topics []Topic
}

// Topic is something that a page explains.
type Topic struct {
	Text string
	Line int // where it is in the page, from 0
}

// names are the pages that are about using the editor, the ones most likely to
// have an answer first.
var names = []string{
	"keys", "commands", "configuration", "editing", "searching", "finding",
	"files-and-windows", "running", "code", "saving", "vim-differences", "stability", "tutorial", "install",
}

// Load reads the pages.
func Load(docs fs.FS) ([]Page, error) {
	var all []Page
	for _, name := range names {
		data, err := fs.ReadFile(docs, name+".md")
		if err != nil {
			return nil, err
		}
		all = append(all, parse(strings.ReplaceAll(string(data), "\r\n", "\n")))
	}
	return all, nil
}

var item = regexp.MustCompile(`^\s*(- |\d+\. )`)

// parse lays out a page. Paragraphs become one line each, to be wrapped to
// suit the window, and tables get even columns.
func parse(markdown string) Page {
	var p Page
	section := ""
	lines := strings.Split(strings.TrimRight(markdown, "\n"), "\n")
	open := false // the last line can be carried on
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		switch {
		case strings.HasPrefix(line, "```"):
			block := []string{line}
			for i++; i < len(lines) && lines[i] != "```"; i++ {
				block = append(block, lines[i])
			}
			if line != "```mermaid" { // there is no way to show a diagram
				p.add(append(block, "```")...)
			}
			open = false
		case strings.HasPrefix(line, "!["): // nor a picture
			open = false
		case strings.HasPrefix(line, "|"):
			var rows [][]string
			for ; i < len(lines) && strings.HasPrefix(lines[i], "|"); i++ {
				rows = append(rows, cells(lines[i]))
			}
			i--
			p.table(rows, section)
			open = false
		case strings.HasPrefix(line, "#"):
			title := strings.TrimLeft(line, "# ")
			if p.Title == "" {
				p.Title = title
			} else {
				p.Topics = append(p.Topics, Topic{title + "  (" + p.Title + ")", len(p.Lines)})
			}
			section = title
			p.add(line)
			open = false
		case line == "":
			p.add("")
			open = false
		case open && !item.MatchString(line):
			p.Lines[len(p.Lines)-1] += " " + clean(strings.TrimSpace(line))
		default:
			p.add(clean(line))
			open = true
		}
	}
	return p
}

// add adds lines, but no more than one blank one in a row.
func (p *Page) add(lines ...string) {
	if n := len(p.Lines); lines[0] == "" && (n == 0 || p.Lines[n-1] == "") {
		return
	}
	p.Lines = append(p.Lines, lines...)
}

func cells(row string) []string {
	var all []string
	for s := range strings.SplitSeq(strings.Trim(row, "| "), "|") {
		all = append(all, clean(strings.TrimSpace(s)))
	}
	return all
}

// table lays out a table, whose second row only divides the titles from the
// rest. Every other row is a topic.
func (p *Page) table(rows [][]string, section string) {
	widths := make([]int, len(rows[0]))
	for i, row := range rows {
		for j := range min(len(row), len(widths)) {
			if i != 1 {
				widths[j] = max(widths[j], width(row[j]))
			}
		}
	}
	for j := range rows[1] {
		n := widths[min(j, len(widths)-1)]
		if j == len(rows[1])-1 {
			n = min(n, 40) // it mustn't wrap
		}
		rows[1][j] = strings.Repeat("─", n)
	}
	for i, row := range rows {
		if i > 1 {
			p.Topics = append(p.Topics, Topic{unquote(strings.Join(slim(row), "  ")) + "  (" + section + ")", len(p.Lines)})
		}
		line := ""
		for j, s := range row {
			if line += s; j < len(row)-1 {
				line += strings.Repeat(" ", max(0, widths[min(j, len(widths)-1)]-width(s))+2)
			}
		}
		p.add(strings.TrimRight(line, " "))
	}
}

// slim leaves out the cells with nothing in them.
func slim(row []string) []string {
	var all []string
	for _, s := range row {
		if s != "" {
			all = append(all, s)
		}
	}
	return all
}

func width(s string) int { return text.Column(s, len(s), 1) }

var (
	link   = regexp.MustCompile(`\[([^\[\]]+)\]\([^()]*\)`)
	inline = regexp.MustCompile(`</?code>`)
	quoted = regexp.MustCompile("``.+?``")
)

// unquote takes off the backquotes around keys and code, but not one that is a
// key itself.
func unquote(s string) string {
	s = quoted.ReplaceAllStringFunc(s, func(s string) string {
		return strings.ReplaceAll(strings.TrimSpace(strings.Trim(s, "`")), "`", "\x00")
	})
	return strings.ReplaceAll(strings.ReplaceAll(s, "`", ""), "\x00", "`")
}

// clean leaves out the parts of a line that only matter to a browser.
func clean(line string) string {
	return html.UnescapeString(inline.ReplaceAllString(link.ReplaceAllString(line, "$1"), "`"))
}
