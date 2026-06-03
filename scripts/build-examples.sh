#!/usr/bin/env bash
# Orchestrator: runs each example's self-contained build.sh
set -euo pipefail
cd "$(dirname "$0")/.."

echo "=== xlauncher: build all examples ==="
mkdir -p dist


bash src/examples/01-node-service/build.sh
echo ""
bash src/examples/02-go-service/build.sh
echo ""
bash src/examples/03-multi-app/build.sh

echo "=== all OK ==="
