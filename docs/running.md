# Running Commands

You can run a build, a test, or anything else your shell knows without leaving goedit, and send text through commands
such as `sort` and `jq`.

## Running Something

`:!` and a command runs it, as in `:!go test ./...`. The command has the terminal to itself until it's done, so you can
answer its questions, and `Ctrl-C` stops it. `Enter` then brings you back.

| Command | Does |
|---------|------|
| `:!make` | Run `make` |
| `:!!` | Run the last one again |
| `:!! -v` | Run it again with ` -v` at the end |
| `:!gofmt -w %` | Run something on this file |

It works on what's on disk, so save first. If you haven't, goedit says so above the output. When a command changes a
file that you have open, goedit [reads it again](files-and-windows.md#when-another-program-changes-a-file).

Commands run in the shell that `$SHELL` names, or in `cmd` on Windows, and in the folder you started goedit in.

## The Name of This File

`%` in a command stands for the file you're in. Letters after it take a part of the name. For `src/main.go`, that's:

| Type | Get |
|------|-----|
| `%` | `src/main.go` |
| `%:p` | The whole path, from `/` |
| `%:h` | `src`, the folder |
| `%:t` | `main.go`, the name without the folder |
| `%:r` | `src/main`, without the ending |
| `%:e` | `go`, the ending |

They can follow each other, so `%:t:r` is `main`. goedit adds quotes where a name needs them, as with spaces in it.

A `%` right next to a letter or digit is left alone, so `:!date +%Y` works as it does in the shell. `\%` is a plain `%`
anywhere.

## Sending Lines Through a Command

`!` and a motion asks for a command. It gets those lines to read, and what it prints takes their place.

| Type | Does |
|------|------|
| `!ip` `sort` | Sort the lines of this paragraph |
| `!!` `bc` | Replace a sum with what it comes to |
| `!G` `column -t` | Line up columns from here to the end |
| `:%!jq .` | Lay out a whole JSON file |
| `:2,5!sort -u` | Sort lines 2 to 5, and drop the ones that are the same |

With a selection, `!` takes the lines it touches. It's always whole lines, even if the motion or selection isn't. `.`
does the same to other lines, and `u` takes it back.

If the command fails and says why, your text stays as it was, and the bottom line has the reason. A slow command shows
that it's running, and `Ctrl-C` stops it. Keys you press in the meantime are kept until it's done.

## Reading and Writing

| Command | Does |
|---------|------|
| `:r !date` | Put what a command prints below this line |
| `:w !wc -w` | Give the text to a command to read, and show what it prints |
| `:2,5w !sh` | Give it only those lines |
| `:w !sudo tee % >/dev/null` | Save a file that only an administrator may write |

`:w !` gives the command what you see, saved or not. The space matters: `:w!` saves this file.
