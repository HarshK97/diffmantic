#!/bin/sh
set -eu

# End-to-end verification of install.sh and shell completions against a local archive server.
# Works on Linux, macOS, and Windows (Git Bash).

ROOT_DIR=$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd)
BIN_INPUT="${1:-}"

if command -v python3 >/dev/null 2>&1; then
  PY=python3
elif command -v python >/dev/null 2>&1; then
  PY=python
else
  echo "Error: python3 or python is required." >&2
  exit 1
fi

OS=$(uname -s | tr '[:upper:]' '[:lower:]')
case "$OS" in
  darwin)               TARGET_OS="darwin" ;;
  linux)                TARGET_OS="linux" ;;
  msys*|mingw*|cygwin*) TARGET_OS="windows" ;;
  *) echo "Error: Unsupported OS: $OS" >&2; exit 1 ;;
esac

ARCH=$(uname -m | tr '[:upper:]' '[:lower:]')
case "$ARCH" in
  x86_64|amd64)  TARGET_ARCH="amd64" ;;
  arm64|aarch64) TARGET_ARCH="arm64" ;;
  *) echo "Error: Unsupported arch: $ARCH" >&2; exit 1 ;;
esac
if [ "$TARGET_OS" = "windows" ] && [ "$TARGET_ARCH" = "arm64" ]; then
  TARGET_ARCH="amd64"
fi

BIN_NAME="diffm"
FORMAT="tar.gz"
if [ "$TARGET_OS" = "windows" ]; then
  BIN_NAME="diffm.exe"
  FORMAT="zip"
fi

WORK=$(mktemp -d)
SERVER_PID=""
cleanup() {
  if [ -n "$SERVER_PID" ]; then
    kill "$SERVER_PID" 2>/dev/null || true
    wait "$SERVER_PID" 2>/dev/null || true
  fi
  rm -rf "$WORK"
}
trap cleanup EXIT
trap 'cleanup; exit 130' INT
trap 'cleanup; exit 143' TERM

mkdir -p "$WORK/pkg" "$WORK/server/v0.0.0-test" "$WORK/home" "$WORK/install-bin" "$WORK/sudo-home" "$WORK/sudo-bin"

if [ -n "$BIN_INPUT" ]; then
  cp "$BIN_INPUT" "$WORK/pkg/$BIN_NAME"
else
  echo "Building $BIN_NAME..."
  (cd "$ROOT_DIR" && go build -o "$WORK/pkg/$BIN_NAME" ./cmd/diffm)
fi
chmod 755 "$WORK/pkg/$BIN_NAME"

ASSET="diffmantic_0.0.0-test_${TARGET_OS}_${TARGET_ARCH}.${FORMAT}"
if [ "$FORMAT" = "zip" ]; then
  (cd "$WORK/pkg" && "$PY" -m zipfile -c "../server/v0.0.0-test/$ASSET" "$BIN_NAME")
else
  tar -czf "$WORK/server/v0.0.0-test/$ASSET" -C "$WORK/pkg" "$BIN_NAME"
fi

# Compute checksum and start ephemeral HTTP server using relative paths for Windows Python compatibility.
(
  cd "$WORK/server/v0.0.0-test"
  "$PY" -c "
import hashlib, sys
h = hashlib.sha256(open(sys.argv[1], 'rb').read()).hexdigest()
open('checksums.txt', 'w').write(f'{h}  {sys.argv[1]}\n')
" "$ASSET"
)

(
  cd "$WORK/server"
  "$PY" -u -c "
import http.server, socketserver
class QuietHandler(http.server.SimpleHTTPRequestHandler):
    def log_message(self, *args): pass
with socketserver.TCPServer(('127.0.0.1', 0), QuietHandler) as httpd:
    open('../port', 'w').write(str(httpd.server_address[1]))
    httpd.serve_forever()
"
) &
SERVER_PID=$!

i=0
while [ ! -s "$WORK/port" ]; do
  i=$((i + 1))
  [ "$i" -le 50 ] || { echo "Error: local HTTP server failed to start" >&2; exit 1; }
  sleep 0.1
done
PORT=$(cat "$WORK/port")

echo "Running install.sh against http://127.0.0.1:$PORT ..."
HOME="$WORK/home" \
  XDG_DATA_HOME="" \
  XDG_CONFIG_HOME="" \
  SUDO_USER="" \
  DIFFM_RELEASE_BASE_URL="http://127.0.0.1:$PORT" \
  sh "$ROOT_DIR/install.sh" --dir="$WORK/install-bin" --version=v0.0.0-test

INSTALLED_BIN="$WORK/install-bin/$BIN_NAME"
"$INSTALLED_BIN" --version

for shell_name in bash zsh fish powershell; do
  out=$("$INSTALLED_BIN" completion "$shell_name")
  [ -n "$out" ] || { echo "Error: empty completion output for $shell_name" >&2; exit 1; }
done

if [ "$TARGET_OS" = "windows" ]; then
  [ ! -e "$WORK/home/.local/share/bash-completion" ] || { echo "Error: unexpected bash completion on Windows" >&2; exit 1; }
  [ ! -e "$WORK/home/.local/share/zsh" ] || { echo "Error: unexpected zsh completion on Windows" >&2; exit 1; }
  [ ! -e "$WORK/home/.config/fish" ] || { echo "Error: unexpected fish completion on Windows" >&2; exit 1; }
else
  for comp_file in \
    "$WORK/home/.local/share/bash-completion/completions/diffm" \
    "$WORK/home/.local/share/zsh/site-functions/_diffm" \
    "$WORK/home/.config/fish/completions/diffm.fish"; do
    [ -s "$comp_file" ] || { echo "Error: missing or empty completion file: $comp_file" >&2; exit 1; }
  done

  # Verify SUDO_USER skips user-home completion writes
  HOME="$WORK/sudo-home" \
    XDG_DATA_HOME="" \
    XDG_CONFIG_HOME="" \
    SUDO_USER="testuser" \
    DIFFM_RELEASE_BASE_URL="http://127.0.0.1:$PORT" \
    sh "$ROOT_DIR/install.sh" --dir="$WORK/sudo-bin" --version=v0.0.0-test >/dev/null
  [ ! -e "$WORK/sudo-home/.local" ] || { echo "Error: completion written under SUDO_USER" >&2; exit 1; }
  [ ! -e "$WORK/sudo-home/.config" ] || { echo "Error: completion written under SUDO_USER" >&2; exit 1; }
fi

echo "install.sh and completion verification passed on $TARGET_OS/$TARGET_ARCH."
