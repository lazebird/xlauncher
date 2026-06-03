#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."

echo "=== xlauncher: 编译 GUI 二进制 ==="
mkdir -p dist
case "$(uname -s)" in
  MINGW*|MSYS*|CYGWIN*) GUI_EXT=.exe;  GUI_LDFLAGS="-s -w -H=windowsgui" ;;
  *)                    GUI_EXT=;       GUI_LDFLAGS="-s -w"               ;;
esac
go build -C src/lib/gui -o "$(pwd)/dist/xlauncher-gui${GUI_EXT}" -ldflags="${GUI_LDFLAGS}" .
echo "  dist/xlauncher-gui${GUI_EXT}"

echo "=== xlauncher: 编译独立二进制 ==="
go build -ldflags='-s -w' -o dist/xlauncher ./src/app
echo "  dist/xlauncher"
