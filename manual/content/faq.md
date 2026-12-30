---
title: FAQ
description: Common questions about diffm behavior, fallbacks, formatting, and Git setup.
---

# FAQ

## Can I pipe diffm output into git apply or patch?

No. `diffm` is built for reading diffs, not generating POSIX patches. Use `git diff` directly when you need a patch file you can apply.

## Why did diffm fall back to a regular line diff?

`diffm` skips AST matching and falls back to a line diff when any of these happen:

- Either file contains merge conflict markers
- The file extension isn't supported, or the two files use different languages
- A file exceeds `--size-limit` (default `1024` KB) or `--node-limit` (default `100000` CST nodes)
- Tree-sitter hits more non-opaque syntax errors than `--parse-error-limit` allows (default `0`; see below)

Binary files short-circuit with a `Binary files ... differ` notice instead of diffing lines. Run `diffm -f json <old> <new>` and check `fallback_reason` if you want to see which fallback triggered.

## What about parse errors?

By default, `--parse-error-limit` is `0`, so broken files fall back to a line diff instead of misaligning syntax. Small, contained `ERROR` nodes stay as **opaque error leaves** (single unparsed chunks that don't count toward the limit), so one unsupported token won't drop the whole file. An `ERROR` node qualifies as opaque when it is:

- Not top-level and spans at most two lines
- Inside closed delimited containers or indentation-based blocks (like Python)
- Free of nested statements, declarations, blocks, `ERROR` nodes, `MISSING` nodes, and braces (`{` or `}`), with at most one `;`

Standalone `MISSING` nodes don't count toward `--parse-error-limit` either.

Parse errors that count toward the limit can still happen with C/C++ preprocessor macros, brand-new syntax not yet supported by the bundled grammar, or genuine syntax mistakes in work-in-progress code. In practice, `diffm` still produces good structural diffs when there are only a few minor parse errors. You can allow more non-opaque parse errors with `--parse-error-limit` or `DIFFM_PARSE_ERROR_LIMIT`:

```shell
export DIFFM_PARSE_ERROR_LIMIT=20
diffm foo1.c foo2.c
```

## Why aren't formatting or indentation changes showing up?

By default, `diffm` hides whitespace-only shifts (even in unified mode) so reformatting doesn't bury real code changes. Pass `--show-style-changes` or set `DIFFM_SHOW_STYLE_CHANGES=1` if you want to see them.

## Why did a moved block show up as red and green instead of cyan or magenta?

Small or low-signal moves (like single keywords or tiny fragments moved across functions) are filtered out so unrelated lines don't falsely show up as moves.

## Why did diffm highlight a whole `{ ... }` block instead of just the lines inside it?

Line diffs like `git diff` keep unchanged `{` and `}` lines as plain context even when most of the block changes. `diffm` compares syntax trees. When a block gets mostly rewritten or its branches change shape, it drops the whole node as one delete and one insert so you don't end up with random braces and keywords matched together. See the `loadConfig` example in [How It Works](how-it-works.html#4-filter-fake-moves).

## Why did diffm switch to unified mode on its own?

Under the default `-f auto`, `diffm` picks `unified` when your terminal is narrower than 120 columns. Pass `-f sbs` to force side-by-side, and add `--force-sbs` if you never want single-column hybrid hunks.

## Should I use pager.diff or diff.external?

Use `pager.diff = diffm`. `diff.external` spawns a new `diffm` process per file and doesn't format `git log -p`. See [Git](git-integration.html) for the full setup.

## How do I hide comments or directional move badges?

- Pass `-C` (`--ignore-comments`) to ignore comment changes.
- Pass `--annotations=false` to hide directional move badges (`→ L...`, `↳ L...`).

## What happens for languages diffm doesn't parse?

Files with unsupported extensions fall back to `diffm`'s weighted line diff automatically. See [Supported Languages](supported-languages.html) for the current list.

## How does diffm handle merge conflicts?

- **In Git pager mode**: Combined diffs (`diff --cc` / `diff --combined`) pass straight through from `git diff` unchanged.
- **In standalone mode**: Files with conflict markers (`<<<<<<<`, `=======`, `>>>>>>>`) fall back to line diff instead of AST matching.
