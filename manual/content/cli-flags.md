---
title: CLI Flags & Environment
description: Complete reference for diffm command-line flags, environment variables, and exit codes.
---

# CLI Flags & Environment

## Output and layout

| Flag | Default | Description |
| :--- | :--- | :--- |
| `-f`, `--format <format>` | `auto` | `auto`, `side-by-side` (`sbs`, `sidebyside`), `unified` (`uni`), or `json` |
| `-u`, `--unified` | `false` | Shorthand for `-f unified` |
| `--force-sbs` | `false` | Force strict 50/50 side-by-side without hybrid hunks |
| `--color <when>` | `auto` | Color output: `always`, `never`, or `auto` |
| `-U`, `--context <lines>` | `3` | Context lines around changes |
| `-n`, `--line-numbers` | `true` | Show line numbers |
| `--annotations` | `true` | Show directional move badges (`→ L...`, `↳ L...`) and fallback annotations (set `--annotations=false` to suppress both) |
| `--tab-width <n>` | `4` | Spaces per tab stop |
| `--wrap` | `false` | Wrap long lines in unified diff |
| `--wrap-width <cols>` | `0` | Explicit wrap width; implies `--wrap` when `> 0` (`0` auto-detects terminal width) |
| `--no-pager` | `false` | Print directly to stdout without a pager |

## Filtering and limits

| Flag | Default | Description |
| :--- | :--- | :--- |
| `-C`, `--ignore-comments` | `false` | Ignore all comments when diffing |
| `--show-style-changes` | `false` | Show whitespace-only or formatting shifts |
| `--size-limit <kb>` | `1024` | Max file size in KB before line-diff fallback (`0` disables) |
| `--node-limit <n>` | `100000` | Max CST node count before line-diff fallback (`0` disables) |
| `-e`, `--parse-error-limit <n>` | `0` | Max non-opaque Tree-sitter parse errors allowed before fallback |

## Git and JSON

| Flag | Default | Description |
| :--- | :--- | :--- |
| `--cached` | `false` | Show only staged changes in Git mode |
| `--textconv` | `false` | Run Git `textconv` filters when comparing binary files |
| `--ui` | `false` | Include line alignment and highlight spans in `-f json` |
| `--full` | `false` | Include actions, line alignment, and highlight spans in `-f json` |

## Debugging and info

| Flag | Description |
| :--- | :--- |
| `--parse-tree` | Dump the simplified Diffmantic AST with node positions and `[ERROR]` / `[OPAQUE]` markers |
| `--cst` | Dump the raw Tree-sitter concrete syntax tree |
| `-h`, `--help` | `-h` for short summary, `--help` for full reference manual |
| `-v`, `--version` | Print the `diffm` version |

Both debug flags take positional `<file>...` args.

## Environment variables

Command-line flags always override environment variables.

| Variable | Equivalent flag / behavior |
| :--- | :--- |
| `DIFFM_FORMAT` | Default `-f` / `--format` |
| `DIFFM_COLOR` | Default `--color` |
| `DIFFM_TAB_WIDTH` | Default `--tab-width` |
| `DIFFM_IGNORE_COMMENTS` | Boolean (`1`, `true`, `yes`, `t`, `y` / `0`, `false`, `no`, `f`, `n`) for `-C` |
| `DIFFM_SHOW_STYLE_CHANGES` | Boolean (`1`, `true`, `yes`, `t`, `y` / `0`, `false`, `no`, `f`, `n`) for `--show-style-changes` |
| `DIFFM_PARSE_ERROR_LIMIT` | Default `--parse-error-limit` |
| `DIFFM_SIZE_LIMIT` | Default `--size-limit` (KB) |
| `DIFFM_NODE_LIMIT` | Default `--node-limit` |
| `DIFFM_PAGER` | Pager command for `diffm` to use (checked before `$GIT_PAGER`, `core.pager`, and `$PAGER`; set to `cat`, `none`, or `never` to disable) |
| `NO_COLOR` | When non-empty, disables ANSI color output in `auto` color mode |
| `TERM` | When set to `dumb`, disables ANSI color output in `auto` mode and disables the interactive pager |
| `COLUMNS` | Fallback terminal width in columns when stdout width cannot be detected (affects `auto` format 120-col threshold and `--wrap`) |

## Shell completion

The install script and Homebrew set up shell completions automatically, but if you need to generate them manually:

```sh
diffm completion <bash|zsh|fish|powershell>
```

## Exit status

| Code | Meaning |
| :--- | :--- |
| `0` | Success (diff completed with or without changes, files are identical, or syntax trees dumped) |
| `1` | An error occurred (invalid args, unsupported format, unreadable file, invalid Git ref, or fatal stream error) |
