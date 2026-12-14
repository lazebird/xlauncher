#!/usr/bin/env bash
# xlauncher 样例统一测试门禁：验证样例能引用 go / rust 分支的启动器正确编译运行。
# 本分支（main）不含启动器实现；实现侧的测试门禁在 go / rust 分支各自执行。
#   Go:    gofmt / go vet / go test / go build（样例 + 共享场景解析）
#   Rust:  rust-host cargo fmt / cargo build（依赖 @rust 分支启动器）
#   一致性：两端宿主对同一场景的解析结果必须一致
# 严格模式：任一步失败即停止，退出码非零。
set -euo pipefail
cd "$(dirname "$0")/.."

if ! command -v go >/dev/null 2>&1 && [ -x /usr/local/go/bin/go ]; then
  export PATH="/usr/local/go/bin:$PATH"
fi

echo "========== [1/6] Go: gofmt =========="
unformatted="$(gofmt -l src/examples)"
if [ -n "$unformatted" ]; then
  echo "以下 Go 文件未格式化：" >&2
  echo "$unformatted" >&2
  exit 1
fi
echo "gofmt OK"

echo "========== [2/6] Go: go vet =========="
# 历史独立样例（01/02/03）含 go:embed 内嵌二进制，需先跑各自 build.sh 才可 vet；
# 这里只 vet 无需内嵌产物的包：go-host 宿主、场景解析与服务源码包。
go vet ./src/examples/go-host/... \
       ./src/examples/02-go-service/server \
       ./src/examples/03-multi-app/backend \
       ./src/examples/03-multi-app/web
echo "go vet OK"

echo "========== [3/6] Go: go test =========="
go test ./src/examples/go-host/...
echo "go test OK（go-host 场景解析）"

echo "========== [4/6] Go: go build go-host + 服务包 =========="
go build -o /tmp/xlauncher-go-host ./src/examples/go-host
for pkg in ./src/examples/02-go-service/server ./src/examples/03-multi-app/backend ./src/examples/03-multi-app/web; do
  go build -o /dev/null "$pkg" || exit 1
done
echo "go build OK（go-host + 服务源码包）"

echo "========== [5/6] Rust: rust-host build =========="
(cd src/examples/rust-host && cargo fmt -- --check && cargo build)
echo "cargo fmt + build OK（rust-host，依赖 @rust 分支启动器）"

echo "========== [6/6] 共享场景一致性（Go vs Rust 宿主） =========="
cp src/examples/rust-host/target/debug/rust-host /tmp/xlauncher-rust-host
for scene in node-service go-service multi-app; do
  /tmp/xlauncher-go-host --print "$scene" src/examples/scenarios.txt > /tmp/xl-go-fields.txt
  /tmp/xlauncher-rust-host --print "$scene" src/examples/scenarios.txt > /tmp/xl-rust-fields.txt
  if ! diff -u /tmp/xl-go-fields.txt /tmp/xl-rust-fields.txt; then
    echo "场景 $scene：两端解析结果不一致" >&2
    exit 1
  fi
done
echo "共享场景一致性 OK（三个用例两端解析结果完全一致）"

echo ""
echo "=========================================="
echo "样例统一验证全部通过（Go + Rust + 共享场景一致性）。"
echo "=========================================="
