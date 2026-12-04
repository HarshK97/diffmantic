---
title: Neovim
description: The Neovim plugin that started Diffmantic, and its move to the diffm CLI.
---

# Neovim

> **Note:** `diffmantic.nvim` doesn't use `diffm` yet. It's still in alpha on its own embedded engine while the migration is underway.

Diffmantic actually started as [diffmantic.nvim](https://github.com/HarshK97/diffmantic.nvim). Once the AST matching and alignment logic got complex enough, keeping it inside a Lua plugin became too slow and hard to test, so the engine was split out into the `diffm` CLI.

The plan is to switch `diffmantic.nvim` over to `diffm -f json --ui` so the plugin only has to draw highlights and buffers instead of running its own diff engine. Until that's ready, you can run `diffm` in a terminal split or through [Git integration](git-integration.html).

If you want to wire `diffm` into Neovim or another editor yourself, check out the [JSON Schema](json-schema.html) docs.
