#!/usr/bin/env bash
# xlauncher 统一测试门禁：在 main 下一次验证 Go 实现 + Go 样例 + Rust 实现 + Rust 样例。
# 严格模式：任一步失败即停止，退出码非零。
#   Go:    gofmt / go vet / go test / go build
#   Rust:  cargo fmt / clippy pedantic / 圈复杂度 / 文件规模 / cargo test（含样例 crate）
set -euo pipefail
cd "$(dirname "$0")/.."

# Go 常见安装于 /usr/local/go/bin，未必在默认 PATH 中。
if ! command -v go >/dev/null 2>&1 && [ -x /usr/local/go/bin/go ]; then
  export PATH="/usr/local/go/bin:$PATH"
fi

echo "========== [1/7] Go: gofmt =========="
unformatted="$(gofmt -l src/lib src/app src/examples)"
if [ -n "$unformatted" ]; then
  echo "以下 Go 文件未格式化：" >&2
  echo "$unformatted" >&2
  exit 1
fi
echo "gofmt OK"

echo "========== [2/7] Go: go vet =========="
go vet ./src/lib/... ./src/app/...
echo "go vet OK"

echo "========== [3/7] Go: go test =========="
go test ./src/lib/... ./src/app/... ./src/examples/go-host/...
echo "go test OK（含 go-host 场景解析）"

echo "========== [4/7] Go: go build =========="
go build ./src/lib/...
go build -o /tmp/xlauncher-test-app ./src/app
echo "go build OK (lib + app)"

echo "========== [5/7] Go 样例编译（内嵌二进制齐备时） =========="
need_node="src/examples/01-node-service/node-linux-x64.gz"
need_go_svc="src/examples/02-go-service/server/server"
need_backend="src/examples/03-multi-app/backend/backend"
need_web="src/examples/03-multi-app/web/web"
if [ -f "$need_node" ] && [ -f "$need_go_svc" ] && [ -f "$need_backend" ] && [ -f "$need_web" ]; then
  go test ./src/examples/...
  echo "Go 样例编译 OK"
else
  echo "跳过：样例内嵌二进制未生成；先运行 bash scripts/build-examples.sh 生成后再验证。"
fi

echo "========== [6/7] Rust: fmt + cargo test =========="
cargo fmt --all -- --check
cargo test --workspace --offline
echo "cargo fmt + test OK（xlauncher + rust-host 样例）"

echo "========== [7/7] Rust: 质量门禁 =========="
node scripts/check-rust.cjs
node scripts/check-rust-complexity.cjs
node scripts/check-file-size.cjs
echo "Rust 质量门禁 OK"

echo "========== [8/8] 共享场景一致性（Go 宿主 vs Rust 宿主） =========="
go build -o /tmp/xlauncher-go-host ./src/examples/go-host
cargo build --offline -p rust-host
for scene in node-service go-service multi-app; do
  /tmp/xlauncher-go-host --print "$scene" src/examples/scenarios.txt > /tmp/xl-go-fields.txt
  target/debug/rust-host --print "$scene" src/examples/scenarios.txt > /tmp/xl-rust-fields.txt
  if ! diff -u /tmp/xl-go-fields.txt /tmp/xl-rust-fields.txt; then
    echo "场景 $scene：两端解析结果不一致" >&2
    exit 1
  fi
done
echo "共享场景一致性 OK（三个用例两端解析结果完全一致）"

echo ""
echo "=========================================="
echo "统一验证全部通过（Go + Rust + 样例 + 共享场景一致性）。"
echo "=========================================="
