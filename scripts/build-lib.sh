#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."

echo "=== xlauncher: 编译核心库 ==="
go build ./src/lib/...
echo "  src/lib/... OK"

echo "=== xlauncher: 编译 GUI 二进制 ==="
mkdir -p dist
go build -C src/lib/gui -o "$(pwd)/dist/xlauncher-gui" -ldflags="-s -w" .
echo "  dist/xlauncher-gui OK"
