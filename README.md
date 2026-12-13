# xlauncher

跨语言的桌面服务管理启动器。各语言实现按分支隔离存放：

| 分支 | 语言 / 内容 |
| --- | --- |
| `main` | 仓库基线（仅 `.gitignore` 与通用资产） |
| `go` | Go 实现（Fyne GUI） |
| `rust` | Rust 实现：crate `xlauncher`（FLTK GUI，库 + 系统原语） |

Rust 分支的 crate 供其他项目通过 git 依赖引用（示例）：

```toml
xlauncher = { git = "https://github.com/lazebird/xlauncher", tag = "v0.1.0" }
```

首次构建需联网拉取 git 源与 crates.io 依赖；之后 `Cargo.lock` 锁定 commit，
离线构建可复现。

## Rust 分支目录

- `src/`：crate 源码（`model` 数据契约、`view` FLTK 渲染、`system` 原生系统操作）
- `assets/`：构建资源（logo）
- `scripts/`：质量门禁（`lint.sh` = cargo fmt + clippy pedantic + 复杂度 + 文件规模）
- `doc/`：设计说明
