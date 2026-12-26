package syntax

import (
	"path/filepath"
	"slices"
	"strings"
)

func words(s string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(s) {
		m[w] = true
	}
	return m
}

// The usual kinds of string.
var (
	double       = quote{pair: pair{`"`, `"`}}
	single       = quote{pair: pair{"'", "'"}}
	doubleMulti  = quote{pair: pair{`"`, `"`}, multi: true}
	singleRaw    = quote{pair: pair{"'", "'"}, raw: true}
	singleMulti  = quote{pair: pair{"'", "'"}, raw: true, multi: true}
	backquoteRaw = quote{pair: pair{"`", "`"}, raw: true, multi: true}
	backquote    = quote{pair: pair{"`", "`"}, multi: true, holes: true}
	triple       = quote{pair: pair{`"""`, `"""`}, multi: true}
	tripleSingle = quote{pair: pair{"'''", "'''"}, multi: true}
)

// hashed returns the kinds of raw string that Rust has, which can hold quotes if
// there are more "#" around them than in them.
func hashed(prefix string) []quote {
	var all []quote
	for n := range 5 {
		marks := strings.Repeat("#", n)
		all = append(all, quote{pair: pair{prefix + marks + `"`, `"` + marks}, raw: true, multi: true})
	}
	return all
}

var (
	slashStar = []pair{{"/*", "*/"}}
	angles    = []pair{{"<!--", "-->"}}
)

var languages = []*Language{
	{
		Name: "go", comments: []string{"//"}, blocks: slashStar, calls: true,
		quotes: []quote{double, single, backquoteRaw},
		keywords: words(`break case chan const continue default defer else fallthrough for func go goto if import
			interface map package range return select struct switch type var`),
		types: words(`any bool byte comparable complex64 complex128 error float32 float64 int int8 int16 int32 int64
			rune string uint uint8 uint16 uint32 uint64 uintptr`),
		constants: words("true false nil iota"),
	},
	{
		Name: "c", comments: []string{"//"}, blocks: slashStar, calls: true, directive: '#',
		quotes: []quote{double, single},
		keywords: words(`auto break case catch class const constexpr continue co_await co_return co_yield default delete
			do else enum explicit export extern final for friend goto if inline mutable namespace new noexcept operator
			override private protected public register requires return sizeof static static_assert struct switch template
			this throw try typedef typename union using virtual volatile while`),
		types: words(`bool char char8_t char16_t char32_t double float int int8_t int16_t int32_t int64_t long short signed
			size_t ssize_t uint8_t uint16_t uint32_t uint64_t unsigned void wchar_t`),
		constants: words("true false NULL nullptr"),
	},
	{
		Name: "java", comments: []string{"//"}, blocks: slashStar, calls: true, sigil: '@',
		quotes: []quote{triple, double, single},
		keywords: words(`abstract assert break case catch class const continue default do else enum extends final finally
			for goto if implements import instanceof interface native new package permits private protected public record
			return sealed static strictfp super switch synchronized this throw throws transient try var volatile while yield`),
		types:     words("boolean byte char double float int long short void String Object"),
		constants: words("true false null"),
	},
	{
		Name: "javascript", comments: []string{"//"}, blocks: slashStar, calls: true, regexes: true, letters: "$",
		quotes: []quote{double, single, backquote},
		keywords: words(`abstract as async await break case catch class const continue debugger declare default delete do
			else enum export extends finally for from function get if implements import in instanceof interface is keyof
			let namespace new of private protected public readonly return satisfies set static super switch this throw try
			type typeof var void while with yield`),
		types:     words("any bigint boolean never number object string symbol unknown"),
		constants: words("true false null undefined NaN Infinity"),
	},
	{
		Name: "python", comments: []string{"#"}, calls: true, sigil: '@', colons: true,
		quotes: []quote{triple, tripleSingle, double, single},
		keywords: words(`and as assert async await break case class continue def del elif else except finally for from
			global if import in is lambda match nonlocal not or pass raise return try while with yield`),
		types:     words("bool bytes dict float frozenset int list object set str tuple type"),
		constants: words("True False None self cls"),
	},
	{
		Name: "rust", comments: []string{"//"}, blocks: slashStar, nest: true, calls: true,
		quotes: slices.Concat([]quote{doubleMulti, {pair: pair{"'", "'"}, short: true}}, hashed("r"), hashed("br")),
		keywords: words(`as async await break const continue crate dyn else enum extern fn for if impl in let loop match mod
			move mut pub ref return static struct super trait type unsafe use where while`),
		types: words(`bool char f32 f64 i8 i16 i32 i64 i128 isize str u8 u16 u32 u64 u128 usize Self String Vec Option
			Result Box`),
		constants: words("true false self None Some Ok Err"),
	},
	{
		Name: "ruby", comments: []string{"#"}, spaced: true, calls: true, sigil: '@',
		blocks: []pair{{"=begin", "=end"}}, quotes: []quote{double, single},
		keywords: words(`alias and begin break case class def defined? do else elsif end ensure for if in module next not or
			redo rescue retry return self super then undef unless until when while yield require require_relative
			attr_reader attr_writer attr_accessor private protected public`),
		constants: words("true false nil"),
	},
	{
		Name: "lua", comments: []string{"--"}, blocks: []pair{{"--[[", "]]"}}, calls: true,
		quotes:    []quote{double, single, {pair: pair{"[[", "]]"}, raw: true, multi: true}},
		keywords:  words(`and break do else elseif end for function goto if in local not or repeat return then until while`),
		constants: words("true false nil self"),
	},
	{
		Name: "shell", comments: []string{"#"}, spaced: true, sigil: '$',
		quotes: []quote{doubleMulti, singleMulti},
		keywords: words(`case do done elif else esac fi for function if in select then until while break continue return
			exit export local readonly declare set unset shift source trap eval exec`),
		types: words("alias cd echo printf read test true false"),
	},
	{
		Name: "sql", comments: []string{"--"}, blocks: slashStar, ignoreCase: true, calls: true,
		quotes: []quote{singleMulti, double},
		keywords: words(`add all alter and as asc begin between by case check column commit constraint create cross database
			default delete desc distinct drop else end exists foreign from full group having if in index inner insert into
			is join key left like limit not offset on or order outer primary references returning right rollback select set
			table then transaction union unique update using values view when where with`),
		types: words(`bigint blob boolean char date datetime decimal double float int integer json jsonb numeric real serial
			smallint text time timestamp uuid varchar`),
		constants: words("true false null"),
	},
	{
		Name: "css", comments: nil, blocks: slashStar, separator: ':', letters: "-", sigil: '@', calls: true,
		quotes:    []quote{double, single},
		constants: words("auto none inherit initial unset"),
	},
	{
		Name: "json", comments: []string{"//"}, blocks: slashStar, separator: ':',
		quotes: []quote{double}, constants: words("true false null"),
	},
	{
		Name: "yaml", comments: []string{"#"}, spaced: true, separator: ':', letters: "-", colons: true,
		quotes: []quote{double, singleRaw}, constants: words("true false null yes no on off"),
	},
	{
		Name: "toml", comments: []string{"#", ";"}, spaced: true, separator: '=', letters: "-.",
		quotes: []quote{triple, tripleSingle, double, singleRaw}, constants: words("true false"),
	},
	{
		Name: "make", comments: []string{"#"}, spaced: true, separator: ':', letters: "-.", sigil: '$',
		keywords: words("define else endef endif export ifdef ifeq ifndef ifneq include override unexport vpath"),
	},
	{
		Name: "dockerfile", comments: []string{"#"}, spaced: true, sigil: '$', quotes: []quote{double, singleRaw},
		keywords: words(`ADD ARG AS CMD COPY ENTRYPOINT ENV EXPOSE FROM HEALTHCHECK LABEL MAINTAINER ONBUILD RUN SHELL
			STOPSIGNAL USER VOLUME WORKDIR`),
	},
	{Name: "html", blocks: angles, custom: markup},
	{Name: "markdown", blocks: angles, custom: markdown},
	{Name: "diff", custom: byPrefix([]prefix{
		{"diff ", Heading}, {"index ", Comment}, {"+++", Heading}, {"---", Heading},
		{"@@", Constant}, {"+", Added}, {"-", Removed},
	})},
	{Name: "commit", comments: []string{"#"}, custom: byPrefix([]prefix{{"#", Comment}})},
	{Name: "text", custom: byPrefix(nil)},
}

// endings maps the end of a file's name, with its dot, to a language.
var endings = map[string]string{
	".txt": "text", ".log": "text",
	".go": "go",
	".c":  "c", ".h": "c", ".cc": "c", ".cpp": "c", ".cxx": "c", ".hh": "c", ".hpp": "c", ".m": "c",
	".java": "java",
	".js":   "javascript", ".jsx": "javascript", ".mjs": "javascript", ".cjs": "javascript",
	".ts": "javascript", ".tsx": "javascript",
	".py": "python", ".pyi": "python", ".rs": "rust", ".rb": "ruby", ".lua": "lua",
	".sh": "shell", ".bash": "shell", ".zsh": "shell", ".sql": "sql",
	".css": "css", ".scss": "css", ".less": "css",
	".json": "json", ".jsonc": "json", ".yaml": "yaml", ".yml": "yaml",
	".toml": "toml", ".ini": "toml", ".cfg": "toml", ".conf": "toml",
	".mk": "make", ".html": "html", ".htm": "html", ".xml": "html", ".svg": "html", ".vue": "html",
	".md": "markdown", ".markdown": "markdown", ".diff": "diff", ".patch": "diff",
}

// names maps whole file names to a language.
var names = map[string]string{
	"Makefile": "make", "makefile": "make", "GNUmakefile": "make",
	"Dockerfile": "dockerfile", "Containerfile": "dockerfile",
	"go.mod": "go", "go.work": "go", "Gemfile": "ruby", "Rakefile": "ruby",
	".bashrc": "shell", ".bash_profile": "shell", ".profile": "shell", ".zshrc": "shell", ".zshenv": "shell",
	".gitconfig": "toml", ".editorconfig": "toml",
	"COMMIT_EDITMSG": "commit", "MERGE_MSG": "commit", "TAG_EDITMSG": "commit",
}

// interpreters maps the program named on a script's first line to a language.
var interpreters = map[string]string{
	"sh": "shell", "bash": "shell", "zsh": "shell", "dash": "shell", "python": "python", "node": "javascript",
	"ruby": "ruby", "lua": "lua",
}

// Named returns the language with the given name, or nil. "text" is the name
// for having no colors.
func Named(name string) *Language {
	for _, l := range languages {
		if l.Name == name {
			return l
		}
	}
	return nil
}

// Detect works out a file's language from its path, or failing that its first
// line. It returns nil if it can't tell.
func Detect(path, first string) *Language {
	base := filepath.Base(path)
	if l := Named(names[base]); l != nil {
		return l
	}
	if l := Named(endings[strings.ToLower(filepath.Ext(base))]); l != nil {
		return l
	}
	script, ok := strings.CutPrefix(first, "#!")
	if !ok {
		return nil
	}
	for _, w := range strings.Fields(script) {
		// The program may be an argument to env, and may end in a version.
		w = strings.TrimRight(filepath.Base(w), "0123456789.")
		if l := Named(interpreters[w]); l != nil {
			return l
		}
	}
	return nil
}
