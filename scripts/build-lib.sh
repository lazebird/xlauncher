#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."

echo "=== xlauncher: 编译验证库 ==="
go build ./src/lib/...
echo "OK"
