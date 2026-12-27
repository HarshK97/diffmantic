# Changelog

All notable changes to Diffmantic will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [0.21.0] - 2026-12-27

### Parsing
- `.h` headers now parse as C++ first and fall back to C only when C produces fewer parse errors.
- Small, contained syntax errors now stay as opaque leaves instead of dropping the whole file back to a line diff.
- Upgraded the Tree-sitter runtime to `v0.27.3` and the Go, JavaScript, and Python grammars to `v0.25.0`, fixing Go generic type aliases and 2D slice indexing, JS `using`/`await using`, and Python `t-strings` and PEP 758 `except` clauses.
- Patched the JavaScript grammar so valid JSX reserved-word names (such as `class=`, `for=`, `default=`, `<class>`, and `<UI.class>`) parse cleanly instead of falling back to a line diff.
- Improved grammar rules for JS/JSX/TS/TSX (optional chaining `?.`, regex literals, `static`/`get`/`set`, `interface_body`), Go type conversions, and Rust tuple `or_pattern` wrappers.

### Diffing
- Fixed JSX/TSX tag-name theft, hollow tag moves, outer-tag highlights on self-closing/paired expansions, and dropped moves between surviving adjacent siblings.
- Reduced spurious moves and lost matches in operator chains (including leading-operator type unions/intersections and right-associative chains) and multi-branch Rust tuple patterns.
- Preserved matches on large literals when a single-argument wrapper (such as C++ `static_cast`) is added or removed.

### Display
- Added word-level diffing for Python f-strings and t-strings while keeping move highlights on inner expressions.

### Performance
- Cut commit-to-commit Git process calls from 7 to 2 by combining diff metadata and reading blobs by OID.
- Fixed a matching hang on deeply nested `if` statements across all supported languages.
- Removed the default `GOGC=200` override, cutting peak memory usage on large multi-file diffs.

## [0.20.0] - 2026-12-14

### Diffing
- Tightened scope and container isolation across functions, closures, `test`/`describe` blocks, sibling maps/dicts, and nested declarations to prevent cross-scope match and move theft.
- Improved statement anchoring for empty leaf statements, C loop initializers, and unrelated imports.

### Parsing
- Expanded Tree-sitter grammar rules for Rust (`struct_expression`, `const_block`, `super`), Python (`type_parameter`, `return_type`), Lua (`goto_statement`), C/C++, and Zig operators.

### Command Line Interface
- Removed the `actions` output format, legacy `tui` alias, `--pager` flag (`DIFFM_NO_PAGER`), and `fallback_annotation` from JSON output.
- Fixed file-mode `-f json` output, `DIFFM_COLOR` / `--color` validation, extra positional argument handling, and write error propagation.
- Added shell completion installation to Homebrew and `install.sh`, and launched the static HTML manual site.

## [0.19.0] - 2026-12-07

### Diffing
- Added word-level diffing for string literals, keeping unchanged text and quotes quiet on single-line, multiline, and moved strings.
- Replaced `--line-limit` / `DIFFM_LINE_LIMIT` with a 100k CST node limit (`--node-limit` / `DIFFM_NODE_LIMIT`) so sparse large files keep structural diffs while dense files fall back cleanly.
- Faster AST parsing and matching via slab-allocated AST nodes, `O(1)` subtree containment checks, and cached per-node lookups.
- Improved matching and move isolation for closures, `if`/`else` guards and init statements, delimited siblings, variable declarations, and comment anchors.

### Display
- Unified diffs now share the same `path [+ins -del ~upd]` file banner and stats as side-by-side diffs.
- Moved edits (`move_update`) now render in italic yellow so edits inside moved code stand out clearly.
- Lowered side-by-side minimum column width from 35 to 25 columns and improved stacking for unmapped multi-line statements.

## [0.18.0] - 2026-11-29

### Fixed
- Moving a statement from outside into a block that also moved won't paint it the same move color anymore. Incoming statements now get a contrasting color (magenta vs cyan) so they stand out from the code that moved with the block. ([#427](https://github.com/HarshK97/diffmantic/pull/427))
- Unwrapping an inner helper call (like changing `ok(endswith(p(val[1]), ...))` to `ok(endswith(val[1], ...))` in Lua or Go) won't let the removed helper steal the outer call's name or arguments anymore. The outer calls stay matched in place, only the removed wrapper shows up as deleted, and identifiers inside separate `if`/`else` blocks stay isolated. ([#426](https://github.com/HarshK97/diffmantic/pull/426))
- Deleting or adding lines inside a closure, call, or block before two similar items (like identical struct literals or repeated calls with the same edit) won't swap them or paint one as a fake move anymore. Closures now track line shifts on their own, and identical siblings in the same list or block stay in order so both update cleanly in place. ([#425](https://github.com/HarshK97/diffmantic/pull/425))
- Deleting one plain `=` assignment while adding another (like in Python, where local bindings don't use `let` or `:=`, or plain `=` assignments in Go, JavaScript, Rust, Lua, or C/C++) won't pair two unrelated assignments together or swallow an extracted expression from a nearby line anymore. Assignments without matching variable words or similar values now show up as clean deletions and additions instead of fake updates and moves. ([#424](https://github.com/HarshK97/diffmantic/pull/424))
- Loop or `if` init statements (like `for s := 0; ...`) won't steal unrelated variable declarations (like `dstDepth := 0`) anymore, and moved guard `if` statements with unchanged conditions (like `if isReady { return true }`) stay highlighted as moves instead of dropping into deletes and inserts. ([#423](https://github.com/HarshK97/diffmantic/pull/423))
- Rewriting Rust generic `impl` blocks (like `impl<T> From<Vec<T>> for AlphaList<T>`) or Lua module methods (`function M.encode` and `function M:send`) won't pair unrelated trait blocks or drop rewritten methods into full deletes and inserts anymore. Rust `impl` blocks now match by their trait and target type instead of a shared `<T>`, and Lua module methods match by their full `M.encode` or `M:send` name. ([#422](https://github.com/HarshK97/diffmantic/pull/422))
- Source move badges now use a standard arrow (`→`) instead of `➔`, fixing missing glyph boxes in minimal terminal fonts and screenshot tools. ([#421](https://github.com/HarshK97/diffmantic/pull/421))
- Wrapping a C++ lambda inside another call (like `identity(identity([&] { ... }()))`) won't bleed insert or delete highlights over the `[&]` capture clause anymore. Argument lists now clip at their own opening delimiter instead of reaching into the nested lambda block. ([#421](https://github.com/HarshK97/diffmantic/pull/421))
- Replacing or deleting a function won't interleave stray braces, semicolons, or return statements with a new function next to it anymore. Completely unmapped functions now render as clean stacked blocks, with the old code on the left and the new code on the right. Inserted comments also stay bonded right above the statement they belong to instead of getting pulled up into deleted blocks above them, and unrelated insertions and deletions won't align side-by-side just because they happen to share a keyword or short token. ([#420](https://github.com/HarshK97/diffmantic/pull/420))
- Merging two sequential `if` statements or guard clauses into a single compound condition (like turning `if a { ... } if b { ... }` into `if a && b { ... }` in Go, Rust, Zig, Python, TypeScript, Java, C/C++, or Lua) won't tear down the first `if` block, delete doc comments, or paint surviving body statements with fake move highlights anymore. Diffmantic now recognizes merged sibling conditions in compound headers, keeping the first `if` block and untouched statements matched in place as context and cleanly highlighting only the combined conditions and moved bodies. ([#418](https://github.com/HarshK97/diffmantic/pull/418), [#419](https://github.com/HarshK97/diffmantic/pull/419))
- Expanding a boolean chain with mixed operators (like adding extra `||` or `&&` checks to a compound condition in Go, Rust, TypeScript, C++, or Zig) won't flip operator matches or highlight untouched operators as inserted anymore. Diffmantic now pairs matching operators together, keeping existing operators matched in place as context and cleanly highlighting only the added clauses. ([#417](https://github.com/HarshK97/diffmantic/pull/417))
- Chaining extra boolean conditions in Zig (like adding `or` or `and` clauses) won't highlight untouched operators as moved. Diffmantic now anchors standalone operators, punctuation, and keywords in place as context. ([#416](https://github.com/HarshK97/diffmantic/pull/416))
- Expanding a boolean condition or chaining extra operators across binary expressions (like adding extra `||` checks or nested `&&` clauses to an existing condition in Go, Rust, TypeScript, Python, Java, C/C++, Zig, or Lua) won't paint untouched operands with fake move highlights anymore. Diffmantic now checks leaf operands without operator interference, keeping stationary expressions matched in place as context and cleanly highlighting only the added operators and clauses. ([#415](https://github.com/HarshK97/diffmantic/pull/415))
- Cleaning up an `if` block or control-flow check and moving an expression into an outer statement (like replacing an `if name == "" { name = getClosure(...) }` fallback with a direct `cmp.Or(...)` in Go, Rust, TypeScript, Python, or Java) won't paint the expression with a fake move highlight just because old and new code happen to land on the same line number. Diffmantic now checks statement block boundaries before trusting same-line row distances, keeping deleted conditionals cleanly highlighted as deletions and outer expressions as additions instead of cross-block moves. ([#414](https://github.com/HarshK97/diffmantic/pull/414))
- Inlining a local variable into a compound expression or boolean chain (like replacing a temporary `is_valid` variable with its underlying `check_a() || check_b()` checks inside an `if` condition or return statement in Go, Rust, TypeScript, Java, or C/C++) won't treat the inlined operands as split across statements or paint untouched sibling expressions with fake move highlights anymore. Diffmantic now recognizes when operands originate from an unmapped inlined variable assignment in the same scope, keeping surrounding conditions matched in place as context and cleanly highlighting only the inlined expressions. ([#413](https://github.com/HarshK97/diffmantic/pull/413))
- Prepending or wrapping a boolean condition around an existing compound expression (like turning `(A && B) || C` into `new_check || (A && B) || C` in Go, TypeScript, Python, or Java) won't let the outer operator steal the inner one, mutate `&&` into `||`, or paint untouched inner checks with fake move highlights anymore. Expressions with mismatched operators now stay isolated when an unmapped child uses the same operator, keeping existing conditions matched in place as context and cleanly highlighting only the added check. ([#410](https://github.com/HarshK97/diffmantic/pull/410))
- Extracting code from a container into a separate function (like pulling statements out of a Rust match arm, a Go switch case, or an if block into a new helper) when the parent container also moves or gets wrapped won't leak the parent's move color anymore. Extracted blocks now verify that they share a destination before inheriting group IDs, giving the extracted code a contrasting move color (magenta vs cyan) and keeping opening and closing braces matched in the same color. ([#409](https://github.com/HarshK97/diffmantic/pull/409))
- Wrapping an existing variable or expression in a delimited container or macro invocation (like turning an argument into `.saturating_sub(...)` inside a Rust `write!` macro, wrapping a variable in a C `{ item }` initializer list, or wrapping an expression in a Java `{ item }` array initializer) won't bleed insert highlights across untouched inner arguments anymore. Delimited containers now carve out their opening and closing delimiters, keeping stationary inner expressions matched cleanly in place as context. ([#407](https://github.com/HarshK97/diffmantic/pull/407))
- Wrapping a multiline call, macro, or expression in a new statement or variable (like turning `foo(...)` into `result := foo(...)` in Go, `int res = foo(...)` in C or Java, or wrapping a multiline `write!` or `match` in Rust) won't bleed delete or insert highlights across unchanged arguments and inner lines anymore. Multiline statement headers and terminators now carve out their spans, keeping stationary inner expressions and arguments matched cleanly in place as context. ([#406](https://github.com/HarshK97/diffmantic/pull/406))
- Adding or removing transparent wrappers like `?` in Rust, `try` in Zig, `await` in JavaScript or Python, or extra parentheses around a call in C won't wipe out the whole line as a delete and insert anymore. Diffmantic now unwraps these wrappers during recovery so the inner expression stays matched as context and only the wrapper highlights. ([#405](https://github.com/HarshK97/diffmantic/pull/405))
- Inserting or removing statements earlier in a block won't break matching for unchanged neighboring statements between anchors anymore. Surviving statements across shifted positions stay matched in place as context instead of falling back to deletions and insertions. ([#404](https://github.com/HarshK97/diffmantic/pull/404))
- Modifying an argument or type parameter when duplicate items sit on the same line (like turning `FnLike<&'a isize, &'a isize>` into `FnLike<&'a isize_evolved, &'a isize>` in Rust, `Tuple[int, int]` into `Tuple[string, int]` in Go, or `Map<String, String>` into `Map<Integer, String>` in Java) won't let the first item steal the second slot or trigger fake crossover moves anymore. Same-line siblings now tie-break by relative column distance, keeping untouched arguments matched in place in their original slots, and renamed macro definitions now match in place without dropping into full deletions and insertions. ([#403](https://github.com/HarshK97/diffmantic/pull/403))
- Rewriting code inside a Lua `else` block or around standalone function calls won't paint untouched `else` keywords as deleted and re-added or let calls get dredged across statement lines anymore. Clauses and function calls stay recognized as distinct statement boundaries, keeping surrounding lines cleanly aligned. ([#402](https://github.com/HarshK97/diffmantic/pull/402))
- Swapping or reusing expressions across different slots in a dictionary, struct, or assignment (like `{ (a + b): (c + d) }` in Python, or struct fields with identical values in Rust, Go, or C) won't let keys match values or tear colons and punctuation anymore. Conflicting slots stay isolated so untouched containers and delimiters stay matched in place as context, while binary expression operands stay free to reorder. ([#401](https://github.com/HarshK97/diffmantic/pull/401))
- Adding a variable initializer to an `if` statement (like turning `if val > 0` into `if err := validate(val); val > 0` in Go or C++) won't scramble the statement or let the new initializer steal existing matches anymore. The condition and body stay paired in place as context, cleanly highlighting just the added initializer. ([#400](https://github.com/HarshK97/diffmantic/pull/400))
- Moving code between branches (like shifting a statement from an `if` block into an `else` block in Go, Python, Java, Rust, or TypeScript) won't get swallowed as unchanged context anymore just because both sat at the same child position. Statements that swap branches now highlight cleanly as moves, and unnesting long if-else ladders or chained calls unwraps all the way to the common parent without hitting a hop limit. ([#400](https://github.com/HarshK97/diffmantic/pull/400))
- Modifying or adding items inside a scoped Rust import (like `use crate::{foo, bar::{...}};`) won't drop the whole import into a delete and insert anymore. The import path stays matched in place as context, highlighting only the added or removed symbols. ([#398](https://github.com/HarshK97/diffmantic/pull/398))
- Wrapping a refactored method call in a chained helper (like changing `.contains_id("diff")` to `.try_contains_id("diff").unwrap_or_default()` in Rust, Go, TypeScript, Python, or Lua) won't let the outer wrapper swallow the old method as a fake update or pull unchanged arguments into a move anymore. Diffmantic now checks callee compatibility on inner calls before pairing outer selectors, so refactored methods update in place, the added wrapper highlights as an insertion, and arguments stay matched as context. ([#397](https://github.com/HarshK97/diffmantic/pull/397))
- Replacing or adding a method call in a chained builder (like swapping `.takes_value(true)` for `.hide_default_value(true)` in Rust, Go, Java, TypeScript, or Python) won't let the new method steal arguments from a deleted call or paint the rest of the chain with fake move highlights anymore. Chained calls now isolate the specific method being invoked instead of comparing the whole receiver pipeline, so deleted methods highlight cleanly as deletions, new methods as additions, and untouched calls in the chain stay matched in place as context. ([#396](https://github.com/HarshK97/diffmantic/pull/396))
- Adding or removing a trailing semicolon on a Rust block tail expression (like turning `set_unique_id(roots, next_id)` into `set_unique_id(roots, next_id);` or changing a multiline expression into a statement) won't drop the untouched expression into a full delete and insert anymore. The expression stays matched in place as context across the transition, cleanly highlighting only the added or removed semicolon. ([#395](https://github.com/HarshK97/diffmantic/pull/395))
- Unnesting imports or declarations from an inline module or namespace out to the file level (like pulling `use itertools;` out of a Rust `mod` block or `using std::vector;` out of a C++ `namespace`) won't drop unqualified statements into a delete and insert anymore. Sibling imports and functions moving out together are recognized as a cohort and stay cleanly highlighted as moves. ([#394](https://github.com/HarshK97/diffmantic/pull/394))
- Deleting an import statement (like `use std::process;` in Rust or an import in Go) won't treat top-of-file doc comments as deleted and re-added anymore. Untouched comments above deleted imports stay matched in place as context. ([#392](https://github.com/HarshK97/diffmantic/pull/392))
- Adding code inside an `else` block (like expanding an `else` branch in Rust, Python, JavaScript, TypeScript, C, C++, or Zig) won't paint the `else` keyword and braces as deleted and re-added anymore. Untouched `else` clauses stay matched in place as context when the statements inside remain matched. ([#393](https://github.com/HarshK97/diffmantic/pull/393))

### Performance
- Faster AST matching when identical code appears across separate changed regions. Top-down matching now skips ambiguity checks across nodes already ruled out by line partitioning, letting unambiguous subtrees pair up immediately. ([#408](https://github.com/HarshK97/diffmantic/pull/408))

## [0.17.0] - 2026-11-18

### Fixed
- Wrapping a function call argument in another helper and splitting it across lines (like formatting a nested call with `rustfmt` in Rust, or multi-line calls in Go, Java, TypeScript, and Python) won't paint the untouched argument with a fake move highlight or split the view into an accordion anymore. Arguments that shift down a line or two inside the same statement stay matched in place as context, cleanly highlighting only the new wrapper.
- Borrowing an argument by reference or wrapping a type in a generic parameter (like turning `repo` into `&repo` or `&mut repo` in Rust, or `Syntax[]` into `Promise<Syntax>[]` in TypeScript and Java) won't paint the untouched variable or type with a fake move or delete-and-insert anymore. Identifiers stay matched in place as context, cleanly highlighting just the added `&`, `&mut`, or generic wrapper.
- Modifying or indexing into an inner component of a chained field access (like turning `config.side_by_side_data.left_panel.width` into `config.side_by_side_data[panel_side].width` in Go, Rust, or TypeScript, or `config->a->b->width` into `config->a[i]->width` in C/C++) won't let the inner field steal the outer field's match anymore. The outer field stays matched in place as context instead of turning into a fake update or deleting and re-inserting the rest of the chain, cleanly highlighting only the changed inner segment.
- Inserting or deleting local variables across statement shifts (like adding `let term_stdout = Term::stdout();` in Rust, `termStdout := TermStdout()` in Go, or `const termStdout = Term.stdout()` in TypeScript) won't let unrelated variables steal each other's identity anymore. Solitary local variables in the same block only match when they share identifier words or substantive expressions, so replaced or shifted bindings highlight cleanly as deletions and insertions instead of fake in-place moves.
- Rewriting a function parameter on the same line (like changing `format_data: &[LineNumberPlaceholderData<'a>]` to `line_numbers_data: &'a LineNumbersData` in Rust, or `formatData: Array<string>` to `lineNumbersData: string` in TypeScript) won't let shared tokens like lifetimes (`'a`) or types (`string`) get flagged as moves into the replacement parameter. Same-line shifts across different unmapped declarations now require a higher move score, so rewritten parameters cleanly highlight as deletions and insertions instead of generating fake move badges.
- Replacing a method call or value inside a struct, map, or object field (like turning `truncation_symbol: "→".to_string()` into `truncation_symbol: format!("{}→{}", 1, 2)` in Rust, or an object method into an arrow function in TypeScript/JavaScript) won't leave the old call's parentheses behind as unhighlighted context anymore. Pairs with matching keys now align their keys and values separately instead of forcing tree edit distance on dissimilar subtrees, cleanly deleting the old call and inserting the replacement.
- Wrapping an existing call or macro in a new helper (like changing `eprintln!(...)` to `fatal(format!(...))` in Rust, or `render(...)` to `die(format(...))` in Go, Python, TypeScript, or Zig) won't let the new outer call steal the inner call's identity or paint unchanged arguments with fake move highlights. The inner call stays matched in place as context, cleanly highlighting only the new outer call and the updated callee.
- Shortening a nested import or chained call (like changing `use crate::a::b::c;` to `use crate::a::b;` in Rust, `import com.example.foo.bar;` to `import com.example.foo;` in Java, `foo.bar.baz()` to `foo.bar()` in Lua, or `@import("foo").bar.baz` in Zig) won't drop the statement into a delete and insert or flag the shared prefix with a fake move. The statement stays matched in place as context, cleanly highlighting only the trimmed path.
- Unnesting declarations with attributes or updating their arguments (like turning an inline Rust module's `#[cfg(test)]` into file-level `#![cfg(test)]`, or adding parameters to a Java `@Deprecated` annotation) won't cross-match into unrelated attributes or drop the line into a delete and insert. Outer and inner attributes in Rust, as well as marker and argument-bearing annotations in Java, now pair cleanly in place, highlighting only the actual attribute changes instead of scrambling surrounding declarations.
- Inserting a new branch in the middle of an if-else ladder or wrapping function call arguments in another helper won't falsely mark surviving code as moved anymore when lines shift. Unchanged branches and call arguments now stay matched in place as context across Rust, C, C++, TypeScript, JavaScript, Go, Java, and Zig, highlighting only the inserted branch or new outer call.
- Refactoring the body of a pattern match arm or switch case (like wrapping a return value in a tuple or rewriting an arm into a nested match) when surrounding code changes won't wipe out the unchanged pattern as a delete and insert anymore. Match arms and switch cases with matching patterns now stay matched in place as context across unmapped scopes, highlighting only the actual modifications.
- Adding new comments inside a moved function or block won't paint them with move-update highlights anymore. Brand-new comments highlight cleanly as green insertions, deleted comments highlight as deletions, and only comments that actually moved with the block keep their move styling.
- Refactoring a Rust macro call (like replacing `eprintln!(...)` with `fatal(...)`) or a Zig builtin (like `@panic(...)` with `fatal(...)`) to a function call won't drop the macro into a delete and insert or cause nearby lines to zipper-misalign anymore. The macro or builtin now pairs directly with the replacement call, keeping unchanged arguments matched in place as context and cleanly highlighting only the updated callee and punctuation.
- Modifying an assignment or variable declaration inside a function (like expanding a call across multiple lines, updating its arguments, or adding a new statement nearby) won't drop the unchanged assignment into a delete and insert anymore. Statements assigning to the same variable now stay paired in place across all supported languages, keeping unchanged code as context and highlighting only the modified expressions or inserted lines.
- Renaming a function or method across large line shifts (or when code moves around it) won't let sibling functions steal its parameters or drop the entire function into a delete and insert. Parameters and function signatures now stay anchored to their parent function header, and functions with matching bodies stay paired in place with their unchanged code kept as context.
- Extracting code from a function into a helper (like pulling statements out of an if-block into a new function) won't tear apart the caller's control flow anymore. The caller's surrounding statements stay matched in place as context instead of matching across functions into the helper, and extracted lines escaping an enclosing move get contrasting move colors (magenta vs cyan).
- Reordering statements inside a moved block or function (like swapping two assignments or nested lines in a loop) now paints the out-of-order statements with a contrasting move color (magenta vs cyan) instead of painting the whole container in a single color. Containers also won't collapse into a single subtree move when inner statements swap relative positions, keeping each move clearly visible.
- Expanding an `if` condition with extra checks (like turning `if A && B` into `if ((A && B) && C) && D`) won't let unchanged expressions get stolen by similar statements in distant functions anymore. The existing condition stays matched in place as context, highlighting only the added checks.
- Wrapping a Rust expression in `Ok(...)` now highlights only the new wrapper. Unchanged code stays matched, and same-named functions in different namespaces no longer share move matches.
- Moving code into or out of a closure now keeps all related statements marked as moves, even when only one statement is recognized at first. Scope checks no longer cross into another method or class, and inserted closing keywords don't carry stray move highlights on their indentation.
- Chaining an extra method call (like adding another `.filter(...)` or `.zip_eq(...)` to a builder or pipeline) won't let the new outer call steal the identity of unchanged inner calls. Existing calls and arguments stay matched in place as context, cleanly highlighting only the new call as an insertion.
- Pulling out variables from `:=` declarations into separate `var` lines (or the other way around) across a block of inserted code won't turn the whole assignment into a delete+insert anymore. The `:=` → `=` transition highlights just the operator, and the right-hand side stays as context.

## [0.16.0] - 2026-11-12

### Added
- Show fallback banners when files exceed size or line limits: when files exceed `DIFFM_SIZE_LIMIT` / `--size-limit` or `DIFFM_LINE_LIMIT` / `--line-limit`, or contain merge conflicts, Diffmantic now badges file banners and hunk headers with the actual count (like `[1.4 MB exceeded DIFFM_SIZE_LIMIT, falling back to line diff]` or `[12,500 lines exceeded DIFFM_LINE_LIMIT, falling back to line diff]`) instead of silently dropping to line diff. JSON output now includes typed `fallback_reason` values (`"file_size_limit"`, `"line_limit"`, `"merge_conflict"`) and `fallback_annotation`.

### Fixed
- Adding or removing attributes and decorators (like Rust's `#[derive(...)]` or Python's `@decorator`) across different functions or structs won't trigger false moves between unrelated declarations anymore. Attributes now stay anchored to the specific declaration they annotate, cleanly showing as deletions and additions unless the decorated declaration itself moved.
- Renaming a method while adding another one with the same name elsewhere (Rust impl blocks, Go receivers, or Zig structs like `const Alpha = struct { ... }`) no longer moves the rename across to the wrong container. It renders as an in-place rename plus a clean insertion.
- Wrapping an argument or collection element (like turning `arg` into `arg[key]`, `&arg`, or `(arg)`) while deleting an earlier item won't falsely flag it as a move anymore. Elements in calls and containers now track relative position instead of raw child offsets, so stationary arguments stay matched in place as context and only highlight the added wrapper.
- Rewriting Rust generic `impl` methods, Python `@decorator` functions, or functions with leading return types in C++, Java, and C won't let inner methods, decorators, or return types steal the declaration's name anymore. Rewritten functions, methods, and fields now stay matched by their real names instead of colliding across unrelated declarations or dropping into delete and insert hunks.
- Unnesting branches in an `else if` or `elif` chain won't make them alternate move colors anymore. When removing the outer `if` wrappers pulls nearby statements closer together in the same order, they keep the same move color.
- Moving statements near extracted conditions or expressions won't clash move colors across different AST parents. Diverging moves now only take contrasting colors when they share a parent container, so body statements don't turn magenta just because an adjacent condition was extracted into a variable. Parallel moves shifting together in the same order also share a color instead of alternating every line.
- Removing a variable initializer from an `if` statement (like deleting `rErr := getReaderErr();` from `if rErr := getReaderErr(); rErr != nil`) won't falsely mark it as moved if you assign to that variable somewhere else (like `rErr = *p`). Variable assignments across different statements only pair when their values actually match, so deleted initializers highlight cleanly as deletions and evolving `if` statements stay matched in place.
- Deleting variables inside a grouped `var (` or `const (` block in Go won't wipe out the whole block as a delete and insert. Surviving variables stay matched in place as context, highlighting only the removed or updated lines. Local closures (like `failReader := func(...)`) also stay matched in place when preceding helper closures are deleted around them, rather than dropping into a delete/insert hunk across line shifts.
- Replacing a function call inside a macro (like swapping `Regex::new(...)` for `format::make_placeholder_regex(...)` in Rust) won't leave the old call's parentheses behind as unhighlighted context. Unrelated calls with completely different names and arguments no longer cross-pair their delimiter frames, cleanly deleting the old call and inserting the new one.
- Rewriting method chains inside macros (like changing `.unwrap().as_str()` to `.map(|m| m.as_str()).unwrap_or("")` in Rust) won't pair unrelated identifiers as fake moves (like `as_str` pretending to move into `map`). Solitary identifiers with completely different names no longer glue together, so newly added methods show up as insertions and real moves stay paired.
- Empty `()` frames in Rust macro payloads (like the `into()` call in `"".into()`) no longer steal the move highlight from a rewritten argument (like `Some("nm")` changing to `Some(Placeholder::NumberMinus)`). The real change now pairs with its actual counterpart and highlights in place instead of painting an unrelated line's empty parens as moved.
- Shortening nested grouped imports (like removing an intermediate module path in `use crate::a::b::b::{c, d};` to `use crate::a::b::{c, d};` in Rust) won't wipe out the whole line as a delete and insert. The outer import statement and curly-brace list stay matched in place as context, cleanly highlighting only the removed or added path segments.
- Wrapping a match arm or switch case in braces (like changing `pat => expr,` to `pat => { expr }` in Rust, Zig, Java, or TypeScript) won't wipe out the whole branch as a delete and insert. The inner statements and arguments stay matched in place as context, highlighting only the added braces and real edits while keeping trailing arms cleanly matched.
- Swapping statements in a function or loop won't wipe out unchanged field or method chains (like `foo.bar`). If you reorder lines and tweak an expression inside one of them (like adding a `.as_ref()` call), the unchanged fields stay matched in place instead of repainting the whole chain red and green.
- Refactoring function parameters (like swapping out arguments or changing both their names and types) won't trigger random moves across unrelated parameters. Parameters are now recognized as declarations across Go, Rust, C, C++, Java, Python, TypeScript, and Zig, so completely replaced parameters highlight cleanly as deletions and additions instead of generating false move badges.
- Trimming or expanding import and namespace paths (like shortening `use crate::a::b::c;` to `use crate::a::b;` in Rust, `using ns::a::b;` in C++, or `import com.example.service;` in Java) across line shifts won't wipe out the declaration as a delete and insert. The shared path prefix stays matched as context, highlighting only the added or removed path segment.
- Changing an enum variant into a tuple or struct variant (like Rust's `HunkHeader` to `HunkHeader(String, String)`) won't let newly added variants steal its identity or wipe out the variant as a delete and insert. The variant name stays matched in place as context, newly added variants highlight as clean insertions, and variants across Rust, C, C++, Java, and TypeScript only pair when their names actually match.
- Adding new fields to a struct, object literal, or annotation (like Rust shorthand fields `hunk_label,` or JS/TS `{ hunkLabel }`) won't trigger random single-token moves across unrelated properties. Shorthands are now recognized as key-value pairs, so newly added fields stay as clean insertions, expanding a shorthand into an explicit `key: val` pair keeps the property matched in place, and refactored field names only pair when their keys actually match.
- Adding or removing pattern arguments in Rust or Python match arms (like changing `State::HunkHeader` to `State::HunkHeader(_, _)` in Rust, or `State.HUNK_HEADER` to `State.HUNK_HEADER(a, b)` in Python) won't wipe out the variant or class name as a delete and insert. The identifier stays matched in place as context, so only the added parentheses and inner fields get highlighted.
- Doc comments on attributed or decorated declarations (like Rust struct fields with `#[structopt(...)]` or TypeScript methods with `@HostListener(...)`) won't falsely match across different fields or methods just because their comments share common words. Comments now bind directly to the annotated field or method instead of falling back to the outer struct or class body.
- Adding symbols to an existing Rust import (like expanding `use foo::Bar;` into `use foo::{Bar, Baz};`) won't wipe out the whole line as a delete and insert. Unchanged path prefixes and existing symbols stay matched as context, so only the new items and braces get highlighted.
- Replacing or renaming struct fields and imports won't pull unrelated fields or distant imports across lines as false moves. Renamed struct fields now only stay aligned in place if their types match, and modified imports must share a path segment, showing completely new fields and imports as clean additions and deletions.
- Adding conditions to a chained expression (like turning `A && B` into `A && C && B`) won't treat untouched operands as deleted and re-inserted. Stationary terms in associative binary chains (like `&&` and `||`) now stay matched in place as context, highlighting only the new condition.
- Adding arguments to a function call while introducing another call with shared arguments in the same block won't let the new call steal the argument list. Calls to different functions now keep their argument lists anchored in place.
- Renaming a local variable inside a function while adding another variable with the original name downstream won't pull the old variable across lines as a false move. Local variable declarations are now matched within their enclosing function rather than across the whole file, keeping in-place renames aligned and showing new variables as clean additions.
- Running `git diff --no-index` through Git's pager (`git config pager.diff diffm`) won't fall back to Git's raw unified diff when comparing external files or folders. Leading slashes stripped by Git diff headers on absolute paths are now restored, and diffs outside a Git repo read straight from disk.
- Moving a comment to a different statement (like shifting an explanation into an inner `if` block or reordering statements under a comment) won't leave the old comment unhighlighted while painting the new one with a move highlight. Comments now only move when the statement they're attached to moves too. If a comment moves to another statement or its original statement was removed, it highlights cleanly as a deletion on the left and an addition on the right.
- Reordering statements (like moving an `if` block before or after a `var` declaration) won't displace unchanged statements in side-by-side or unified views. Unmoved statements and variable declarations now keep their alignment priority instead of letting in-place moves steal the visual row.
- Refactoring print, log, or macro calls (like changing `eprintln!(...)` to `fatal(format!(...))` or `log.Printf(...)` to `logger.Errorf(...)`) won't wipe out identical format strings or arguments as a delete and insert. Format strings, multiline messages, and closures now stay matched as context, so only the call wrappers get highlighted.
- Updating function calls inside argument lists or collections (like changing `testutil.Leaf(...)` to `testutil.NodeAt(...)` with extra arguments) now keeps shared arguments matched in place instead of treating the entire call as deleted and re-inserted.
- Code with loop macros (like C's `FOR_ALL_TAB_WINDOWS`) or work-in-progress edits with missing semicolons no longer drops to line diffing. Tree-sitter inserts virtual zero-width tokens (`MISSING`) to keep parsing around omitted syntax; Diffmantic now treats these as recovery placeholders instead of fatal syntax errors, keeping full structural diffing active across the rest of the file.

### Performance
- Diffing massive files no longer freezes your terminal. Pairing unchanged lines across files now scales in O(N log N) time instead of quadratically, fixing a bottleneck that could stall the pager for 1–2+ seconds on files with tens of thousands of lines (like lockfiles or large generated schemas).
- Faster AST matching on large files, up to 3.5× faster on files with tens of thousands of lines. When diffing files with long runs of unchanged lines, Diffmantic now skips evaluating container hierarchies across untouched code, and only calculates expensive subtree affinity scores when an edited candidate actually needs arbitration.
- Pipelined concurrent Git pager diffing: When using Diffmantic as Git's stream-hijacking pager (`git diff | diffm`, `git log -p | diffm`, or `git config pager.diff diffm`), files now diff concurrently across background CPU workers while streaming, running up to 3× faster with bounded memory and instant, clean exit when quitting the pager (`q`).

## [0.15.0] - 2026-11-5

### Added
- Honor `diff` and `binary` attributes from `.gitattributes` for file diffs and directory comparisons. Files marked `-diff` or `binary` (such as minified bundles) skip AST parsing and are treated as binary, while files marked `diff` force text diffing even with NUL bytes. Attribute lookups are cached and skip subprocesses outside Git repos.
- Add word-level diffing to line fallback mode. When diffing files without AST support (like Markdown, SQL, YAML, or plain text) or files with syntax errors, we now highlight the specific words and punctuation that changed instead of painting entire lines red and green. Small edits like changing an argument or fixing a typo show as inline updates, while additions and deletions highlight right inside the line.
- Added `--show-style-changes` flag (and matching `DIFFM_SHOW_STYLE_CHANGES` environment variable) to show changes that only differ in whitespace or formatting. By default, cosmetic changes like `gofmt` column realignments or re-indented code blocks are hidden from diff hunks (matching Difftastic). If you want to see formatting differences, pass `--show-style-changes` or set `DIFFM_SHOW_STYLE_CHANGES=1`.

### Changed
- Comment edits now show only the words that changed. Very short or rewritten comments stay separate, avoiding false updates.
- Moved declarations (like functions, types, or methods) now use opening-line badges instead of injecting move summaries into hunk headers, keeping hunk headers clean across both unified and side-by-side views.
- Directional move badges on runs of consecutive single-line statements now collapse into a single badge on the opening line, eliminating repetitive badge ladders while keeping compound statements like `if` and `for` clearly badged on their headers.
- Cleaned up unused Tree-sitter rule tables for scoped declarations and ignored labels, dropping dead label-stripping logic during AST ingestion.

### Performance
- Multi-file branch diffs are up to 9% faster. When `GOGC` isn't set, branch diffs use a 200% heap growth target, cutting GC cycles roughly in half while peak memory stays around 150 MB. Existing `GOGC` and `GOMEMLIMIT` values still take priority.

### Fixed
- Adding a label to an existing statement or loop (like `outer:` in Go, Java, JS, or C/C++) won't treat the enclosed code as moved or rewritten just because Tree-sitter wrapped it in a new label node.
- Inserting a new statement above an existing one (like adding a guard `if`) won't treat expressions moved into the new statement as stationary just because their line and column coordinates happen to collide.
- Prepending operands to a chained expression (like adding styles to `color.MoveFg + badgeText`) won't invert operand positions across the operator or highlight untouched operands as false moves.
- Move highlights and badges now keep the same color on both sides, even when a statement grows or shrinks as it moves. When a reorder leaves two equally long move groups, the larger block stays together and the smaller move stands on its own.
- Side-by-side view no longer stretches columns across the entire terminal width when diffing files with short lines. On wide and ultrawide monitors, Diffmantic previously split the full screen width evenly between columns, leaving large empty voids between the two panes. Column width is now capped dynamically based on the longest line in the visible diff (with a comfortable minimum of 35 columns), keeping the dual panes closely aligned while still wrapping long lines when needed.
- Line number gutters no longer add extra leading spaces on small files or hunks near the top of large files. Previously, Diffmantic sized gutters based on total lines in the file with a minimum width of 3, leaving awkward spaces on 1-digit and 2-digit line numbers. Gutter widths now size against the highest line number visible in the diff, and wrapped continuation lines and missing counterpart gutters use clean spaces instead of dots.
- Pulling one side of a condition into a variable (like extracting one half of an `||` or `&&`) won't swallow the operator and the new condition into a giant move badge. Only the extracted condition shows as moved, while the operator and new code highlight cleanly as additions and deletions.
- Extracting a closure or local function into a helper won't steal identical statements from untouched functions or show false move.
- Cosmetic formatting and indentation shifts across side-by-side and unified diffs are now handled consistently. Previously, `diffm -f sbs` could expand whole files or structs when a formatter aligned columns, while `-f unified` split re-indented blocks into deletion and insertion hunks. Both modes now treat formatting shifts on unchanged statements as quiet context lines.
- File banners and summary stats no longer count pure formatting shifts as modified lines (`~`) when style changes are hidden, eliminating phantom update counts above empty diff output.
- Comments attached to moved functions or code blocks (like leading doc comments) now highlight in the same move color as the code rather than appearing as unhighlighted white text, and edits made to the comment in transit cleanly promote to a combined move-and-update (`move_update`) highlight.
- Moving a block statement (like an `if` or `for` loop) along with its body now keeps the header, body statements, and enclosing braces in the same move color, rather than splitting the header into a conflicting color.
- Extracting a statement block into a new helper function or inlining a helper back into a caller now preserves move highlights on the closing delimiter, rather than fracturing it into a spurious insert or delete.
- Moving or extracting a run of consecutive statements (like procedural setup code or test steps) into another function now preserves them as moves even without an enclosing loop or block, while repetitive boilerplate like identical assertions still falls back to inserts and deletes.
- Editing or deleting code earlier in a file won't cause similar statements in sibling branches (like `then` vs `else`) to cross-match inverted just because line numbers shifted above them.

### Removed
- Dropped `-p` / `--patch`. Diffmantic is built for reading structural diffs in your terminal, not generating patches for `git apply`. If you need a patch file, use `git diff`.

## [0.14.0] - 2026-10-29

### Added
- Git pager mode: run Diffmantic directly as your Git pager (`git config pager.diff diffm`, `git config pager.log diffm`, or piped `git diff | diffm`). It intercepts patch streams on stdin, pulls the underlying Git blobs into memory, and renders full structural AST diffs while streaming commit logs and author metadata through untouched.
- Auto format switching (`--format auto` or default when unset): automatically picks side-by-side on wide terminals (≥ 120 columns) and switches to unified on narrower screens so code doesn't get squeezed or wrapped.
- Clear parse error fallback indicators: file banners and the first hunk header now badge `[line-diff fallback: parse error]` (or unsupported/mismatched languages) when Tree-sitter runs into syntax errors, and JSON output includes `fallback_reason: "parse_error"` so you know why AST matching was skipped.
- Built-in reference manual and quick help: replaced external roff man pages with an embedded terminal manual (`diffm --help`, `diffm help`) and a single-screen flag overview (`diffm -h`), eliminating man page installation issues across Windows and `go install`.
- Git diff headers in patch mode: patch mode (`-p` / `--patch`) now outputs standard `diff --git`, file mode, and index headers so `git apply` can consume unified diffs directly.
- External diff driver support: `diff.external` now accepts 7 to 9 arguments on file renames and `/dev/null` comparisons (like Lazygit diffing untracked files with `--no-index`).

### Changed
- Dim italic move badges: directional move badges now render in dim italics so they read like subtle hints instead of code tokens, keeping underlines free for in-place edits.
- Contrasting colors for reordered statements: when moving code into a helper, statements that stay in relative order use teal, while reordered or hoisted outliers stand out in contrasting mauve.
- Tab expansion: unwrapped lines in unified diff mode now expand tabs against column stops according to `--tab-width`, while patch mode (`-p`) keeps literal tabs intact for `git apply`.

### Fixed
- Pulling an expression out into an adjacent variable declaration (like `val := ...`) now stays tracked as a clean move instead of falling back to a delete and insert.
- Changing an expression statement into a variable assignment (like `EnsureIndex(root)` turning into `index := EnsureIndex(root)`) now keeps the unchanged expression matched in place.
- Reordering a single statement in a moved block no longer marks the whole block as swapped; Diffmantic keeps the in-order chain grouped and isolates only the reordered statements.
- Splitting compound boolean conditions across statements (like breaking an `if` condition into an `if`/`else-if` chain) won't turn the outer condition into a false move, while extracted clauses stay marked as moves.
- Inverted nested guards wrapping the same body block now match cleanly without flagging unchanged body statements as modified.
- Identical literals across nearby lines now respect statement affinity, stopping them from jumping across statements based purely on line drift.
- Sibling statements sharing boilerplate (like repeated error handling or dispatch branches) won't invert matches or show false cross-branch moves when earlier lines shift.
- Closures and anonymous functions (like Go `func()` literals or JavaScript arrow functions) now act as strict scope boundaries, stopping expressions and local variables from moving across unrelated closures in the same function.
- Quitting `less` early with `q` now cancels background workers immediately and handles closed pipes cleanly without printing "file already closed" write errors.

### Performance
- Directory diffs and multi-file Git diffs now process files concurrently across a worker pool (up to 4 workers), streaming results in order roughly 2–3x faster while keeping memory footprint low.
- Git stream pager mode fetches objects sequentially over a persistent `git cat-file --batch` coprocess, eliminating child process overhead per file.

## [0.13.0] - 2026-10-19

### Added
- Added `-u` shorthand flag for unified diffs (`-f unified`).

### Changed
- Renamed inline diffs to unified (`-f unified`) across the CLI and engine to match standard diff conventions.
- Swapped the destination move badge arrow from `⤹` to `↳` so fonts that lack the curved arrow don't render a tofu box.
- Hid move badges when the source and destination sit within 15 lines of each other. You can already see both on screen side by side, so the extra badge just added clutter.
- Edits inside moved blocks now show up in bold underlined amber instead of matching the move color, making changes inside moved code stand out right away.
- Cleaned up side-by-side file banners by dropping the heavy `━━━` box bars in favor of a clean path and diff stats header.

### Fixed
- Fields inside struct literals and dictionary entries won't cross-match across different collections or steal fields from deleted siblings.
- Nested calls with the same name (like `max(foo(a), max(0, b))`) won't flip identities and scramble argument matches.
- Function calls that wrap callbacks (like `sort.Slice` or `slices.SortStableFunc`) won't match outer calls against inner helper bodies or leave behind stranded `()` moves.
- Moving an init statement (like `if x := ...; cond`) out of a header into an outer block now stays marked as a move instead of falling back to a delete and insert.
- In Go, changing `var x T` to a short variable declaration (`x := ...`) now matches in place instead of showing up as a deleted and re-inserted statement.
- Added or removed trailing commas and semicolons on otherwise untouched lines now highlight as edits instead of getting ignored.
- Highlight spans no longer swallow unmatched `(` or `}` delimiters when merging gaps across edited names.
- Outer containers whose children are all accounted for (like replacing a Rust use list with a path qualifier) won't paint untouched path prefixes or semicolons as edits.
- Trailing comments on lines ending with commas or semicolons now stick to their statement instead of dropping down to the next line.
- Comments anchored to surviving statements now pair up before unanchored text matching runs, so deleted code can't steal comments from surviving blocks.
- Tightened move thresholds for expressions moving between different containers in the same statement, so updated items don't steal pieces from deleted neighbors.
- When a hollow block falls back to a delete and insert, its surviving child statements now get checked against move thresholds individually instead of riding along as ghost moves.
- Swapped or grouped moves that mix multiline and single-line statements now keep the same color across the whole group instead of splitting across teal and mauve.
- Dropping an operand from a chained expression like `(A || B) || C` won't shift inner operators off by one level.
- Duplicate statements in neighboring blocks won't grab matches in the wrong block during early tree matching.
- Statements moved together into a helper function now pair up by assigned variable names, and bare jump statements (`break`, `continue`) in moved loop bodies stay matched.
- Top-down tree matching now prioritizes direct parent similarity over outer loop fallbacks, stopping outer blocks from stealing matches from modified direct parents.
- Re-indented statements match reliably during early line diffing, and single-line statements won't lock into unchanged blocks just because they sit next to a closing brace.

### Performance
- Skipped AST parsing entirely when Git passes identical blob hashes (mode-only changes) or when comparing identical files.

## [0.12.0] - 2026-10-09

### Changed
- Trimmed the move palette down to two alternating colors (teal and mauve) so screens look less busy, leaving bold blue just for hunk headers.
- Multiline moved blocks now default to teal, while swapped lines alternate colors so you can tell them apart.
- Trailing commas, semicolons, and brackets now highlight along with surrounding code edits instead of getting left behind as plain unhighlighted characters.
- Comments stay anchored to the statements they describe. Opening braces won't swallow leading comments anymore, and comments across separate branches or functions won't pair up as edits.

### Fixed
- Edits inside moved blocks now keep the block's move color, while nearby punctuation like commas or dots highlights cleanly as added or removed instead of picking up the move color.
- Hoisted declarations and small statements moved into or out of blocks (or moved together across functions) now stay marked as moves instead of falling back to deletes and inserts.
- Tightened statement boundaries across all supported languages so small tokens can't jump across unrelated statements during heavy refactors.
- Stopped tiny moves from pulling lines apart into giant alignment gaps, and dropped phantom moves on hollow blocks.
- Unchanged code now takes priority over moved blocks during line alignment so it doesn't get pushed into spacer rows.
- Replacing a deleted function at the exact same line position no longer tricks Diffmantic into treating the replacement as unchanged code.
- Wrapping or unwrapping code in loops and blocks now keeps the original statements matched, and changing function calls inside `if` and `else` branches won't break matching for the surrounding block.
- Newly extracted helper calls won't steal matches from an existing call in the same scope.
- Stopped intermediate assignments in moved blocks from pairing up unless they actually share variable names.
- In Go, switching a slice to an array with implicit length (like `[]string` to `[...]string`) now highlights just the brackets and dots, leaving the unchanged type name alone.
- In inline diff mode, lines where whitespace changed just to re-align columns (like struct fields or variable tables) stay as neutral context lines.
- Passing multiline closures into function calls no longer paints untouched comments inside the closure green as additions.

### Performance
- Streamed Git blob lookups in batches, making Git diffs noticeably faster on commits touching lots of files.
- Line alignment is roughly 30% faster on large files (50k+ lines) by looking up unchanged statements with binary search.

## [0.11.0] - 2026-10-02

### Changed
- Child blocks and statements moving together inside a parent block now inherit their parent's move color instead of clashing in alternating colors.
- Directional move badges (`➔ L...`) no longer repeat on every single line inside an already-badged moved block.
- Swapped code now gets distinct color slots. When two statements swap places, each takes a different color so you can tell them apart immediately.
- Breakaway moves keep consistent colors across both sides, even when surrounded by newly inserted or deleted code.

### Fixed
- Surviving statements inside a rewritten or deleted block are now promoted to individual moves instead of vanishing into a generic delete.
- Stopped hollow blocks, loops, and `if` statements from claiming false moves across functions when their entire body was deleted or replaced.
- Stopped boilerplate guards and bare exit blocks (like `{ return }` or `err != nil`) from matching as moves across unrelated functions.
- Relocated statements held only by a lone keyword like `if` or `for` no longer drag across lines as phantom moves when the inner code doesn't match.
- Editing an expression in place (like reordering terms or chained calls) now shows cleanly as an update rather than marking pieces as moved.
- Stopped unrelated variable assignments from pairing up unless they actually share variable names on the left-hand side.
- Lines inside moved blocks now align side-by-side using gap matching, keeping statements and closures aligned without artificial spacer lines.
- Closing braces before `else`, `catch`, or `finally` now align directly with the attached clause instead of jumping down to the end of the statement.
- Unpaired lines in single-column side-by-side view now stay neutral instead of lighting up as red or green edits when lines split.

### Performance
- Batched node cleanup when demoting moves, speeding up post-processing on large refactors.
- Leaner binary size and faster native builds by dropping non-core grammars.

### Removed
- Dropped markup and data formats (HTML, CSS, JSON, YAML, TOML) along with PHP and Ruby to focus Diffmantic strictly on its 10 core languages (Go, Java, JavaScript, TypeScript, TSX, Python, Rust, Zig, C, C++, Lua). Unsupported formats automatically fall back to line diffing.

## [0.10.0] - 2026-09-26

### Added
- Recursive directory diffing (`diffm dir_a dir_b`). Compares two directories file-by-file and streams the diffs straight to your pager. Unchanged and binary files are skipped automatically. Huge thanks to @ParthVitnor in #180, Diffmantic's very first contributor!
- Full-width view for one-sided changes in side-by-side mode. Files or hunks that are purely added or purely deleted now take up the whole terminal instead of squeezing into cramped half-screen columns. Mixed edits stay in the 50/50 dual-column view.
- Added `--force-sbs` flag if you prefer strict 50/50 split columns even for pure additions or deletions.
- Distinct colors for separate moves. When code moves around or swaps places in the same file, Diffmantic cycles through teal, mauve, and sapphire so you can tell which moved block belongs where. The destination badges match the colors too.
- Better move detection inside `switch`, `case`, and pattern-matching blocks. Moving code into or between case arms now shows up as a move instead of getting split into a delete and insert.

### Changed
- Move badges (`[L...]`) in side-by-side mode now dock at the end of wrapped lines instead of sticking to the first line.
- Dropped the split divider lines (`─── ··· ───`) between hunks in side-by-side mode for a cleaner look.

### Fixed
- Stopped small helpers and field lookups from showing up as moves when inlining or extracting a variable. Big expressions still show as moved, but tiny shared calls now cleanly show as deletes and inserts instead of creating distracting color mismatches.
- Stopped small snippets, bare `return` statements, and boilerplate guards from falsely matching as moves across unrelated functions far apart in the file.
- Stopped deleted `if` conditions from pairing with surviving code when the inner block was completely rewritten or matched elsewhere.
- Kept function signatures (parameters and return types) bound to their own function during refactors instead of letting extracted helpers steal them.
- Fixed code appearing later in a file stealing move matches from earlier code when both blocks were the same size.
- Stopped standalone operators, keywords, and punctuation from jumping across blocks as phantom moves.
- Better matching for JSX attributes. Shared attributes like `className` now match their actual element instead of pairing with neighboring tags.
- Stopped move badges and headers from showing up on JSX tags that were simply added or deleted.
- Fixed JSX expressions wrapped in `{...}` losing their structure when diffed.
- Removed phantom highlight boxes around moved lines that end with a semicolon.
- Fixed ghost move highlights showing up inside code whose outer block already fell back to a regular delete and insert.
- Fixed false red deletion highlights when multiple lines are collapsed into one. Unchanged text now stays neutral while line numbers show lines were removed.
- Fixed closing brackets and delimiter lines in inline diffs collapsing into unchanged context when surrounded by changes.
- Fixed nested highlights (like an edit inside a moved block) overlapping and glitching terminal colors.

## [0.9.0] - 2026-09-19

### Added
- Side-by-side diff renderer (`-f side-by-side` / `-f sbs`). Diffmantic streams side-by-side output directly through your pager (`$PAGER`, `less`, or `more`) without buffering delays.
- Support for Git external diff drivers (`git -c diff.external=diffm diff` or `git config diff.external diffm`), letting you use Diffmantic as Git's global diff tool.
- On-the-fly streaming for Git diffs and revisions. Changes render concurrently file-by-file instead of buffering the entire repository diff in memory first.
- Unix manual pages (`diffm.1` and `diffmantic.1`) for command documentation directly in your terminal via `man diffm`.
- Move destination badges (`[L...]`) rendered in move-teal on moved blocks and declarations, making it obvious where code moved.
- Configuration through standard environment variables (`DIFFM_FORMAT`, `DIFFM_TAB_WIDTH`, `DIFFM_IGNORE_COMMENTS`, `DIFFM_PARSE_ERROR_LIMIT`, `DIFFM_SIZE_LIMIT`, `DIFFM_LINE_LIMIT`, `DIFFM_NO_PAGER`).
- Added `--line-limit` flag to set the maximum line count (default 10,000) for AST parsing before falling back to line diffing.
- Added `--textconv` flag to run external text conversion filters when diffing binary files configured in Git.
- Shell tab completion for `--format` and `--color` flags.

### Changed
- Side-by-side (`sbs`) is now the default diff format everywhere. Running `diffm` without `-f` prints a side-by-side diff through your terminal pager.
- Replaced YAML config files (`~/.config/diffmantic/config.yml`) with zero-dependency `DIFFM_*` environment variables for simpler shell scripts and CI.

### Fixed
- Collapsed noisy nested move highlights into outermost containers, preventing inner tokens from rendering as fragmented "tag soup".
- Absorbed list commas (`,`) in argument lists, parameter lists, and array literals so delimiter punctuation highlights with surrounding changes instead of being left behind.
- Fixed closing brackets on indexed expressions (like Python subscripts `obj[...]`) picking up false move highlights.
- Contiguous deletions and insertions now group into clean replacement blocks instead of alternating back and forth between single lines.
- Misplaced flags passed after the `--` positional delimiter (like `diffm a b -- -f json`) now trigger a clear error message explaining flag placement.
- Stopped exit calls (like `os.Exit` or `panic`) and boilerplate guards from falsely matching as moves across unrelated functions.

### Performance
- Faster, cleaner line alignment on large files with heavy edits. Uses affine gap costs to keep matched code blocks aligned side-by-side without artificial zipper gaps.
- Unified structural move scoring into a single pass, speeding up matching on large refactors.

## [0.8.0] - 2026-09-15

### Added
- Added `--wrap` and `--wrap-width` flags for inline diffs. Long lines wrap to your terminal width with text staying aligned behind the gutter. Wrapping stays off in `-p/--patch` mode so patches still apply cleanly.
- Added `--tab-width` flag (and `tab_width` in config) so tabs render at the width you want.
- Added `--parse-tree` and `--cst` flags to inspect the AST or concrete syntax tree for any file, making it easy to see how Diffmantic parses your code.
- Added dedicated container matching for data and markup formats (JSON, YAML, TOML, HTML, CSS). Keys match in O(N) time, and renamed keys are distinguished from changed values.

### Changed
- Inline diff is now the default output everywhere. Running `diffm` without `-f` prints an inline diff through your pager (`$PAGER`, `less`, or `more`).
- Switched to the native Tree-sitter C runtime with all 18 grammars statically linked into the binary. You don't need any external tools or package managers installed, and parsing runs up to 8.5x faster.
- Raised the large-file threshold from 400 KB to 1 MB (with a 10,000-line cap) before falling back to line diffing.
- Weighted line diffing to prioritize real code over blank lines and lone brackets when finding hunk matches.
- Change hunks now settle on blank lines and closing brackets where possible, so diffs break naturally like paragraphs.

### Fixed
- Fixed uncolored member connectors (`.`, `->`, `::`) and sequence commas when calling methods or changing fields (like `obj.field` or `std::vector`). The connector punctuation now highlights with the rest of the change.
- Fixed unhighlighted closing brackets (`)`, `]`, `}`) when their enclosing block was added or removed.
- Fixed trailing closing parentheses being left behind when an opening paren was part of a change (like `.map(&:strip)`).
- Stopped small expressions and tokens from falsely matching across different functions or scopes. Cross-scope shifts now cleanly show as a delete and an insert.
- Prevented stationary sibling blocks from accidentally stealing outer container wrappers from neighboring code.
- Cleaned up noisy move highlights when wrapping existing code in a new block or container. Surviving inner code no longer shows as moved.
- Gated function call matching on shared names or arguments so unrelated calls aren't paired together.

### Removed
- Removed the interactive fullscreen viewer (`-f tui`). Use `-f inline` with the pager instead.
- Removed `-t`/`--theme`, custom YAML themes, and the `themes/` config folder. Output now uses a clean 16-color palette that works out of the box in any light or dark terminal.

## [0.7.0] - 2026-09-03

### Added
- Added a dedicated comment diffing pipeline (`internal/comments`) that diffs single-line and multiline comments alongside AST matching (PR #124).
- Added `-C` / `--ignore-comments` flag to skip comment diffing when you only care about code logic changes (PR #124).
- Added `comments` grammar rules across supported languages so Tree-sitter identifies comment node types accurately (PR #124).
- Added an AST-aware inline diff renderer (`-f inline` or `-p`/`--patch`) with syntax highlighting, hunk headers, and terminal pager support (PR #138).
- Unified CLI commands: combined file and git diffing under `diffm` with automatic routing for revisions and file paths, plus support for `~/.config/diffmantic/config.yml` (PR #133).
- Added Catppuccin Mocha (dark) and Latte (light) themes with auto terminal background detection and custom YAML theme support (PR #131).
- Added an interactive hover popover in the TUI to inspect AST node types and action details on the fly (PR #132).
- Added rule-driven aliasing for ternary (`? :`), Elvis (`?:`), and try/catch operators across supported languages (PR #137).

### Changed
- Preserved in-place updates for modified operators (like changing `==` to `!=`, `<` to `<=`, or `+=` to `-=`) instead of splitting them into noisy delete and insert pairs (PR #139).
- Suppressed redundant outer wrapper actions when inner code moves, cutting duplicate highlight boxes and phantom move annotations (PR #136).
- Migrated language rule definitions to native Go static declarations for faster startup and zero registry overhead (PR #134, #135).

### Fixed
- Fixed noisy whole-block delete/insert actions on multiline docstrings by running line-level diffs inside comment blocks (PR #124).
- Fixed comments falsely matching similar comments in other functions or branches by locking comment matching to their enclosing scope (PR #124).
- Fixed small subtrees matching across unrelated scopes in TopDown diffing (PR #126).
- Restricted keyword tagging to terminal leaf nodes and anchored stationary containers during recovery (PR #127).
- Fixed multiline comment continuity in sequence line alignment (PR #129).
- Preserved outer container peer matching in BottomUp candidate selection (PR #125).

### Performance
- Ran comment extraction and diffing concurrently with Tree-sitter parsing and AST matching, keeping comment diffing overhead near zero wall-clock time (PR #124).

## [0.6.0] - 2026-08-21

### Added
- Added rule-driven `identifiers` configuration across 13 languages to support language-specific identifier and declaration symbol matching (such as PHP variable names, Ruby constants, and C++ operator names) (PR #107).
- Added rule-driven `equivalent_types` cross-construct matching across 14 languages to pair related AST nodes (such as standard function declarations and arrow functions) during refactorings (PR #105).
- Added scalar type equivalence (`plain_scalar`, `double_quote_scalar`, `single_quote_scalar`) to YAML rules with quote-insensitive literal comparison in Zhang-Shasha recovery (PR #123).
- Added `--ui` and `--full` flags for JSON output. `--ui` returns side-by-side line alignment and inline highlight spans without the AST action tree, while `--full` includes both.
- Added `left_highlights` and `right_highlights` to the JSON output so editor plugins and frontends can render inline diff highlights directly.

### Changed
- Switched line alignment and highlight spans to compact JSON tuples (`[left_line, right_line]` and `[line, start_col, end_col, action]`), cutting UI payload sizes by over 70%.
- Cleaned up noisy edit scripts by pruning redundant scaffolding moves, inserts, and deletes under active parent containers (PR #119).
- Improved `TopDown` candidate matching to break ties between identical subtrees using two-level parent lineage and ancestor pair keys (PR #119).
- Bumped the minimum Go requirement in `go.mod` to Go 1.26.

### Fixed
- Fixed a cache collision bug in Git status mode where partially staged files shared the same diff cache entry between staged and unstaged views (PR #106).
- Fixed TUI highlight collisions where outer container actions overwrote inner moved or updated expressions, prioritizing smaller AST nodes for character-level highlights (PR #120).
- Fixed highlight span merging dropping nested and start-coaligned sub-spans under multiline containers (PR #120).
- Fixed an issue where keywords (like `if`, `then`, or type specifiers) were stolen or marked as moved across adjacent variable declarations and `if/else` clauses.
- Fixed false-positive matches between deleted and surviving variables when expressions have the exact same shape.
- Fixed YAML scalar label loss during AST construction by including scalar types (plain, string, single-quote, and double-quote scalars) in string literal classifications (PR #122).
- Cleaned up AST diff noise by marking YAML flow wrappers (`flow_node`, `flow_pair`) as scaffolding and flattening Ruby regular expressions into atomic literals (PR #122).
- Fixed cross-role node matching by enforcing key-value pair role compatibility in Bottom-Up candidate selection, unmatched leaf matching, and recovery (PR #123).

### Performance
- Compiled Tree-sitter AST transformation rules into O(1) hash sets and cached rule pointers, eliminating repeated slice scans and struct copies on every AST node (PR #118).
- Sped up declaration matching across files with many functions or components, cutting matching time by up to 20% on large refactors (PR #108).
- Made Git diff computations run asynchronously during status refresh in the TUI, preventing UI freezes while background diffs compute (PR #106).

## [0.5.0] - 2026-08-15

### Added
- Completed support for all 16 target languages and formats: Go, Java, JavaScript, TypeScript, JSX, TSX, Python, Rust, Zig, C, C++, PHP, Ruby, JSON, YAML, TOML, HTML, CSS, and Lua with 100+ golden integration test fixtures.
- Added order-insensitive container node matching (`unordered`) for JSON objects, YAML mappings, TOML tables, HTML start tags, CSS selectors, Python dictionaries/sets, and Ruby hashes (PR #90).
- Added key-value pair value container and key-name affinity matching across dictionary and map entries (PR #91).
- Added native keyword container mapping (`keywords`) in parent containers, eliminating cross-scope keyword stealing (PR #85).
- Added multi-line scalar and literal flattening (`flattened`) for multi-line strings, text blocks, comments, and doc comments across languages.
- Added 400 KB file size safety limit with automatic fallback to line diffing on large source files (PR #70).
- Added dynamic worker concurrency throttling in TUI Git status precomputation to keep memory usage under 1.8 GB (PR #72).
- Added Action Inspector panel, change indicators, edge chevrons, and jump keys (`n`, `N`, `[`, `]`) to the TUI viewer (PR #79).

### Changed
- Shifted structural punctuation marks to ignored rules in language rule files so formatting changes do not pollute diff output (PR #83).
- Updated production build configuration to embed the 16 core target languages using selective build tags (`grammar_subset`), reducing binary size to 13.06 MB (-55.2%).
- Upgraded Tree-sitter core dependency from `gotreesitter` v0.48.1 to v0.50.1 (PR #97).

### Fixed
- Fixed large-distance line jumping during LineDiff DP backtracking on repeated token patterns.
- Fixed container node matching in Bottom-Up phase with container tag-name affinity for HTML and XML elements.
- Fixed unaligned line pair gaps by coalescing unaligned deletion and insertion rows in the alignment grid (PR #81).

### Performance
- Parallelized AST parsing (File A and File B) and line group partitioning concurrently using goroutines (PR #96), reducing full pipeline latency by ~20.5% suite-wide.
- Rewrote Chawathe edit script child alignment with direct O(1) parent pointer checks (PR #56), cutting edit script execution time by 19.84% (geometric mean) and reducing heap allocations by 33.89%.
- Accelerated engine performance across large 10,000-line fixtures (PR #74), achieving a 36.0% overall execution time drop (2,098 ms down to 1,333 ms geomean) and cutting heap memory by 635 MB.
- Compacted AST nodes into root-owned flat arrays in `ASTIndex` (PR #55), reducing `BenchmarkMatch` execution time by 17.34% (geometric mean) and memory by 11.12%.
- Reduced compiled binary size from 29.12 MB down to 13.06 MB, achieving a 55.2% size reduction using selective build tags (`grammar_subset`) and symbol stripping flags (`-ldflags="-s -w" -trimpath`).

### Security
- Updated build and dependency configurations to enforce trimmed paths and stripped symbols in production executables.

## [0.4.0] - 2026-08-06

### Added
- Added Universal LineDiff engine with Matsumoto line group partitioning for line-level diffing on unstructured text and fallback cases (PR #46), cutting large diff latency by 42.17% (geometric mean) and saving 43.04% RAM (~48.7 MB per diff).
- Added compact AST Arena index (`ASTIndex`) storing pre-order and post-order node IDs in flat arrays for O(1) subtree containment checks.
- Added Zhang-Shasha tree edit distance recovery for exact alignment of small unmatched subtrees.
- Added automated path-aware benchmarking workflow for pull requests.

### Changed
- Updated Tree-sitter core dependency from `gotreesitter` v0.16.0 to v0.48.1.

### Fixed
- Fixed memory thrashing during line alignment on 14,000-line files by trimming unchanged prefixes and suffixes before running LCS dynamic programming (PR #51), cutting suite execution time by 17.57% (geometric mean) and memory by 12.32%.

### Performance
- Accelerated `TopDown` candidate matching by pre-computing similarity metrics once per candidate pair and indexing height buckets with 64-bit subtree hashes. On a single 4,042-line Rust file (`rust_expr_call_precedence`), candidate sort time dropped from 9.30 seconds to 85.8 microseconds (108,000x sort speedup) and overall diff time dropped by 5.3x.
- Accelerated `BottomUp` candidate matching by walking mapped ancestor chains instead of scanning all target nodes, speeding up BottomUp execution by 6.9x.
- Accelerated leaf node matching with type and label hash maps alongside similarity memoization (PR #48), cutting suite execution time by 5.31% (geomean) and dropping peak leaf matching time on a single 500 KB file (`eval.lua`) from 1 minute 47 seconds to 65 milliseconds (2,000x peak speedup).
- Accelerated line alignment serialization by trimming unchanged prefix and suffix runs (PR #51), reducing matrix memory allocations by 20,000x and speeding up peak serialization on a single 14,000-line file from 1.9 seconds to 2.7 milliseconds (700x peak speedup).

### Security
- Updated Tree-sitter dependency to patch upstream parsing vulnerabilities.

## [0.3.0] - 2026-07-31

### Added
- Added revision diffing support so users can diff git commits directly with commands like `diffm HEAD~1 HEAD`.
- Added path filtering support in Git diff mode.
- Added automated Homebrew tap updates to the release pipeline.

### Changed
- Refactored core engine helpers to use Go standard library `slices` and `maps` packages, removing over 1,000 lines of custom helper code.

### Fixed
- Fixed noise from structural delimiters like parentheses, brackets, and braces through delimiter aliasing and post-processing punctuation filtering.
- Fixed crashes on merge conflict files by adding fallback line-diff handling.

### Performance
- Reduced engine memory overhead by eliminating custom helper slice allocations in favor of Go standard library primitives.

### Security
- Verified safe handling of untrusted diff inputs and revision specifications.

## [0.2.0] - 2026-07-26

### Added
- Added interactive terminal user interface built with Bubbletea, Lipgloss, and Bubbles.
- Added interactive Git status mode with file tree navigation, file staging (`s`), unstaging (`u`), and inline commit capability (`c`).
- Added Action Inspector panel (`i` key) displaying detailed AST edit action data for active lines.
- Added syntax highlighting powered by Tree-sitter query highlights with Catppuccin Mocha color palette.
- Added code folding for unchanged blocks while retaining surrounding context lines.
- Added side-by-side line alignment grid syncing matching AST nodes across left and right panes.
- Added navigation controls including vim movement keys, search, viewport centering (`z.`, `zt`, `zb`), and modal help window (`?`).
- Added function declaration matching by receiver type and function name.

### Changed
- Updated CLI display output to launch interactive TUI mode by default when running in a terminal.

### Fixed
- Fixed scroll alignment bugs during side-by-side rendering in narrow terminal windows.

### Performance
- Optimized TUI view rendering by caching highlighted line spans across redraw cycles.

### Security
- Verified terminal escape sequence handling to prevent terminal injection.

## [0.1.0] - 2026-07-14

### Added
- Created core structural AST diffing engine in Go using Tree-sitter.
- Added two-pass tree matching pipeline with `TopDown` height-bucket matching and `BottomUp` subtree similarity matching.
- Added Chawathe edit script generator producing atomic Insert, Delete, Move, and Update actions.
- Added post-processing step to collapse redundant child actions into single block operations.
- Added AST language parser rules for Go, Python, JavaScript, and TypeScript.
- Created `diffm` CLI entry point with versioned JSON v1 schema output support.
- Added initial release workflow configuration with GoReleaser.

### Changed
- Initial public release of Diffmantic structural diff engine.

### Fixed
- Initial release.

### Performance
- Initial baseline engine implementation.

### Security
- Initial baseline release security check.

[Unreleased]: https://github.com/HarshK97/diffmantic/compare/v0.20.0...HEAD
[0.20.0]: https://github.com/HarshK97/diffmantic/compare/v0.19.0...v0.20.0
[0.19.0]: https://github.com/HarshK97/diffmantic/compare/v0.18.0...v0.19.0
[0.18.0]: https://github.com/HarshK97/diffmantic/compare/v0.17.0...v0.18.0
[0.17.0]: https://github.com/HarshK97/diffmantic/compare/v0.16.0...v0.17.0
[0.16.0]: https://github.com/HarshK97/diffmantic/compare/v0.15.0...v0.16.0
[0.15.0]: https://github.com/HarshK97/diffmantic/compare/v0.14.0...v0.15.0
[0.14.0]: https://github.com/HarshK97/diffmantic/compare/v0.13.0...v0.14.0
[0.13.0]: https://github.com/HarshK97/diffmantic/compare/v0.12.0...v0.13.0
[0.12.0]: https://github.com/HarshK97/diffmantic/compare/v0.11.0...v0.12.0
[0.11.0]: https://github.com/HarshK97/diffmantic/compare/v0.10.0...v0.11.0
[0.10.0]: https://github.com/HarshK97/diffmantic/compare/v0.9.0...v0.10.0
[0.9.0]: https://github.com/HarshK97/diffmantic/compare/v0.8.0...v0.9.0
[0.8.0]: https://github.com/HarshK97/diffmantic/compare/v0.7.0...v0.8.0
[0.7.0]: https://github.com/HarshK97/diffmantic/compare/v0.6.0...v0.7.0
[0.6.0]: https://github.com/HarshK97/diffmantic/compare/v0.5.0...v0.6.0
[0.5.0]: https://github.com/HarshK97/diffmantic/compare/v0.4.0...v0.5.0
[0.4.0]: https://github.com/HarshK97/diffmantic/compare/v0.3.0...v0.4.0
[0.3.0]: https://github.com/HarshK97/diffmantic/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/HarshK97/diffmantic/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/HarshK97/diffmantic/releases/tag/v0.1.0
