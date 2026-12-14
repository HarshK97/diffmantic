<div align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/logo-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="assets/logo-light.svg">
    <img alt="diffmantic" src="assets/logo-light.svg" width="320">
  </picture>
  <p>
    <strong>A structural AST diff engine that understands code movement and in-place changes.</strong>
  </p>
  <p>
    <a href="https://github.com/HarshK97/diffmantic/actions/workflows/ci.yml"><img src="https://github.com/HarshK97/diffmantic/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
    <a href="https://github.com/HarshK97/diffmantic/releases/latest"><img src="https://img.shields.io/github/v/release/HarshK97/diffmantic?label=release" alt="Latest Release"></a>
    <a href="https://github.com/HarshK97/diffmantic/blob/main/LICENSE"><img src="https://img.shields.io/github/license/HarshK97/diffmantic" alt="License: MIT"></a>
    <a href="https://github.com/HarshK97/diffmantic/blob/main/go.mod"><img src="https://img.shields.io/badge/Go-1.25+-00ADD8?logo=go&logoColor=white" alt="Go Version"></a>
  </p>
  <p>
    <a href="https://diffmantic.pages.dev/"><strong>Read the Manual &rarr;</strong></a>
  </p>
</div>

---

<p align="center">
  <img src="assets/demo.png" alt="diffmantic structural diff demo">
</p>

---

`diffmantic` (`diffm`) is a structural diff tool powered by [Tree-sitter](https://tree-sitter.github.io/). Instead of showing a moved function as a full delete and re-add, it tracks structural movement separately from in-place edits, diffs comments and strings at the word level, and highlights exact AST node changes.

**Color key:** **Green** insert · **Red** delete · **Yellow** in-place update · **Cyan / Magenta** moved code.

## Installation

```bash
# Install script (Linux / macOS)
curl -fsSL https://raw.githubusercontent.com/HarshK97/diffmantic/main/install.sh | sh
```

This installs the `diffm` binary to `~/.local/bin` (auto-detecting OS/arch and verifying the SHA256 checksum). Make sure `~/.local/bin` is in your `$PATH`.

### Homebrew

```bash
# Homebrew
brew install HarshK97/tap/diffmantic
```

For custom install directories, pinning a version, prebuilt binaries, building from source (Go 1.25+ and a C compiler), or uninstalling, see [Installation](https://diffmantic.pages.dev/manual/installation.html).

## Quick Start

```bash
diffm                         # Unstaged changes in a Git repo
diffm before.go after.go      # Side-by-side (>=120 cols) or unified (<120 cols)
diffm dir-a/ dir-b/           # Recursive directory diff in one pager session
git config --global pager.diff diffm   # Use diffm as your Git pager
git diff | diffm              # Or pipe any Git patch stream directly
```

Full documentation is in [the manual](https://diffmantic.pages.dev/manual/quick-start.html) and `diffm --help` ([CLI Flags & Environment](https://diffmantic.pages.dev/manual/cli-flags.html), [Output Formats](https://diffmantic.pages.dev/manual/output-formats.html), [Git Mode](https://diffmantic.pages.dev/manual/git-mode.html), [Git Integration](https://diffmantic.pages.dev/manual/git-integration.html)).

## Examples

### Move detection and inline edits

![Screenshot of diffmantic move and inline rename in Go](assets/example_move.png)

Moved functions and blocks are tracked in cyan/magenta with directional line badges (`→ L3`, `↳ L13`), while renames and edits inside the moved code stay highlighted in yellow.

### Reformatting and expression splits

![Screenshot of diffmantic reformatting in TypeScript](assets/example_reformat.png)

Because matching happens on the AST rather than lines, splitting a call across multiple lines keeps unchanged nodes quiet and highlights only the actual edits.

### Unified and hybrid layouts

![Screenshot of diffmantic unified diff in Python](assets/example_unified.png)

Use `-f auto` (default) to switch between side-by-side (with full-width hybrid hunks) and unified (`-u`) based on terminal width, or pass `-u` explicitly.

### Git integration

![Screenshot of diffmantic in Git mode with Rust](assets/example_git.png)

Run `diffm` directly inside any repository or wire it into `pager.diff`, `pager.show`, and `pager.log` for full AST diffs across `git diff`, `git show`, and `git log -p`.

## Supported Languages

`diffmantic` bundles native Tree-sitter grammars for **10 core languages** across **11 grammars**: Go, Java, JavaScript/JSX, TypeScript, TSX, Python, Rust, Zig, C, C++, and Lua.

Go, Rust, and TypeScript/TSX have seen the most real-world testing so far. The rest have full rule sets and test coverage, just fewer real repos thrown at them yet. If you hit an odd move or highlight, please open an issue.

Unsupported files and mismatched extensions automatically fall back to a weighted line diff. See [Supported Languages](https://diffmantic.pages.dev/manual/supported-languages.html) for the full extension list.

## Non-goals

- **POSIX patch generation:** `diffmantic` is built strictly for human diff comprehension, not `git apply` or `patch`. Use `git diff` or `diff` when you need an applyable patch.
- **3-way merging:** AST-aware merging is out of scope.

## FAQ

Questions on parse error tolerances, automatic line-diff fallbacks, suppressed whitespace shifts, merge conflicts, or JSON output are covered in [the FAQ](https://diffmantic.pages.dev/manual/faq.html).

## Editor Integrations

### Neovim

[diffmantic.nvim](https://github.com/HarshK97/diffmantic.nvim) is the Neovim plugin that started this whole project. It currently ships with its own embedded alpha engine and is being migrated to use the `diffm` CLI as its backend via JSON output (see [Editors](https://diffmantic.pages.dev/manual/editors.html)).

### VS Code

Planned. `diffm -f json` (`--ui`, `--full`) already outputs a stable `v1` schema with AST actions, line alignment, and character highlight spans for editor backends (see [JSON Schema](https://diffmantic.pages.dev/manual/json-schema.html)).

## License

MIT. See [LICENSE](LICENSE).

## Acknowledgements

The engine is based on foundational research in AST differencing, tree edit distance, and edit script generation:

- [GumTree: A Complete Approach for AST Differencing](https://hal.science/hal-04855170v1/file/GumTree_simple__fine_grained__accurate_and_scalable_source_differencing.pdf), Falleri et al.
- [Beyond GumTree: A Hybrid Approach to Generate Edit Scripts](https://www.researchgate.net/publication/335498580_Beyond_GumTree_A_Hybrid_Approach_to_Generate_Edit_Scripts), Junnosuke Matsumoto, Yoshiki Higo, and Shinji Kusumoto (MSR, 2019).
- [Simple Fast Algorithms for the Editing Distance Between Trees and Related Problems](https://doi.org/10.1137/0218082), Kaizhong Zhang and Dennis Shasha (SIAM Journal on Computing, 1989).
- [Change Detection in Hierarchically Structured Information](https://doi.org/10.1145/235968.235970), Sudarshan S. Chawathe, Anand Rajaraman, Hector Garcia-Molina, and Jennifer Widom (ACM SIGMOD, 1996).
- [GumTree GitHub Repository](https://github.com/GumTreeDiff/gumtree)
