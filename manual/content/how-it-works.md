---
title: How It Works
description: A simple overview of how diffm turns source files into a structural diff.
---

# How It Works

Regular diff tools compare files line by line. Move a function or rename a variable, and they just show red deletions in one spot and green additions in another.

`diffm` compares syntax trees instead. Here is the path from two files on disk to the diff in your terminal:

```mermaid
flowchart TD
    A["Two files"] --> B["1. Pre-flight checks"]
    B -->|"conflicts, too big, unsupported"| F["Line diff fallback"]
    B --> C["2. Parse and lock untouched code"]
    C --> D["3. Match what changed (top-down + bottom-up)"]
    D --> E["4. Filter fake moves"]
    E --> G["5. Align lines and render"]
```

## 1. Pre-flight checks

Before running AST matching, `diffm` checks if structural diffing makes sense for the pair (file-level checks run before parsing; node count and syntax error limits are checked during/after parsing):

| Check | Default limit | What happens |
| :--- | :--- | :--- |
| Binary files | Any | Prints `Binary files ... differ` |
| Merge conflict markers | Any | Falls back to line diff |
| Unsupported or mismatched languages | `.go` vs `.txt`, etc. | Falls back to line diff |
| File size or CST node count | Over 1 MB or 100,000 CST nodes | Falls back to line diff |
| Too many syntax errors | Over `0` non-opaque errors ([details](faq.html#what-about-parse-errors)) | Falls back to line diff |

## 2. Parse and lock untouched code

For supported languages, `diffm` parses both files at the same time using Tree-sitter.

- **Bottom-up hashing**: Every subtree gets a hash, so identical blocks anywhere in the file are easy to spot.
- **Comments stay separate**: Comments attach to nearby statements as trivia instead of living inside the syntax tree. Editing a comment won't break a structural match.
- **Lock unchanged regions**: A fast line diff pairs up untouched lines in matching context first. That shrinks the problem down to just the parts that actually changed.

## 3. Match what changed

Next, `diffm` pairs up the remaining nodes in two passes:

1. **Top-down**: Finds identical subtrees by hash, starting with big blocks (functions, structs) and working down to expressions. If a small snippet appears in more than one place, parent context breaks the tie.
2. **Bottom-up**: Pairs containers whose insides mostly match, even if the signature or header changed. For small edited subtrees, it pairs changed children directly and recovers surrounding keywords and sibling statements.

Here's an example. When `loadUser` moves above `saveUser` and its return value changes, `diffm` tracks the move and highlights only the edited string:

```diffm lang=go cmd="diffm before.go after.go"
package store

func saveUser(id string) error {
	if id == "" {
		return ErrEmptyID
	}
	return writeKey("user:"+id, id)
}

func loadUser(id string) string {
	return "user:" + id
}
===
package store

func loadUser(id string) string {
	return "usr:" + id
}

func saveUser(id string) error {
	if id == "" {
		return ErrEmptyID
	}
	return writeKey("user:"+id, id)
}
```

## 4. Filter fake moves

From those matched nodes, `diffm` builds an edit script: **Insert**, **Delete**, **Update**, and **Move**.

Raw tree matching can be too eager, like matching a lone `return` or a stray bracket across two unrelated functions. Post-processing cleans that up:

- **Score every move**: Larger blocks and declarations keep their move status. Weak, coincidental token matches get demoted to a normal delete and insert.

  Here, `return false` is removed from `checkA` and added to `checkB`. Because it's a tiny snippet crossing into a different function, `diffm` demotes it to red/green instead of calling it a move:

```diffm lang=go cmd="diffm before.go after.go"
package auth

func checkA(ok bool) bool {
	if !ok {
		return false
	}
	return true
}

func checkB(n int) bool {
	return n > 0
}
===
package auth

func checkA(ok bool) bool {
	return ok
}

func checkB(n int) bool {
	if n <= 0 {
		return false
	}
	return true
}
```

- **Unwrap stationary code**: If an expression stayed in place while a wrapper around it changed, `diffm` drops the fake move on the inner code.

  Here is the simplified AST hierarchy when `compute(x)` gets wrapped in `check(...)`:

  ```text
  Before:
  return_statement
  └── expression_list
      └── call_expression: compute(x)

  After:
  return_statement
  └── expression_list
      └── call_expression: check(...)
          └── argument_list
              └── call_expression: compute(x)
  ```

  In the new tree, `compute(x)` sits two levels deeper, so raw matching flags it as moved. Since it never left its spot, `diffm` unwraps that move and highlights only `check(` and `)`:

```diffm lang=go cmd="diffm before.go after.go"
package app

func run(x int) int {
	return compute(x)
}
===
package app

func run(x int) int {
	return check(compute(x))
}
```

- **Collapse and group**: Heavily rewritten blocks collapse into a clean delete and insert instead of matching stray `if` or `return` keywords. Moves that travel together in the same order share a color:

```diffm lang=go cmd="diffm before.go after.go"
package store

func loadConfig(path string) (Config, error) {
	if path == "" {
		return Config{Timeout: 30, Retries: 3}, nil
	}
	return readJSON(path)
}
===
package store

func loadConfig(path string) (Config, error) {
	if env := getenv("APP_CFG"); env != "" {
		cfg, err := parseYAML(env)
		return cfg, err
	}
	return readJSON(path)
}
```

## 5. Align lines and render

Finally, `diffm` pairs up left and right lines for display in four priority tiers:

| Tier | What it aligns |
| :--- | :--- |
| **1. Hard anchors** | Unchanged lines, matched comments, untouched statements |
| **2. Stationary statements** | Statements that stayed in place even though their insides changed |
| **3. In-place moves** | Minor local shifts that line up |
| **4. Gap fill** | Pairs similar lines in the remaining gaps, or stacks deletions above insertions |

In line-diff fallback mode, tiers 2 and 3 are skipped and alignment relies only on text similarity.

## Papers and references

`diffm`'s matching and edit-script pipeline builds on [GumTree](https://github.com/GumTreeDiff/gumtree) and a few classic tree-diffing papers:

- [GumTree: A Complete Approach for AST Differencing](https://hal.science/hal-04855170v1/file/GumTree_simple__fine_grained__accurate_and_scalable_source_differencing.pdf) (Falleri et al.)
- [Beyond GumTree: A Hybrid Approach to Generate Edit Scripts](https://www.researchgate.net/publication/335498580_Beyond_GumTree_A_Hybrid_Approach_to_Generate_Edit_Scripts) (Matsumoto et al., MSR 2019)
- [Simple Fast Algorithms for the Editing Distance Between Trees and Related Problems](https://doi.org/10.1137/0218082) (Zhang and Shasha, 1989)
- [Change Detection in Hierarchically Structured Information](https://doi.org/10.1145/235968.235970) (Chawathe et al., 1996)

---

Want to dig into the code or add a language? See [CONTRIBUTING.md](https://github.com/HarshK97/diffmantic/blob/main/CONTRIBUTING.md).
