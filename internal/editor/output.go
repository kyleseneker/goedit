package editor

import (
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/kyleseneker/goedit/internal/buffer"
)

// placeForms are the ways that compilers and tests write down a place in a file:
// its name, the line, and perhaps the column.
var placeForms = []*regexp.Regexp{
	regexp.MustCompile(`File "([^"]+)", line (\d+)()`),                                   // Python
	regexp.MustCompile(`([^\s()'"<>\[\]]+)\((\d+)(?:, ?(\d+))?\)`),                       // TypeScript, C#
	regexp.MustCompile(`^\s*((?:[A-Za-z]:[\\/])?[^:]+):(\d+)(?::(\d+))?`),                // there may be spaces in it
	regexp.MustCompile(`((?:[A-Za-z]:[\\/])?[^\s:()'"<>\[\],]+):\[?(\d+)(?:[:,](\d+))?`), // anywhere in a line
}

var (
	// terminalCodes set colors and the like.
	terminalCodes = regexp.MustCompile(`\x1b(?:\[[0-9;?]*[ -/]*[@-~]|\][^\x07\x1b]*(?:\x07|\x1b\\)|[@-Z^_])`)
	// goPackage ends what "go test" says about a package, where files are named
	// without their folder.
	goPackage = regexp.MustCompile(`^(?:FAIL|ok  )\t(\S+)`)
	// aboutMake is make saying that something failed, and where it was told to do that.
	aboutMake = regexp.MustCompile(`^\S*make(?:\.exe)?(?:\[\d+\])?: `)
)

// output is what a command printed.
type output struct {
	dir   string          // where it ran
	top   string          // the folder of the project
	files func() []string // the files in there

	named map[string][]string  // those, by their name without the folder
	known map[[2]string]string // where a name in a Go package leads
}

// read lists the lines. Choosing one that mentions a place in the project goes
// there.
func (o *output) read(s string) []choice {
	lines := strings.Split(terminalCodes.ReplaceAllString(strings.ReplaceAll(s, "\r\n", "\n"), ""), "\n")
	var all []choice
	pkg := ""
	for _, line := range slices.Backward(lines) {
		line = strings.TrimRight(line[strings.LastIndexByte(line, '\r')+1:], " \t") // or else it was written over
		if line == "" {
			continue
		}
		if m := goPackage.FindStringSubmatch(line); m != nil {
			pkg = m[1]
		}
		all = append(all, o.choice(strings.ReplaceAll(line, "\t", "    "), pkg))
	}
	slices.Reverse(all)
	for i := range all { // some say what is wrong on the line before
		if c := &all[i]; c.placed && i > 0 && !strings.ContainsFunc(c.text[c.at[len(c.at)-1]+1:], unicode.IsLetter) && !all[i-1].placed {
			c.about = all[i-1].text
		}
	}
	return all
}

// choice returns what to list for a line.
func (o *output) choice(line, pkg string) choice {
	if aboutMake.MatchString(line) {
		return choice{text: line, plain: true}
	}
	for _, form := range placeForms {
		for _, m := range form.FindAllStringSubmatchIndex(line, -1) {
			file := o.find(line[m[2]:m[3]], pkg)
			if file == "" {
				continue
			}
			n, _ := strconv.Atoi(line[m[4]:m[5]])
			col := 0
			if m[6] >= 0 {
				col, _ = strconv.Atoi(line[m[6]:m[7]])
			}
			p := buffer.Pos{Line: max(0, n-1), Col: max(0, col-1)}
			c := choice{text: line, path: file, placed: true, from: p, to: p}
			for i := m[2]; i < m[1]; i++ {
				c.at = append(c.at, i)
			}
			return c
		}
	}
	return choice{text: line, plain: true}
}

// find returns the path of a file in the project from what a command calls it, or
// "" if there is none.
func (o *output) find(name, pkg string) string {
	key := [2]string{name, pkg}
	if found, ok := o.known[key]; ok {
		return found
	}
	if o.known == nil {
		o.known = map[[2]string]string{}
	}
	o.known[key] = o.look(name, pkg)
	return o.known[key]
}

func (o *output) look(name, pkg string) string {
	bare := !strings.ContainsAny(name, `/\`)
	if bare && pkg != "" {
		if file := o.inPackage(name, pkg); file != "" {
			return file
		}
	}
	file := name
	if !filepath.IsAbs(name) {
		file = filepath.Join(o.dir, name)
	}
	if info, err := os.Stat(file); err == nil {
		if info.Mode().IsRegular() && o.ours(file) {
			return short(realPath(file))
		}
		return ""
	}
	if all := o.called(name); len(all) == 1 {
		return tidy(filepath.Join(o.top, all[0]))
	}
	return ""
}

// ours reports whether a file is one that the user may want to change, and not
// from a library.
func (o *output) ours(file string) bool {
	inside, err := filepath.Rel(realPath(o.top), realPath(file))
	if err != nil || !filepath.IsLocal(inside) {
		return false
	}
	return !slices.ContainsFunc(strings.Split(filepath.ToSlash(inside), "/"), func(s string) bool {
		return s[0] == '.' || s == "node_modules" || s == "site-packages"
	})
}

// called returns the files in the project whose path ends in a name.
func (o *output) called(name string) []string {
	if o.named == nil {
		o.named = map[string][]string{}
		for _, file := range o.files() {
			o.named[path.Base(file)] = append(o.named[path.Base(file)], file)
		}
	}
	name = path.Clean(filepath.ToSlash(name))
	var all []string
	for _, file := range o.named[path.Base(name)] {
		if strings.HasSuffix("/"+file, "/"+name) {
			all = append(all, file)
		}
	}
	return all
}

// inPackage returns a file in a Go package. Which folder that is in shows from
// the end of the package's path.
func (o *output) inPackage(name, pkg string) string {
	best, most := "", -1
	for _, file := range o.called(name) {
		dir := strings.TrimSuffix(file, name) // with a slash at the end, or nothing
		if strings.HasSuffix("/"+pkg+"/", "/"+dir) && len(dir) > most {
			best, most = tidy(filepath.Join(o.top, file)), len(dir)
		}
	}
	return best
}
