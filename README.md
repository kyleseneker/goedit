<p align="center">
  <img src="docs/assets/logo.svg" height="160" alt="">
</p>

<h1 align="center">goedit</h1>

<p align="center">
  A text editor for the terminal that works like Vim, written in Go.
</p>

<p align="center">
  <a href="https://github.com/kyleseneker/goedit/actions/workflows/ci.yml"><img src="https://github.com/kyleseneker/goedit/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/kyleseneker/goedit" alt="License"></a>
</p>

<p align="center">
  <a href="https://kyle.seneker.io/goedit/">Documentation</a> ·
  <a href="docs/tutorial.md">Tutorial</a> ·
  <a href="docs/keys.md">Keys</a> ·
  <a href="docs/vim-differences.md">Differences from Vim</a>
</p>

---

> **Status:** In development, with one maintainer. Things may still change between releases.

<p align="center">
  <img src="docs/assets/screenshot.png" width="720" alt="goedit with two files open, one above the other">
</p>

## Why goedit?

- **Vim's everyday keys.** You move around and give commands in Normal mode, and type text in Insert mode. Operators,
  motions, text objects, counts, registers, macros, block selections, and split windows are all there.
- **Finding things is built in.** `Space` opens a menu for [finding files](docs/finding.md) by a few letters, searching
  the whole project as you type, and [replacing](docs/searching.md#in-the-whole-project) what you find in every file at
  once. `:help` finds the key or command for anything.
- **It knows your code.** With a [language server](docs/code.md) such as `gopls` installed, it shows mistakes as you
  type, goes to definitions, finishes names, and renames them across the project, after showing you every change.
- **Git in the margin.** You see [which lines you've changed](docs/files-and-windows.md#what-youve-changed) since you
  last staged or committed them, and can look at, stage, or take back each change.
- **Nothing to set up.** It picks up each file's indentation, and colors [20 kinds of file](docs/configuration.md#colors)
  with your terminal's own theme. The [config file](docs/configuration.md#config-file) is optional.
- **Careful with files.** It notices when
  [another program changes a file](docs/files-and-windows.md#when-another-program-changes-a-file) you have open, and won't
  save over that unless you say so. Most saves swap a finished file into place, so a crash can't leave you with half of
  one. Text you haven't saved [survives a power cut](docs/saving.md#after-a-power-cut).
  [How Saving Works](docs/saving.md) has the details, and the exceptions.

## Why Not Just Vim?

Vim and Neovim can do all of this and more, once you've picked the plugins and written the config. Helix needs no setup
either, but you'd learn its own keys. goedit is for when you know Vim's keys and want the rest to be there already.

| | goedit | Vim | Neovim | Helix |
|---|--------|-----|--------|-------|
| Keys | Vim's everyday ones | Vim's | Vim's | Its own |
| Finding files and text as you type | Built in | Plugin | Plugin | Built in |
| Code help from a language server | Built in | Plugin | Built in, but you set up each server | Built in |
| Git changes in the margin | Built in | Plugin | Plugin | Built in |
| Plugins and scripting | No | Yes | Yes | No |

Stay with Vim or Neovim if you rely on your plugins, on folds, tabs, or spell checking, or if you mostly work on servers
that already have Vim. [Differences from Vim](docs/vim-differences.md) lists what you'd miss.

## Quick Start

On macOS or Linux, with [Homebrew](https://brew.sh):

```bash
brew install kyleseneker/tap/goedit
goedit notes.txt
```

For Windows, or without Homebrew, there are [downloads](docs/install.md#download). `go install`
[works too](docs/install.md#with-go).

If you've never used a modal editor, four things will get you through: `i` starts typing, `Esc` stops, `:w` saves, and
`:q` quits. The [Tutorial](docs/tutorial.md) goes on from there.

It's developed on macOS and tested on Linux and Windows too. It also builds for FreeBSD.

## The Basics

An operator acts on whatever the motion after it covers, so `dw` deletes a word and `y}` copies to the end of the
paragraph. Doubling it acts on lines: `dd`, `yy`.

| Keys | Does |
|------|------|
| `h` `j` `k` `l`, `w` `b`, `gg` `G` | Move by character or line, by word, to the start or end |
| `d` `c` `y` | Delete, change, copy |
| `ciw` `di"` `da(` | Act on the word, string, or brackets the cursor is in |
| `v` `V` `Ctrl-V` | Select characters, lines, or a block |
| `p` `u` `.` | Put back, undo, repeat |
| `/` `n` | Search, go to the next match |
| `Space` `f`, `Space` `/` | Find a file, search the whole project |
| `gd` `K` `]d` | Go to a definition, explain a name, go to the next mistake |
| `Ctrl-W` `s` or `v` | Split the window |
| `:e name` `:ls` `:b name` | Open a file, list the open ones, switch to one |
| `:%s/old/new/g` | Replace |

[Keys](docs/keys.md) and [Commands](docs/commands.md) list everything.

## Documentation

| Document | Description |
|----------|-------------|
| [Install](docs/install.md) | Installing goedit, supported platforms, and clipboard tools |
| [Tutorial](docs/tutorial.md) | Editing a first file, a step at a time |
| [Moving and Editing](docs/editing.md) | Operators, motions, text objects, selections, registers, and macros |
| [Search and Replace](docs/searching.md) | Searching, patterns, and `:s` |
| [Finding Files and Text](docs/finding.md) | Finding a file by name, and searching a whole project |
| [Working With Code](docs/code.md) | Mistakes, definitions, suggestions, and renaming, with a language server |
| [Files and Windows](docs/files-and-windows.md) | Several files, split windows, saving, and quitting |
| [Running Commands](docs/running.md) | Running a build or a test, and sending text through other programs |
| [Configuration](docs/configuration.md) | Settings, the config file, indentation, and colors |
| [Keys](docs/keys.md) | Every key in every mode |
| [Commands](docs/commands.md) | Options for `goedit` itself, every `:` command, and line ranges |
| [Differences from Vim](docs/vim-differences.md) | What works another way, and what isn't there |
| [Speed](docs/speed.md) | How fast it is next to Vim, Neovim, and Helix |
| [What Stays the Same](docs/stability.md) | What you can count on from version 1.0 on |
| [How Saving Works](docs/saving.md) | What goedit does to avoid losing or altering a file |
| [Architecture](docs/architecture.md) | The packages, and how a key press becomes a change |
| [Changelog](CHANGELOG.md) | What changed in each version |

## Contributing

`make help` lists what there is to run. `make test` runs the tests, and `make docs-serve` previews the docs. The docs
need Python 3.11 or later, and titles and headings in `docs/` use title case. [Architecture](docs/architecture.md) shows
where to make a change. `GOEDIT_SERVERS=gopls,clangd make test` also tries out those language servers.

If a key, command, or setting changes, its page in `docs/` should change with it. Anything that people who use goedit would
notice also gets a line under "Unreleased" in the [changelog](CHANGELOG.md).

If you found a way to make goedit do harm, please [report it privately](SECURITY.md).

Pushing a version tag such as `v0.1.0` tests, builds, and publishes a [release](.goreleaser.yaml). `make snapshot` builds
the same files without publishing them, and needs [GoReleaser](https://goreleaser.com/install/).

## License

[MIT](LICENSE)
