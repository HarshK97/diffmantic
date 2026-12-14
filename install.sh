#!/bin/sh
set -eu

# Diffmantic Installer Script
# Usage:
#   curl --proto '=https' --tlsv1.2 -fsSL https://raw.githubusercontent.com/HarshK97/diffmantic/main/install.sh | sh
#   curl --proto '=https' --tlsv1.2 -fsSL https://raw.githubusercontent.com/HarshK97/diffmantic/main/install.sh | sh -s -- --dir="$HOME/.local/bin"

OWNER="HarshK97"
REPO="diffmantic"
BINARY_NAME="diffm"

INSTALL_DIR=""
VERSION=""
VERIFY_CHECKSUM=1
TEMP_DIR=""
STAGE_BIN=""

cleanup() {
  if [ -n "$STAGE_BIN" ] && [ -f "$STAGE_BIN" ]; then
    rm -f "$STAGE_BIN"
  fi
  STAGE_BIN=""
  if [ -n "$TEMP_DIR" ] && [ -d "$TEMP_DIR" ]; then
    rm -rf "$TEMP_DIR"
  fi
  TEMP_DIR=""
}
trap cleanup EXIT
trap 'cleanup; exit 130' INT
trap 'cleanup; exit 143' TERM

usage() {
  cat <<EOF
Usage: $0 [--dir <path>] [--version <version>] [--no-verify] [-h|--help]

Options:
  --dir=<path>, --dir <path>          Install directory (default: ~/.local/bin)
  --version=<ver>, --version <ver>    Release version to install (default: latest)
  --no-verify                         Skip SHA256 checksum verification
  -h, --help                          Show this help message
EOF
}

need_cmd() {
  if ! command -v "$1" >/dev/null 2>&1; then
    echo "Error: Required command '$1' not found." >&2
    exit 1
  fi
}

require_arg() {
  if [ -z "$2" ]; then
    echo "Error: Option '$1' requires a non-empty value." >&2
    exit 1
  fi
}

while [ $# -gt 0 ]; do
  case "$1" in
    --dir=*)
      INSTALL_DIR="${1#*=}"
      require_arg "--dir" "$INSTALL_DIR"
      ;;
    --dir)
      [ $# -ge 2 ] || { echo "Error: Option '--dir' requires a value." >&2; exit 1; }
      INSTALL_DIR="$2"
      require_arg "--dir" "$INSTALL_DIR"
      shift
      ;;
    --version=*)
      VERSION="${1#*=}"
      require_arg "--version" "$VERSION"
      ;;
    --version)
      [ $# -ge 2 ] || { echo "Error: Option '--version' requires a value." >&2; exit 1; }
      VERSION="$2"
      require_arg "--version" "$VERSION"
      shift
      ;;
    --no-verify)
      VERIFY_CHECKSUM=0
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      echo "Error: Unrecognized option '$1'" >&2
      usage >&2
      exit 1
      ;;
  esac
  shift
done

need_cmd curl
need_cmd uname
need_cmd mktemp
need_cmd awk
need_cmd tr

if [ -z "$INSTALL_DIR" ]; then
  if [ -n "${DIFFM_INSTALL_DIR:-}" ]; then
    INSTALL_DIR="$DIFFM_INSTALL_DIR"
  elif [ -n "${XDG_BIN_HOME:-}" ]; then
    INSTALL_DIR="$XDG_BIN_HOME"
  elif [ -n "${XDG_DATA_HOME:-}" ]; then
    INSTALL_DIR="$(dirname "$XDG_DATA_HOME")/bin"
  elif [ -n "${HOME:-}" ]; then
    INSTALL_DIR="$HOME/.local/bin"
  else
    echo "Error: Could not determine install directory (HOME is unset); pass --dir <path> or set DIFFM_INSTALL_DIR." >&2
    exit 1
  fi
fi

# Normalize trailing slash (keep "/" intact)
while [ "$INSTALL_DIR" != "/" ] && [ "${INSTALL_DIR%/}" != "$INSTALL_DIR" ]; do
  INSTALL_DIR="${INSTALL_DIR%/}"
done

# Detect OS
OS=$(uname -s | tr '[:upper:]' '[:lower:]')
case "$OS" in
  darwin)               TARGET_OS="darwin" ;;
  linux)                TARGET_OS="linux" ;;
  msys*|mingw*|cygwin*) TARGET_OS="windows" ;;
  *)
    echo "Error: Unsupported operating system: $OS" >&2
    exit 1
    ;;
esac

# Detect Architecture
ARCH=$(uname -m | tr '[:upper:]' '[:lower:]')
case "$ARCH" in
  x86_64|amd64)  TARGET_ARCH="amd64" ;;
  arm64|aarch64) TARGET_ARCH="arm64" ;;
  *)
    echo "Error: Unsupported CPU architecture: $ARCH" >&2
    exit 1
    ;;
esac

# Release archives currently ship windows_amd64 only (runs under Windows ARM64 emulation).
if [ "$TARGET_OS" = "windows" ] && [ "$TARGET_ARCH" = "arm64" ]; then
  TARGET_ARCH="amd64"
fi

# Set Extension and Binary Name
FORMAT="tar.gz"
REAL_BINARY_NAME="$BINARY_NAME"
if [ "$TARGET_OS" = "windows" ]; then
  FORMAT="zip"
  REAL_BINARY_NAME="${BINARY_NAME}.exe"
  if ! command -v unzip >/dev/null 2>&1 && ! command -v powershell.exe >/dev/null 2>&1 && ! command -v pwsh >/dev/null 2>&1; then
    echo "Error: Required command 'unzip' or PowerShell not found." >&2
    exit 1
  fi
else
  need_cmd tar
fi

# Resolve latest version via HTTP redirect (avoids GitHub REST API rate limits)
if [ -z "$VERSION" ] || [ "$VERSION" = "latest" ]; then
  echo "Checking the latest release version..."
  LATEST_REDIRECT=$(curl --proto '=https' --tlsv1.2 -fsSLI -o /dev/null -w '%{url_effective}' "https://github.com/$OWNER/$REPO/releases/latest" || true)
  case "$LATEST_REDIRECT" in
    */releases/tag/?*)
      VERSION="${LATEST_REDIRECT##*/releases/tag/}"
      VERSION="${VERSION%%\?*}"
      VERSION="${VERSION%%#*}"
      VERSION="${VERSION%/}"
      ;;
    *)
      VERSION=""
      ;;
  esac
  if [ -z "$VERSION" ]; then
    echo "Error: Failed to resolve the latest release version from GitHub." >&2
    exit 1
  fi
fi

VERSION_CLEAN="${VERSION#v}"
VERSION_TAG="v${VERSION_CLEAN}"

# Build Asset Name (must match .goreleaser.yaml name_template)
ASSET_NAME="diffmantic_${VERSION_CLEAN}_${TARGET_OS}_${TARGET_ARCH}.${FORMAT}"
RELEASE_BASE_URL="${DIFFM_RELEASE_BASE_URL:-https://github.com/$OWNER/$REPO/releases/download}"
RELEASE_BASE_URL="${RELEASE_BASE_URL%/}"
DOWNLOAD_URL="$RELEASE_BASE_URL/$VERSION_TAG/$ASSET_NAME"
CHECKSUMS_URL="$RELEASE_BASE_URL/$VERSION_TAG/checksums.txt"

fetch() {
  if [ -n "${DIFFM_RELEASE_BASE_URL:-}" ]; then
    curl -fsSL -o "$1" "$2"
  else
    curl --proto '=https' --tlsv1.2 -fsSL -o "$1" "$2"
  fi
}

echo "Resolved target: OS=$TARGET_OS, ARCH=$TARGET_ARCH, VERSION=$VERSION_TAG"

# Verify target directory is creatable and writable before downloading
if ! mkdir -p "$INSTALL_DIR" 2>/dev/null || [ ! -w "$INSTALL_DIR" ]; then
  echo "Error: Cannot write to install directory: $INSTALL_DIR" >&2
  echo "Pass --dir=<writable-path> or re-run with elevated permissions." >&2
  exit 1
fi

TEMP_DIR=$(mktemp -d)
TEMP_FILE="$TEMP_DIR/$ASSET_NAME"

echo "Downloading $DOWNLOAD_URL ..."
if ! fetch "$TEMP_FILE" "$DOWNLOAD_URL"; then
  echo "Error: Failed to download release asset: $ASSET_NAME" >&2
  exit 1
fi

if [ "$VERIFY_CHECKSUM" -eq 1 ]; then
  echo "Verifying checksum..."
  CHECKSUM_FILE="$TEMP_DIR/checksums.txt"
  if ! fetch "$CHECKSUM_FILE" "$CHECKSUMS_URL"; then
    echo "Error: Failed to download checksums.txt (pass --no-verify to skip)." >&2
    exit 1
  fi

  EXPECTED_HASH=$(awk -v f="$ASSET_NAME" '{ sub(/\r$/, ""); if ($2 == f) { print $1; exit } }' "$CHECKSUM_FILE")
  if [ -z "$EXPECTED_HASH" ]; then
    echo "Error: Checksum for $ASSET_NAME not found in checksums.txt (pass --no-verify to skip)." >&2
    exit 1
  fi

  ACTUAL_HASH=""
  if command -v sha256sum >/dev/null 2>&1; then
    ACTUAL_HASH=$(sha256sum "$TEMP_FILE" | awk '{ print $1 }')
  elif command -v shasum >/dev/null 2>&1; then
    ACTUAL_HASH=$(shasum -a 256 "$TEMP_FILE" | awk '{ print $1 }')
  else
    echo "Error: Neither sha256sum nor shasum found to verify checksum (pass --no-verify to skip)." >&2
    exit 1
  fi

  if [ "$ACTUAL_HASH" != "$EXPECTED_HASH" ]; then
    echo "Error: Checksum verification failed for $ASSET_NAME" >&2
    echo "Expected: $EXPECTED_HASH" >&2
    echo "Actual:   $ACTUAL_HASH" >&2
    exit 1
  fi
  echo "Checksum verified successfully."
fi

echo "Extracting binary..."
if [ "$FORMAT" = "zip" ]; then
  if command -v unzip >/dev/null 2>&1; then
    unzip -q -o "$TEMP_FILE" -d "$TEMP_DIR"
  else
    WIN_ZIP="$TEMP_FILE"
    WIN_DEST="$TEMP_DIR"
    if command -v cygpath >/dev/null 2>&1; then
      WIN_ZIP=$(cygpath -w "$TEMP_FILE")
      WIN_DEST=$(cygpath -w "$TEMP_DIR")
    fi
    if command -v powershell.exe >/dev/null 2>&1; then
      powershell.exe -NoProfile -Command "Expand-Archive -Force -LiteralPath '$WIN_ZIP' -DestinationPath '$WIN_DEST'"
    else
      pwsh -NoProfile -Command "Expand-Archive -Force -LiteralPath '$WIN_ZIP' -DestinationPath '$WIN_DEST'"
    fi
  fi
else
  tar -xzf "$TEMP_FILE" -C "$TEMP_DIR"
fi

# Stage inside target directory and set permissions before atomic rename
STAGE_BIN="$INSTALL_DIR/.${REAL_BINARY_NAME}.tmp.$$"
cp "$TEMP_DIR/$REAL_BINARY_NAME" "$STAGE_BIN"
chmod 755 "$STAGE_BIN"
mv -f "$STAGE_BIN" "$INSTALL_DIR/$REAL_BINARY_NAME"
STAGE_BIN=""

echo "Successfully installed $REAL_BINARY_NAME to $INSTALL_DIR/$REAL_BINARY_NAME"

# Install shell completions into user data/config dirs (best-effort; skip under sudo so $HOME stays user-owned)
install_completion() {
  comp_shell="$1"
  comp_dest="$2"
  comp_dir=$(dirname "$comp_dest")
  if mkdir -p "$comp_dir" 2>/dev/null && [ -w "$comp_dir" ]; then
    comp_tmp="$TEMP_DIR/${BINARY_NAME}.${comp_shell}"
    if "$INSTALL_DIR/$REAL_BINARY_NAME" completion "$comp_shell" > "$comp_tmp" 2>/dev/null &&
       mv -f "$comp_tmp" "$comp_dest" 2>/dev/null; then
      return 0
    fi
  fi
  return 1
}

if [ "$TARGET_OS" != "windows" ] && [ -n "${HOME:-}" ] && [ -z "${SUDO_USER:-}" ] && { [ "$(id -u)" -ne 0 ] || [ "$HOME" = "/root" ]; }; then
  DATA_HOME="${XDG_DATA_HOME:-$HOME/.local/share}"
  CONFIG_HOME="${XDG_CONFIG_HOME:-$HOME/.config}"
  install_completion bash "$DATA_HOME/bash-completion/completions/$BINARY_NAME" || true
  if install_completion zsh "$DATA_HOME/zsh/site-functions/_$BINARY_NAME"; then
    echo "Installed zsh completions to $DATA_HOME/zsh/site-functions/_$BINARY_NAME (ensure this dir is on fpath before compinit)"
  fi
  install_completion fish "$CONFIG_HOME/fish/completions/${BINARY_NAME}.fish" || true
fi

# Check if INSTALL_DIR is on PATH
case ":$PATH:" in
  *:"$INSTALL_DIR":*) ;;
  *)
    echo ""
    echo "Warning: $INSTALL_DIR is not on your PATH."
    echo "You can add it by appending this line to your shell profile (e.g., ~/.bashrc or ~/.zshrc):"
    echo "  export PATH=\"\$PATH:$INSTALL_DIR\""
    ;;
esac
