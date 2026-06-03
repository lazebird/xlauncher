#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."

echo "=== xlauncher: 全量编译 ==="

echo "--- 库 ---"
go build ./src/lib/...

echo "--- GUI 二进制 ---"
case "$(uname -s)" in
  MINGW*|MSYS*|CYGWIN*) GUI_EXT=.exe;  GUI_LDFLAGS="-s -w -H=windowsgui" ;;
  *)                    GUI_EXT=;       GUI_LDFLAGS="-s -w"               ;;
esac
go build -C src/lib/gui -o "$(pwd)/dist/xlauncher-gui${GUI_EXT}" -ldflags="${GUI_LDFLAGS}" .

echo "--- 独立二进制 ---"
mkdir -p dist
case "$(uname -s)" in
  MINGW*|MSYS*|CYGWIN*) EXT=.exe;  LDFLAGS="-s -w -H=windowsgui" ;;
  *)                    EXT=;      LDFLAGS="-s -w"                ;;
esac
go build -ldflags="${LDFLAGS}" -o "dist/xlauncher${EXT}" ./src/app

echo "--- 示例 ---"
bash src/examples/01-node-service/build.sh
bash src/examples/02-go-service/build.sh
bash src/examples/03-multi-app/build.sh

echo ""
echo "输出:"
ls -lh dist/
echo "OK"
