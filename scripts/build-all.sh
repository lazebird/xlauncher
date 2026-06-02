#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."

echo "=== xlauncher: 全量编译 ==="

echo "--- 库 ---"
go build ./src/lib/...

echo "--- 独立二进制 ---"
mkdir -p dist
go build -ldflags='-s -w' -o dist/xlauncher ./src/app

echo "--- 示例 ---"
go build -ldflags='-s -w' -o dist/example-node  ./src/examples/01-node-service
go build -ldflags='-s -w' -o dist/example-go    ./src/examples/02-go-service
go build -ldflags='-s -w' -o dist/example-multi ./src/examples/03-multi-app

echo ""
echo "输出:"
ls -lh dist/
echo "OK"
