#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."

echo "=== xlauncher: 编译单进程二进制 ==="
mkdir -p dist
case "$(uname -s)" in
  MINGW*|MSYS*|CYGWIN*) EXT=.exe;  LDFLAGS="-s -w -H=windowsgui" ;;
  *)                    EXT=;       LDFLAGS="-s -w"               ;;
esac
go build -ldflags="${LDFLAGS}" -o "dist/xlauncher${EXT}" ./src/app
echo "  dist/xlauncher${EXT}"
