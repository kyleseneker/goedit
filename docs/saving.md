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
    Save[":w"] --> Swap{"Safe to swap<br>the file?"}
    Swap -->|Yes| Temp["Write a new file beside it"] --> Changed1{"Changed on disk?"}
    Swap -->|No| Changed2{"Changed on disk?"}
    Changed1 -->|No| Rename["Rename it into place"]
    Changed2 -->|No| Direct["Write to the file itself"]
    Changed1 -->|Yes| Refuse["Refuse, unless !"]
    Changed2 -->|Yes| Refuse
```

Most saves write a new file and swap it into place, so a crash or a full disk can't leave you with half a file. The new
file gets the old one's permissions, access list, and owner. On macOS and Linux it gets the extended attributes too, such
as Finder tags, and on macOS and Windows the date the old one was created.

goedit writes to the file itself when swapping would change more than its contents:

- It has several hard links, which a swap would separate.
- It belongs to a user or group goedit can't give the new file.
- goedit can't create files in that folder.
- The system doesn't let another file take its place, as with one on macOS that mustn't be deleted.

Those saves aren't as safe: a crash or a full disk partway through can cut the file short.

With [`formatonsave`](configuration.md#settings), the language server gets up to three seconds to format the file first.
If you change, close, or reread the file before it answers, goedit saves what was there when you typed `:w`, without
formatting it.

If the path is a symlink, goedit saves to the file it points to and leaves the link alone. If the path leads to another
file than when you opened it, `:w` stops and tells you where it leads now. Someone who can write to that folder may have
put a link there to make you change a file that only you can write to.

## When It Refuses

| Reason | What It Says |
|--------|--------------|
| Another program changed the file since you opened it | `it has changed on disk` |
| The path has become a symlink, or leads to another file | `it leads somewhere else now`, and where |
| `:w name`, and that file exists | `file already exists` |
| A new file, and something else has created it since | `file already exists` |
| The file is read-only | `permission denied` |
| `:w` with a <code>&#124;</code> in the name, as in <code>:w&#124;q</code> | <code>&#124; doesn't join commands here</code> |

To tell whether a file changed, goedit reads it again and compares its contents with what it last read or wrote. That
catches a change that leaves the size and time alone, and ignores a new time with the same contents. It checks just
before writing, but can't lock the file, so a program that writes to it in that same instant can still lose its change.

It also looks when you come back to goedit, so you
[usually know before you save](files-and-windows.md#when-another-program-changes-a-file).

Adding `!` goes ahead anyway. For a read-only file, that works if the file is yours and you can write to its folder.

goedit won't open or save over a folder, a pipe, or a device, with or without `!`.

## After a Crash

If goedit crashes, its terminal closes, or it's told to stop, it writes unsaved changes to `name.goedit-save` beside the
original. It never replaces an earlier one, so there may also be a `name.goedit-save.1`. If it can't write there, it uses
the system's temporary folder. A file with no name becomes `untitled.goedit-save`.

The next time you open the file, goedit tells you that there are unsaved changes. To recover them:

1. Type `:recover`. The text from the crash takes the place of what you see, but nothing is saved yet. If there are
   several copies, you get a list, with the latest first.
2. Look at what it changes. The margin marks how it [differs from the file on disk](files-and-windows.md#comparing): `]c`
   goes to the next difference, and `Space` `z` puts back what the file has there. `u` drops the rescued text again.
3. Save with `:w`. goedit then asks whether to delete the copy.

If the copy has nothing that the file doesn't, `:recover` says so and offers to delete it. For a file with no name, type
`:recover` in the folder you started goedit in, before opening anything. `:recover name` takes the text from any other
file, such as one in the temporary folder.

## After a Power Cut

A power cut or `kill -9` gives goedit no time to write anything. So it also keeps a copy of any text you haven't saved,
usually only a few seconds old. `:recover` finds it like one from a crash, and calls it "goedit's copy".

These copies are in `~/.local/state/goedit/recovery`, or in `$XDG_STATE_HOME/goedit/recovery` if that's set. Only you can
read them. goedit deletes a copy when you save the file, undo your changes, or close it. Copies left by a power cut stay
for 90 days.

Some files aren't copied:

- Files in the system's temporary folders. Password managers and tools such as `kubectl edit` put secrets there for you to
  edit.
- Anything you edit with `sudo` if that keeps your own home folder. The copies would belong to root.

`:set norecovery` keeps no copies at all. If you edit secrets elsewhere, put `norecovery` in your
[config file](configuration.md#config-file).
