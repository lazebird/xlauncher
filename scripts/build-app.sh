#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."

echo "=== xlauncher: 编译独立二进制 ==="
mkdir -p dist
go build -ldflags='-s -w' -o dist/xlauncher ./src/app
echo "输出: dist/xlauncher"
