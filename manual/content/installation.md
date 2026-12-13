---
title: Installation
description: Install diffm via the install script, Homebrew, prebuilt binaries, or from source.
---

# Installation

## Install script (recommended)

```shell
curl -fsSL https://raw.githubusercontent.com/HarshK97/diffmantic/main/install.sh | sh
```

This detects your OS and architecture, downloads the matching binary from [GitHub Releases](https://github.com/HarshK97/diffmantic/releases), verifies its SHA256 checksum, and installs `diffm` to the first configured location: `$DIFFM_INSTALL_DIR`, `$XDG_BIN_HOME`, `$XDG_DATA_HOME/../bin`, or `~/.local/bin` by default. If the install directory isn't on your `$PATH` yet, the script prints the `export PATH` line to add to your shell profile.

You can customize the target directory or pin a specific version:

```shell
# Install to a custom directory
curl -fsSL https://raw.githubusercontent.com/HarshK97/diffmantic/main/install.sh \
  | sh -s -- --dir=/usr/local/bin

# Install a specific release
curl -fsSL https://raw.githubusercontent.com/HarshK97/diffmantic/main/install.sh \
  | sh -s -- --version={{.Version}}
```

## Homebrew

```shell
brew install HarshK97/tap/diffmantic
```

## Prebuilt binaries

Prebuilt archives for Linux (`amd64`, `arm64`), macOS (`amd64`, `arm64`), and Windows (`amd64`) are available on the [GitHub Releases](https://github.com/HarshK97/diffmantic/releases) page.

- **Linux / macOS**: Extract the archive and move `diffm` to a directory on your `$PATH` (such as `~/.local/bin` or `/usr/local/bin`).
- **Windows**: Download the Windows `.zip` archive, extract `diffm.exe` to a folder (for example `%LOCALAPPDATA%\Programs\diffm\`), and add that folder to your user `Path` environment variable.

## Build from source

Building from source requires **Go 1.25+**, a **C compiler** (`gcc` or `clang`), **git**, and **ar** for the native Tree-sitter bridge.

```shell
git clone https://github.com/HarshK97/diffmantic.git
cd diffmantic

# Build the diffm binary in the repo root
make build

# Install the binary (defaults to ~/.local/bin)
make install
```

## Verify the install

Check that `diffm` is on your `$PATH`:

```shell
diffm --version
```

## Uninstall

Remove the binary (or uninstall via Homebrew) and, if configured, unset Git pager integration:

```shell
# If installed via install.sh or make install
rm -f ~/.local/bin/diffm

# If installed via Homebrew
brew uninstall diffmantic
```
