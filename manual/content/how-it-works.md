---
title: How It Works
description: How diffm parses code into syntax trees, matches moved blocks, and aligns lines.
---

# How It Works

Standard diff tools compare files line by line. That's fast, but it has no idea what your code means. Move a function or rename a variable, and a line diff just sees deleted lines in one spot and added lines in another.

`diffm` works on syntax trees instead. Here's what happens when you diff two files.

## 1. Pre-flight checks and fallback

Before parsing anything, `diffm` checks whether AST diffing makes sense for the pair:

- **Binary files** and files with **merge conflict markers** fall back to line diffing.
- **Unsupported or mismatched languages** (like comparing a `.go` file to a `.txt` file) fall back to line diffing.
- **Size limits**: files over **1 MB** or **10,000 lines** fall back to line diffing by default so large generated files don't stall your terminal.

If a file has more syntax errors than the configured parse-error limit, `diffm` also falls back to line diffing rather than guessing on a broken tree.

## 2. Parsing and locking untouched code

For supported languages, `diffm` parses both files concurrently with Tree-sitter. Each syntax tree gets hashed bottom-up so identical subtrees share the same hash. Comments aren't mixed into the AST as child nodes; they're attached as trivia to their surrounding statements so comment edits don't break structural matches.

At the same time, `diffm` runs a fast line diff to find untouched regions. Lines that didn't change (and sit in the same surrounding context) are locked together first. That keeps unchanged code from accidentally matching somewhere else and narrows the search down to what actually changed.

## 3. Structural matching

Next, `diffm` pairs up the remaining nodes in two main passes:

- **Top-down matching** looks for identical subtrees by hash, starting from the largest structures (functions, structs, blocks) down to smaller expressions. If the same small snippet appears in multiple places, `diffm` breaks ties using its parent context and where it sits in the declaration.
- **Bottom-up matching** pairs containers whose inner statements mostly match, even if their signatures or headers changed. For small, edited subtrees, it runs a tree edit distance pass (Zhang-Shasha) to pair up changed children, followed by recovery passes for sibling statements and keywords.

## 4. Edit script and move filtering

From those node pairs, `diffm` builds an edit script of four operations: **Insert**, **Delete**, **Update**, and **Move**.

Raw tree matching can sometimes be too eager, for example matching a stray `return` or a single punctuation token across two unrelated functions as a "move." So `diffm` runs a post-processing pass to clean that up:

- **Structural move scoring**: Every move is scored based on its size, height, line count, and role (declarations and blocks carry more weight than bare tokens). Cross-scope moves between different functions have a much higher bar than local reorderings. Weak or coincidental matches get demoted to a normal delete and insert.
- **Stationary unwrapping**: If an expression stayed in place while a wrapper around it changed, `diffm` drops the fake move on the inner expression.
- **Collapsing and grouping**: Heavily rewritten containers collapse into a clean delete + insert instead of noisy micro-edits. Surviving moves that travel together in the same order are grouped so they share a color.

## 5. Line alignment

Finally, `diffm` pairs up left and right lines for display using four priority tiers:

1. **Hard anchors**: Unchanged lines, matched comments, and untouched statements.
2. **Stationary statements**: Statements that stayed in place even though their contents changed.
3. **In-place moves**: Minor local shifts that line up cleanly.
4. **Gotoh dynamic programming**: Fills the remaining gaps between anchors by matching similar lines, or stacks deletions above insertions when a gap has no matches at all.

In line-diff fallback mode, tiers 2 and 3 are skipped and alignment relies solely on text similarity.
