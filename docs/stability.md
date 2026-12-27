# What Stays the Same

From version 1.0 on, you can count on what's below until there's a 2.0. Updating to a newer 1.x shouldn't break your
habits, your config file, or your scripts.

## What You Can Count On

- **Keys and commands keep doing what they do.** That goes for everything in [Keys](keys.md) and
  [Commands](commands.md). New ones may come, but keys that you've [mapped](configuration.md#key-mappings) stay yours.
- **Your config file keeps working.** [Settings](configuration.md#settings) keep their names and what they mean. If one
  gets another default, the release notes say so at the top.
- **You can go back to an older 1.x.** It keeps what a newer one remembers about your files, and finds the
  [copies of unsaved text](saving.md#after-a-power-cut) that it left. It may not know a newer setting in your config
  file. It says so then, and uses the rest.
- **macOS, Linux, and Windows stay supported,** on Intel, AMD, and ARM processors. [Platforms](install.md#platforms) says
  how each is tested. Needing a newer version of one of them can come with any release, and the release notes say so.

## What May Change

- How the screen looks, and how messages are worded.
- Which suggestions and search results come first.
- What a [language server](code.md) does, as that's a program of its own.
- The Go packages in the source code. They're only there for goedit itself.

Mistakes get fixed, even if you've gotten used to one. If something has to change to keep you safe, it does, and the
release notes say so.
