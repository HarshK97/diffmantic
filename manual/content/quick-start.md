---
title: Quick Start
description: Run your first structural diff on files, directories, and Git repositories.
---

# Quick Start

`diffm` parses source files into Abstract Syntax Trees (ASTs) using [Tree-sitter](https://tree-sitter.github.io/). Instead of showing a moved function as a full delete and re-add, it tracks structural movement separately from in-place edits.

If you haven't installed `diffm` yet, start with [Installation](installation.html).

## Your first diff

Compare two files:

```diffm lang=go cmd="diffm before.go after.go"
package mathutil

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func sum(nums []int) int {
	total := 0
	for _, n := range nums {
		total += n
	}
	return total
}
===
package mathutil

func sum(values []int) int {
	total := 0
	for _, n := range values {
		total += n
	}
	return total
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
```

In the output above, `diffm` separates movement from edits using color:

- **Cyan**: moved code (`sum` moved from line 13 to line 3, with `→ L3` and `↳ L13` badges).
- **Yellow**: in-place updates (`nums` was renamed to `values` inside the moved function).
- **Green / Red**: added and deleted code.
- **Magenta**: a second move color used when nearby or swapped blocks move independently.
- **Red / Green line numbers**: a line with no counterpart at that spot on the other side gets a **red** number in the old file (removed from there) or a **green** number in the new file (added there). That's why `sum` has red line numbers `13–19` on the left and green `3–9` on the right, while aligned lines stay gray.

In multi-file and Git diffs, the `[+N -N ~N]` banner at the top of each file counts added, removed, and updated lines (see [File banner](output-formats.html#file-banner)).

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

Run `diffm` inside any Git repository with no arguments to inspect unstaged changes, or pass `--cached` and Git revisions:

```shell
# Unstaged changes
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
