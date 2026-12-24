# Finding Files and Text

goedit can find a file by name and search a whole project, without leaving the editor. Press `Space` in Normal mode and
a menu shows what can follow:

| Keys | Does |
|------|------|
| `Space` `f`, or `Ctrl-P` | Find a file in the project |
| `Space` `b` | Switch to an open file |
| `Space` `/` | Search the project |
| `Space` `*` | Search the project for the word under the cursor |
| `Space` `'` | Go back to the last list, where you left it |

The menu also has keys for [working with code](code.md) and for
[what you've changed](files-and-windows.md#what-youve-changed).

Each of these opens a list that narrows as you type. In a terminal at least 100 columns wide, a preview shows beside it.

## Finding a File

Type a few letters from the path, in order. `edpick` finds `internal/editor/picker.go`. Letters that start a word or
follow each other count for more, so the best match is usually at the top.

Separate words with spaces to match them in any order: `test buffer` finds `internal/buffer/buffer_test.go`. A word
ignores case unless it has a capital letter in it. Accents count, so `é` finds `École.txt` but `e` doesn't.

## Searching the Project

`Space` `/` lists each matching line as you type. The [patterns](searching.md#patterns) are the same as for `/`.

It searches files as they are on disk, so changes you haven't saved don't show up. It skips binary files and any over
4 MB, and stops at 2,000 lines.

## Using the List

| Keys | Does |
|------|------|
| `Up` `Down`, or `Ctrl-P` `Ctrl-N`, or `Ctrl-K` `Ctrl-J` | Move by one; `Tab` also moves down |
| `PageUp` `PageDown`, or `Ctrl-B` `Ctrl-F` | Move by ten |
| `Enter` | Open what's chosen |
| `Ctrl-V` | Open it in a new window, side by side |
| `Ctrl-S` | Open it in a new window, one above the other |
| `Ctrl-W` `Ctrl-U` | Delete a word, or everything before the cursor |
| `Esc` | Close the list |

`Ctrl-O` brings you back to where you were, even in another file. To work through a list, open one, then press `Space`
`'` to go back for the next.

## What Counts as the Project

The project is the Git repository you started goedit in, without the files it ignores.

Outside a repository, it's the folder you started in and everything below it. goedit leaves out hidden folders, and ones
named `node_modules`, `vendor`, `target`, `dist`, `build`, or `__pycache__`.
