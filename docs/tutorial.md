# Tutorial

This fixes up a shopping list, using most of what you need day to day. It assumes goedit is
[installed](install.md) and that you've never used an editor like Vim.

## Open a File

Make the list, then open it:

```bash
cat > shopping.txt <<'LIST'
Shopping

milk
eggs
eggs
bred (sourdough)
apples, pears
LIST
goedit shopping.txt
```

The bar at the bottom shows the mode, the file, and where the cursor is. It says `NORMAL`, which means keys are
commands: pressing `j` moves down a line and doesn't type a `j`.

If you get lost, `Esc` brings you back to Normal mode. `:q!` and `Enter` quits without saving anything.

## Type Something

1. Press `G` to go to the last line.
2. Press `o` to open a new line below it. The bar now says `INSERT`, and keys type text.
3. Type `coffee`.
4. Press `Esc` to go back to Normal mode.

## Fix a Word

1. Type `/bred` and press `Enter`. The cursor goes to the match.
2. Press `cw` to change the word. It disappears and you're in Insert mode.
3. Type `bread`, then press `Esc`.

`c` is an operator and `w` is a motion. The operator says what to do, and the motion says how far.

## Delete a Line

`eggs` is there twice.

1. Press `5G` to go to line 5.
2. Press `dd`. Doubling an operator makes it act on the whole line.
3. Press `u` to undo that, and `Ctrl-R` to redo it.

## Change What's in the Brackets

1. Press `f(` to move to the bracket on this line.
2. Press `ci(`, which means change inside the brackets.
3. Type `rye`, then press `Esc`.

You can be anywhere between the brackets for this. `ci"` does the same for a string, and `ciw` for a word.

## Edit Several Lines at Once

Put a dash in front of every item:

1. Press `3G` to go to `milk`.
2. Press `Ctrl-V` to start selecting a block, then `G` to stretch it to the last line.
3. Press `I`, type a dash and a space, then press `Esc`. The dash appears on every line.

## Replace

Type `:%s/pears/plums/` and press `Enter`. `%` means every line, and `s` is short for substitute.

## Save and Quit

Type `:w` and press `Enter` to save, then `:q` and `Enter` to quit. `:wq` does both.

```bash
cat shopping.txt
```

```text
Shopping

- milk
- eggs
- bread (rye)
- apples, plums
- coffee
```

## Next Steps

- [Moving and Editing](editing.md) explains how operators and motions combine.
- [Keys](keys.md) lists everything goedit answers to.
