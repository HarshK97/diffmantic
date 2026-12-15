---
title: Standalone Git Mode
description: Inspect unstaged changes, staged changes, commits, branches, and paths directly with diffm.
---

# Standalone Git Mode

You don't need to change your Git config to use `diffm` in a repository. Run `diffm` directly inside any Git repo and it reads from Git automatically.

## Unstaged and staged changes

```shell
# All working tree changes (both staged and unstaged)
diffm

# Staged changes only
diffm --cached
```

## Comparing commits and branches

Pass one revision to compare the working tree against it, or two revisions to compare them directly:

```shell
# Working tree vs HEAD~1
diffm HEAD~1

# Compare two commits
diffm HEAD~1 HEAD

# Compare two branches
diffm main feature-branch
```

## Scoping to a file or directory

Add a path after a revision to inspect a single file or subdirectory:

```shell
diffm HEAD~1 src/server.go
```

## Combining with format and filter flags

All format, layout, and filtering flags work in standalone Git mode too:

```shell
# Unified diff of staged changes
diffm --cached -u

# Ignore comments while reviewing a branch
diffm main feature-branch -C

# Run configured Git textconv filters on binary files
diffm --textconv
```

If you want `git diff`, `git show`, and `git log -p` to use `diffm` automatically without typing it each time, see [Git](git-integration.html) under **Integrations**.
