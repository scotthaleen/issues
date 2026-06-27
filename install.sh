#!/usr/bin/env bash
# Install the issues CLI binary.
#
# Usage:
#   curl -fsSL http://your-server/install.sh | bash
#   ./install.sh                          # from repo checkout
#   ./install.sh --server                 # also install issue-server
#   INSTALL_DIR=/usr/local/bin ./install.sh
#
# Expects cross-compiled binaries in dist/release/ (built by: go-task release:cli).
# If dist/release/ doesn't exist, falls back to building from source.

set -euo pipefail

INSTALL_DIR="${INSTALL_DIR:-$HOME/.local/bin}"
INSTALL_SERVER=false

for arg in "$@"; do
  case "$arg" in
    --server) INSTALL_SERVER=true ;;
    *) echo "Unknown argument: $arg"; exit 1 ;;
  esac
done

detect_platform() {
  local os arch
  os="$(uname -s | tr '[:upper:]' '[:lower:]')"
  arch="$(uname -m)"

  case "$arch" in
    x86_64|amd64) arch="amd64" ;;
    aarch64|arm64) arch="arm64" ;;
    *) echo "Unsupported architecture: $arch" >&2; exit 1 ;;
  esac

  case "$os" in
    linux|darwin) ;;
    *) echo "Unsupported OS: $os" >&2; exit 1 ;;
  esac

  echo "${os}/${arch}"
}

PLATFORM="$(detect_platform)"
OS="${PLATFORM%%/*}"
ARCH="${PLATFORM##*/}"

echo "Platform: ${OS}/${ARCH}"
echo "Install dir: ${INSTALL_DIR}"

# Check for pre-built binaries first.
RELEASE_DIR="dist/release"
CLI_BIN="${RELEASE_DIR}/issues-${OS}-${ARCH}"
SERVER_BIN="${RELEASE_DIR}/issue-server-${OS}-${ARCH}"

if [ -f "$CLI_BIN" ]; then
  echo "Found pre-built binary: ${CLI_BIN}"
else
  echo "No pre-built binary found. Building from source..."
  if ! command -v go &>/dev/null; then
    echo "Error: Go toolchain not found. Either build with 'go-task release:cli' first, or install Go." >&2
    exit 1
  fi
  if command -v go-task &>/dev/null; then
    go-task release:cli
  else
    echo "Error: go-task not found. Run 'go-task release:cli' on a build machine first." >&2
    exit 1
  fi
fi

mkdir -p "$INSTALL_DIR"
cp "$CLI_BIN" "${INSTALL_DIR}/issues"
chmod +x "${INSTALL_DIR}/issues"
echo "Installed: ${INSTALL_DIR}/issues"

if [ "$INSTALL_SERVER" = true ]; then
  if [ -f "$SERVER_BIN" ]; then
    cp "$SERVER_BIN" "${INSTALL_DIR}/issue-server"
    chmod +x "${INSTALL_DIR}/issue-server"
    echo "Installed: ${INSTALL_DIR}/issue-server"
  else
    echo "Warning: server binary not found at ${SERVER_BIN}" >&2
    echo "Run 'go-task release' to build server binaries too." >&2
  fi
fi

# Check PATH.
if ! echo "$PATH" | tr ':' '\n' | grep -qx "$INSTALL_DIR"; then
  echo ""
  echo "Add to your shell profile:"
  echo "  export PATH=\"${INSTALL_DIR}:\$PATH\""
fi

echo ""
echo "Setup a repo:"
echo "  cd ~/your-project"
echo "  issues init --server http://your-server:4747 --project your-project"
