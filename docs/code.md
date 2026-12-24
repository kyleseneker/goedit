# Working With Code

goedit can point out mistakes as you type, jump to where something is defined, finish names for you, and rename them
everywhere. The knowledge comes from a language server, which is a separate program for each language.

## Setting Up

Install the server for your language, and make sure your shell can find it. goedit starts it when you open a file that
needs it, so there's nothing to configure.

| Language | Server |
|----------|--------|
| Go | [`gopls`](https://go.dev/gopls/) |
| Rust | [`rust-analyzer`](https://rust-analyzer.github.io/) |
| C and C++ | [`clangd`](https://clangd.llvm.org/), which comes with Apple's command line tools |
| Python | `pyright-langserver`, `basedpyright-langserver`, or `pylsp` |
| JavaScript and TypeScript | `typescript-language-server` |
| Java | `jdtls` |
| Ruby | `ruby-lsp` or `solargraph` |
| Lua | `lua-language-server` |
| Shell | `bash-language-server` |
| HTML, CSS, JSON | `vscode-html-language-server`, `vscode-css-language-server`, `vscode-json-language-server` |
| YAML | `yaml-language-server` |
| TOML | `taplo` |
| Dockerfiles | `docker-langserver` |
| Markdown | `marksman` |

Where there are several, goedit uses the first one it finds. `gopls` and `clangd` are the ones it has been tried with.

`:lsp` says which server a file has. `No language server for this file` means there isn't one for the language, or it
isn't installed. `:lsp restart` starts it again, which helps if it stops or gets confused.

## Problems

Mistakes are underlined, with the reason after the end of the line. The line's number turns red for an error and yellow
for anything less. When the cursor is on the line, the reason also shows at the bottom of the screen, and `E2 W1` in the
status bar means two errors and one warning.

| Keys | Does |
|------|------|
| `]d` `[d` | Go to the next or previous problem |
| `Space` `d` | List the problems in every open file |
| `Space` `a` | List ways to fix or improve what's under the cursor |

While you're typing in a line, goedit leaves out the reason after it.

## Looking Around

| Keys | Does |
|------|------|
| `K` | Explain what's under the cursor; any key closes it |
| `gd` | Go to where it's defined |
| `gD` | Go to where it's declared |
| `gy` | Go to its type |
| `gI` | Go to what implements it |
| `gr` | Go to where it's used |
| `Space` `s` | Go to a name in this file |
| `Space` `S` | Go to a name anywhere in the project |

If there are several places, they come up in a [list](finding.md#using-the-list), and `]q` and `[q`
[go through them](finding.md#going-through-results). `Ctrl-O` brings you back.

## Suggestions

Ways to finish a word come up as you type it:

| Keys | Does |
|------|------|
| `Tab`, `Ctrl-Y` | Take the highlighted suggestion, or the first if none is |
| `Ctrl-N` `Ctrl-P`, `Down` `Up` | Highlight the next or previous one |
| `Enter` | Take the highlighted one; if none is, start a new line as usual |
| `Ctrl-E` | Close the list |

Taking a name from a package you haven't imported adds the import too, if the server can do that.

`Ctrl-N` also works without a language server. It suggests words from the files you have open.

`.` and macros repeat the word you took, without looking it up again.

## Changing Code

| Keys | Does |
|------|------|
| `Space` `r` | Rename what's under the cursor, everywhere it's used |
| `Space` `=` | Format the file |

If a new name changes other files too, you see every place first, as it would be. The arrow keys go through them, `Enter`
makes all the changes, and `Esc` none. The same goes for anything else a server offers to change in several files.

| Keys | Does |
|------|------|
| `Space` `u` | Undo the last change to several files, in all of them |

goedit opens the files it changed without saving them; `:wa` saves them all. `u` undoes the change in one file only.
`Space` `u` still works after you've saved, but not once you've changed one of the files in another way.

If a file has changed in a way the server hasn't seen, nothing is renamed, and goedit says which file it was.

To format each time you save, put `formatonsave` in your [config file](configuration.md#config-file). The file is saved
as it is if there's a syntax error, or if you carry on typing before the server is done. `:wa` saves without formatting.

## Turning It Off

`:set nolsp` stops the language servers, and `:set nosuggest` stops suggestions from coming up until you press `Ctrl-N`.
