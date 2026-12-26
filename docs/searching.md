# Search and Replace

## Searching

Type `/`, a pattern, and `Enter`. goedit moves to the match as you type, and `Esc` takes you back to where you were.

| Keys | Does |
|------|------|
| `/` | Search forward |
| `?` | Search backward |
| `n` `N` | Go to the next match, or the one before |
| `*` `#` | Search for the word under the cursor, forward or backward |
| `g*` `g#` | The same, but also find it inside longer words |

These search the current file. [Finding Files and Text](finding.md#searching-the-project) covers the whole project.

At the end of the file, a search carries on from the other end and says so. `Up` and `Down` bring back earlier searches.

Matches stay highlighted. `:noh` clears them until the next search, and `:set nohlsearch` turns highlighting off.

## Patterns

Patterns are regular expressions in [Go's syntax](https://pkg.go.dev/regexp/syntax):

| Pattern | Matches |
|---------|---------|
| `colou?r` | `color` or `colour` |
| <code>(get&#124;set)Name</code> | `getName` or `setName` |
| `\bcat\b` | `cat`, but not `catalog` |
| `^\s*$` | A blank line |
| `v\d+\.\d+` | `v1.26` |

To search for a character that means something, such as `.`, `(`, or `*`, put `\` before it.

A pattern ignores case unless it has a capital letter in it. `error` finds `Error`, but `Error` doesn't find `error`.
Escapes such as `\S` don't count as capitals. `*` and `#` always match case.

A match never crosses from one line to the next.

## Changing Matches One by One

`gn` stands for a match: the one under the cursor, or else the next. Search for something, and `cgn` changes the next
match to whatever you type before `Esc`. Then each `.` changes one more, and `n` skips one. `dgn` deletes a match, and
`gn` by itself selects it. `gN` goes the other way.

## Replacing

`:s/old/new/` replaces the first match on the current line. What you put around it changes how far it goes:

| Command | Replaces |
|---------|----------|
| `:s/old/new/` | The first match on this line |
| `:s/old/new/g` | Every match on this line |
| `:%s/old/new/g` | Every match in the file |
| `:10,20s/old/new/g` | Every match on lines 10 to 20 |
| `:%s/old/new/gc` | Every match you say yes to |
| `:%s/old/new/gi` | Every match, ignoring case even if the pattern has a capital |

With lines selected, `:` starts the command with `'<,'>`, which is the selection.

`u` undoes the whole replacement. `&` does the last one again on the line you're in, for the first match there. `g&` does
it again in the whole file, with the same flags.

### One at a Time

With the `c` flag, goedit goes to each match in turn and shows what it would put there:

| Key | Does |
|-----|------|
| `y` | Replace this one |
| `n` | Leave this one as it is |
| `a` | Replace this one and all the rest |
| `l` | Replace this one, then stop |
| `q` or `Esc` | Stop here |

The text changes as you go. Afterwards, one `u` undoes all of it, and `Ctrl-O` goes back to where you were.

### In the Replacement

| Text | Puts In |
|------|---------|
| `&` or `\0` | The whole match |
| `\1` to `\9` | What a group in the pattern matched |
| `\n` | A line break |
| `\t` | A tab |
| `\&` `\\` | A plain `&` or `\` |

`:%s/(\w+), (\w+)/\2 \1/` turns `Hopper, Grace` into `Grace Hopper`.

### Shortcuts

- Any character can stand in for `/`, which helps with paths: `:%s#/usr/local#/opt#g`.
- An empty pattern means the last search. Try it with `/` first, then run `:%s//new/g`.

### In the Whole Project

`Space` `R` replaces something in every file of the [project](finding.md#what-counts-as-the-project). It asks what to
replace, starting from your last search, and then what to replace it with. [Patterns](#patterns) and
[replacements](#in-the-replacement) work as they do in `:s`, but there's no `/` to put around them. It always replaces
every match on a line.

You then see every change first, as it would be. The arrow keys go through them, `Enter` makes all of them, and `Esc`
none.

Nothing is saved yet. The files are open with the changes in them, so you can look them over first. `:wa` saves them
all, and `Space` `u` takes the changes back in all of them.

It looks at the same files as [a search of the project](finding.md#searching-the-project), and at your text as it is
now. If something is in more than 20,000 lines, goedit leaves it all alone. To rename something in code, use
[`Space` `r`](code.md) instead, which knows what a name stands for.
