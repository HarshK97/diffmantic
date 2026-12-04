---
title: Files & Directories
description: Diff files and directory trees, switch output formats, and customize layout options.
---

# Files & Directories

## Comparing two files

Pass two file paths to `diffm`:

```shell
diffm old.go new.go
```

`diffm` streams the output through your terminal pager when stdout is a TTY. To print directly to stdout without a pager, pass `--no-pager`:

```shell
diffm --no-pager old.go new.go
```

## Comparing directories

Pass two directories to diff their trees recursively in a single pager session:

```shell
diffm dir_a/ dir_b/
```

Only changed, added, or deleted files are shown. Unsupported extensions and binary files automatically fall back to line diffing.

Directory mode skips `.git` subdirectories. For Git-tracked diffs, use [Standalone Git Mode](git-mode.html) or [Git integration](git-integration.html).

## Output formats

By default, `diffm` uses `-f auto`: it picks `side-by-side` when your terminal is at least 120 columns wide, and `unified` on narrower terminals.

| Flag | Format | Notes |
| :--- | :--- | :--- |
| `-f auto` | Auto (default) | Side-by-side at `>= 120` cols, unified below `120` |
| `-f side-by-side` / `-f sbs` | Side-by-side | Uses full-width hybrid hunks for pure add/delete blocks |
| `--force-sbs` | Strict 50/50 | Disables hybrid single-column hunks in side-by-side |
| `-u` / `-f unified` | Unified | AST-aware unified view with move highlights and badges |
| `-f json` | JSON | AST edit actions (`--ui` adds alignment & spans; `--full` includes everything) |
| `-f actions` | Actions | Human-readable list of raw AST edit actions |

### Wrapping long lines

In unified mode, pass `--wrap` to wrap long lines to your terminal width, or set a column limit with `--wrap-width`:

```shell
diffm -u --wrap old.go new.go
diffm -u --wrap --wrap-width 100 old.go new.go
```

### JSON output for tools and editors

`-f json` outputs raw AST actions by default. Add `--ui` for line alignment and character highlight spans, or `--full` for both:

```shell
diffm -f json --ui old.go new.go
diffm -f json --full old.go new.go
```

## Display and filtering options

- **Ignore comments**: Pass `-C` / `--ignore-comments` to skip comment diffs completely.
- **Show formatting changes**: `diffm` hides whitespace-only shifts by default; pass `--show-style-changes` to surface them.
- **Context lines**: Adjust surrounding context with `-U <lines>` (default `3`).
- **Hide move badges**: Pass `--annotations=false` to hide `→ L...` / `↳ L...` badges.
- **Line numbers & tabs**: Toggle line numbers with `-n` (`--line-numbers=false` to hide) and set tab stops with `--tab-width <n>` (default `4`).
