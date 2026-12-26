package editor

import (
	"regexp"
	"strings"

	"github.com/kyleseneker/goedit/internal/text"
)

var (
	quoteMark  = regexp.MustCompile(`^\s*(>\s?)+`)
	commitMark = regexp.MustCompile(`^(#|\s*(>\s?)+)`) // Git leaves out what comes after a "#"
	starMark   = regexp.MustCompile(`^\s*\*(\s|$)`)
	docMark    = regexp.MustCompile(`^\s*(//+!?|#+:?|--+|;+) ?`) // of comments, also ones that explain code
	noMark     = regexp.MustCompile(`^`)
	commentEnd = regexp.MustCompile(`\*/|-->|\]\]|"""|'''`)
	listMark   = regexp.MustCompile(`^([-*+•]|\d{1,3}[.)])(\s+|$)`)
	fenceMark  = regexp.MustCompile("^(`{3,}[^`]*|~{3,}.*)$")
	docField   = regexp.MustCompile(`^(\*{0,2}\w+(( \([^)]*\))?:| --)\s|:\w)`) // as in "name (int): what it is"
	docTag     = regexp.MustCompile(`^@[A-Za-z]`)
	// ownLine has a layout of its own: headings, tables, rules, the targets of
	// links, and HTML tags on a line of their own.
	ownLine = regexp.MustCompile(`^(#{1,6}(\s|$)|\||([-*_=~+#/.]\s?){3,}$|=+$|--+$|\[[^\]]+\]:|</?[A-Za-z!][^>]*>$)`)
	docCode = regexp.MustCompile(`^(>>>|\.\.\s)`)
	// These comments are meant for programs. The last ones are only if there's
	// no space in front.
	forPrograms = regexp.MustCompile(`^(\+build|@ts-|eslint-|prettier-|clang-format|NOLINT|noqa|type: ignore|shellcheck |frozen_string_literal|-\*-|syntax=|vim:|#(include|define|if|endif|pragma)\b)`)
	directive   = regexp.MustCompile(`^(!|[a-z]+:\S|nolint|export |line |#?(region|endregion))`)
)

// passage is a line of text, apart from what makes it a comment or a quote.
type passage struct {
	mark, body string
	marks      *regexp.Regexp // finds the mark in a line like this one
	comment    bool           // it is in one
	doc        bool           // it is in a string that explains some Python code
}

type passageKind int

const (
	ordinaryText passageKind = iota
	noText
	listText  // starts an item in a list
	tagText   // starts with something like "@param"
	fenceText // starts or ends code
	ownText   // stays on a line of its own
)

// is reports whether the file is in a language.
func (f *File) is(language string) bool { return f.language != nil && f.language.Name == language }

// passageAt returns the text in a line, if there is nothing else in it.
func (f *File) passageAt(n int) (p passage, ok bool) {
	line := f.Line(n)
	switch {
	case f.is("commit"):
		return passage{marks: commitMark}.read(line), !strings.HasPrefix(line, "#")
	case f.isProse():
		return passage{marks: quoteMark}.read(line), true
	}
	switch comment, str := f.colors.Inside(n); {
	case comment:
		return passage{marks: starMark, comment: true}.read(line), !commentEnd.MatchString(line)
	case str:
		return passage{marks: noMark, doc: true}.read(line), f.is("python") && !commentEnd.MatchString(line)
	}
	open, end := f.language.Comment()
	ok = open != "" && end == "" && strings.HasPrefix(line[len(text.Indent(line)):], open)
	return passage{marks: docMark, comment: true}.read(line), ok
}

// read returns what a line says if it is of the same sort.
func (p passage) read(line string) passage {
	p.mark = p.marks.FindString(line)
	p.body = line[len(p.mark):]
	return p
}

// trim only takes away the spaces that say nothing, unlike the wide ones that
// start a paragraph in Japanese.
func trim(s string) string { return strings.TrimRight(s[len(text.Indent(s)):], " \t") }

func (p passage) kind() passageKind {
	s := trim(p.body)
	tight := p.mark != "" && p.body == s && !strings.HasSuffix(p.mark, " ")
	switch {
	case s == "":
		return noText
	case fenceMark.MatchString(s):
		return fenceText
	case ownLine.MatchString(s), columns.MatchString(s), tableRule.MatchString(s), p.doc && docCode.MatchString(s), p.comment && forPrograms.MatchString(s),
		p.comment && tight && directive.MatchString(s):
		return ownText
	case listMark.MatchString(s):
		p.mark, p.body = "- ", s[len(listMark.FindString(s)):]
		if in := p.kind(); in == ownText || in == fenceText {
			return in // it is all there is in the item
		}
		return listText
	case p.doc && docField.MatchString(s):
		return listText
	case p.comment && docTag.MatchString(s):
		return tagText
	}
	return ordinaryText
}
