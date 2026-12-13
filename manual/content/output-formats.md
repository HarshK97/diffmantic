---
title: Output Formats
description: Side-by-side, hybrid, unified, actions, and JSON output formats in diffm.
---

# Output Formats

By default, `diffm` uses `-f auto` and picks a layout based on your terminal width:

- **120 columns or wider**: `side-by-side`
- **Under 120 columns**: `unified`

You can override this any time with `-f` (`--format`), `-u`, or `DIFFM_FORMAT`.

## File banner

Multi-file diffs (Git and directory modes) and streamed Git diffs in `side-by-side` and `unified` mode start each file with a banner showing the file path and line stats:

```text
pkg/auth/token.go  [+12 -4 ~3]
```

- **`+N`** (green): lines added in the new file.
- **`-N`** (red): lines removed from the old file.
- **`~N`** (yellow): lines present on both sides that changed in place. Whitespace and style-only edits don't count here unless you pass `--show-style-changes`. When `~N` is `0`, `diffm` drops it and just prints `[+N -N]`.

## Side-by-side and hybrid mode

Side-by-side (`-f side-by-side` or `-f sbs`) puts the old and new versions next to each other with aligned line numbers:

```diffm lang=go keep-sbs=true cmd="diffm -f sbs before.go after.go"
package cache

func getTTL(fast bool) int {
	if fast {
		return 30
	}
	return 300
}
===
package cache

func getTTL(mode string) int {
	if mode == "fast" {
		return 15
	}
	return 300
}
```

When a second pane would just be empty space (a new or deleted file, or a pure-addition/deletion hunk), `-f sbs` automatically switches that hunk to a single-column **hybrid** layout (and on terminals narrower than 80 columns, `-f sbs` falls back to unified mode unless `--force-sbs` is passed):

```diffm lang=go keep-sbs=true cmd="diffm -f sbs before.go after.go"
package cache

func defaultTTL() int {
	return 300
}
===
package cache

func defaultTTL() int {
	return 300
}

func maxTTL() int {
	return 3600
}
```

Pass `--force-sbs` if you always want a strict 50/50 split.

## Unified

Unified (`-u` or `-f unified`) stacks changes in a single column while keeping structural highlights and move colors (showing `-` and `+` markers when `--line-numbers=false` or color is off):

```diffm lang=go format=unified cmd="diffm -u before.go after.go"
package cache

func getTTL(fast bool) int {
	if fast {
		return 30
	}
	return 300
}
===
package cache

func getTTL(fast bool, maxTTL int) int {
	if fast {
		return 30
	}
	if maxTTL > 0 {
		return maxTTL
	}
	return 300
}
```

Unified mode works well in narrow editor splits or when skimming `git log -p`. Add `--wrap` (and optionally `--wrap-width <cols>`) to wrap long lines cleanly.

## Actions and JSON

For scripting or inspecting what the AST matcher did:

- **`-f actions`**: Prints the raw AST edit script (`Insert`, `Delete`, `Move`, `Update`).
- **`-f json`**: Outputs structured JSON (add `--ui` for line alignment and highlight spans, or `--full` for both). See [JSON Schema](json-schema.html) for the full format.
