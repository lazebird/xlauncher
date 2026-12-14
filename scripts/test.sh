#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."

echo "=== xlauncher: 运行测试 ==="
go vet ./src/lib/...
go test ./src/lib/... -v
echo "OK"
