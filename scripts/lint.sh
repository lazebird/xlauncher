#!/usr/bin/env bash
# xlauncher 质量门禁：Rust 格式 / clippy / 复杂度 / 代码规模，严格零告警。
# 任一检查失败即停止。环境变量：MAX_RUST_COMPLEXITY、MAX_FILE_LINES、LINT_TIMEOUT、RUST_CLIPPY_ARGS。
set -euo pipefail
cd "$(dirname "$0")/.."

echo "==> cargo fmt --check"
cargo fmt --all -- --check

echo "==> check-rust.cjs (clippy pedantic)"
node scripts/check-rust.cjs

echo "==> check-rust-complexity.cjs"
node scripts/check-rust-complexity.cjs

echo "==> check-file-size.cjs"
node scripts/check-file-size.cjs

echo "xlauncher lint 全部通过。"
