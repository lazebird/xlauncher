#!/usr/bin/env bash
# xlauncher 全项目代码格式化脚本
set -euo pipefail
cd "$(dirname "$0")/.."

echo "=== xlauncher: 代码格式化 ==="

# ── Go ──────────────────────────────────────────────
echo "--- go fmt ---"
go fmt ./...

echo "--- go vet ---"
go vet ./...

# ── Markdown（可选） ────────────────────────────────
if command -v prettier &> /dev/null; then
    echo "--- prettier (Markdown / YAML / JSON) ---"
    prettier --check --write \
      "doc/**/*.md" \
      "*.md" \
      "**/*.yml" \
      "**/*.yaml" \
      "**/*.json" \
      --ignore-path .gitignore 2>/dev/null || true
else
    echo "--- prettier 未安装，跳过 Markdown/YAML/JSON 格式化 ---"
fi

echo ""
echo "OK"
