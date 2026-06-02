#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."

echo "=== xlauncher: 准备嵌入资源 ==="
mkdir -p dist src/examples/01-node-service/node-bin

# 复制系统 node 二进制用于嵌入 example-node
NODE_BIN="$(command -v node)"
echo "  复制 node 二进制: $NODE_BIN"
cp "$NODE_BIN" src/examples/01-node-service/node-bin/node

echo "=== xlauncher: 编译内嵌服务器二进制 ==="

go build -o src/examples/02-go-service/server/server    ./src/examples/02-go-service/server/
echo "  src/examples/02-go-service/server/server"

go build -o src/examples/03-multi-app/backend/backend   ./src/examples/03-multi-app/backend/
echo "  src/examples/03-multi-app/backend/backend"

go build -o src/examples/03-multi-app/web/web           ./src/examples/03-multi-app/web/
echo "  src/examples/03-multi-app/web/web"

echo "=== xlauncher: 编译示例程序（内嵌依赖）==="

go build -ldflags='-s -w' -o dist/example-node  ./src/examples/01-node-service
echo "  dist/example-node    (01-node-service)"

go build -ldflags='-s -w' -o dist/example-go    ./src/examples/02-go-service
echo "  dist/example-go      (02-go-service)"

go build -ldflags='-s -w' -o dist/example-multi ./src/examples/03-multi-app
echo "  dist/example-multi   (03-multi-app)"

echo "OK"
