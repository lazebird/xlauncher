#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."

echo "=== xlauncher: 编译 GUI 二进制 ==="
mkdir -p dist
go build -C src/lib/gui -o "$(pwd)/dist/xlauncher-gui" -ldflags="-s -w" .
echo "  dist/xlauncher-gui"

echo "=== xlauncher: 编译独立二进制 ==="
go build -ldflags='-s -w' -o dist/xlauncher ./src/app
echo "  dist/xlauncher"
