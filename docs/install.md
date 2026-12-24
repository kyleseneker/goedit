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

These pages describe the newest commit. It has a few things that v0.1.1 doesn't:

- [Marks for what you've changed](files-and-windows.md#what-youve-changed) since you last staged or committed a file.
- `gc`, which turns lines into comments and back.
- [Indentation](configuration.md#indentation) that suits the language, in new files.
- [Starting in a folder](finding.md#what-counts-as-the-project), as in `goedit .`.
- `]q` and `[q`, which [go through results](finding.md#going-through-results), and searching text you haven't saved.
- A [look at the changes](code.md#changing-code) before a rename reaches other files, and a way to undo it in all of them.
- [`:help`](finding.md#finding-help), which finds the key or command for something.
- [Confirming each match](searching.md#one-at-a-time) with `:s/old/new/c`.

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
