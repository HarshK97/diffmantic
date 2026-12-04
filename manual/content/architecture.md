---
title: Architecture
description: Where things live in the diffm codebase and how to debug and test changes.
---

# Architecture

Here is where everything lives in the codebase and how to debug or test changes.

## Where the code lives

The pipeline is split across packages under `internal/`:

| Stage | Package | What it does |
| :--- | :--- | :--- |
| **CLI & Git** | `cmd/diffm/`, `internal/git/` | Entry point, flags, and batch Git object reads |
| **Pipeline** | `internal/pipeline/` | Orchestrates parsing, matching, post-processing, and fallback |
| **Stream pager** | `internal/streamdiff/`, `internal/pager/` | Hijacks `git diff` / `git log -p` streams and drives the terminal pager |
| **Parsing & rules** | `internal/treesitter/`, `internal/treesitter/rules/`, `native/bridge/` | C99 Tree-sitter bridge, trivia attachment, declarative language rules |
| **Comments** | `internal/comments/` | Statement-anchored comment extraction and word-level comment diffing |
| **Tree matching** | `internal/engine/` | Line partition, top-down hash match, bottom-up & recovery |
| **Edit script** | `internal/actions/` | Turns node mappings into Insert, Delete, Move, Update |
| **Post-processing** | `internal/postprocess/` | Move scoring, stationary unwrapping, collapsing, grouping |
| **Alignment & spans** | `internal/serialize/` | 4-tier line alignment, highlight spans, JSON schema |
| **Rendering & color** | `internal/sidebyside/`, `internal/unified/`, `internal/renderutil/`, `internal/color/` | Terminal side-by-side, unified view, move badges, ANSI palette |
| **Test helpers** | `internal/testutil/` | Content-anchored AST assertions and alignment grid helpers |

## Debugging syntax trees

When a diff looks off, always inspect the actual syntax tree before guessing:

```bash
# See the simplified Diffmantic AST (node IDs, types, byte spans, trivia)
./diffm --parse-tree path/to/file.go

# See the raw Tree-sitter CST (all punctuation, field names, ERROR/MISSING nodes)
./diffm --cst path/to/file.go
```

For example, given `sample.go`:

```go
package app

func add(a, b int) int {
	return a + b
}
```

`--parse-tree` strips delimiters like `(`, `,`, `)`, `{`, `}` into trivia and aliases `+` to `arithmetic_operator_literal`:

```text
source_file [1:1 - 6:1] (bytes 0-54)
├── package_clause [1:1 - 1:12] (bytes 0-11)
│   ├── package: "package" [kw] [1:1 - 1:8] (bytes 0-7)
│   └── package_identifier: "app" [1:9 - 1:12] (bytes 8-11)
└── function_declaration [3:1 - 5:2] (bytes 13-53)
    ├── func: "func" [kw] [3:1 - 3:5] (bytes 13-17)
    ├── identifier: "add" [3:6 - 3:9] (bytes 18-21)
    ├── parameter_list [3:9 - 3:19] (bytes 21-31)
    │   └── parameter_declaration [3:10 - 3:18] (bytes 22-30)
    │       ├── identifier: "a" [3:10 - 3:11] (bytes 22-23)
    │       ├── identifier: "b" [3:13 - 3:14] (bytes 25-26)
    │       └── type_identifier: "int" [3:15 - 3:18] (bytes 27-30)
    ├── type_identifier: "int" [3:20 - 3:23] (bytes 32-35)
    └── block [3:24 - 5:2] (bytes 36-53)
        └── return_statement [4:2 - 4:14] (bytes 39-51)
            ├── return: "return" [kw] [4:2 - 4:8] (bytes 39-45)
            └── expression_list [4:9 - 4:14] (bytes 46-51)
                └── binary_expression [4:9 - 4:14] (bytes 46-51)
                    ├── identifier: "a" [4:9 - 4:10] (bytes 46-47)
                    ├── arithmetic_operator_literal: "+" [4:11 - 4:12] (bytes 48-49)
                    └── identifier: "b" [4:13 - 4:14] (bytes 50-51)
```

`--cst` shows the raw Tree-sitter tree with every punctuation token intact:

```text
source_file [1:1 - 6:1] (bytes 0-54)
├── package_clause [1:1 - 1:12] (bytes 0-11)
│   ├── package [1:1 - 1:8] (bytes 0-7)
│   └── package_identifier: "app" [1:9 - 1:12] (bytes 8-11)
└── function_declaration [3:1 - 5:2] (bytes 13-53)
    ├── func [3:1 - 3:5] (bytes 13-17)
    ├── identifier: "add" [3:6 - 3:9] (bytes 18-21)
    ├── parameter_list [3:9 - 3:19] (bytes 21-31)
    │   ├── ( [3:9 - 3:10] (bytes 21-22)
    │   ├── parameter_declaration [3:10 - 3:18] (bytes 22-30)
    │   │   ├── identifier: "a" [3:10 - 3:11] (bytes 22-23)
    │   │   ├── , [3:11 - 3:12] (bytes 23-24)
    │   │   ├── identifier: "b" [3:13 - 3:14] (bytes 25-26)
    │   │   └── type_identifier: "int" [3:15 - 3:18] (bytes 27-30)
    │   └── ) [3:18 - 3:19] (bytes 30-31)
    ├── type_identifier: "int" [3:20 - 3:23] (bytes 32-35)
    └── block [3:24 - 5:2] (bytes 36-53)
        ├── { [3:24 - 3:25] (bytes 36-37)
        ├── return_statement [4:2 - 4:14] (bytes 39-51)
        │   ├── return [4:2 - 4:8] (bytes 39-45)
        │   └── expression_list [4:9 - 4:14] (bytes 46-51)
        │       └── binary_expression [4:9 - 4:14] (bytes 46-51)
        │           ├── identifier: "a" [4:9 - 4:10] (bytes 46-47)
        │           ├── + [4:11 - 4:12] (bytes 48-49)
        │           └── identifier: "b" [4:13 - 4:14] (bytes 50-51)
        └── } [5:1 - 5:2] (bytes 52-53)
```

## Building, linting, and testing

```bash
# Build the diffm binary
make build

# Run fast unit tests
make test-unit

# Run everything (lint, unit, e2e)
make test

# Format and lint manually
golangci-lint fmt ./...
golangci-lint run ./...
```
