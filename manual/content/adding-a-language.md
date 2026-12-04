---
title: Adding a Language
description: Step-by-step guide to adding a new Tree-sitter grammar and declarative rules to diffm.
---

# Adding a Language

`diffm` doesn't hardcode language syntax in its matching engine. Every language is wired up in two layers: the native Tree-sitter grammar, and a rules file that tells the engine which nodes are functions, blocks, and statements.

## 1. Add the grammar to `native/bridge/`

1. Add the upstream Tree-sitter repo and pinned tag to `native/bridge/grammars.json`.
2. Register the C symbol in `native/bridge/src/registry.c`:
   ```c
   extern const TSLanguage* tree_sitter_<lang>(void);
   ```
   and add the lookup line inside `diffmantic_get_native_language`:
   ```c
   if (strcmp(name, "<lang>") == 0) return tree_sitter_<lang>();
   ```
3. Rebuild the static grammar archive:
   ```bash
   make grammars-native
   ```

## 2. Wire up file detection

Add the file extensions (and any special filenames) in `internal/treesitter/detect.go` under `extToLang` (or `basenameToLang`).

## 3. Write the declarative rules

Create `internal/treesitter/rules/<lang>.go` and register it in the language map in `internal/treesitter/rules/rules.go`.

Look at `internal/treesitter/rules/lua.go` or `internal/treesitter/rules/go.go` for the shape. You map the grammar's node names into categories the engine understands:

- **`Declarations`**: functions, methods, classes, structs, types
- **`Blocks`** & **`DelimitedContainers`**: `{ ... }`, `[ ... ]`, `( ... )`, argument/parameter lists
- **`Statements`**: `if`, `for`, `return`, assignments, expression statements
- **`Wrappers`** & **`Flattened`**: intermediate nodes or string literals that should unwrap or flatten
- **`Ignored`** & **`Aliased`**: punctuation/comments to strip as trivia, and operators to normalize

Use `./diffm --cst <sample>` on real code in the target language so you don't have to guess node names.

## 4. Verify grammar symbols and tests

Every node name in `internal/treesitter/rules/<lang>.go` is checked against the compiled Tree-sitter C symbol table by `TestAllLanguageRulesMatchGrammarSymbols` in `internal/treesitter/rules/rules_grammar_test.go`. Any typo fails immediately.

Run the unit tests and build to verify:

```bash
make build
make test-unit
```
