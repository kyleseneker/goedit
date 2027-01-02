# Moving and Editing

Most commands in Normal mode are built from a few parts. Learn some of each and they multiply.

```mermaid
flowchart LR
    Count["Count<br>3"] --> Operator["Operator<br>d"] --> Target["Motion or text object<br>w"]
```

`3dw` and `d3w` both delete three words. This page explains the parts, and [Keys](keys.md) lists all of them.

## Motions

A motion moves the cursor. These cover most of it:

| Keys | Moves |
|------|-------|
| `h` `j` `k` `l` | Left, down, up, right |
| `w` `b` `e` | To the next word, back a word, to the end of the word |
| `0` `^` `$` | To the start of the line, its first character, its end |
| `f` and a character | To that character in the line; `;` repeats it and `,` goes back |
| `{` `}` | To the blank line before or after this paragraph |
| `]]` `[[` | To the next function, or to the start of this one; in Markdown, to a heading |
| `gg` `G` | To the first line, the last line; `42G` goes to line 42 |
| `%` | To the matching bracket |
| `/` and a pattern | To the next match |

Most take a count, so `5j` moves down five lines.

`w`, `b`, and `e` stop at punctuation. `W`, `B`, and `E` only stop at spaces.

### Going Back

Long moves such as `G`, `%`, and a search are remembered. `Ctrl-O` goes back to where you were, even if that was in
another file, and `Tab` goes forward again.

`g;` goes to where you last changed something, then to the change before that, and `g,` comes back. `gi` goes to where
you last stopped typing and carries on there.

### Marks

To mark a place yourself, press `ma`, and `` `a `` returns to it. Any letter works in place of `a`. Each file has its own
small letters.

There's only one of each capital letter, whichever file it's in. `mA` marks a place, and `` `A `` opens that file if need
be and goes there. goedit [remembers](files-and-windows.md#picking-up-where-you-left-off) these for the next time.

`:marks` lists them all to choose from, and `:delm a` deletes one.

goedit sets some marks itself:

| Mark | Is Where |
|------|----------|
| `'` | You were before the last long move |
| `.` | The last change was |
| `^` | You last stopped typing |
| `[` `]` | The text that was last changed, copied, or put back starts and ends |
| `<` `>` | The last selection starts and ends |
| `{` `}` | This paragraph starts and ends |
| `(` `)` | This sentence starts and ends |

So `` `[v`] `` selects what you've just put back with `p`, and `:'{,'}sort` sorts the lines of this paragraph.

## Operators

An operator acts on whatever the motion after it covers:

| Operator | Does |
|----------|------|
| `d` | Delete |
| `c` | Change: delete, then start typing |
| `y` | Yank, which means copy |
| `>` `<` | Indent, unindent |
| `=` | [Indent by the brackets](#indenting-code) around the lines |
| `gq` | [Fill paragraphs](#filling-paragraphs) of text or comments |
| `gu` `gU` `g~` | Lower case, upper case, swap case |
| `gc` | Turn lines into comments, or back if they all are already |

So `y}` copies to the end of the paragraph, `dt,` deletes up to the next comma, and `d/end` followed by `Enter` deletes
up to the next `end`.

Doubling an operator makes it act on whole lines: `dd`, `yy`, `>>`, `gcc`. `3dd` deletes three lines.

## Indenting Code

`=` puts code where the brackets around it say it goes. `==` does one line, `=i{` what's in a block, and `gg=G` the whole
file. It's handy after pasting something from elsewhere.

It goes by the lines above, so start at the first line that's wrong. Whatever is a matter of taste stays as it was if it
makes sense, such as arguments that start below each other.

This works in Go, Rust, C, C++, Java, JavaScript, TypeScript, CSS, and JSON, without a language server. Tags in JSX aren't
laid out: they only move along with the code around them. In other languages, use `>` and `<`, or have the language server
[format the file](code.md#changing-code) with `Space` `=`.

## Filling Paragraphs

`gq` moves words from line to line until each is as full as it can be. `gqip` does the paragraph you're in, `gqq` one
line, and `gggqG` the whole file. It's for text and comments that got ragged as you changed them.

A line can be 80 columns wide, unless you say `:set textwidth=100`. In commit messages it's never more than 72. Lines
don't break by themselves while you type.

It knows its way around:

- Comments keep their `//`, `#`, or `*`, and items in lists stay apart, with their text below each other.
- Headings, tables, and code stay as they are, in Markdown and in comments.
- In Python, docstrings count as text, but no other strings do.
- The lines where a `/* */` comment or a docstring starts and ends stay as they are.

Code itself isn't text: if there's nothing else in what you picked, `gq` says so and changes nothing.

`gw` does the same as `gq`, but leaves the cursor at the same place in the text.

## Text Objects

After an operator, `i` (inside) or `a` (around) names the thing the cursor is in, wherever in it you are:

| Keys | Acts On |
|------|---------|
| `iw` `aw` | A word; with `a`, the space beside it too |
| `is` `as` | A sentence; with `a`, the space after it too |
| `ip` `ap` | A paragraph; with `a`, the blank lines after it too |
| `i"` `a"` | What's between quotes; with `a`, the quotes and the space after them too |
| `i(` `a(` | What's in brackets; with `a`, the brackets too |
| `it` `at` | What's in an HTML tag; with `a`, the tags too |

`ciw` changes a word, `di"` empties a string, and `da(` deletes brackets and everything in them. `'`, `` ` ``, `[`, `{`,
and `<` work the same way. A count goes further out: `d2i(` works on the second pair of brackets around the cursor.

## Repeating and Undoing

`.` repeats the last change where the cursor is now. Change one word with `ciw`, move to the next one, and press `.` to
make the same change.

`u` undoes and `Ctrl-R` redoes. Everything typed between entering Insert mode and pressing `Esc` counts as one
change, unless you press `Ctrl-O` on the way. So does everything that a [macro](#macros) or a
[key mapping](configuration.md#key-mappings) does.

## Selecting First

To see what you're about to change, select it:

| Key | Selects |
|-----|---------|
| `v` | Characters |
| `V` | Lines |
| `Ctrl-V` | A block, which is a rectangle of text |

Move to stretch the selection, then use an operator without a motion: `vjjd`. `o` switches to the other end of the
selection, and `gv` brings back the last one.

With a block, `I` types before it on every line and `A` types after it. `$` stretches the block to the end of each line,
however long they are.

If your terminal uses `Ctrl-V` to paste, `Ctrl-Q` also starts a block.

## Changing Numbers

`Ctrl-A` adds 1 to the number at the cursor, or the next one in the line, and `Ctrl-X` takes 1 away. A count adds or
takes away that much: `10` `Ctrl-A`.

With text selected, they change the first number in each line. `g` `Ctrl-A` adds 1 to the first line's, 2 to the second
line's, and so on. To number a list, start every line with `0.`, select the lines, and press `g` `Ctrl-A`.

They keep zeros at the start, and also work on hexadecimal numbers such as `0xff` and binary ones such as `0b101`.

## Copying and Pasting

What you delete or copy goes into a register, and `p` puts it back after the cursor, or `P` before it. Lines go below or
above the current one. With text selected, `p` swaps it with the register, and `P` leaves the register as it is.

To use a particular register, name it first with `"`:

| Register | Holds |
|----------|-------|
| `"a` to `"z`, `"0` to `"9` | Whatever you put there |
| `"A` to `"Z` | The same as the small letters, but adding to what's there |
| `"0` | Also the last thing copied, even if you've deleted something since |
| `"+` or `"*` | The system clipboard |
| `"_` | Nothing: what you delete is thrown away |
| `"%` `"/` `":` | This file's name, the last search, and the last command; you can only put these |

`"+yy` copies a line to the clipboard and `"+p` pastes from it. To use the clipboard for everything, turn on
[`clipboard`](configuration.md#settings).

`:reg` lists what's in them all, and choosing one puts it after the cursor.

While typing, `Ctrl-R` and a register's letter types what's in it, and so it does after `:` or `/`. After those, `Ctrl-R`
`Ctrl-W` puts in the word under the cursor: `:s/`, `Ctrl-R` `Ctrl-W`, `/new/`.

Pasting with your terminal works too, in any mode. The text goes in as it is, with no extra indentation.

## Macros

A macro records keys so you can play them back:

1. Press `qa` to start recording in `a`.
2. Do something, finishing where the next one should start.
3. Press `q` to stop.
4. Press `@a` to replay it, or `20@a` to replay it 20 times.

`@@` replays the last one again, and `@:` repeats the last `:` command. A macro stops at the first command that fails, such as a search with no match, so a
count that's too high does no harm.

### Changing a Macro

A macro is text in a register like any other, with names for the keys that don't type anything: `A;<Esc>j`. To fix one
you've recorded in `a`:

1. Press `o` and `Esc` for an empty line, then `"ap` to put the macro there.
2. Change it.
3. Press `"add` to take it back into `a`.

`qA` records more keys onto the end of what's in `a`. You can also write a macro from scratch and copy it to a register.
The names are the ones for [key mappings](configuration.md#key-mappings), and a `<` that would be taken for one is `<lt>`.
