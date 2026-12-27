---
title: JSON Schema
description: Schema v1 specification for diffm -f json, --ui, and --full output.
---

# JSON Schema

`diffm` outputs structured JSON (schema `"v1"`) for editor plugins, review tools, and custom frontends.

For editor and UI plugins, use `diffm -f json --ui`. It gives you pre-resolved line alignment and highlight spans without the extra payload of raw AST `actions`. Use `--full` only when you also need the AST edit script.

## Output modes

| Command | Included fields |
| :--- | :--- |
| `diffm -f json old.go new.go` | `version`, `actions` |
| `diffm -f json --ui old.go new.go` | `version`, `line_alignment`, `left_highlights`, `right_highlights` |
| `diffm -f json --full old.go new.go` | `version`, `actions`, `line_alignment`, `left_highlights`, `right_highlights` |

## Envelope

| Field | Type | Description |
| :--- | :--- | :--- |
| `version` | `string` | Schema version (`"v1"`) |
| `is_binary` | `bool` | `true` when binary content is detected (omitted if `false`) |
| `fallback_reason` | `string` | Set when AST diffing fell back to line diffing |
| `actions` | `Action[]` | AST edit script operations |
| `line_alignment` | `[int, int][]` | 0-indexed `[left_line, right_line]` pairs (`-1` for filler rows) |
| `left_highlights` | `HighlightSpan[]` | Pre-resolved highlight spans for the left file |
| `right_highlights` | `HighlightSpan[]` | Pre-resolved highlight spans for the right file |

## Action and NodeRef

Each entry in `actions` represents an AST edit operation:

| Field | Type | Description |
| :--- | :--- | :--- |
| `action` | `string` | `"insert"`, `"delete"`, `"update"`, or `"move"` |
| `node` | `NodeRef` | Target node (`tree`: `"before"` or `"after"`, `type`, `label`, `start_byte`, `end_byte`) |
| `parent` | `NodeRef` | Parent node (source parent for `delete`, destination parent for `insert`/`move`) |
| `position` | `int` | 0-indexed child position in `parent` |
| `old_parent` | `NodeRef` | Source parent node (moves) |
| `old_position` | `int` | Source child position (moves) |
| `old_value` / `new_value` | `string` | Previous and updated values (updates) |
| `subtree` | `bool` | `true` when the operation applies to the entire subtree |
| `dest_node` | `NodeRef` | Matched destination node (when present) |
| `dest_start_byte` / `dest_end_byte` | `uint32` | Destination byte range (moves) |
| `group_id` | `string` | Shared ID for co-moving sibling groups |

## HighlightSpan tuples

Each entry in `left_highlights` and `right_highlights` is serialized as a 4-element tuple:

```text
[line, start_col, end_col, action]
```

- `line`: 0-indexed line number
- `start_col` / `end_col`: 0-indexed column offsets on that line
- `action`: `"insert"`, `"delete"`, `"update"`, `"move"`, or `"move_update"`

## fallback_reason values

| Value | Cause |
| :--- | :--- |
| `"parse_error"` | Non-opaque Tree-sitter parse errors exceeded `--parse-error-limit` ([details](faq.html#what-about-parse-errors)) |
| `"file_size_limit"` | File exceeded `--size-limit` |
| `"node_limit"` | File exceeded `--node-limit` |
| `"merge_conflict"` | Unresolved Git merge conflict markers detected |
| `"unsupported_language"` | File extension has no Tree-sitter grammar |
| `"mismatched_languages"` | Left and right files have different languages |

## Example (`--ui`)

Given `before.go` and `after.go` where `sub` moves above `add` and renames parameter `a` to `x`:

`before.go`:

```go
package calc

func add(a, b int) int {
	return a + b
}

func sub(a, b int) int {
	return a - b
}
```

`after.go`:

```go
package calc

func sub(x, b int) int {
	return x - b
}

func add(a, b int) int {
	return a + b
}
```

Running `diffm -f json --ui before.go after.go` produces:

```json
{
  "version": "v1",
  "line_alignment": [
    [0, 0],
    [1, 1],
    [-1, 2],
    [-1, 3],
    [-1, 4],
    [-1, 5],
    [2, 6],
    [3, 7],
    [4, 8],
    [5, 9],
    [6, -1],
    [7, -1],
    [8, -1],
    [9, -1]
  ],
  "left_highlights": [
    [6, 0, 9, "move"],
    [6, 9, 10, "move_update"],
    [6, 10, 24, "move"],
    [7, 0, 8, "move"],
    [7, 8, 9, "move_update"],
    [7, 9, 13, "move"],
    [8, 0, 1, "move"]
  ],
  "right_highlights": [
    [2, 0, 9, "move"],
    [2, 9, 10, "move_update"],
    [2, 10, 24, "move"],
    [3, 0, 8, "move"],
    [3, 8, 9, "move_update"],
    [3, 9, 13, "move"],
    [4, 0, 1, "move"]
  ]
}
```
