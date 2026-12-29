# Install

## Homebrew

On macOS or Linux, if you have [Homebrew](https://brew.sh):

```bash
brew install kyleseneker/tap/goedit
```

`brew upgrade goedit` updates it.

## Download

Each [release](https://github.com/kyleseneker/goedit/releases/latest) has a file for every system. On macOS or Linux, this
downloads the latest one and puts it where your shell can find it:

```bash
curl -fL https://github.com/kyleseneker/goedit/releases/latest/download/goedit_darwin_arm64.tar.gz | tar -xz goedit
sudo mkdir -p /usr/local/bin
sudo mv goedit /usr/local/bin/
```

On Windows, run this in PowerShell. It puts goedit in a folder that's in your `PATH` already:

```powershell
curl.exe -fLO https://github.com/kyleseneker/goedit/releases/latest/download/goedit_windows_amd64.zip
Expand-Archive -Force goedit_windows_amd64.zip goedit
mv -Force goedit\goedit.exe $env:LOCALAPPDATA\Microsoft\WindowsApps
```

Swap the file's name for the one that fits:

| System | File |
|--------|------|
| macOS, Apple silicon | `goedit_darwin_arm64.tar.gz` |
| macOS, Intel | `goedit_darwin_amd64.tar.gz` |
| Linux | `goedit_linux_amd64.tar.gz` or `goedit_linux_arm64.tar.gz` |
| FreeBSD | `goedit_freebsd_amd64.tar.gz` or `goedit_freebsd_arm64.tar.gz` |
| Windows | `goedit_windows_amd64.zip` or `goedit_windows_arm64.zip` |

`amd64` is for Intel and AMD processors. macOS has to be version 13 or later. `checksums.txt` has the SHA-256 of each file.

To update, run the same commands again.

The macOS files aren't signed with an Apple developer certificate, so macOS may refuse to run one you downloaded in a
browser. `xattr -d com.apple.quarantine goedit` allows it. Downloading with `curl` avoids this.

## With Go

You need [Go](https://go.dev/dl/) 1.21 or later, which downloads the newer one that goedit is built with if it has to:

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

These pages describe the newest commit. It has something that v0.6.2 doesn't:

- Language servers that run a project's code wait until you [allow the project](code.md#allowing-a-project). v0.6.2 starts
  them right away.

To get it now, install `@main` or build from source.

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
| macOS, Linux, Windows | Tested in CI, which also installs and tries each release, on Intel or AMD and on ARM |
| FreeBSD | Built in CI, but the tests don't run there |

On Windows, `Ctrl-Z` doesn't suspend goedit.

## Clipboard Tools

On macOS and Windows, the system clipboard just works. On Linux and FreeBSD, goedit reaches it through one of these
command-line tools:

| Session | Tool |
|---------|------|
| Wayland | `wl-copy` and `wl-paste`, from wl-clipboard |
| X11 | `xclip` or `xsel` |

Without one, everything else still works, and using the clipboard says `No clipboard available`. If the
[`clipboard`](configuration.md#settings) setting is on, it says so once, and what you copy stays in goedit.

Pasting can need the program that you copied in. If that hangs, goedit gives up after five seconds, and says so.

## Next Steps

Edit a first file in the [Tutorial](tutorial.md), or see [Differences from Vim](vim-differences.md) if you know the
keys already.
