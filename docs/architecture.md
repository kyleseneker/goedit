# Architecture

goedit is one small Go program. The editor itself knows nothing about terminals: it takes keys and updates its state, and
another package draws the result.

```mermaid
flowchart LR
    Terminal <-->|keys, cells| tui
    tui -->|HandleKey| editor
    editor -->|Replace| buffer
    editor -->|line| syntax
    editor --> project
    editor --> lsp
    lsp <-->|requests, answers| Servers[Language servers]
    editor --> clipboard
    editor --> diff
    buffer <-->|Load, Save| Disk
    project -->|read| Disk
```

## Packages

| Package | Holds |
|---------|-------|
| `main` | Options, the config file, and rescuing unsaved work |
| `internal/tui` | Drawing and keyboard input, using [tcell](https://github.com/gdamore/tcell) |
| `internal/editor` | Modes, commands, windows, and everything the keys do |
| `internal/buffer` | A file's text, undo history, loading, and saving |
| `internal/gap` | Lists that stay fast to change however long they are, for the lines of a file |
| `internal/lsp` | Talking to [language servers](https://microsoft.github.io/language-server-protocol/) |
| `internal/project` | Listing the files in a project, searching them, and asking Git about one |
| `internal/state` | What goedit keeps for itself: copies of unsaved text, recent files, and earlier commands |
| `internal/diff` | Finding the lines that differ between two texts |
| `internal/help` | Laying out these docs for the terminal, and finding topics in them |
| `internal/fuzzy` | Matching a few typed letters against a path |
| `internal/syntax` | Working out which parts of a line to color |
| `internal/regex` | Regular expressions that skip lines which can't match |
| `internal/text` | Characters, their width on screen, and wrapping |
| `internal/clipboard` | The system clipboard |
| `internal/shell` | Running other programs |

## From a Key to a Change

Take `d2w`:

1. `tui` turns the terminal's events into keys and passes each one to `Editor.HandleKey`.
2. The editor collects keys until they make a whole command. `d` and `d2` are incomplete. `d2w` is an operator, a count,
   and a motion.
3. The motion says where it would move the cursor, which gives the span of text to act on.
4. The operator acts on that span. It changes the text through `buffer.Replace` and saves what it removed in a register.
5. `tui` draws the windows again, once it has dealt with every key that's waiting.

## Design

**Every change goes through `buffer.Replace`.** There's no other way to modify the text, so undo can't miss anything. The
buffer reports each change, and the editor uses that to keep marks, other windows, and syntax colors in the right place.

**Commands are tables.** Motions, operators, actions, and `:` commands are maps from a name to a function. A new motion
works with every operator, because operators only see the span it covers.

**`.` and macros replay keys.** goedit remembers what you typed, not what it did. A repeated change goes through the same
code as the original.

**Slow work happens in the background.** Searching a project and waiting for a language server happen on other goroutines,
which never touch the editor. They hand back a function for the main one to run, so the editor's state needs no locks and typing never waits.

**Tests type keys.** Most editor tests are a line of text, some keys, and the text that should result, with `|` marking
the cursor. They also check that undo restores the original.

**One test uses a real terminal.** The one in `test/terminal` starts the program itself on Linux, macOS, and Windows, types
into it, and reads the screen. It kills goedit, closes its window, and moves between versions. After a release, CI runs it
on each download as well.

## Where to Make a Change

| To Change | Look In |
|-----------|---------|
| A motion | `internal/editor/motion.go` |
| A text object | `internal/editor/object.go` |
| An operator | `internal/editor/operator.go` |
| Any other key | `internal/editor/action.go`, or `insert.go` for Insert mode |
| The `Space` menu, or a list | `internal/editor/menu.go`, `picker.go` |
| A `:` command | `internal/editor/command.go`, or `substitute.go` for `:s` |
| What happens when a file is saved | `internal/editor/save.go` |
| Anything that needs a language server | `internal/editor/code.go`, `problem.go`, `suggest.go` |
| Replacing in the whole project, or changing several files at once | `internal/editor/replace.go`, `everywhere.go` |
| `:!`, and `!` for lines | `internal/editor/outside.go` |
| `:make` and `:test`, or finding places in what they print | `internal/editor/build.go`, `output.go` |
| The marks for Git | `internal/editor/git.go` |
| What happens when files change on disk, or `:diff` | `internal/editor/disk.go`, `compare.go` |
| The copies of unsaved text, or `:recover` | `internal/editor/copies.go`, `rescue.go` |
| What goedit remembers until the next time | `internal/editor/memory.go`, `internal/state/memory.go` |
| Which language servers there are | `internal/editor/server.go` |
| A setting | `internal/editor/settings.go` |
| Key mappings | `internal/editor/mapping.go` |
| A language's colors | `internal/syntax/languages.go` |
| How something looks | `internal/tui/draw.go` |

Each source file has its tests beside it. `make test` runs them all, and `make vet` looks for mistakes the compiler
doesn't catch.
