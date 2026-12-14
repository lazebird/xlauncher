#!/usr/bin/env bash
# xlauncher 样例全量编译。
# 本分支（main）只保留样例与契约/UI 规范，启动器实现在 go / rust 分支：
#   - Go 样例经 go.mod 的 @go 分支依赖解析启动器库
#   - Rust 样例（rust-host）经 Cargo.toml 的 branch=rust 依赖解析
# 同一份 src/examples/scenarios.txt 在两端打开后界面与功能一致（均遵循 UI_SPEC v1.9）。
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

echo "=== xlauncher 样例编译（启动器来自 go / rust 分支）==="

echo "--- [1/4] 准备两端共用的服务二进制 dist/services/ ---"
SERVICES=dist/services
mkdir -p "$SERVICES/server"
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

echo "--- [2/4] 复制共享场景定义到 dist/ ---"
cp src/examples/scenarios.txt dist/scenarios.txt

echo "--- [3/4] Go 统一样例宿主（依赖 @go 分支启动器）---"
go build -ldflags="${LDFLAGS}" -o "dist/example-go-host${EXT}" ./src/examples/go-host

echo "--- [4/4] Rust 统一样例宿主（依赖 @rust 分支启动器）---"
(cd src/examples/rust-host && cargo build)
cp src/examples/rust-host/target/debug/rust-host "dist/example-rust-host${EXT}"

echo ""
echo "=== 输出 ==="
ls -lh dist/
echo ""
echo "=== 同一用例的双版本启动方式（在仓库根目录执行）==="
echo "  Go:   ./dist/example-go-host    multi-app dist/scenarios.txt"
echo "  Rust: ./dist/example-rust-host  multi-app dist/scenarios.txt"
echo "  可选场景: node-service / go-service / multi-app"
echo "OK"
