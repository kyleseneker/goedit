# Install

## Download

Each [release](https://github.com/kyleseneker/goedit/releases/latest) has a file for every system. On macOS or Linux, this
downloads the latest one and puts it where your shell can find it:

```bash
curl -fL https://github.com/kyleseneker/goedit/releases/latest/download/goedit_darwin_arm64.tar.gz | tar -xz goedit
sudo mkdir -p /usr/local/bin
sudo mv goedit /usr/local/bin/
```

Swap `goedit_darwin_arm64.tar.gz` for the one that fits:

| System | File |
|--------|------|
| macOS, Apple silicon | `goedit_darwin_arm64.tar.gz` |
| macOS, Intel | `goedit_darwin_amd64.tar.gz` |
| Linux | `goedit_linux_amd64.tar.gz` or `goedit_linux_arm64.tar.gz` |
| FreeBSD | `goedit_freebsd_amd64.tar.gz` or `goedit_freebsd_arm64.tar.gz` |
| Windows | `goedit_windows_amd64.zip` or `goedit_windows_arm64.zip` |

`amd64` is for Intel and AMD processors. `checksums.txt` has the SHA-256 of each file.

The macOS files aren't signed with an Apple developer certificate, so macOS may refuse to run one you downloaded in a
browser. `xattr -d com.apple.quarantine goedit` allows it. Downloading with `curl` avoids this.

## With Go

goedit needs [Go](https://go.dev/dl/) 1.26 or later to build:

```bash
go install github.com/kyleseneker/goedit@latest
```

This installs the latest release. Run the same command again to update, or use `@main` for the newest commit.

Check that your shell can find it:

```bash
goedit --version
```

If it can't, add Go's bin folder to your `PATH`. It's `$(go env GOPATH)/bin`, unless you've set `GOBIN`.

## What Isn't Released Yet

These pages describe the newest commit. It has a few things that v0.4.0 doesn't:

- Commands for lines: `:m`, `:t`, `:j`, `:pu`, `:sort`, `:g`, `:v`, and `:norm`. [They're listed here](commands.md#editing).
- `:r name`, and `:2,5w name` to save part of a file.
- `:sav` saves under another name, `:up` saves if there's a need, and `:cq` calls off a `git commit`.
- [Marks](editing.md#marks) with capital letters go from one file to another, and `:marks` lists them.
- [Macros](editing.md#changing-a-macro) are text in registers, so you can change them. `@:` repeats a command.
- `Ctrl-R` puts in a register while you type, and `:reg` lists them.
- While you type, `Ctrl-O` does one command, `Ctrl-T` and `Ctrl-D` indent, and `Ctrl-V` types a key as it is.
- `(` and `)` move by sentences, and `is` and `it` are [text objects](editing.md#text-objects) for sentences and tags.
- `=` [indents code](editing.md#indenting-code) by the brackets around it.
- `gq` [fills paragraphs](editing.md#filling-paragraphs) of text or comments up to `textwidth`.
- [`cgn`](searching.md#changing-matches-one-by-one) and `.` change one match after another. `&` repeats the last `:s`.
- `g;` goes back to [what you last changed](editing.md#going-back), and `gi` carries on typing there.
- `[{`, `50%`, `g*`, and `Ctrl-]` work as in Vim.
- Windows can [change size](files-and-windows.md#sizes-and-places) and move to an edge of the screen, and `:new` splits
  off an empty one.
- `gf` opens the [file named under the cursor](files-and-windows.md#files-named-in-the-text), and `Ctrl-^` goes back to
  the one before.

To get them now, install `@main` or build from source.

## From Source

```bash
git clone https://github.com/kyleseneker/goedit
cd goedit
go build
./goedit --version
```

## Platforms

| System | Support |
|--------|---------|
| macOS | Developed here, and tested in CI |
| Linux, Windows | Tested in CI |
| FreeBSD | Built in CI, but the tests don't run there |

On Windows, `Ctrl-Z` doesn't suspend goedit.

## Clipboard Tools

goedit reaches the system clipboard through a command-line tool. macOS and Windows come with one. Linux and FreeBSD
need one of these:

| Session | Tool |
|---------|------|
| Wayland | `wl-copy` and `wl-paste`, from wl-clipboard |
| X11 | `xclip` or `xsel` |

Without one, everything else still works, and using the clipboard says `No clipboard available`.

## Next Steps

Edit a first file in the [Tutorial](tutorial.md), or see [Differences from Vim](vim-differences.md) if you know the
keys already.
