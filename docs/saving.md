# How Saving Works

goedit tries hard not to lose or alter anything you didn't mean to change.

## What Stays the Same

Saving a file you haven't edited leaves it byte for byte the same. When you have edited it, goedit keeps:

- Windows line endings, if every line has them. If only some do, the stray carriage returns are left where they are.
- A missing line break at the end of the file.
- A byte order mark at the start.
- Bytes that aren't valid text.

`Ctrl-G` shows any of the first three that apply, as `[crlf]`, `[noeol]`, and `[bom]`.

## How a File Is Written

```mermaid
flowchart TD
    Save[":w"] --> Changed{"Changed on disk?"}
    Changed -->|Yes| Refuse["Refuse, unless !"]
    Changed -->|No| Swap{"Safe to swap<br>the file?"}
    Swap -->|Yes| Temp["Write a new file beside it"] --> Rename["Rename it into place"]
    Swap -->|No| Direct["Write to the file itself"]
```

Most saves write a new file and swap it into place, so a crash or a full disk can't leave you with half a file. The new
file gets the old one's permissions and owner. On macOS and Linux it gets the extended attributes too, such as Finder
tags.

goedit writes to the file itself when swapping would change more than its contents:

- It has several hard links, which a swap would separate.
- It belongs to a user or group goedit can't give the new file.
- goedit can't create files in that folder.

With [`formatonsave`](configuration.md#settings), the language server gets up to three seconds to format the file first.
If you change, close, or reread the file before it answers, goedit saves what was there when you typed `:w`, without
formatting it.

If the path is a symlink, goedit saves to the file it points to and leaves the link alone.

## When It Refuses

| Reason | What It Says |
|--------|--------------|
| Another program changed the file since you opened it | `file has changed on disk since it was opened` |
| `:w name`, and that file exists | `file already exists` |
| A new file, and something else has created it since | `file already exists` |
| The file is read-only | `permission denied` |

Adding `!` goes ahead anyway. For a read-only file, that works if the file is yours and you can write to its folder.

goedit won't open or save over a folder, a pipe, or a device, with or without `!`.

## After a Crash

If goedit crashes, its terminal closes, or it's told to stop, it writes unsaved changes to `name.goedit-save` beside the
original. It never replaces an earlier one, so there may also be a `name.goedit-save.1`. If it can't write there, it uses
the system's temporary folder. A file with no name becomes `untitled.goedit-save`.

The next time you open the file, goedit tells you that `name.goedit-save` is there. To recover from it:

1. Compare the two with `diff name name.goedit-save`.
2. If you want the rescued version, move it over the original.
3. Otherwise delete it. goedit doesn't remove it for you.

There's no swap file, so a power cut or `kill -9` loses whatever you hadn't saved.
