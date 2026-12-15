# Contributing to diffm

Thanks for wanting to contribute! Here's a quick map of where things live, how to debug and test changes, and how to add support for a new language.

## AI policy

Use whatever tools help you write code, including LLMs, as long as you follow a few rules:

- **Understand your code:** Read everything you submit and make sure you understand how it works before opening a PR. You should be able to discuss any part of your changes.
- **Disclose AI use:** Mention in the PR description if you used AI tools to write the code.
- **Keep discussions human:** Don't use LLMs to write issue or PR comments. Talk to other contributors yourself.

## Where the code lives

The diff pipeline is split across packages under `internal/`:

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

## Writing tests

- **Parse real code**: Use `treesitter.Parse` with real code snippets instead of mocking AST nodes.
- **Assert on content, not line numbers**: Use `internal/testutil/` helpers (`FindNodeByText`, `AssertMappedText`, `AssertTagged`, `AssertAlignmentGrid`) so tests don't break when a line shifts.
- **Include real context for engine fixes**: For `internal/engine/` or `internal/postprocess/` bugs, add a `FullEngine` test with realistic surrounding code so line partitioning and context heuristics actually run.

## Debugging syntax trees

When a diff looks off, check the actual syntax tree before guessing:

```bash
# Simplified Diffmantic AST (node IDs, types, byte spans, trivia)
./diffm --parse-tree path/to/file.go

# Raw Tree-sitter CST (all punctuation, field names, ERROR/MISSING nodes)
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

### Check against Go (cross-language baseline)

When diagnosing an unexpected move, match, or highlight in another language (Rust, Python, TypeScript, C/C++, etc.), try reproducing the same structure in Go and running `./diffm` on both:

- If **both Go and the other language** hit the same issue, it's likely a core engine, post-processing, or serialization bug.
- If **Go diffs cleanly** while the other language fails, run `./diffm --cst` on both snippets to compare how the grammars shape the tree (for example, `parenthesized_expression` wrappers or different block/statement nesting). Fix grammar differences declaratively in `internal/treesitter/rules/<lang>.go`; don't add language-specific hacks to the engine.

## Adding a language

`diffm` doesn't hardcode language syntax in its matching engine. Each language is wired up in two layers: the native Tree-sitter grammar and a declarative rules file that tells the engine which nodes are functions, blocks, and statements.

### 1. Add the grammar to `native/bridge/`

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

### 2. Wire up file detection

Add the file extensions (and any special filenames) in `internal/treesitter/detect.go` under `extToLang` (or `basenameToLang`).

### 3. Write the declarative rules

Create `internal/treesitter/rules/<lang>.go` and register it in `internal/treesitter/rules/rules.go`. Look at `lua.go` or `go.go` for the layout, and run `./diffm --cst <sample>` on real code so you don't have to guess node names.

Here's what each field in `rules.Rules` is for:

#### Ingestion, trivia, and normalization

- **`Ignored`**: Tokens stripped from the AST and stored as trivia instead (`(`, `)`, `,`, `;`, newlines, comments).
- **`Comments`**: Comment nodes (`comment`, `line_comment`). Attached to nearby statements and diffed word-by-word.
- **`DocCommentRoles`** & **`DocCommentPrefixes`**: Marks explicit doc comments (like Rust's `///` or Java's `/**`) so plain `//` section headers don't stick to the next declaration.
- **`Aliased`**: Maps raw operators (`+`, `==`, `:=`) to shared names like `arithmetic_operator_literal` so changing `+` to `-` shows up as an update.
- **`Flattened`**: Nodes whose children collapse into one leaf with the raw text (like template strings).
- **`Strings`**: Plain string literals that get word-level diffing.
- **`Keywords`**: Language keywords (`func`, `if`, `return`) treated as structural glue rather than values.
- **`Sentinels`**: Constants like `nil`, `null`, `None`, `true`, `false` so unrelated lines don't match just because they both return `nil`.
- **`SignificantWhitespace`**: Set `true` if indentation defines blocks (like Python).

#### Declarations, identifiers, and types

- **`Declarations`**: Functions, structs, classes, parameters, imports.
- **`ContainerDeclarations`**: Top-level scope boundaries (functions, classes, structs) used when scoring moves across scopes.
- **`LocalVarDeclarations`**: Local variables and constants (`var`, `const`, `let`, `:=`).
- **`Imports`**: Import, include, or `use` declarations.
- **`Declarators`**: C/C++-style declarators that wrap a name and parameters (`function_declarator`).
- **`Implementations`**: Implementation blocks like Rust's `impl_item`.
- **`Attributes`**: Decorators, attributes, and annotations.
- **`Identifiers`**: Names like `identifier`, `field_identifier`, `type_identifier`.
- **`Types`**: Type names and type expressions.
- **`Closures`**: Lambdas, arrow functions, and `func` literals.

#### Statements, control flow, and expressions

- **`Statements`**: `if`, `for`, `return`, assignments, expression statements.
- **`Assignments`**: Assignment statements and expressions (`=`, `+=`).
- **`JumpStatements`**: `return`, `break`, `continue`, `goto`, `throw`, `raise`.
- **`TerminalCalls`**: Calls that never return (`os.Exit`, `sys.exit`, `panic`).
- **`Calls`**: Function and method calls.
- **`Selectors`**: Member and field lookups (`a.b`, `a->b`).
- **`SelectorDelimiters`**: Selector separator if it isn't `.` (like `:` or `::`).
- **`Indexed`**: Subscript and slice expressions (`arr[i]`).
- **`Expressions`**: Binary, unary, and other expression nodes.
- **`Clauses`**: Branch wrappers like `else_clause`, `elif_clause`, `catch_clause`.
- **`CaseClauses`**: Braceless switch/match arms (`case`, `default`, `match_arm`).
- **`Tags`**: HTML or JSX tags and elements.

#### Containers, delimiters, and tree structure

- **`Blocks`**: Statement blocks (`{ ... }`).
- **`DelimitedContainers`**: Comma- or separator-delimited lists (arguments, parameters, array literals).
- **`Wrappers`**: Grouping nodes (`parenthesized_expression`, `expression_list`) that can unwrap during matching.
- **`Pairs`**: Key-value or field pairs (`key: val`).
- **`Unordered`**: Containers where item order doesn't matter (sets, dicts) so reordering items doesn't show up as moves.
- **`Scaffolding`**: Boilerplate nodes (`source_file`, `block`, `if_statement`) discounted when scoring moves.
- **`EquivalentTypes`**: Node types that can match across a refactor (like `function_declaration` and `method_declaration`).
- **`OpeningDelimiters`**, **`ClosingDelimiters`**, **`Separators`**: Bracket openers, closers, and item separators. Defaults to `{ ( [ < |`, `} ) ] > |`, and `, ; : => -> ::`.

#### Semantic edge roles

- **`FieldRoles`**: Maps Tree-sitter field names (`function`, `operand`, `field`, `value`, `left`, `right`, `key`, `name`, `type`) to roles (`RoleCallee`, `RoleReceiver`, `RoleMember`, `RoleAssignedValue`, `RoleAssignTarget`, `RolePairKey`, `RoleType`) so the engine knows which side is the callee, receiver, or assignment target.

### 4. Verify grammar symbols and tests

Every node name in `internal/treesitter/rules/<lang>.go` is checked against the compiled Tree-sitter C symbol table by `TestAllLanguageRulesMatchGrammarSymbols` in `internal/treesitter/rules/rules_grammar_test.go`. Any typo fails right away.

Build and run the unit tests to verify:

```bash
make build
make test-unit
```

## One small rule

Please don't fix `// canditdate mappings` in `internal/engine/top-down.go`. It's a typo I (Harsh) made when I was writing the foundation of the engine by hand, and I keep it there as a trophy.
