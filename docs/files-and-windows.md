# Files and Windows

## Several Files

Name as many files as you like, or open more once you're in:

```bash
goedit main.go main_test.go
```

| Command | Does |
|---------|------|
| `:e name` | Open a file, start a new one, or list the files in a folder |
| `:ls` | List the open files |
| `:bn` `:bp` | Go to the next or previous one |
| `:b 2` | Go to a file by its number in `:ls` |
| `:b test` | Go to a file by part of its name |
| `:bd` | Close this file |

`Space` `f` finds a file by a few letters of its path, and `Space` `b` lists the open ones.
[Finding Files and Text](finding.md) has more.

A file stays open when you switch away from it, along with its unsaved changes, undo history, and marks. In `:ls`, `+`
marks unsaved changes and brackets show the file you're in.

`Tab` completes file names after commands such as `:e` and `:w`. `~` means your home folder.

## Split Windows

A window shows a file. Split one to see two files, or two parts of the same file:

| Keys | Command | Does |
|------|---------|------|
| `Ctrl-W` `s` | `:sp` | Split, one above the other |
| `Ctrl-W` `v` | `:vs` | Split side by side |
| `Ctrl-W` `h` `j` `k` `l` | | Go to the window in that direction |
| `Ctrl-W` `w` | | Go to the next window |
| `Ctrl-W` `c` | `:clo` | Close this window |
| `Ctrl-W` `o` | `:on` | Close all the others |

`:sp name` and `:vs name` open a file in the new window. You can keep `Ctrl` held for the second key.

Closing a window doesn't close its file. `:ls` still lists it.

## What You've Changed

In a Git repository, the margin beside the line numbers shows how a file differs from what you last staged or committed:

| Mark | Means |
|------|-------|
| Green bar | The line is new |
| Blue bar | The line has changed |
| Red edge | Lines between these two are gone |

| Keys | Does |
|------|------|
| `]c` `[c` | Go to the next or previous change |
| `Space` `c` | Show what was here before; any key closes it |
| `Space` `z` | Take back the change here; `u` undoes that |

The marks follow what you type. After a commit in another terminal, they catch up when you switch back to goedit or save.
Some terminals don't say when you switch back, and then it's when you save.

Files that Git doesn't have get no marks, and nor do ones kept in Git LFS. `:set nogit` turns the marks off.

## Saving

| Command | Does |
|---------|------|
| `:w` | Save |
| `:w name` | Save a copy as `name`, and carry on with the original |
| `:wa` | Save every file that has changed |
| `:e!` | Go back to what's on disk, dropping your changes |

If the file has no name yet, `:w` asks for one, and `:w name` gives it that name.

goedit refuses to save over changes another program has made, over a file you didn't open, or to a read-only file. It
says why, and `:w!` goes ahead anyway. [How Saving Works](saving.md) has the details.

## Quitting

| Command | Does |
|---------|------|
| `:q` | Close this window, or quit if it's the only one |
| `:wq` | Save, then do the same |
| `:x` or `ZZ` | The same as `:wq`, but only saves if something changed |
| `:qa` | Quit, however many windows there are |
| `:wqa` | Save everything and quit |
| `:q!` or `ZQ` | Quit without saving; with several windows, close this one |
| `:qa!` | Quit without saving anything |

If any open file has unsaved changes, quitting stops and shows you which one.

`Ctrl-Z` puts goedit aside and returns you to the shell. `fg` brings it back.
