#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
PROJECT_ROOT="$(cd ../../.. && pwd)"

echo "=== 02-go-service: build server binary ==="
go build -o server/server ./server/
echo "  server/server"

case "$(uname -s)" in
  MINGW*|MSYS*|CYGWIN*) EXT=.exe;  LDFLAGS="-s -w -H=windowsgui" ;;
  *)                    EXT=;      LDFLAGS="-s -w"                ;;
esac

echo "=== 02-go-service: build ==="
go build -ldflags="${LDFLAGS}" -o "$PROJECT_ROOT/dist/example-go${EXT}" .
echo "  dist/example-go${EXT}"
echo "OK"
