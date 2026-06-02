#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"

# ---- Platform detection ----
case "$(uname -s)" in
  Linux*)  ARCH=linux-x64;  EXT=;            EMBED=node-linux-x64.gz;     TAR_TYPE=tar.xz; NEED_STRIP=1; LDFLAGS="-s -w";;
  MINGW*|MSYS*|CYGWIN*)
           ARCH=win-x64;    EXT=.exe;        EMBED=node-win-x64.exe.gz;  TAR_TYPE=zip;    NEED_STRIP=;  LDFLAGS="-s -w -H=windowsgui";;
  *)       echo "Unsupported platform: $(uname -s)"; exit 1;;
esac

NODE_VERSION="22.14.0"
PROJECT_ROOT="$(cd ../../.. && pwd)"
CACHE_DIR="$PROJECT_ROOT/.cache/node"

echo "=== 01-node-service: prepare Node.js ${NODE_VERSION} for ${ARCH} ==="
mkdir -p "$CACHE_DIR"
CACHED_NODE="$CACHE_DIR/node-${ARCH}"

# Download + cache
if [ ! -f "$CACHED_NODE" ]; then
  echo "  downloading..."
  case "$TAR_TYPE" in
    zip)
      curl -fSL "https://nodejs.org/dist/v${NODE_VERSION}/node-v${NODE_VERSION}-win-x64.zip" -o "$CACHE_DIR/node.zip"
      unzip -o "$CACHE_DIR/node.zip" "node-v${NODE_VERSION}-win-x64/node.exe" -d "$CACHE_DIR" > /dev/null
      mv "$CACHE_DIR/node-v${NODE_VERSION}-win-x64/node.exe" "$CACHED_NODE"
      rm -rf "$CACHE_DIR/node-v${NODE_VERSION}-win-x64" "$CACHE_DIR/node.zip"
      ;;
    *)
      curl -fSL "https://nodejs.org/dist/v${NODE_VERSION}/node-v${NODE_VERSION}-linux-x64.tar.xz" -o "$CACHE_DIR/node.tar.xz"
      tar xf "$CACHE_DIR/node.tar.xz" -C "$CACHE_DIR" "node-v${NODE_VERSION}-linux-x64/bin/node"
      mv "$CACHE_DIR/node-v${NODE_VERSION}-linux-x64/bin/node" "$CACHED_NODE"
      rm -rf "$CACHE_DIR/node-v${NODE_VERSION}-linux-x64" "$CACHE_DIR/node.tar.xz"
      if [ -n "$NEED_STRIP" ]; then
        strip "$CACHED_NODE"
      fi
      ;;
  esac
fi

# Gzip to embed location
echo "  gzip -> ${EMBED}"
gzip -c "$CACHED_NODE" > "$EMBED"
SIZE=$(stat -c%s "$EMBED" 2>/dev/null || stat -f%z "$EMBED" 2>/dev/null)
echo "  ${EMBED}: $(( SIZE / 1024 / 1024 )) MB"

echo "=== 01-node-service: build ==="
go build -ldflags="${LDFLAGS}" -o "$PROJECT_ROOT/dist/example-node${EXT}" .
echo "  dist/example-node${EXT}"
echo "OK"
