# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project adheres to
[Semantic Versioning](https://semver.org/spec/v2.0.0.html). [What Stays the Same](docs/stability.md) says what that covers.
Each [release](https://github.com/kyleseneker/goedit/releases) has the downloads and, from 0.2.0 on, longer notes.

## [Unreleased]

### Added

- `g^`, `gm`, and `gM` move within a row or a line, and `go` goes to a byte. `Ctrl-J` and `Ctrl-N` are the same as `j`, and
  `Ctrl-H` is the same as `h`.
- `Ctrl` and `Shift` with `Left` and `Right` move by words, `Ctrl-Home` and `Ctrl-End` go to the ends of the file, and
  `Shift-Up` and `Shift-Down` go up and down a window.
- `zl`, `zh`, `zL`, `zH`, `zs`, and `ze` scroll sideways with `nowrap`. `z+` and `z^` go to the line below the window or
  the one above, and `zt`, `zz`, `zb`, and the like take the number of a line.
- `gp` and `gP` leave the cursor after what they put. `]p` and `[p` indent lines like the one you're on.
- `gw` fills text as `gq` does, but leaves the cursor where it was. `g?` moves letters 13 places along the alphabet.
- `v`, `V`, or `Ctrl-V` between an operator and a motion says whether to take characters, lines, or a block, as in `dVw`.
- `ga` and `g8` show what a character is, and `g` `Ctrl-G` counts words, characters, and bytes, also of what's selected.
- While typing, `Ctrl-Y` and `Ctrl-E` copy the character above the cursor or below it, and `Ctrl-A` types again what you
  typed the last time.
- On the command line, `Ctrl-P` and `Ctrl-N` go through earlier ones, and `Ctrl-B` and `Ctrl-E` go to the start and the
  end.
- `Ctrl-W` `x` swaps two windows, and `r` and `R` move them all on by a place. `t`, `b`, and `W` go to the first, last, and
  previous one, and `Ctrl-W` `^` splits to show the file from before. Counts work for going to a window and for the size of
  a new one. The `Ctrl-W` keys work with text selected, too.
- `Ctrl-T` goes back to where you were before `gd`, `gf`, or a choice from a list, past any other moves since. `Ctrl-W` `]`
  goes to a definition in a new window.
- `Ctrl-L` draws the screen again after another program has written on it.
- `]]` and `[[` go to the next function or the one before, in any language, and to headings in Markdown. `][` and `[]` go
  to their ends, and `]m`, `[m`, `]M`, and `[M` are the same for methods in a class.
- `` ]` ``, `` [` ``, `]'`, and `['` go to the next mark or the one before, and `` g` `` and `g'` go to a mark without
  adding to the jumps. `'{` and `'}` are where this paragraph starts and ends, as in `:'{,'}sort`, and `'(` and `')` are
  the same for a sentence.

### Changed

- With text selected, `P` no longer puts it in the register, so you can replace several things with the same text. `p`
  ends on the last character of what it puts, as it does without a selection.
- `Ctrl-W` `p` goes to the window you used last, as in Vim. It was the one before in order, which is now `Ctrl-W` `W`.
- Searching a huge file is up to 30 times faster, and so is replacing what's only in a few of its lines.
- Searching a project with very many files is about four times faster on macOS, and more so if its folders are deep.
- Deleting, adding, or moving very many lines one by one no longer freezes goedit, as `:g/word/d`, `:g/word/m0`, or a macro
  does in a huge file. Deleting a million lines took two minutes and now takes less than a second, and so does undoing it.
- `==` on many lines one by one, as with `:g/word/norm ==`, is up to 60 times faster.

### Fixed

- Counts above 99,999 work where they're about lines, as in `500000G` and `200000dd`.
- After changing the case of lines, or copying, replacing, or changing lines that were selected, the cursor is where Vim
  leaves it.
- While typing, `Ctrl-W` and `Ctrl-U` stop once where you began, so they no longer take what was there before along with
  what you typed.
- With `nowrap`, `g0` and `g$` go to the edges of the window instead of the ends of the line, as in Vim.
- Searching the project for text that isn't UTF-8, such as some copied from an old file, no longer crashes goedit.
- In a file without a name, choosing from a list of its lines or marks, or `]q` and `[q` after that, goes to where the place
  is now, not to its old line number after a change above it, and to that file if you're in another one.

## [0.7.0] - 2026-12-29

### Added

- [What Stays the Same](docs/stability.md) says what you can count on from version 1.0 on: keys, commands, and your config
  file keep working, and you can go back to an older 1.x.
- [SECURITY.md](SECURITY.md) says how to report a security problem in private.

### Changed

- Language servers that can run a project's code wait until you allow the project with `:lsp allow`. These are
  `rust-analyzer`, `typescript-language-server`, `jdtls`, `ruby-lsp`, `solargraph`, and any that goedit doesn't know. A
  line such as `lsp allow ~/code` in the config file allows everything in a folder.
  [More](docs/code.md#allowing-a-project)

### Fixed

- `:w|q` saved to a file called `|q`, and `:w >>name` to one called `>>name`. Both now say what's wrong and save nothing.
- Saving keeps a file's access list and creation date on macOS and Windows, and its hard links on Windows.
- Saving works for a file that no other can take the place of, such as one that's mounted into a container by itself.
- Copying and pasting on Windows keeps every character, and no longer adds a line break.
- A program that doesn't hand over what you copied in it no longer hangs goedit. It gives up after five seconds.
- Language servers hear about files that other programs change, so what they say keeps up after `git pull`, for one.
- `:b` with the whole name of a file goes there, even if the name is also a part of another one's.
- When many goedits ended at once on a slow disk, some lost the places, commands, and searches they should remember.
- goedit could go on drawing for the terminal's old size until the next key, if the terminal reported a new size before the
  system knew about it.
- `:wa` and `:wqa` go by a file's new first line, such as `#!/bin/sh`, to tell its language, as `:w` does.
- The place you left a file at stays with its text when a change to the whole project moves that while the file is hidden.
- The places in a list that you opened again could move twice as far as the text when a language server changed a file.
- `:set` and the config file give `makeprg` and `testprg` the rest of the line even if they come after another setting, as in
  `:set nowrap makeprg=go test ./...`.
- A project search, a replace, or the file picker that ran at the very moment of a save could list the file that the save
  writes first, named `.goedit-` and a number. Choosing it opened an empty new file. These files are left out now, and
  language servers no longer hear about them either.
- `:wq!` and `:x!` quit even if another file had unsaved changes, which were lost. Now they stop and say so, as `:wq` does.
- After the first file was chosen from a list, `Ctrl-O` went back to an empty file that was no longer open. What was typed
  there could get lost, and `:bd` ended goedit.
- Closing a file while another window had gone back with `Ctrl-O` could keep `Tab` from going forward again there.
- `Enter` or `o` could end goedit after a line of Python or YAML that ends in `:` and closes a bracket from a line further in.
- With `nolsp` set, `:make` and `:test` never finished. `:lsp restart` stopped them too.
- With `clipboard` set and no clipboard to be had, as over SSH, nothing could be deleted, copied, or put. goedit now says so
  once and keeps the text to itself.

### Security

- The name of a file could still run a command where `%` stood for it in `:!`, inside backticks or inside a `$(…)` within
  double quotes.
- In zsh, `%` in `:!` stood for a program instead of the file if the file's name started with `=`: for one called `=ls`,
  `:!rm %` tried to delete `ls` itself.
- `:w` didn't notice when a link was changed to lead to another file whose name differs only in capitals, on disks where
  those matter.

## [0.6.2] - 2026-12-26

### Added

- Each download comes with a record of where and from what it was built, which
  `gh attestation verify <file> --repo kyleseneker/goedit` checks.

### Changed

- On Windows, running a program in the current folder takes `.\build`, as in PowerShell.
- On a Mac, goedit needs macOS 13 or later.

### Fixed

- The first key typed after `:!` or `Ctrl-Z` got lost now and then.
- When a language server changes a file that you aren't looking at, goedit says which.

### Security

- Opening a folder of a cloned repository could run a command from it, through a second repository hidden inside. So could
  staging a change, or asking who last changed a line.
- On Windows, a program in the project's folder, such as a `git.bat`, could run in place of the real one.
- Saving in a folder that other users can write to could create or change other files of yours. `:w` now stops if the path
  leads to another file than when you opened it, and `:w!` saves there anyway.
- The name of a file could run a command when `%` stood for it in `:!`, in fish, csh, and tcsh. `Tab` after `:!` could
  put in such names in any shell.
- Searching and replacing in the whole project followed symlinks to files outside of it.
- The Go that built earlier versions had a known hole that goedit could reach.
- File names could send escape codes to the terminal in error messages, an odd answer from a language server could end
  goedit, some lines took ages to color, and goedit used a state folder even if it belonged to someone else.

## [0.6.1] - 2026-12-26

### Added

- `brew install kyleseneker/tap/goedit` installs goedit on macOS and Linux.

### Fixed

- Accents and other characters beyond plain English letters can be typed and seen whatever the system's language is set to.
  With `C` or `POSIX`, as on many servers, typing `é` did nothing, and one in a file showed as `?`.

## [0.6.0] - 2026-12-26

### Added

- `:test` and `:make`, or `Space` `t` and `Space` `m`, run your tests or a build while you go on editing. `]q` goes through
  what failed, and `testprg` and `makeprg` set the command.
- `:!` runs any other command. `%` in it stands for the current file.
- `!` sends lines through a command, as in `!ip` and then `sort`, or `:%!jq .`. `:r !` puts in what a command prints, and
  `:w !` gives it your text.
- `Space` `g` stages the change under the cursor, and `Space` `w` shows who last changed a line, and why.
- `Space` `R` replaces in the whole project, after showing you every change.

### Changed

- One `u` takes back everything that a macro or a key mapping did, as in Vim, instead of one change at a time.

### Fixed

- A crash when a macro deleted lines and then used `L`.
- In a macro, `H`, `M`, `L`, `Ctrl-E`, and `Ctrl-Y` went by what was on the screen before it started.
- An edit from a language server that came between a letter and its accent went wrong.
- The `Space` menu left keys out in a short terminal.

## [0.5.0] - 2026-12-26

### Added

- `gq` fills paragraphs of text, comments, and Markdown lists, up to `textwidth`.
- `=` indents code by the brackets around it.
- Commands for lines: `:g`, `:sort`, `:m`, `:t`, `:j`, `:pu`, `:r`, and `:w` with a range.
- `gn` selects the next match, so `cgn` and then `.` changes matches one by one. `&` and `g&` repeat the last `:s`.
- Macros are text in registers, so you can paste one, change it, and copy it back. `:reg` shows them all.
- Marks with capital letters go from one file to another, `g;` and `g,` go through your last changes, and `gi` carries on
  typing where you stopped.
- `gf` opens the file named under the cursor, and `Ctrl-^` goes back.
- Windows can change size and move to an edge of the screen, and `:new` splits off an empty one.
- `:sav` saves under another name, `:up` saves only if something changed, `:f` shows the file's name, and `:cq` quits with
  an error, which calls off a `git commit`.
- While typing: `Ctrl-R`, `Ctrl-O`, `Ctrl-T`, `Ctrl-D`, and `Ctrl-V`.
- Sentences and tags as text objects, and `(` and `)` to move by sentences.
- `[{` and its kin, `50%`, `g*` and `g#`, and `Ctrl-]`.

### Changed

- Joining thousands of lines with `J` is instant. 20,000 lines took 8 seconds.

### Fixed

- A crash when `.` repeated a change that had a `.` typed in it while selecting.
- A crash when a closing bracket was typed before an accent.
- `j` went one column to the right after you had deleted the end of a line.
- goedit guessed a file's indentation from the text in its strings, not only from its code.
- Colors in Rust's raw strings, in templates inside templates, and in tags that end after a bracket.
- A window can be split as long as the ones beside it have room to give.

## [0.4.0] - 2026-12-26

### Added

- goedit remembers where you were in your files, and your last commands and searches. `noremember` turns that off.
- `Space` `o` lists recent files.
- `:map` and its kin make some keys stand for others, for now or in the config file.
- What a function takes shows as you type a call.
- Suggestions and formatting for CSS, HTML, and JSON.
- TypeScript 7 works, with the server that comes with it.
- A line such as `lsp python ruff server` in the config file chooses another language server.
- `:lsp` says why there is no language server, and how to install one.

### Fixed

- Formatting changed the file's own indentation, from two spaces to four.
- Mistakes in CSS didn't show, and those in Ruby didn't keep up with what you typed.
- Renaming with `pylsp` or `jdtls` showed a whole file as one change, and formatting with them moved the cursor.
- `gd` showed a list if the server gave the same place twice.
- The docs left out the parts of `pylsp` that find mistakes. `pip install "python-lsp-server[all]"` installs them.

## [0.3.0] - 2026-12-25

### Added

- goedit keeps copies of unsaved text while you type, and `:recover` brings it back after a crash or a power cut.
  `norecovery` turns the copies off.
- A file that another program changed is read again when you come back to goedit, unless you have unsaved changes in it.
- `:diff` marks how your text differs from what's on disk, or from another file.
- New lines are indented by the brackets around them, and after a colon in Python and YAML. `nosmartindent` turns that off.
- `Ctrl-A` and `Ctrl-X` change numbers, and `g` `Ctrl-A` numbers a list.
- `R` types over text.

### Changed

- `u` brings back the changes that `:e!` dropped.

## [0.2.0] - 2026-12-24

### Added

- `goedit .` opens a folder, and lists its files to choose from.
- `:help` finds any key, command, or setting, and opens the page about it.
- `]q` and `[q` step through the results of a search, a name's uses, or a list of problems.
- Before a rename changes several files, you see every place. `Space` `u` undoes it in all of them.
- The `c` flag, as in `:%s/old/new/gc`, asks about each match.
- Marks beside the line numbers show what you've changed since you last staged or committed it, and you can take back each
  change.
- `gc` comments lines out and back in.
- New files are indented the way their language usually is.

### Changed

- Searching the project covers changes that you haven't saved.
- `Enter` in a list that's still loading waits for the best match, instead of closing the list.
- Typing is quicker in very long lines, in long runs of Chinese or Japanese text, and in very large files that Git
  tracks.

### Fixed

- Renaming in a file opened through a symlinked folder could garble the new name.
- A file could be opened twice, through a symlink or with different capitals in its name.
- Finding files by name works with accents and other alphabets.
- Paths show forward slashes on Windows, so typing `sub/file` finds it.
- A folder named `~` inside a project was taken for your home folder.

## [0.1.1] - 2026-12-24

### Fixed

- `:w` could save over another program's change if that had left the file's size and time as they were.
- With `formatonsave`, `:w` saves what was there when you typed it, even if you type on or close the file before the
  language server is done.
- A language server's changes to several files are made in all of them or in none.
- `:s` refuses flags that it doesn't know. With `c`, which asks first in Vim, it replaced everything without asking.
- With `NO_COLOR` set, colored text looked as if it were selected.

## [0.1.0] - 2026-12-24

### Added

- Vim's everyday keys: operators, motions, text objects, counts, registers, marks, macros, and undo, and selecting
  characters, lines, or a block.
- Searching with Go's patterns, and replacing with `:s`.
- Several open files, and split windows.
- A `Space` menu that finds files by a few letters, and searches the whole project as you type.
- Help from language servers: mistakes, definitions, suggestions, renaming, and formatting.
- Colors for 20 kinds of file, from your terminal's own theme.
- Long lines that wrap between words.
- An optional config file, and indentation that follows each file's own.
- Saving that swaps a finished file into place where it can, and rescues unsaved text in a crash.
- Downloads for macOS, Linux, Windows, and FreeBSD.

[Unreleased]: https://github.com/kyleseneker/goedit/compare/v0.7.0...HEAD
[0.7.0]: https://github.com/kyleseneker/goedit/compare/v0.6.2...v0.7.0
[0.6.2]: https://github.com/kyleseneker/goedit/compare/v0.6.1...v0.6.2
[0.6.1]: https://github.com/kyleseneker/goedit/compare/v0.6.0...v0.6.1
[0.6.0]: https://github.com/kyleseneker/goedit/compare/v0.5.0...v0.6.0
[0.5.0]: https://github.com/kyleseneker/goedit/compare/v0.4.0...v0.5.0
[0.4.0]: https://github.com/kyleseneker/goedit/compare/v0.3.0...v0.4.0
[0.3.0]: https://github.com/kyleseneker/goedit/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/kyleseneker/goedit/compare/v0.1.1...v0.2.0
[0.1.1]: https://github.com/kyleseneker/goedit/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/kyleseneker/goedit/releases/tag/v0.1.0
