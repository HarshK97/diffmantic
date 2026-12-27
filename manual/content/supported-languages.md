---
title: Supported Languages
description: Languages, Tree-sitter grammars, and file extensions supported by diffm.
---

# Supported Languages

`diffm` ships with native Tree-sitter grammars for **10 core programming languages** across **11 grammars** (the table has 11 rows because TypeScript and TSX use separate parsers).

| Language | Extensions |
| :--- | :--- |
| **Go** | `.go` |
| **Java** | `.java` |
| **JavaScript / JSX** | `.js`, `.jsx`, `.mjs`, `.cjs` |
| **TypeScript** | `.ts`, `.mts`, `.cts` |
| **TSX** | `.tsx` |
| **Python** | `.py`, `.pyi` |
| **Rust** | `.rs` |
| **Zig** | `.zig` |
| **C** | `.c`, `.h` (fallback) |
| **C++** | `.cpp`, `.cc`, `.cxx`, `.c++`, `.hpp`, `.hh`, `.hxx`, `.h++`, `.h` (default) |
| **Lua** | `.lua` |

Header files (`.h`) are parsed as C++ first and fall back to C only if C produces strictly fewer total `ERROR` and `MISSING` nodes (including opaque error leaves). In diff mode, this applies when both sides are `.h` (or one side is empty), not when diffing `.h` against `.c`. It also applies to `--parse-tree` and `--cst`.

## Compressed suffixes

If a filename ends with `.gz`, `.zst`, `.xz`, or `.bz2` (for example `main.go.zst` or `script.py.gz`), `diffm` inspects the inner extension to detect the language. This applies before the `.h` C++-first check as well (for example `.h.gz` or `.h.zst`). This exists for Git `--textconv` filters, where Git passes the decompressed source bytes while keeping the original compressed filename. `diffm` does not decompress binary archives itself.

## Line-diff fallback

Files with unsupported extensions, plain text files, or mismatched languages across the two sides (like comparing `.go` to `.txt`) automatically fall back to `diffm`'s weighted line diff.
