#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."

echo "=== xlauncher: 全量编译 ==="

echo "--- 库 ---"
go build ./src/lib/...

echo "--- 单进程二进制 ---"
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

echo "--- 示例 ---"
bash src/examples/01-node-service/build.sh
bash src/examples/02-go-service/build.sh
bash src/examples/03-multi-app/build.sh

echo ""
echo "输出:"
ls -lh dist/
echo "OK"
