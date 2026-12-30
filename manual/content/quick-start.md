---
title: Quick Start
description: Run your first structural diff on files, directories, and Git repositories.
---

# Quick Start

`diffm` parses source files into Abstract Syntax Trees (ASTs) using [Tree-sitter](https://tree-sitter.github.io/). Instead of showing a moved block as a full delete and re-add, it tracks structural movement separately from in-place edits.

If you haven't installed `diffm` yet, start with [Installation](installation.html).

## Your first diff

Compare two files:

```diffm lang=go cmd="diffm before.go after.go"
package billing

func calcTotal(acct Account, items []Item) int {
	total := 0
	for _, item := range items {
		total += item.Price
	}
	sub := applyCoupon(acct, total)
	tax := calcTax(sub)
	shipping := calcShipping(acct, sub)
	if acct.Frozen {
		logSkip(acct.ID)
		return 0
	}
	return sub + tax + shipping
}
===
package billing

func calcTotal(acct Account, items []Item) int {
	if acct.IsLocked {
		logSkip(acct.ID)
		return 0
	}
	total := 0
	for _, item := range items {
		total += item.Price
	}
	sub := applyCoupon(acct, total)
	tax := calcTax(sub)
	shipping := calcShipping(acct, sub)
	return sub + tax + shipping
}
```

In the output above, `diffm` separates movement from edits using color:

- **Cyan**: moved code (`if acct.Frozen` moved from line 11 to line 4, with `→ L4` and `↳ L11` badges).
- **Yellow**: in-place updates (`Frozen` was renamed to `IsLocked` inside the moved `if` block).
- **Red / Green line numbers**: a line with no counterpart at that spot on the other side gets a **red** number in the old file (removed from there) or a **green** number in the new file (added there). That's why the moved `if` block has red line numbers `11–14` on the left and green `4–7` on the right, while aligned lines stay gray.

For added/deleted code (**green** / **red**), the 2-color move system (**magenta**), and move badges in detail, see [Colors & Moves](colors-and-moves.html). If a bigger diff looks busy with mixed colors on the same line, jump to [Reading a real refactor](colors-and-moves.html#reading-a-real-refactor). In multi-file and Git diffs, the `[+N -N ~N]` banner at the top of each file counts added, removed, and updated lines (see [File banner](output-formats.html#file-banner)).

## Diffing files

By default, `diffm` uses the `auto` format and streams through your terminal pager. On terminals 120 columns or wider it renders side-by-side; on narrower terminals it switches to unified:

```shell
diffm before.go after.go
```

You can also force a layout explicitly with `-u` (`-f unified`) or `-f side-by-side` (`-f sbs`):

```shell
diffm before.go after.go -u
diffm before.go after.go -f side-by-side
```

For unsupported extensions or plain-text files, `diffm` automatically falls back to line-based diffing.

## Diffing directories

Pass two directory paths to diff their trees recursively in a single pager session:

```shell
diffm dir-a/ dir-b/
```

## Diffing in a Git repository

Run `diffm` inside any Git repository with no arguments to inspect working tree changes (both staged and unstaged), or pass `--cached` and Git revisions:

```shell
# All working tree changes (staged and unstaged)
diffm

# Staged changes
diffm --cached

# Compare revisions or branches
diffm HEAD~1 HEAD
diffm main feature-branch
```

## Built-in help

`diffm` includes its own CLI summary and full reference manual:

```shell
# Short usage summary and flags
diffm -h

# Complete reference manual and Git integration guide
diffm --help
```
