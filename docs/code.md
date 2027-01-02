# Working With Code

goedit can point out mistakes as you type, jump to where something is defined, finish names for you, and rename them
everywhere. The knowledge comes from a language server, which is a separate program for each language.

## Setting Up

Install the server for your language, and make sure your shell can find it. goedit starts it when you open a file that
needs it, so there's nothing to configure. Some also need you to [allow the project](#allowing-a-project).

| Language | Server | To Install It |
|----------|--------|---------------|
| Go | `gopls` | `go install golang.org/x/tools/gopls@latest` |
| Rust | `rust-analyzer` | `rustup component add rust-analyzer` |
| C and C++ | `clangd` | It comes with Apple's command line tools; elsewhere, [see here](https://clangd.llvm.org/installation) |
| Python | `pyright-langserver` | `npm install -g pyright` |
| | `basedpyright-langserver` | `pip install basedpyright` |
| | `pylsp` | `pip install "python-lsp-server[all]"` |
| JavaScript and TypeScript | `typescript-language-server` | `npm install -g typescript-language-server typescript@6` |
| | `tsc`, from TypeScript 7 | `npm install -g typescript` |
| Java | `jdtls` | [See here](https://github.com/eclipse-jdtls/eclipse.jdt.ls) |
| Ruby | `ruby-lsp` | `gem install ruby-lsp` |
| | `solargraph` | `gem install solargraph` |
| Lua | `lua-language-server` | [See here](https://luals.github.io) |
| Shell | `bash-language-server` | `npm install -g bash-language-server` |
| HTML, CSS, JSON | `vscode-html-language-server` and so on | `npm install -g vscode-langservers-extracted` |
| YAML | `yaml-language-server` | `npm install -g yaml-language-server` |
| TOML | `taplo` | [See here](https://taplo.tamasfe.dev) |
| Dockerfiles | `docker-langserver` | `npm install -g dockerfile-language-server-nodejs` |
| Markdown | `marksman` | [See here](https://github.com/artempyanykh/marksman) |

Where there are several, goedit uses the first one that it finds and that starts. Language servers differ in what they
do. If one can't do something, goedit says so. The one for shell scripts needs `shellcheck` to find mistakes and `shfmt`
to format. Of those for Python, only `pylsp` formats.

`:lsp` says which server a file has. If there's none, it says why, and what to install. After that, `:lsp restart` starts
it. That also helps if one stops or gets confused, say by files that
[changed without goedit noticing](files-and-windows.md#when-another-program-changes-a-file).

## Allowing a Project

Some servers run code that comes with a project, so opening a file could run something that you've never looked at.
goedit doesn't start those until you allow it:

| Server | What It Runs |
|--------|--------------|
| `rust-analyzer` | Build scripts and macros |
| `typescript-language-server` | The TypeScript in `node_modules`, if there is one |
| `jdtls` | Gradle build files |
| `ruby-lsp` | The `Gemfile` |
| `solargraph` | Gemspec files |
| One that's not in the table above | goedit can't tell |

When you open a file that needs one of them, goedit says that it could run the project's code. If you trust the project,
type `:lsp allow`. goedit remembers that, so you only do it once for each project. `:lsp disallow` takes it back.

To allow everything in a folder, such as the one where you keep your own projects, put it in your
[config file](configuration.md#config-file):

```sh
lsp allow ~/code
```

The other servers start without that. Once you've allowed a project, it stays allowed when its code changes, such as after
`git pull`. For projects in the system's temporary folders, and with `noremember`, that only lasts until you quit.

goedit itself never runs anything from a project unless you ask it to, as with `:make`.

## Using Another Server

To choose the server for a language yourself, put a line like one of these in your
[config file](configuration.md#config-file):

```sh
lsp python pylsp                # one from the table
lsp python ruff server          # any other, with its arguments
lsp ruby ~/bin/ruby-lsp         # one that your shell doesn't find
lsp sql sqls                    # for a language that isn't in the table
```

The first word after `lsp` is the [file type](configuration.md#colors), which is `javascript` for TypeScript too. goedit
then uses that server and no other, and says so if it can't find it. `:lsp python pylsp` does the same until you quit.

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
| `gd` | Go to where it's defined; `Ctrl-W` `]` does so in a new window |
| `gD` | Go to where it's declared |
| `gy` | Go to its type |
| `gI` | Go to what implements it |
| `gr` | Go to where it's used |
| `Space` `s` | Go to a name in this file |
| `Space` `S` | Go to a name anywhere in the project |

If there are several places, they come up in a [list](finding.md#using-the-list), and `]q` and `[q`
[go through them](finding.md#going-through-results). `Ctrl-T` brings you back, however much you've moved around there.
`Ctrl-O` goes back one long move at a time.

## Suggestions

Ways to finish a word come up as you type it:

| Keys | Does |
|------|------|
| `Tab`, `Ctrl-Y` | Take the highlighted suggestion, or the first if none is |
| `Ctrl-N` `Ctrl-P`, `Down` `Up` | Highlight the next or previous one |
| `Enter` | Take the highlighted one; if none is, start a new line as usual |
| `Ctrl-E` | Close the list |

Taking a name from a package you haven't imported adds the import too, if the server can do that. If a suggestion has a
place to go on typing, as in `color: ;`, the cursor goes there.

After the `(` of a call, goedit shows what the function takes, with the argument you're typing highlighted. Ruby's
servers can only do that if the `)` is there already.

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

`:set nolsp` stops the language servers. `:set nosuggest` stops what comes up as you type: suggestions, unless you press
`Ctrl-N`, and what a function takes.
