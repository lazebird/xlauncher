#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."

echo "=== xlauncher: 编译单进程二进制 ==="
mkdir -p dist
case "$(uname -s)" in
  MINGW*|MSYS*|CYGWIN*) EXT=.exe;  LDFLAGS="-s -w -H=windowsgui"; TAGS="windowsgui" ;;
  *)                    EXT=;       LDFLAGS="-s -w";               TAGS=""          ;;
esac
if [ -n "$TAGS" ]; then
  go build -tags="$TAGS" -ldflags="${LDFLAGS}" -o "dist/xlauncher${EXT}" ./src/app
else
  go build -ldflags="${LDFLAGS}" -o "dist/xlauncher${EXT}" ./src/app
fi
echo "  dist/xlauncher${EXT}"
