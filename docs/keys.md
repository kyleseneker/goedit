# Keys

Keys are case-sensitive: `w` and `W` are different commands. `Ctrl-W` `s` means press `Ctrl-W`, let go, then press `s`.
[Moving and Editing](editing.md) explains how these fit together.

## Motions

These work in Normal and Visual mode, and after an operator. Most take a count first, as in `3w`.

### Within a Line

| Keys | Moves To |
|------|----------|
| `h` `l`, `Left` `Right` | The character before or after; `Backspace` and `Ctrl-H` are the same as `h` |
| `0`, `Home` | The start of the line |
| `^` | The first character that isn't a space |
| `$`, `End` | The end of the line |
| `g_` | The last character that isn't a space |
| <code>&#124;</code> | The first column, or with a count, that column |
| `gM` | The middle of the line, or with a count, that many percent along it |
| `f` `F` and a character | The next or previous one in the line |
| `t` `T` and a character | Just before the next one, or just after the previous one |
| `;` `,` | Repeat the last `f`, `F`, `t`, or `T`, the same way or the other way |

### Words, Sentences, and Paragraphs

| Keys | Moves To |
|------|----------|
| `w` `W` | The start of the next word; `Shift-Right` and `Ctrl-Right` are the same |
| `b` `B` | The start of this word or the one before; `Shift-Left` and `Ctrl-Left` are the same |
| `e` `E` | The end of this word or the next one |
| `ge` `gE` | The end of the word before |
| `{` `}` | The blank line before or after the paragraph |
| `(` `)` | The start of this sentence or the one before, or of the next one |
| `%` | The matching bracket |
| `[(` `[{` | The `(` or `{` that this is inside; with a count, further out |
| `])` `]}` | The `)` or `}` at the other end of that |

The capitals only count spaces as the end of a word. A sentence ends at `.`, `!`, or `?` with a space after it, and at
the end of a paragraph.

### Functions and Headings

| Keys | Moves To |
|------|----------|
| `]]` `[[` | The start of the next function, or of this one or the one before |
| `][` `[]` | The end of this function or the next one, or of the one before |
| `]m` `[m` | The same as `]]` and `[[`, but for methods in a class as well |
| `]M` `[M` | The same as `][` and `[]`, but for methods in a class as well |

Classes, types, and whatever else starts at the left edge and has more inside count as well as functions. In Markdown,
these go to headings, in TOML to tables, and in a diff to files and hunks. After an operator, `]]` stops below the end of
this function if that comes first, so `d]]` at the start of one deletes it and nothing else.

### Lines and the Screen

| Keys | Moves To |
|------|----------|
| `j` `k`, `Down` `Up` | The line below or above; `Ctrl-J` and `Ctrl-N` are the same as `j` |
| `gj` `gk`, `g` `Down` `g` `Up` | The row below or above, where a long line wraps |
| `g0` `g$`, `g` `Home` `g` `End` | The start or end of the row, or of what you see of the line if it doesn't wrap |
| `g^` `gm` | The first character in the row that isn't a space, or the one in the middle of the window |
| `+` `-`, `Enter` | The first character of the line below or above; `Enter` is the same as `+` |
| `_` | The first character of this line, or with a count, that many lines on, counting this one |
| `gg` `G` | The first line or the last, or with a count, that line; `Ctrl-Home` is the same as `gg` |
| `Ctrl-End` | The end of the last line, or with a count, of that line |
| `50%` | Halfway through the file, or any other part of it |
| `go` | The first byte of the file, or with a count, that one |
| `H` `M` `L` | The top, middle, or bottom of the window |

### Searches, Marks, and Jumps

| Keys | Moves To |
|------|----------|
| `/` `?` | The next or previous match of a pattern |
| `n` `N` | The next match, or the one before |
| `*` `#` | The next or previous use of the word under the cursor |
| `g*` `g#` | The same, but also as a part of longer words |
| `` ` `` and a letter | A [mark](editing.md#marks); a capital's may be in another file |
| `'` and a letter | The first character of a mark's line |
| `` g` `` `g'` and a letter | The same two, without adding to the jumps |
| `` ]` `` `` [` `` | The next mark with a small letter, or the one before |
| `]'` `['` | The first character of the next line with such a mark, or the one before |
| `Ctrl-O` `Tab` | Back and forward through where long moves started, even in another file; Normal mode only |
| `Ctrl-T` | Back to where you were before you went to a definition, a file by its name, or a choice from a list, past any other moves since |
| `g;` `g,` | Back and forward through [what you've changed](editing.md#going-back) in this file; not after an operator |

## Operators

Follow one with a motion or a text object, or double it for whole lines. In Visual mode it acts on the selection.

| Keys | Lines | Does |
|------|-------|------|
| `d` | `dd` | Delete |
| `c` | `cc` | Delete and start typing |
| `y` | `yy` | Copy |
| `>` `<` | `>>` `<<` | Indent, unindent |
| `=` | `==` | [Indent by the brackets](editing.md#indenting-code) around the lines, in languages that have them |
| `gq` | `gqq` | [Fill paragraphs](editing.md#filling-paragraphs) of text or comments up to `textwidth` |
| `gw` | `gww` | The same as `gq`, but the cursor stays at the same place in the text |
| `gu` `gU` `g~` | `gugu` `gUgU` `g~g~` | Lower case, upper case, swap case |
| `g?` | `g??` | Move each letter 13 places along the alphabet, to hide what it says; the same again brings it back |
| `gc` | `gcc` | Turn lines into comments, or back |
| `!` | `!!` | [Send lines through a command](running.md#sending-lines-through-a-command), such as `sort` |

A key in between says what to take, whatever the motion would:

| Keys | Takes |
|------|-------|
| `v` | Characters, as in `dvj`. If the motion does that already, one more or one less, so `dvw` takes the first letter of the next word too |
| `V` | Whole lines, as in `dVw` |
| `Ctrl-V` | The block with its corners where the motion starts and ends, as in `d` `Ctrl-V` `3j` |

## Text Objects

These work after an operator and in Visual mode. `i` takes the inside, and `a` takes what's around it too.

| Keys | Means |
|------|-------|
| `iw` `aw`, `iW` `aW` | A word |
| `is` `as` | A sentence |
| `ip` `ap` | A paragraph |
| `i"` `a"`, `i'` `a'`, `` i` `` `` a` `` | Quotes |
| `i(` `a(` | Round brackets; `)` and `b` also work |
| `i[` `a[` | Square brackets; `]` also works |
| `i{` `a{` | Curly brackets; `}` and `B` also work |
| `i<` `a<` | Angle brackets; `>` also works |
| `it` `at` | An HTML, XML, or JSX tag and the one that closes it |
| `gn` `gN` | The [match](searching.md#changing-matches-one-by-one) under the cursor, or the next or previous one |

With a selection, the ones for brackets and tags select further out each time: `vi(`, then `i(` again.

## Normal Mode

### Start Typing

| Keys | Types |
|------|-------|
| `i` `a` | Before or after the cursor |
| `I` `A` | At the start or end of the line |
| `o` `O` | On a new line below or above |
| `gi` | Where you last stopped typing |
| `R` | Over what's there, in Replace mode; `Backspace` brings it back |

### Change Text

| Keys | Does |
|------|------|
| `x` `X` | Delete the character under or before the cursor; `Delete` is the same as `x` |
| `D` `C` | Delete or change to the end of the line |
| `s` `S` | Change this character or this line |
| `Y` | Copy this line |
| `r` and a character | Replace the character under the cursor |
| `~` | Swap the case of a character |
| `Ctrl-A` `Ctrl-X` | Add 1 to the next number in the line, or take 1 away; `5` `Ctrl-A` adds 5 |
| `J` `gJ` | Join the next line onto this one, with or without tidying the space between |
| `p` `P` | Put back what was copied or deleted, after or before the cursor |
| `gp` `gP` | The same, but leave the cursor after what was put |
| `]p` `[p` | Put lines below or above this one, and indent them like it; `]P` and `[P` are the same as `[p` |
| `u` `Ctrl-R` | Undo, redo |
| `.` | Repeat the last change |
| `&` `g&` | Repeat the last [`:s`](searching.md#replacing) on this line without its flags, or on every line with them |

### Registers, Marks, and Macros

| Keys | Does |
|------|------|
| `"` and a register | Use that [register](editing.md#copying-and-pasting) for the next command |
| `m` and a letter | Mark this place |
| `q` and a letter or digit | Record a [macro](editing.md#macros) in that register; `q` again stops, and a capital adds to what's there |
| `@` and a register | Replay a macro, or whatever else is in there |
| `@@` | Replay the last one again |
| `@:` | Repeat the last `:` command |

### Scroll

| Keys | Moves |
|------|-------|
| `Ctrl-D` `Ctrl-U` | Down or up half a window |
| `Ctrl-F` `Ctrl-B`, `PageDown` `PageUp`, `Shift-Down` `Shift-Up` | Down or up a whole window |
| `Ctrl-E` `Ctrl-Y` | The view down or up a row |
| `zt` `zz` `zb` | The view, to put this line at the top, middle, or bottom; with a count, that line |
| `z` `Enter`, `z.` `z-` | The same, and the cursor to the line's first character |
| `z+` `z^` | The line below the window to the top, or the one above it to the bottom |
| `zl` `zh`, `z` `Right` `z` `Left` | The view right or left by a column, if [`nowrap`](configuration.md#settings) is on |
| `zL` `zH` | The view right or left by half a window |
| `zs` `ze` | The view, to put the cursor at the left or right edge |

### Windows

The second key works whether or not `Ctrl` is still held. A count before `Ctrl-W` says how many rows or columns of text a
new window gets, and elsewhere, how far to go.

| Keys | Does |
|------|------|
| `Ctrl-W` `s` | Split, one above the other |
| `Ctrl-W` `v` | Split side by side |
| `Ctrl-W` `n` | Split, and start a new file |
| `Ctrl-W` `h` `j` `k` `l`, or arrows | Go to the window in that direction |
| `Ctrl-W` `w` `W` | Go to the next or previous window, or with a count, to the one with that number |
| `Ctrl-W` `p` | Go to the window you used last |
| `Ctrl-W` `t` `b` | Go to the first or last window |
| `Ctrl-W` `c` | Close this window |
| `Ctrl-W` `o` | Close all the others |
| `Ctrl-W` `q` | The same as `:q` |
| `Ctrl-W` `+` `-` | Make this window higher or lower by a row, or with a count, by that many |
| `Ctrl-W` `>` `<` | Make it wider or narrower |
| `Ctrl-W` `_` | Make it as high as it can be, or with a count, that many rows |
| `Ctrl-W` <code>&#124;</code> | Make it as wide as it can be, or with a count, that many columns |
| `Ctrl-W` `=` | Make all windows the same size again |
| `Ctrl-W` `H` `J` `K` `L` | Move it to the left, bottom, top, or right edge of the screen |
| `Ctrl-W` `x` | Swap it with the next one in its row or column, or with a count, with the one with that number |
| `Ctrl-W` `r` `R` | Move all the windows in its row or column on by one place, or back |

### Files

| Keys | Does |
|------|------|
| `gf` `gF` | Open the [file named under the cursor](files-and-windows.md#files-named-in-the-text) |
| `Ctrl-W` `f` `F` | Open it in a new window |
| `Ctrl-^` | Go back to the file that was in this window before; `Ctrl-6` is the same key |
| `Ctrl-W` `^`, `Ctrl-W` `6` | Show that file in a new window, with `Ctrl` still held for the `6` |

### Find

These open a [list to choose from](finding.md#using-the-list).

| Keys | Does |
|------|------|
| `Space` `f`, `Ctrl-P` | Find a file in the project |
| `Space` `o` | Open a recent file |
| `Space` `b` | Switch to an open file |
| `Space` `/` | Search the project |
| `Space` `*` | Search the project for the word under the cursor |
| `Space` `R` | [Replace in the whole project](searching.md#in-the-whole-project), after showing every change |
| `Space` `'` | Go back to the last list |
| `Space` `?` | [Find help](finding.md#finding-help) |
| `]q` `[q` | Go to the next or previous [result](finding.md#going-through-results), without the list |

### Build and Test

| Keys | Does |
|------|------|
| `Space` `t` | [Run the tests](running.md#building-and-testing), the same ones as last time |
| `Space` `m` | Build the project |
| `Ctrl-C` | Stop that |

### Code

These need a [language server](code.md).

| Keys | Does |
|------|------|
| `gd` `gD` | Go to the definition or declaration; `Ctrl-]` is the same as `gd` |
| `Ctrl-W` `]` | Go to the definition in a new window |
| `gy` `gI` | Go to the type or the implementations |
| `gr` | Go to where it's used |
| `K` | Explain what's under the cursor |
| `]d` `[d` | Go to the next or previous problem |
| `Space` `s` `S` | Go to a name in this file or the project |
| `Space` `d` | List problems |
| `Space` `a` | List ways to fix or improve this |
| `Space` `r` | Rename this everywhere |
| `Space` `u` | Undo the last change to several files, in all of them |
| `Space` `=` | Format the file |

### Git

These work on [what you've changed](files-and-windows.md#what-youve-changed) since you last staged or committed the file.

| Keys | Does |
|------|------|
| `]c` `[c` | Go to the next or previous change |
| `Space` `c` | Show what was here before |
| `Space` `z` | Take back the change here |
| `Space` `g` | Stage the change here |
| `Space` `w` | Show who last changed this line, and why |

After [`:diff`](files-and-windows.md#comparing), the first three work on the differences from another version of the
file.

### Everything Else

| Keys | Does |
|------|------|
| `v` `V` `Ctrl-V` | Select characters, lines, or a block; `Ctrl-Q` is the same as `Ctrl-V` |
| `gv` | Select what was last selected |
| `gn` `gN` | Select the match under the cursor, or the next or previous one |
| `:` | Type a [command](commands.md) |
| `Ctrl-G` | Show the file's name and length |
| `g` `Ctrl-G` | Show which word, character, and byte of the file this is, or with a selection, how many that has |
| `ga` `g8` | Show the character's number in Unicode, or its bytes |
| `ZZ` `ZQ` | The same as `:x` and `:q!` |
| `Ctrl-L` | Draw the screen again, in case another program has written on it |
| `Ctrl-C` | The same as `Esc`, in any mode |
| `Ctrl-Z` | Suspend goedit; not on Windows |

## Visual Mode

Motions stretch the selection, and operators act on it.

| Keys | Does |
|------|------|
| `v` `V` `Ctrl-V` | Change what kind of selection it is, or stop selecting |
| `o` | Go to the other end of the selection |
| `O` | Go to the other corner of a block, on the same line |
| `x` `s` | Delete or change the selection |
| `X` `S` `Y` | Delete, change, or copy the lines it touches; with a block, `Y` copies only the block. `R` is the same as `S` |
| `D` `C` | The same as `X` and `S`; with a block, delete or change from its left edge to the end of each line |
| `u` `U` `~` | Lower case, upper case, swap case |
| `r` and a character | Replace every character with it |
| `Ctrl-A` `Ctrl-X` | Add 1 to the first number selected in each line, or take 1 away |
| `g` `Ctrl-A`, `g` `Ctrl-X` | The same, but by 1 more in each line, so that a list [counts up](editing.md#changing-numbers) |
| `J` `gJ` | Join the lines |
| `p` `gp` | Swap the selection with what was copied; with `gp`, the cursor goes after it |
| `P` | Replace it without changing what `p` will put, so that you can do the same elsewhere |
| `I` `A` | With a block, type before or after it on every line |
| `$` | With a block, stretch it to the end of every line |
| `:` | Type a command for the selected lines |
| `Esc` | Stop selecting |

## Insert Mode

| Keys | Does |
|------|------|
| `Esc` | Go back to Normal mode |
| `Tab` | Indent, with spaces if `expandtab` is on |
| `Backspace`, `Ctrl-H` | Delete the character before the cursor |
| `Delete` | Delete the character under the cursor |
| `Enter`, `Ctrl-J` | Start a new line |
| `Ctrl-W` | Delete the word before the cursor |
| `Ctrl-U` | Delete back to the start of the text on this line; like `Ctrl-W`, it stops once where you began to type |
| `Ctrl-R` and a register | Type what's in that [register](editing.md#copying-and-pasting) |
| `Ctrl-A` | Type again what you typed the last time in Insert mode |
| `Ctrl-Y` `Ctrl-E` | Type the character above the cursor, or the one below it |
| `Ctrl-T` `Ctrl-D` | Indent the line one step more or less |
| `Ctrl-O` | Do one Normal mode command, then go on typing |
| `Ctrl-V` and a key | Type that key's character as it is, such as a tab where `Tab` gives spaces; `Ctrl-Q` is the same |
| `Ctrl-V` `u` and a number | Type the character with that number in Unicode, as in `Ctrl-V` `u00e9` for é |
| Arrows, `Home` `End`, `PageUp` `PageDown` | Move without leaving Insert mode |
| `Ctrl-Left` `Ctrl-Right`, `Ctrl-Home` `Ctrl-End` | Move by a word, or to the start or end of the file; `Shift-Left` and `Shift-Right` also go by words |
| `Ctrl-N` `Ctrl-P` | [Suggest](code.md#suggestions) ways to finish the word |

While there are suggestions:

| Keys | Does |
|------|------|
| `Tab`, `Ctrl-Y` | Take the highlighted one, or the first if none is |
| `Ctrl-N` `Ctrl-P`, `Down` `Up` | Highlight the next or previous one |
| `Enter` | Take the highlighted one, if there is one |
| `Ctrl-E` | Close the list |

A count repeats what you type: `20i-` and `Esc` types 20 dashes.

## Command Line

After `:`, `/`, or `?`:

| Keys | Does |
|------|------|
| `Enter` | Run it |
| `Esc` | Cancel |
| `Up` `Down` | Go through earlier ones; so do `Ctrl-P` and `Ctrl-N` |
| `Tab` | Complete a file name, after `:` |
| `Left` `Right`, `Home` `End` | Move the cursor; `Ctrl-B` and `Ctrl-E` are the same as `Home` and `End` |
| `Ctrl-Left` `Ctrl-Right` | Move it by a word; so do `Shift-Left` and `Shift-Right` |
| `Ctrl-W` | Delete the word before the cursor |
| `Ctrl-U` | Delete back to the start |
| `Ctrl-R` and a register | Put in what's in that [register](editing.md#copying-and-pasting) |
| `Ctrl-R` `Ctrl-W` | Put in the word under the cursor |

`Ctrl-R` works in [lists](finding.md#using-the-list) too.
