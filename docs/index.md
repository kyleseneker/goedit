# goedit

A text editor for the terminal, written in Go. It works like Vim: you move around and give commands in Normal mode, and
type text in Insert mode.

![goedit with two files open, one above the other](assets/screenshot.png)

## Getting Started

| Task | Guide |
|------|-------|
| Install goedit | [Install](install.md) |
| Edit a first file, a step at a time | [Tutorial](tutorial.md) |
| Check what's different, if you know Vim | [Differences from Vim](vim-differences.md) |

If you only need to get in and out: `i` starts typing, `Esc` stops, `:w` saves, and `:q` quits. `:help`
finds everything else.

These pages describe the newest commit, which has [something](install.md#what-isnt-released-yet) that the latest release
doesn't.

## How the Modes Work

```mermaid
flowchart LR
    Insert["Insert<br>keys type text"]
    Normal["Normal<br>keys are commands"]
    Visual["Visual<br>keys act on a selection"]
    Prompt["Command line<br>:w, :q, /search"]
    Normal -->|"i a o"| Insert -->|Esc| Normal
    Normal -->|"v V Ctrl-V"| Visual -->|Esc| Normal
    Normal -->|": / ?"| Prompt -->|Enter or Esc| Normal
```

goedit starts in Normal mode. Commands there combine: `d` deletes, `w` moves by a word, so `dw` deletes a word and
`d3w` deletes three. [Moving and Editing](editing.md) covers the rest.

## Documentation

| Topic | What You'll Find |
|-------|------------------|
| [Moving and Editing](editing.md) | Operators, motions, text objects, selections, registers, and macros |
| [Search and Replace](searching.md) | Searching, patterns, and `:s` |
| [Finding Files and Text](finding.md) | Finding a file by name, and searching a whole project |
| [Working With Code](code.md) | Mistakes, definitions, suggestions, and renaming, with a language server |
| [Files and Windows](files-and-windows.md) | Several files, split windows, saving, and quitting |
| [Running Commands](running.md) | Running a build or a test, and sending text through other programs |
| [Configuration](configuration.md) | Settings, the config file, indentation, and colors |
| [Keys](keys.md) | Every key in every mode |
| [Commands](commands.md) | Options for `goedit` itself, every `:` command, and line ranges |
| [Differences from Vim](vim-differences.md) | What works another way, and what isn't there |
| [What Stays the Same](stability.md) | What you can count on from version 1.0 on |
| [How Saving Works](saving.md) | What goedit does to avoid losing or altering a file |
| [Architecture](architecture.md) | The packages, and how a key press becomes a change |

These docs follow [main](https://github.com/kyleseneker/goedit), which can be ahead of the
[latest release](https://github.com/kyleseneker/goedit/releases/latest). The
[changelog](https://github.com/kyleseneker/goedit/blob/main/CHANGELOG.md) lists what changed in each version, and what
isn't released yet.
