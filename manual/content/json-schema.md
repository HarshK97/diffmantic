---
title: JSON Schema
description: Schema v1 specification for diffm -f json, --ui, and --full output.
---

# JSON Schema

`diffm` outputs structured JSON (schema `"v1"`) for editor plugins, review tools, and custom frontends.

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
| `fallback_annotation` | `string` | Human-readable fallback notice |
| `actions` | `Action[]` | AST edit script operations |
| `line_alignment` | `[int, int][]` | 0-indexed `[left_line, right_line]` pairs (`-1` for filler rows) |
| `left_highlights` | `HighlightSpan[]` | Pre-resolved highlight spans for the left file |
| `right_highlights` | `HighlightSpan[]` | Pre-resolved highlight spans for the right file |

## `Action` and `NodeRef`

Each entry in `actions` represents an AST edit operation:

| Field | Type | Description |
| :--- | :--- | :--- |
| `action` | `string` | `"insert"`, `"delete"`, `"update"`, or `"move"` |
| `node` | `NodeRef` | Target node (`tree`: `"before"` or `"after"`, `type`, `label`, `start_byte`, `end_byte`) |
| `parent` | `NodeRef` | Destination parent node |
| `position` | `int` | 0-indexed child position in `parent` |
| `old_parent` | `NodeRef` | Source parent node (moves) |
| `old_position` | `int` | Source child position (moves) |
| `old_value` / `new_value` | `string` | Previous and updated values (updates) |
| `subtree` | `bool` | `true` when the operation applies to the entire subtree |
| `dest_node` | `NodeRef` | Matched destination node (when present) |
| `dest_start_byte` / `dest_end_byte` | `uint32` | Destination byte range (moves) |
| `group_id` | `string` | Shared ID for co-moving sibling groups |

## `HighlightSpan` tuples

Each entry in `left_highlights` and `right_highlights` is serialized as a 4-element tuple:

```text
[line, start_col, end_col, action]
```

- `line`: 0-indexed line number
- `start_col` / `end_col`: 0-indexed column offsets on that line
- `action`: `"insert"`, `"delete"`, `"update"`, `"move"`, or `"move_update"`

## `fallback_reason` values

| Value | Cause |
| :--- | :--- |
| `"parse_error"` | Tree-sitter parse errors exceeded `--parse-error-limit` |
| `"file_size_limit"` | File exceeded `--size-limit` |
| `"line_limit"` | File exceeded `--line-limit` |
| `"merge_conflict"` | Unresolved Git merge conflict markers detected |
| `"unsupported_language"` | File extension has no Tree-sitter grammar |
| `"mismatched_languages"` | Left and right files have different languages |

## Example (`--ui`)

```json
{
  "version": "v1",
  "line_alignment": [
    [0, 0],
    [1, 1],
    [2, -1],
    [-1, 2]
  ],
  "left_highlights": [
    [2, 1, 11, "move"]
  ],
  "right_highlights": [
    [2, 1, 7, "move"]
  ]
}
```
