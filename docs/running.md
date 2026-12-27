# Running Commands

You can build and test your project, or run anything else your shell knows, without leaving goedit. You can also send
text through commands such as `sort` and `jq`.

## Building and Testing

`:test` runs your project's tests, and `:make` builds it. You can go on editing in the meantime.

If something fails, the output comes up as a [list](finding.md#using-the-list), with the code beside it. `Enter` on a
line that names a file and a line number goes there, and `]q` goes to the next one. If you've started on something else
by then, the bottom line says how it went, and `]q` goes to the first failure.

| Keys | Command | Does |
|------|---------|------|
| `Space` `t` | `:test` | Run the tests; with the key, the same ones as last time |
| `Space` `m` | `:make` | Build, or whatever else you gave `:make` last time |
| `]q` `[q` | `:cn` `:cp` | Go to the next or previous place in the output |
| `Space` `'` | | Bring back all of the output, even if nothing failed |
| `Ctrl-C` | | Stop what's running |

What you add goes to the command: `:test ./parser -run Empty` runs `go test ./parser -run Empty` in a Go project.

They work on what's on disk. If you have files that aren't saved, goedit says so.

### What They Run

goedit goes by what's in the folder of the file you're in, or the nearest one above it:

| File | `:make` | `:test` |
|------|---------|---------|
| `Makefile` | `make` | `make test`, if there's none of the others |
| `go.mod` | `go vet ./...`, which also compiles everything | `go test ./...` |
| `Cargo.toml` | `cargo build` | `cargo test` |
| `package.json` | `npm run build` | `npm test` |
| `pyproject.toml`, `pytest.ini`, `setup.py` | | `pytest` |
| `pom.xml` | `mvn -q compile` | `mvn -q test` |
| `gradlew` | `./gradlew build` | `./gradlew test` |

If your project needs something else, say so with `:set testprg=go test -race ./...` and `:set makeprg=ninja -C out`, or
in the [config file](configuration.md#config-file). These run in the folder you started goedit in.

`]q` only stops at files in your project, not at those of a library or the language itself.

## Running Something Else

`:!` and a command runs it, as in `:!git push`. The command has the terminal to itself until it's done, so you can
answer its questions, and `Ctrl-C` stops it. `Enter` then brings you back.

| Command | Does |
|---------|------|
| `:!git log` | Run `git log` |
| `:!!` | Run the last one again |
| `:!! -v` | Run it again with ` -v` at the end |
| `:!gofmt -w %` | Run something on this file |

It works on what's on disk, so save first. If you haven't, goedit says so above the output. When a command changes a
file that you have open, goedit [reads it again](files-and-windows.md#when-another-program-changes-a-file).

Commands run in the shell that `$SHELL` names, or in `cmd` on Windows, and in the folder you started goedit in.

On Windows, write `.\build` for a program in that folder itself. goedit doesn't look there by default, since a project from
someone else could have its own `git` or `node` in it.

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
In the few places where quotes might not help, such as inside `$((…))`, it says so and runs nothing.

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
