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
| `:b test` | Go to a file by its name, or a part of that; a whole name comes before a part of another |
| `:bd` | Close this file |

`Ctrl-^`, which is `Ctrl-6` on many keyboards, goes back to the file this window showed before. Press it again to return.

`Space` `f` finds a file by a few letters of its path, and `Space` `b` lists the open ones.
[Finding Files and Text](finding.md) has more.

A file stays open when you switch away from it, along with its unsaved changes, undo history, and marks. In `:ls`, `+`
marks unsaved changes and brackets show the file you're in.

`Tab` completes file names after commands such as `:e` and `:w`. `~` means your home folder.

### Files Named in the Text

`gf` opens the file whose name is under the cursor, and `Ctrl-W` `f` opens it in a new window. If a line number follows,
as in `main.go:42`, it goes there. If the name has a space in it, select it first.

It looks in the folder of the file you're in, then in the current folder, and then at the top of the project. `./util`
finds `util.js` if you're in a `.js` file.

## Picking Up Where You Left Off

When you open a file again, even days later, the cursor is where you left it. `goedit +1 name` starts at the top.
`Space` `o` lists your [recent files](finding.md#recent-files), and `Up` after `:` or `/` brings back commands and
searches from earlier sessions.

goedit keeps this in `~/.local/state/goedit/memory.json`, or in `$XDG_STATE_HOME/goedit` if that's set. Only you can read
it. It holds the last 500 files, 200 commands and searches each, the [marks](editing.md#marks) with capital letters, and
the projects that you've [allowed](code.md#allowing-a-project). That includes a password that you typed in a command.
Delete the file to forget them all.

Files in the system's temporary folders aren't remembered, nor are Git's own, such as commit messages. goedit writes the
rest down when you quit. `:set noremember` stops it, and it belongs in your [config file](configuration.md#config-file)
if you never want this.

## Split Windows

A window shows a file. Split one to see two files, or two parts of the same file:

| Keys | Command | Does |
|------|---------|------|
| `Ctrl-W` `s` | `:sp` | Split, one above the other |
| `Ctrl-W` `v` | `:vs` | Split side by side |
| `Ctrl-W` `n` | `:new` | Split, and start a new file |
| `Ctrl-W` `h` `j` `k` `l` | | Go to the window in that direction |
| `Ctrl-W` `w` | | Go to the next window |
| `Ctrl-W` `p` | | Go back to the window you used last |
| `Ctrl-W` `c` | `:clo` | Close this window |
| `Ctrl-W` `o` | `:on` | Close all the others |

`:sp name` and `:vs name` open a file in the new window. You can keep `Ctrl` held for the second key.

Closing a window doesn't close its file. `:ls` still lists it.

### Sizes and Places

Put a count before `Ctrl-W` to change a window by more than one row or column: `5` `Ctrl-W` `+` makes it five rows
higher.

| Keys | Does |
|------|------|
| `Ctrl-W` `+` `-` | Make this window higher or lower |
| `Ctrl-W` `>` `<` | Make it wider or narrower |
| `Ctrl-W` `_` | Make it as high as it can be |
| `Ctrl-W` <code>&#124;</code> | Make it as wide as it can be |
| `Ctrl-W` `=` | Make all windows the same size again |
| `Ctrl-W` `H` `J` `K` `L` | Move it to the left, bottom, top, or right edge of the screen |
| `Ctrl-W` `x` | Swap it with the next one |
| `Ctrl-W` `r` `R` | Move all the windows in its row or column on by one place, or back |

Two windows one above the other become two side by side with `Ctrl-W` `H`, and `Ctrl-W` `K` turns them back. Opening or
closing a window evens out the ones next to it.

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
| `Space` `g` | Stage the change here, and no other |
| `Space` `w` | Show who last changed this line, and the message of that commit |

`:!git commit` commits [without leaving goedit](running.md#running-something-else), and `:!git diff --staged` shows what
that would be. `:!git add %` stages all of this file, and `:!git restore --staged %` unstages it.

The marks follow what you type. After a commit in another terminal, they catch up when you switch back to goedit or save.
Some terminals don't say when you switch back, and then it's when you save.

Files that Git doesn't have get no marks, and nor do ones kept in Git LFS. `:set nogit` turns the marks off.

## Saving

| Command | Does |
|---------|------|
| `:w` | Save |
| `:w name` | Save a copy as `name`, and carry on with the original |
| `:sav name` | Save as `name`, and carry on with that |
| `:wa` | Save every file that has changed |
| `:e!` | Go back to what's on disk, dropping your changes; `u` brings them back |

If the file has no name yet, `:w` asks for one, and `:w name` gives it that name.

goedit refuses to save over changes another program has made, over a file you didn't open, or to a read-only file. It
says why, and `:w!` goes ahead anyway. [How Saving Works](saving.md) has the details.

## When Another Program Changes a File

Say you switch branches in another terminal, or a formatter rewrites a file you have open. When you come back, goedit
looks at the open files again.

If you had nothing to save in a file, goedit shows what's there now. `u` goes back to the text from before.

If you did, it leaves your text alone and tells you. `[changed on disk]` stays beside the name until you decide:

| Command | Does |
|---------|------|
| `:diff` | [Mark the differences](#comparing), so you can put the two together |
| `:e!` | Take what's on disk; `u` brings yours back |
| `:w!` | Save yours over it |

If the file is gone, it says `[not on disk]`, and `:w` puts it back.

Some terminals don't say when you come back. Then goedit finds out when you first change the file, or when you save it.

[Language servers](code.md) hear about files you don't have open too, so what they say about your code keeps up. In a Git
repository, that goes for every file that isn't ignored; elsewhere, only for those in the same folder as yours.

## Comparing

`:diff` marks how your text differs from the file on disk. It borrows [the marks for Git](#what-youve-changed) and their
keys, in any folder:

| Keys | Does |
|------|------|
| `]c` `[c` | Go to the next or previous difference |
| `Space` `c` | Show what the file on disk has here |
| `Space` `z` | Take that instead of yours; `u` undoes it |

`:diff name` compares with another file. If you have that one open, it's with the text as you typed `:diff`, saved or
not.

`:diffoff` goes back to the marks for Git. So does saving or rereading the file, if you were comparing it with itself.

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
