---
title: Installation
description: Install diffm via the install script, Homebrew, prebuilt binaries, or from source.
---

# Installation

## Install script (recommended)

```shell
curl -fsSL https://raw.githubusercontent.com/HarshK97/diffmantic/main/install.sh | sh
```

This detects your OS and architecture, downloads the matching binary from [GitHub Releases](https://github.com/HarshK97/diffmantic/releases), verifies its SHA256 checksum, and installs `diffm` to `~/.local/bin`. Make sure `~/.local/bin` is in your `$PATH`.

You can customize the target directory or pin a specific version:

```shell
# Install to a custom directory
curl -fsSL https://raw.githubusercontent.com/HarshK97/diffmantic/main/install.sh \
  | sh -s -- --dir=/usr/local/bin

# Install a specific release
curl -fsSL https://raw.githubusercontent.com/HarshK97/diffmantic/main/install.sh \
  | sh -s -- --version=v0.18.0
```

## Homebrew

```shell
brew install HarshK97/tap/diffmantic
```

## Prebuilt binaries

Prebuilt archives for Linux, macOS, and Windows (`amd64` and `arm64`) are available on the [GitHub Releases](https://github.com/HarshK97/diffmantic/releases) page.

Download the archive for your platform, extract it, and place `diffm` somewhere on your `$PATH`.

## Build from source

Building from source requires **Go 1.26+** and a **C compiler** (`gcc` or `clang`) for the native Tree-sitter bridge.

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
