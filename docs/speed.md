# Speed

In everyday files, you won't notice a difference in speed between goedit, Vim, Neovim, and Helix. Huge ones open quickly in
goedit too, and typing in them stays instant.

| | goedit | Vim | Neovim | Helix |
|---|--------|-----|--------|-------|
| Open a Go file of 1,000 lines | 17 ms | 23 ms | 48 ms | 43 ms |
| Open a text of a million lines | 65 ms | 80 ms | 105 ms | 53 ms |
| Show a letter typed in the middle of it | 0.6 ms | 0.5 ms | 0.9 ms | 1.3 ms |
| Find a word in its last line | 0.12 s | 0.03 s | 0.08 s | 0.01 s |
| Replace a word in every line | 0.9 s | 0.3 s | 1.2 s | 7.1 s |
| Memory with the Go file open | 13 MB | 40 MB | 28 MB | 28 MB |
| Memory with the million lines open | 129 MB | 105 MB | 93 MB | 91 MB |

## How It Was Measured

- On 1 January 2027, on a MacBook Pro with an M4 Pro and macOS 26.7, with Neovim 0.13.0, Helix 25.07.1, and Vim 9.2,
  built from its source code. goedit was built from its source code too: version 0.7.0 needs 3 seconds to find the word. The older Vim that comes with macOS took up to twice as long to open and search
  the million lines, and used less memory.
- Each editor ran as it comes: no config, no plugins, and no language server.
- The million lines are 59 MB of plain text.
- Times run from starting the editor, or pressing the key, until the result is sent to the terminal. What the terminal
  takes to draw it comes on top, and is the same for all of them.
- The numbers are the middle of 10 rounds for the Go file, and of 3 for the million lines. The editors took turns.
- Helix has no command for replacing. It selects every match and changes them all at once, with a million cursors.

With all four installed, `make speed` in goedit's [source code](https://github.com/kyleseneker/goedit) measures them again
and prints the table.
