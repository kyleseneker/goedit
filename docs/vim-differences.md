# Differences from Vim

goedit has Vim's everyday keys, and they do what your fingers expect. This page is about the rest.

## What Works Another Way

| Thing | In goedit |
|-------|-----------|
| Patterns | They use [Go's syntax](https://pkg.go.dev/regexp/syntax), so it's <code>(a&#124;b)+</code> where Vim has <code>&#92;(a&#92;&#124;b&#92;)&#92;+</code>, and `\b` where Vim has `\<` and `\>` |
| Case in searches | Ignored unless the pattern has a capital, as with Vim's `ignorecase` and `smartcase` |
| `:s` flags | `g`, `i`, and `c` only. With any other, nothing is replaced |
| `&` and `g&` | They use the pattern of the last `:s`, even if you've searched for something else since |
| Long lines | They wrap between words, as with Vim's `linebreak` |
| `u` | It undoes a change to several files, such as a rename, only in the one you're in. [`Space` `u`](code.md#changing-code) undoes it in all of them |
| Unsaved files | You can switch away from one without saving it, as with Vim's `hidden` |
| `:w name` | It refuses if `name` exists, and `!` overwrites it |
| `:g/pattern/` | With no command, it lists the lines [to choose from](commands.md#on-every-matching-line) |
| `:sort` | `n` takes decimals too, and `u` drops lines that are the same all through, wherever they are |
| `:norm` | Special keys are written out, as in `<Esc>` |
| Key mappings | `map` and `noremap` are [the same](configuration.md#key-mappings): what a mapping stands for is never mapped again. `<Leader>` is `Space` |
| Macros | In a register, special keys are written out, as in `A;<Esc>j`. Running lines you've copied doesn't press `Enter` after the last one |
| Digit registers | `"1` to `"9` only hold what you put there. Deleted text doesn't move through them |
| `Ctrl-A` and dashes | In `2026-01-05`, the dashes aren't minus signs, so `Ctrl-A` on the `05` gives `06` |
| `gf` | It goes to the line number after the name, as `gF` does |
| `gr` and `gI` | They go to [where something is used](code.md#looking-around) and to what implements it. `0i` types at the start of a line, as Vim's `gI` does |
| `Ctrl-T` | There are no tags, so it goes back from whatever `gd`, `gf`, or a choice from a list led to |
| `Ctrl-^` | It goes back to the file the window showed before only while that's open |
| `Space` and `Ctrl-P` | `Space` opens a menu instead of moving right, and `Ctrl-P` [finds a file](finding.md) instead of moving up |
| Completion | Suggestions [come up as you type](code.md#suggestions) if there's a language server. `Ctrl-N` asks for them, and `Ctrl-X` isn't there |
| `:make` | It runs in the background, and [goes by what kind of project it is](running.md#what-they-run) unless you set `makeprg`. It finds places in the output without an `errorformat`. `:test` does the same for tests |
| `:!` | `%` is this file only where it's [a word of its own](running.md#the-name-of-this-file), and the name is quoted for you. `!` inside a command is just that |
| Filters that fail | [The text stays as it was](running.md#sending-lines-through-a-command), and you see why. Vim puts the error in its place |
| Quickfix list | `]q`, `[q`, `:cn`, and `:cp` go through [the last results you chose from](finding.md#going-through-results). There's no `:copen`; `Space` `'` brings the list back |
| `:diff` | It [marks the differences](files-and-windows.md#comparing) in the margin, instead of showing two windows side by side. `Space` `z` is Vim's `do`; there's no `dp` |
| Files changed by other programs | They're [read again](files-and-windows.md#when-another-program-changes-a-file) if you had nothing to save, as with `autoread` |
| `:help` | It [lists what matches](finding.md#finding-help) and shows these docs, not Vim's |
| `]]`, `[[`, and `]m` | They [find functions](keys.md#functions-and-headings) in any language. Vim only looks for a `{`, which for `]]` has to be in the first column |
| `K` | It asks the language server instead of opening a manual page |
| Indentation | Taken from the file when you open it, ahead of your settings |
| `=` | It only works in [languages that put brackets around blocks](editing.md#indenting-code) |
| `gq` and `gw` | They leave code alone, and what mustn't be joined in Markdown. [This is what they go by](editing.md#filling-paragraphs) |
| `textwidth` | Only `gq` and `gw` use it. Lines don't break while you type |
| Your last place in a file | goedit [goes back to it](files-and-windows.md#picking-up-where-you-left-off) without any setup |
| Swap files | goedit keeps [copies of unsaved text](saving.md#after-a-power-cut) in a folder of its own, not beside the file. [`:recover`](saving.md#after-a-crash) brings one back |

## What Isn't There

- Vimscript, plugins, and abbreviations. The config file holds settings and key mappings, and nothing else.
- Several commands in one line, joined by `|`, and `:w >>name`. goedit says so and does nothing. For the second, there's
  `:w !cat >>name`.
- Folds, tabs, tags, spell checking, preview windows, and the mouse, along with their keys.
- `:grep` and a terminal in a window. `Space` `/` [searches the project](finding.md), and [`:!`](running.md) runs
  commands.
- Undo history after you close a file, going through it by time with `g-` and `g+`, and `U`.
- What may follow a second `/` in a search, as in `/word/e`. Here `/` is a character like any other, so you can search for
  `internal/editor`. To change a match, there's `cgn`.
- Select mode (`gh`), Ex mode (`Q`), and the window with earlier commands (`q:`). `:` and `Up` goes through those.
- Digraphs (`Ctrl-K`) and expressions (`Ctrl-R` `=`) while typing. `Ctrl-V` `u` and a number types any character.
- The registers `".`, `"-`, and `"#`. `Ctrl-A` types again what you typed last, and `:e #` goes to the file from before.
- Some keys that few people use: `gx`, `gR`, `gs`, `zy`, `zp`, `[/`, `[#`, `[i`, and the like, and `Ctrl-G` while typing.
- `:cd`, `:retab`, and commands that go through all files or windows, such as `:bufdo` and `:argdo`.
