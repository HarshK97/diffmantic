---
title: Git
description: Use diffm as your Git pager, pipe git diff/log streams, or configure per-extension drivers.
---

# Git

`diffm` can act as your default Git pager so `git diff`, `git show`, and `git log -p` all get structural AST diffs automatically. If you prefer not to change your Git config, use [Standalone Git Mode](git-mode.html) instead.

## Git pager (recommended)

Add `diffm` to `~/.gitconfig`:

```ini
[pager]
    diff = diffm
    show = diffm
    log  = diffm
```

Or configure it with `git config`:

```shell
git config --global pager.diff diffm
git config --global pager.show diffm
git config --global pager.log  diffm
```

If you prefer unified diffs by default, pass `-u` (for example `pager.diff = diffm -u`). Non-interactive environments (scripts, pipes, CI) bypass the pager and get standard Git output.

`diffm` resolves your underlying terminal pager in order: `$DIFFM_PAGER`, `$GIT_PAGER`, `core.pager`, `$PAGER`, then `less -RFX`.

## Piped Git streams

You can pipe any Git patch or commit log directly into `diffm`:

```shell
git diff | diffm
git log -p -n 5 | diffm
git show HEAD | diffm
```

`diffm` intercepts `diff --git` hunks, fetches the underlying blobs via Git, and passes commit headers and log metadata through as-is. Pass `--pager` to force stream mode explicitly when reading from stdin.

## External diff driver (legacy)

`diffm` also supports Git's 7-argument `diff.external` protocol:

```shell
git config --global diff.external diffm
```

Pager integration is strongly preferred over `diff.external`: `diff.external` spawns a new `diffm` process per file and doesn't format `git log -p`.

## Reverting Git integration

To restore Git's default pager or diff driver:

```shell
git config --global --unset pager.diff
git config --global --unset pager.show
git config --global --unset pager.log
```
