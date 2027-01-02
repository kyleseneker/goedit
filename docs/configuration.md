# Configuration

goedit works without any configuration. Settings change with `:set`, and a file keeps the ones you want every time.

## Settings

| Setting | Short | Default | Does |
|---------|-------|---------|------|
| `number` | `nu` | on | Show line numbers |
| `relativenumber` | `rnu` | off | Number lines by their distance from the cursor |
| `wrap` | | on | Continue long lines on the next row |
| `hlsearch` | `hls` | on | Highlight search matches |
| `syntax` | `syn` | on | Color text according to its language |
| `clipboard` | `cb` | off | Copy to and paste from the system clipboard by default |
| `expandtab` | `et` | off | Indent with spaces instead of tabs |
| `tabstop=4` | `ts` | 4 | How wide a tab looks, from 1 to 32 |
| `shiftwidth=4` | `sw` | 4 | How far `>` and `<` move text, from 1 to 32 |
| `textwidth=80` | `tw` | 80 | How wide [`gq`](editing.md#filling-paragraphs) makes lines, from 1 to 1000 |
| `smartindent` | `si` | on | [Indent new lines](#indentation) by the brackets around them |
| `recovery` | | on | [Keep copies of unsaved text](saving.md#after-a-power-cut) in case goedit is killed |
| `remember` | | on | [Pick up where you left off](files-and-windows.md#picking-up-where-you-left-off) in a file |
| `git` | | on | Mark lines that [differ from Git's copy](files-and-windows.md#what-youve-changed) |
| `lsp` | | on | Use [language servers](code.md) |
| `suggest` | | on | Suggest ways to finish a word as you type, and show what a function takes |
| `formatonsave` | `fos` | off | Have the language server format a file when you save it |
| `makeprg=make` | `mp` | by project | What [`:make`](running.md#what-they-run) runs |
| `testprg=make test` | | by project | What `:test` runs |
| `filetype=go` | `ft` | detected | The file's language, for colors and language servers |

| Command | Does |
|---------|------|
| `:set wrap` | Turn a setting on |
| `:set nowrap` | Turn it off |
| `:set tabstop=8` | Give it a value |
| `:set wrap?` | Show what it is now |

`:set` takes several at once: `:set expandtab shiftwidth=2`. `makeprg` and `testprg` take the rest of the line.

With both `number` and `relativenumber` on, the current line shows its real number and the others show their distance.

## Config File

Put settings in `~/.config/goedit/config`, written as you would after `:set`:

```sh
relativenumber
clipboard
expandtab shiftwidth=2   # for new files
```

It can also hold [key mappings](#key-mappings) and the [language servers](code.md#using-another-server) you prefer.

If `$XDG_CONFIG_HOME` is set, goedit looks for `goedit/config` in there instead. `#` starts a comment, and lines may
begin with `set`.

A line with a mistake doesn't stop the others. goedit starts, and the bottom of the screen says what was wrong with the
first one: `Config file: line 2: Unknown setting: relativenumbers`.

## Key Mappings

A mapping makes some keys stand for others. Put mappings in the config file, or type them after `:` to try them out:

```vim
imap jk <Esc>
nmap Y y$
nmap <Space>w :w<Enter>
vmap > >gv
```

These leave Insert mode with `jk`, copy to the end of the line with `Y`, save with `Space` `w`, and keep the selection
when you indent it.

| Command | Where It Works |
|---------|----------------|
| `nmap` | Normal mode |
| `vmap` | Visual mode |
| `imap` | Insert mode |
| `map` | Normal and Visual mode, and after an operator such as `d` |

`:map` lists your mappings, or `:imap` only those for Insert mode, and `:map Y` shows one. `:unmap Y` drops it, and `nmap Q <Nop>` makes a key do nothing.

Write special keys as `<Esc>`, `<Enter>`, `<Tab>`, `<Space>`, `<BS>`, `<Del>`, `<Up>`, `<PageUp>`, or `<C-s>` for
`Ctrl-S`. `<S-Left>` and `<C-Left>` are an arrow with `Shift` or `Ctrl`. `<lt>` is a plain `<`. `<Leader>` is the same as
`<Space>`, and mappings that begin with it show up in the [`Space` menu](finding.md).

These can't be mapped: function keys, `Ctrl-C`, `Ctrl-Z`, and keys with `Alt`. Nor can `Shift` or `Ctrl` with a special
key, unless [goedit has a use for it](keys.md).

When goedit gets a key that a longer mapping starts with, it waits a second for the rest. The bottom of the screen shows
what it's waiting with.

The keys on the right do what they always do, even if you've mapped them too. That's what Vim's `nnoremap` is for, and
goedit takes that name as well. A comment can't follow a mapping on the same line.

## Indentation

goedit looks at how a file is already indented when it opens it, and does the same. A file indented with tabs gets tabs,
and one indented with two spaces gets two spaces.

A new file, or one with no indentation to go by, gets what's usual for its language:

| Language | Indentation |
|----------|-------------|
| Go, Makefiles | Tabs |
| Python, Rust, Java | Four spaces |
| JavaScript, TypeScript, JSON, HTML, CSS, Ruby, Lua, TOML, Markdown | Two spaces |
| YAML | Two spaces |
| Anything else | Tabs |

`expandtab` and `shiftwidth` in your config file replace these, and `noexpandtab` asks for tabs. Go and Makefiles get
tabs regardless, and YAML gets spaces, because the language needs them or everyone agrees on them.

If it guesses wrong, `:set` changes the current file, and files you open after it that have no indentation of their own.

A new line starts with the same indentation as the one before. If that one leaves a bracket open, or ends in a colon in
Python or YAML, the new line goes a step further in. A closing bracket at the start of a line moves back under the line
that it belongs to. `:set nosmartindent` leaves only the first part. To indent lines that are already there, use
[`=`](editing.md#indenting-code).

With `expandtab` on, `Backspace` at the start of a line removes a whole step of indentation.

## Colors

The colors are the ones your terminal is set to use, so they follow its theme. If the environment variable
[`NO_COLOR`](https://no-color.org) is set, there are none, and matches are shown the same way as a selection.

goedit goes by the file's name, or by a first line such as `#!/bin/sh`. If it guesses wrong, name the language with
`:set filetype=python`. `text` means none.

| Language | `filetype` |
|----------|------------|
| Go | `go` |
| C and C++ | `c` |
| Java | `java` |
| JavaScript and TypeScript | `javascript` |
| Python | `python` |
| Rust | `rust` |
| Ruby | `ruby` |
| Lua | `lua` |
| Shell | `shell` |
| SQL | `sql` |
| HTML and XML | `html` |
| CSS | `css` |
| JSON | `json` |
| YAML | `yaml` |
| TOML and INI | `toml` |
| Markdown | `markdown` |
| Makefiles | `make` |
| Dockerfiles | `dockerfile` |
| Patches | `diff` |
| Commit messages | `commit` |

goedit works as Git's editor with `git config --global core.editor goedit`, and colors commit messages. `:cq` calls off
the commit.
