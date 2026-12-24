# goedit

[![Go Report Card](https://goreportcard.com/badge/github.com/kyleseneker/goedit)](https://goreportcard.com/report/github.com/kyleseneker/goedit)

A text editor for the terminal, written in Go. It works like Vim: you move around and give commands in Normal mode, and type text in Insert mode.

## Install

With Go 1.26 or later:

```sh
go install github.com/kyleseneker/goedit@latest
```

Or from a copy of the source, `go build`.

It is developed on macOS, and also builds for Linux, FreeBSD and Windows.

## Use

```sh
goedit notes.txt          # open a file, or start a new one
goedit +42 main.go        # start on line 42
goedit main.go main_test.go
```

If you have never used a modal editor, four things will get you through: `i` starts typing, `Esc` stops, `:w` saves, and `:q` quits.

### Moving

| Keys | Moves |
| --- | --- |
| `h` `j` `k` `l`, arrows | one character or line |
| `w` `b` `e` `ge`, or `W` `B` `E` `gE` | by word |
| `0` `^` `$` `g_` | within the line |
| `f` `F` `t` `T`, then `;` and `,` | to a character in the line |
| `gg` `G` `42G` | to the start, the end, or a line |
| `{` `}` | by paragraph |
| `%` | to the matching bracket |
| `H` `M` `L` | to the top, middle or bottom of the screen |
| `/` `?`, then `n` and `N` | to a search match |
| `*` `#` | to the next or previous use of the word under the cursor |
| `ma`, then `` `a `` or `'a` | back to a mark |
| `Ctrl-O` `Tab` | back and forward through earlier positions |
| `gj` `gk` `g0` `g$` | by rows of the screen, where a long line wraps |
| `Ctrl-D` `Ctrl-U` `Ctrl-F` `Ctrl-B` | by half a screen or a whole one |

### Changing text

An operator acts on whatever the motion after it covers, so `dw` deletes a word and `y}` copies to the end of the paragraph. Doubling it acts on lines: `dd`, `yy`.

| Operator | Does |
| --- | --- |
| `d` `c` `y` | delete, change, copy |
| `>` `<` | indent, unindent |
| `gu` `gU` `g~` | lower case, upper case, swap case |

After an operator, `i` and `a` name the thing the cursor is in: `ciw` changes a word, `di"` empties a string, `da(` deletes brackets and all. The things are `w` `W` `p` `"` `'` `` ` `` `(` `[` `{` `<`.

| Keys | Does |
| --- | --- |
| `i` `a` `I` `A` `o` `O` | start typing |
| `x` `D` `C` `s` `S` `r` `J` `~` | small edits |
| `p` `P` | put back what was copied or deleted |
| `u` `Ctrl-R` | undo, redo |
| `.` | repeat the last change |
| `v` `V` `Ctrl-V` | select characters, lines or a block, then use an operator |
| `I` `A` with a block selected | type before or after it on every line |
| `"a` before a command | use register `a`; `"+` is the system clipboard |
| `qa` … `q`, then `@a` | record and replay a macro |

Most commands take a count first, as in `3dd`.

### Finding things

Press `Space` and a menu shows what can follow:

| Keys | Does |
| --- | --- |
| `Space` `f`, or `Ctrl-P` | find a file by typing a few letters of its path |
| `Space` `/` | search the whole project as you type |
| `Space` `*` | search it for the word under the cursor |
| `Space` `b` | switch to an open file |
| `Space` `'` | go back to the last list |

In a list, the arrows or `Ctrl-N` and `Ctrl-P` move, and `Enter` opens. `Ctrl-V` and `Ctrl-S` open in a new window instead. `Ctrl-O` brings you back to where you were, even in another file.

The project is the Git repository you started in, without the files it ignores, or else the current directory.

### Windows

| Keys | Does |
| --- | --- |
| `Ctrl-W` `s` or `v` | split the window, one above the other or side by side |
| `Ctrl-W` `h` `j` `k` `l` | go to the window in that direction |
| `Ctrl-W` `w` | go to the next window |
| `Ctrl-W` `c` or `o` | close this window, or all the others |

### Commands

| Command | Does |
| --- | --- |
| `:w` `:w name` | save, or save a copy |
| `:q` `:q!` `:wq` `:x` | quit, discard and quit, save and quit; with several windows, close this one |
| `:qa` `:qa!` | quit however many windows there are |
| `:sp name` `:vs name` | split the window, showing another file if you name one |
| `:e name` `:e!` | open a file, or reload this one |
| `:bn` `:bp` `:b name` `:ls` `:bd` | move between open files, list them, close one |
| `:%s/old/new/g` | replace |
| `:42` | go to a line |
| `:set name` `:set noname` | change a setting |
| `:noh` | stop highlighting search matches |

Commands that work on lines take a range: `:2,5d`, `:%s/…/…/`, or a selection.

Settings are `number`, `relativenumber`, `wrap`, `hlsearch`, `syntax`, `clipboard` (use the system clipboard by default), `expandtab`, `tabstop` and `shiftwidth`. Indentation is detected from each file.

### Configuration

To keep settings, put them in `~/.config/goedit/config`, written as you would after `:set`:

```sh
relativenumber
clipboard
expandtab shiftwidth=2   # for new files
```

If `$XDG_CONFIG_HOME` is set, goedit looks there instead of `~/.config`.

### Colors

goedit colors Go, C and C++, Java, JavaScript and TypeScript, Python, Rust, Ruby, Lua, shell, SQL, HTML, CSS, JSON, YAML, TOML, Markdown, makefiles, Dockerfiles, patches and commit messages. It goes by the file's name, or a first line such as `#!/bin/sh`. If it guesses wrong, name the language: `:set filetype=python`, or `text` for none.

The colors are the ones your terminal is set to use, so they follow its theme.

### Differences from Vim

- Search patterns use [Go's syntax](https://pkg.go.dev/regexp/syntax), so it's `(a|b)+` rather than `\(a\|b\)\+`. They ignore case unless they contain a capital letter.
- `Space` opens a menu instead of moving right.
- Long lines wrap between words. With `:set nowrap` they scroll sideways instead.

## Your files

goedit tries hard not to lose or alter anything:

- Saving a file you haven't changed leaves it byte for byte the same, including Windows line endings, a missing final line break, and bytes that aren't valid text.
- Most saves write a new file and swap it into place, so a crash or full disk can't leave half a file. Files with several hard links or a different owner are written directly.
- It won't overwrite a file that something else has changed since you opened it, unless you add `!`.
- If goedit crashes or its terminal closes, unsaved changes go into `name.goedit-save` beside the original.

## Code

| Package | Holds |
| --- | --- |
| `internal/text` | characters and their width on screen |
| `internal/buffer` | a file's text, undo history, loading and saving |
| `internal/editor` | modes, commands and everything the keys do |
| `internal/project`, `internal/fuzzy` | finding files and text in a project |
| `internal/syntax` | working out which parts of a line to color |
| `internal/tui` | drawing and keyboard input, using [tcell](https://github.com/gdamore/tcell) |
| `internal/clipboard` | the system clipboard |

The editor package knows nothing about terminals, so its tests simply type keys and check the text that results. Each source file has its tests beside it. Run them with `go test ./...`.

## License

MIT. See [LICENSE](LICENSE).
