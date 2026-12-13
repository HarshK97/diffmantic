---
title: Editors
description: The Neovim plugin, its migration to diffm, and wiring diffm into any editor.
---

# Editors

`diffm` is designed to be an editor backend as much as a terminal tool. `-f json --ui` emits line alignment and pre-resolved highlight spans, so a plugin only has to draw buffers and highlights instead of running its own diff engine.

## Neovim

Diffmantic started as [diffmantic.nvim](https://github.com/HarshK97/diffmantic.nvim). Once the AST matching and alignment logic got complex enough, keeping it inside a Lua plugin became too slow and hard to test, so the engine was split out into the `diffm` CLI.

> **Note:** `diffmantic.nvim` is still in alpha and runs its own embedded engine. The migration to `diffm -f json --ui` is underway but not finished yet.

Until that lands, you can run `diffm` in a terminal split or wire it in through [Git integration](git-integration.html).

## Wiring diffm into another editor

Point your integration at the JSON output:

```shell
diffm -f json --ui old.go new.go
```

The envelope carries `line_alignment` for pairing rows and `left_highlights` / `right_highlights` for character spans. Add `--full` if you also want the raw AST edit script. See [JSON Schema](json-schema.html) for the field reference.
