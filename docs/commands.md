# Commands

## Starting goedit

```text
goedit [+line] [file ...]
goedit folder
```

| Option | Does |
|--------|------|
| `+42` | Start on line 42 |
| `+` | Start on the last line |
| `--` | Treat everything after this as a file name |
| `-h`, `--help` | Show the usage |
| `--version` | Show the version |

With several files, goedit shows the first, and `+line` applies to that one. With a folder, it starts there and
[lists the files](finding.md#what-counts-as-the-project) to choose from.

| Exit Code | Means |
|-----------|-------|
| 0 | You quit normally |
| 1 | You quit with `:cq`, a file couldn't be opened, the terminal couldn't be used, or goedit was stopped or crashed |
| 2 | An option wasn't recognized |

## Files

Type these after `:`. The short and long names do the same thing.

| Command | Long Name | Does |
|---------|-----------|------|
| `:w` | `:write` | Save; `:w name` saves a copy, and `:2,5w name` only those lines |
| `:wa` | `:wall` | Save every file that has changed |
| `:up` | `:update` | Save, but only if something has changed |
| `:sav name` | `:saveas` | Save under another name, and go on with that file; the old one stays as it was |
| `:e name` | `:edit` | Open a file, or list the files in a folder |
| `:e` | `:edit` | Read this file again from disk; `:e!` drops your changes, and `u` brings them back |
| `:r name` | `:read` | Put what another file holds below this line; `:r !date` takes what a command prints |
| `:enew` | | Start an empty file with no name |
| `:ls` | `:files`, `:buffers` | List the open files |
| `:f` | `:file` | Show this file's name and how long it is, as `Ctrl-G` does |
| `:bn` `:bp` | `:bnext`, `:bprevious` | Go to the next or previous file |
| `:e #` | `:b #` | Go back to the file that was in this window before |
| `:b 2` | `:buffer` | Go to a file by number, or by its name or a part of that |
| `:bd` | `:bdelete` | Close this file; `:bd!` drops your changes |
| `:diff` | | Mark where the text [differs from what's on disk](files-and-windows.md#comparing); `:diff name` compares another file |
| `:diffo` | `:diffoff` | Stop comparing |
| `:rec` | `:recover` | Bring back what [a crash](saving.md#after-a-crash) left unsaved; `:recover name` takes it from that file |
| `:cn` `:cp` | `:cnext`, `:cprevious` | Go to the next or previous [result](finding.md#going-through-results) |

`:w!` saves even if the file has [changed on disk, exists already, or is read-only](saving.md#when-it-refuses).

## Quitting

| Command | Long Name | Does |
|---------|-----------|------|
| `:q` | `:quit` | Close this window, or quit if it's the only one |
| `:wq` | | Save, then do the same |
| `:x` | `:xit` | The same as `:wq`, but only saves if something changed |
| `:qa` | `:qall`, `:quita`, `:quitall` | Quit, whatever windows are open |
| `:wqa` `:xa` | `:wqall`, `:xall` | Save everything and quit |
| `:cq` | `:cquit` | Quit without saving, and call off what goedit was opened for, such as a `git commit` |

`:q!` and `:qa!` quit without saving. `:wq!` and `:x!` save as `:w!` does, and still don't quit if another file has changes
that aren't saved.

## Other Programs

| Command | Long Name | Does |
|---------|-----------|------|
| `:test` | | [Run the project's tests](running.md#building-and-testing); what you add goes to the command that does it |
| `:make` | `:mak` | Build the project, the same way |
| `:!` | | [Run a command](running.md#running-something-else), as in `:!git push`; `:%!sort` sends lines through it |
| `:!!` | | Run the last one again |
| `:w !wc` | `:write` | Give the text to a command to read |

In all of them, `%` stands for [this file's name](running.md#the-name-of-this-file).

## Marks and Registers

| Command | Long Name | Does |
|---------|-----------|------|
| `:marks` | | List the [marks](editing.md#marks) to choose from |
| `:delm a b` | `:delmarks` | Delete marks; `:delm!` deletes all the small letters |
| `:reg` | `:registers`, `:di`, `:display` | List what's in the [registers](editing.md#copying-and-pasting), and put the one you choose; `:reg ab` lists only those |

## Windows

| Command | Long Name | Does |
|---------|-----------|------|
| `:sp` | `:split` | Split, one above the other; `:sp name` opens a file there |
| `:vs` | `:vsplit` | Split side by side; `:vs name` opens a file there |
| `:new` | | Split, and start a new file; `:new name` is the same as `:sp name` |
| `:vne` | `:vnew` | Split side by side, and start a new file |
| `:clo` | `:close` | Close this window |
| `:on` | `:only` | Close all the others |

## Editing

| Command | Long Name | Does |
|---------|-----------|------|
| `:s/old/new/` | `:substitute` | [Replace](searching.md#replacing); `:s` alone does the last one again, without its flags |
| `:d` | `:delete` | Delete lines; `:d a` keeps them in register `a` |
| `:y` | `:yank` | Copy lines; `:y a` puts them in register `a` |
| `:pu` | `:put` | Put what you copied below this line, as lines of its own; `:pu!` puts it above, and `:pu a` takes register `a` |
| `:j` | `:join` | Join this line with the next, or all lines in a range; `:j!` leaves the spaces as they are |
| `:>` `:<` | | Indent, unindent lines |
| `:m 12` | `:move` | Move lines below line 12; `:m 0` puts them at the top, and `:m +1` moves this line down |
| `:t 12` | `:co`, `:copy` | Copy lines below line 12; `:t .` doubles this one |
| `:sor` | `:sort` | [Sort](#sorting) every line, or those in a range |
| `:g/pattern/d` | `:global` | Run a command on [each line that matches](#on-every-matching-line) |
| `:v/pattern/d` | `:vglobal` | Run it on each line that doesn't; `:g!` is the same |
| `:norm keys` | `:normal` | Type keys in Normal mode, on each line if there's a range |
| `:u` | `:undo` | Undo |
| `:red` | `:redo` | Redo |

Except for `:sort`, `:g`, and `:v`, these work on the current line unless you give a [range](#ranges). `:u` and `:red`
don't take one.

### Sorting

`:sort` puts lines in order, and `:sort!` in reverse. Letters after it change how:

| Letter | Does |
|--------|------|
| `i` | Treat capitals and small letters alike |
| `n` | Go by the first number in each line; lines without one come first |
| `u` | Drop lines that are there already |

A pattern skips part of each line, so `:sort /.*,/` goes by what comes after the last comma. With `r`, it goes by what
matches instead: `:sort /\d+/ r`.

### On Every Matching Line

`:g/pattern/command` goes to each line that matches and runs a command there. One `u` undoes it all.

| Command | Does |
|---------|------|
| `:g/TODO/d` | Delete every line with `TODO` in it |
| `:v/TODO/d` | Delete all the others |
| `:g/^import/m 0` | Move every line that starts with `import` to the top |
| `:g/name/s/old/new/` | Replace, but only in lines with `name` in them |
| `:g/^func/norm A // checked` | Type something at the end of each one |
| `:g/TODO/` | List them to choose from |

The [patterns](searching.md#patterns) are the same as for `/`. In `:norm`, `<Esc>` and `<Enter>` stand for those keys.
If the keys end in the middle of something, `Esc` is pressed for you.

## Settings

| Command | Long Name | Does |
|---------|-----------|------|
| `:se` | `:set` | Change or show a [setting](configuration.md#settings) |
| `:map` `:nmap` `:vmap` `:imap` | `:noremap`, `:nnoremap`, `:vnoremap`, `:inoremap` | [Map keys](configuration.md#key-mappings) to others, or list the ones that are |
| `:unmap` `:nunmap` `:vunmap` `:iunmap` | | Drop a mapping |
| `:noh` | `:nohlsearch` | Stop highlighting matches until the next search |
| `:lsp` | | Say which [language server](code.md) this file has, or why it has none; `:lsp restart` starts it again |
| `:lsp allow` | | Let language servers [run code from this project](code.md#allowing-a-project); `:lsp disallow` takes that back |
| `:lsp python pylsp` | | Use [another language server](code.md#using-another-server) for a file type |

## Help

| Command | Long Name | Does |
|---------|-----------|------|
| `:h` | `:help` | [Find help](finding.md#finding-help); `:h word` starts with what matches `word` |

## Ranges

A range goes before a command and says which lines it's for. On its own, it moves to the last of them, so `:42` goes to
line 42.

| Range | Means |
|-------|-------|
| `5` | Line 5 |
| `2,5` | Lines 2 to 5 |
| `%` | Every line |
| `.` | The current line |
| `$` | The last line |
| `'a` | The line with mark `a` |
| `'<,'>` | The selected lines; goedit fills this in when you press `:` with a selection |
| `.,$` | From here to the end |
| `.,+3` | This line and the next three |
| `$-1` | The last line but one |

`3:` starts the command with `.,.+2`, which is three lines from the current one.
