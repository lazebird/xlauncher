#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."

echo "=== xlauncher: 编译核心库 ==="
go build ./src/lib/...
echo "  src/lib/... OK"
