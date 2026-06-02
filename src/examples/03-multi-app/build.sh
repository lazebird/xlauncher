#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
PROJECT_ROOT="$(cd ../../.. && pwd)"

echo "=== 03-multi-app: build server binaries ==="
go build -o backend/backend  ./backend/
echo "  backend/backend"
go build -o web/web          ./web/
echo "  web/web"

case "$(uname -s)" in
  MINGW*|MSYS*|CYGWIN*) EXT=.exe;  LDFLAGS="-s -w -H=windowsgui" ;;
  *)                    EXT=;      LDFLAGS="-s -w"                ;;
esac

echo "=== 03-multi-app: build ==="
go build -ldflags="${LDFLAGS}" -o "$PROJECT_ROOT/dist/example-multi${EXT}" .
echo "  dist/example-multi${EXT}"
echo "OK"
