# Security

## Reporting a Problem

Please [report it privately on GitHub](https://github.com/kyleseneker/goedit/security/advisories/new) rather than in an
issue, so that it can be fixed before everyone knows about it. Say which version you have (`goedit --version`), which
system, and what someone could do with it.

Fixes go into the next release. Older ones don't get any, so please try the
[latest release](https://github.com/kyleseneker/goedit/releases/latest) first.

## What Counts

You should be able to open any file or project without it doing anything to you. These would be problems, for example:

- Opening, searching, or saving a file runs something from its project, before you've
  [allowed that](docs/code.md#allowing-a-project).
- A file, its name, or what a language server says makes goedit change files you didn't ask it to, or sends commands to
  your terminal.
- Another user of the same computer can read what goedit keeps for you, or have it write where only you can.

What you ask for is up to you: `:!`, `:make`, and `:test` run commands, and a language server that you've allowed does
what it likes.
