# Install

## With Go

goedit needs [Go](https://go.dev/dl/) 1.26 or later to build:

```bash
go install github.com/kyleseneker/goedit@latest
```

There are no tagged releases yet, so `@latest` is the newest commit on `main`. Run the same command again to update.

Check that your shell can find it:

```bash
goedit --version
```

If it can't, add Go's bin folder to your `PATH`. It's `$(go env GOPATH)/bin`, unless you've set `GOBIN`.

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
| Linux | Tested in CI |
| FreeBSD, Windows | Built in CI, but the tests don't run there |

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
