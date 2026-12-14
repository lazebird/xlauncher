#!/usr/bin/env bash
# xlauncher 全量编译：基于同一份共享场景定义（src/examples/scenarios.txt），
# 编译 Go 与 Rust 两个版本的宿主程序，并准备两端共用的服务二进制。
# 同一用例用两个宿主打开后，界面与功能一致（均遵循 UI_SPEC v1.5）。
set -euo pipefail
cd "$(dirname "$0")/.."

# Go 未必在默认 PATH。
if ! command -v go >/dev/null 2>&1 && [ -x /usr/local/go/bin/go ]; then
  export PATH="/usr/local/go/bin:$PATH"
fi

case "$(uname -s)" in
  MINGW*|MSYS*|CYGWIN*) EXT=.exe; LDFLAGS="-s -w -H=windowsgui"; NODE_BIN=node.exe ;;
  *)                    EXT=;     LDFLAGS="-s -w";              NODE_BIN=node    ;;
esac

echo "=== xlauncher: 全量编译（Go + Rust 双版本）==="

echo "--- [1/6] Go 核心库 + 单进程二进制 ---"
go build ./src/lib/...
mkdir -p dist
go build -ldflags="${LDFLAGS}" -o "dist/xlauncher${EXT}" ./src/app

echo "--- [2/6] 准备两端共用的服务二进制 dist/services/ ---"
SERVICES=dist/services
mkdir -p "$SERVICES/server"
# Node 运行时：优先用本地缓存，其次从内嵌 gz 解压（不联网）。
if [ -f ".cache/node/node-linux-x64" ]; then
  cp ".cache/node/node-linux-x64" "$SERVICES/${NODE_BIN}"
elif [ -f "src/examples/01-node-service/node-linux-x64.gz" ]; then
  gzip -dc "src/examples/01-node-service/node-linux-x64.gz" > "$SERVICES/${NODE_BIN}"
else
  echo "提示：未找到 Node 运行时，先运行 bash src/examples/01-node-service/build.sh" >&2
fi
chmod +x "$SERVICES/${NODE_BIN}" 2>/dev/null || true
cp src/examples/01-node-service/server/index.js "$SERVICES/server/index.js"
go build -o "$SERVICES/go-api${EXT}"  ./src/examples/02-go-service/server
go build -o "$SERVICES/backend${EXT}" ./src/examples/03-multi-app/backend
go build -o "$SERVICES/web${EXT}"     ./src/examples/03-multi-app/web

echo "--- [3/6] 复制共享场景定义到 dist/ ---"
cp src/examples/scenarios.txt dist/scenarios.txt

echo "--- [4/6] Go 统一样例宿主 ---"
go build -ldflags="${LDFLAGS}" -o "dist/example-go-host${EXT}" ./src/examples/go-host

echo "--- [5/6] Rust 统一样例宿主 ---"
cargo build --offline -p rust-host
cp target/debug/rust-host "dist/example-rust-host${EXT}"

echo "--- [6/6] 历史独立示例（保留） ---"
bash src/examples/01-node-service/build.sh
bash src/examples/02-go-service/build.sh
bash src/examples/03-multi-app/build.sh

echo ""
echo "=== 输出 ==="
ls -lh dist/
echo ""
echo "=== 同一用例的双版本启动方式（在仓库根目录执行）==="
echo "  Go:   ./dist/example-go-host    multi-app dist/scenarios.txt"
echo "  Rust: ./dist/example-rust-host  multi-app dist/scenarios.txt"
echo "  可选场景: node-service / go-service / multi-app"
echo "OK"
