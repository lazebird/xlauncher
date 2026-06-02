#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
PROJECT_ROOT="$(cd ../../.. && pwd)"

echo "=== 02-go-service: build server binary ==="
go build -o server/server ./server/
echo "  server/server"

echo "=== 02-go-service: build ==="
go build -ldflags='-s -w' -o "$PROJECT_ROOT/dist/example-go" .
echo "  dist/example-go"
echo "OK"
