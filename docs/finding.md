# Finding Files and Text

goedit can find a file by name and search a whole project, without leaving the editor. Press `Space` in Normal mode and
a menu shows what can follow:

| Keys | Does |
|------|------|
| `Space` `f`, or `Ctrl-P` | Find a file in the project |
| `Space` `o` | Open a recent file |
| `Space` `b` | Switch to an open file |
| `Space` `/` | Search the project |
| `Space` `*` | Search the project for the word under the cursor |
| `Space` `R` | [Replace in the project](searching.md#in-the-whole-project) |
| `Space` `'` | Go back to the last list, where you left it |
| `Space` `?` | Find help |

The menu also has keys for [working with code](code.md) and for
[what you've changed](files-and-windows.md#what-youve-changed).

Each of these opens a list that narrows as you type. In a terminal at least 100 columns wide, a preview shows beside it.

## Finding a File

Type a few letters from the path, in order. `edpick` finds `internal/editor/picker.go`. Letters that start a word or
follow each other count for more, so the best match is usually at the top.

Separate words with spaces to match them in any order: `test buffer` finds `internal/buffer/buffer_test.go`. A word
ignores case unless it has a capital letter in it. Accents count, so `é` finds `École.txt` but `e` doesn't.

There's no need to wait for the list. If you press `Enter` before it's ready, the best match opens as soon as it is.

## Recent Files

`Space` `o` lists the files you've used, in this project or anywhere else. The last one is at the top, so `Space` `o`
`Enter` takes you back to it. They stay in that order as you type.

## Searching the Project

`Space` `/` lists each matching line as you type. The [patterns](searching.md#patterns) are the same as for `/`.

It looks at your text as it is now, saved or not, in the files you have open, and at what's on disk for the rest. It
skips binary files, symlinks, and any file over 4 MB, and stops at 2,000 lines.

To change what you find, [replace it in the whole project](searching.md#in-the-whole-project).

## Finding Help

`Space` `?` or `:help` lists every key, command, and setting. Type what you want to do, or a key you'd like to know
about: `:help swap case` and `:help ctrl-o` both work.

`Enter` opens that page of these docs in a window of its own, which `:q` closes. Everything in there works as in any
other file, so `/` searches it.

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

`Ctrl-O` brings you back to where you were, even in another file.

## Going Through Results

Once you've opened one result, you can reach the others without the list:

| Keys | Command | Does |
|------|---------|------|
| `]q` | `:cn` | Go to the next result |
| `[q` | `:cp` | Go to the one before |

They work for a search of the project, for places such as [where a name is used](code.md#looking-around), for problems,
and for [tests that failed](running.md#building-and-testing). The bottom line says which one you're at. After the last
comes the first again.

If you had narrowed the list down, they keep to what was left. They still find the right place after you've changed the
text around it. Finding a file in between doesn't disturb them.

## What Counts as the Project

The project is the Git repository you started goedit in, without the files it ignores. The top of the list has its name.

`goedit ~/code/site` starts in that folder and lists its files, and `goedit .` lists the ones in the folder you're in.
Once you're in goedit, `:e folder` lists the files in one, but the project stays the same.

Outside a repository, the project is the folder you started in and everything below it. goedit leaves out hidden
folders, and ones named `node_modules`, `vendor`, `target`, `dist`, `build`, or `__pycache__`.
