# 版本与发布策略

> 本文是 `main` 分支的说明性文档，给 go / rust 两个实现分支共同的发布提供依据。
> 它描述**应当如何做**，实际发布动作由维护者执行。

---

## 1. 结论先行

**两个实现分支可以直接作为 Go module / Rust crate 依赖使用，无需额外打 tag。**

2026-12-14 实测：

| 语言 | 引用方式 | 解析结果 | 是否锁定 |
| --- | --- | --- | --- |
| Go | `go get .../src/lib@go` | pseudo-version `v0.0.0-20261214022927-15abfeed2543`（go 分支 `15abfee`） | 写入 `go.mod`/`go.sum`，固定 |
| Rust | `{ git = "...", branch = "rust" }` | `...?branch=rust#7605eb73...`（rust 分支 `7605eb7`） | 写入 `Cargo.lock`，固定 |

两者一旦解析就写入各自锁文件，因此**可复现**。Rust 的 virtual workspace 也能正确定位到
`src/` 下的 `xlauncher` crate，无需改仓库结构。是否打 tag 不再是"能不能用"的问题，
而是"要不要语义版本与稳定性承诺"的取舍（见第 2 节）。

### 但仍需避开现有旧 tag

`v0.1.0` / `v0.2.0` 指向 rust 与 main 的共享祖先提交（`34407e4` / `069057e`），
属早期单分支 Rust 结构，**不含 `go.mod`**；`go` 分支从未被任何 tag 覆盖；
Rust 的 `Cargo.toml` 仍是 `version = "0.1.0"`，与 `v0.2.0` tag 不一致。
因此**不要按这两个旧 tag 取依赖**——直接用分支，或按第 4 节重新打 tag。

---

## 2. 取舍：直接引用分支 vs 打 tag

| 维度 | 直接用分支 | 打 tag |
| --- | --- | --- |
| 可复现 | ✅ pseudo-version / lockfile 锁定具体 commit | ✅ 锁定到 tag 指向的 commit |
| 语义版本 | ❌ pseudo-version 不表达兼容性/破坏性变更 | ✅ `v0.3.0` 表达新旧与兼容边界 |
| 稳定性承诺 | 弱：分支可随时推进甚至 force push | 强：tag 一经发布不可变，等同发布承诺 |
| 更新方式 | `go get -u` / `cargo update` 跟随分支推进 | 显式改版本号，升级是明确动作 |
| 维护成本 | 零：无需任何发版动作 | 每次发版打 tag + 建 Release + 同步 crate 版本 |
| 首次解析 | 跟随当时分支 HEAD | 固定 |

**建议**：

- 内部使用、消费者少、能接受"跟随最新"——**直接用分支即可，不打 tag**，这是零成本方案。
- 对外分发、需要语义化版本或明确的兼容性承诺（例如声明 v0.3 起破坏性变更）——再打 tag，
  两套方式可并存，互不冲突。

---

## 3. 下游消费方式

### Go

```bash
# 直接用分支（实测：解析为固定 pseudo-version 写入 go.mod，可复现）
go get github.com/lazebird/xlauncher/src/lib@go
```

Go module 路径是 `github.com/lazebird/xlauncher`，模块根在 `go` 分支，库代码在 `src/lib` 子包。
`@go` 解析产生的 pseudo-version 一旦写入 `go.mod`/`go.sum` 即固定；只有显式
`go get -u` 才会跟随分支推进。若已按第 4 节打 tag，可改用 `@go/v0.3.0` 锁定语义版本。

### Rust

```toml
# 直接用分支（实测：Cargo.lock 锁定到解析时的 commit，可复现）
xlauncher = { git = "https://github.com/lazebird/xlauncher", branch = "rust" }
```

virtual workspace 根在 `rust` 分支，实际 crate 是 `src/Cargo.toml` 中的 `xlauncher`，
Cargo 会自动定位。**提交 `Cargo.lock` 即可锁定版本**；`cargo update` 才跟随分支。
若已打 tag，可改用 `tag = "rust/v0.3.0"` 锁定语义版本。

---

## 4. 可选：打 tag（需要语义版本时）

三条分支长期并存，一个全局递增的 `vN.N.N` 无法表达"哪个语言实现"。
如需 tag，推荐**按实现分支命名空间化**，契约/文档版本单独标记：

| tag 形式 | 指向分支 | 语义 | 示例 |
| --- | --- | --- | --- |
| `go/vX.Y.Z` | `go` | Go 实现版本（库 + 进程池 + Fyne 窗口） | `go/v0.3.0` |
| `rust/vX.Y.Z` | `rust` | Rust crate 版本（可嵌入 FLTK 窗口） | `rust/v0.3.0` |
| `spec-vX.Y.Z` | `main` | 契约 / UI 规范版本（纯文档，不含代码） | `spec-v1.2.0` |

- **go 与 rust 独立版本号**：两条实现线 API 与能力不同（Go 自带进程编排，Rust 只做窗口），
  各自按语义化版本独立递增。
- **规范版本用 `spec-` 前缀**：与实现版本解耦；Release 说明里注明对齐的契约版本。
- **旧 tag 保留**：删除已发布的 tag 会破坏已有引用，但应标注"旧单分支结构、仅 Rust、不含 Go 代码"。
- 打 `rust/vX.Y.Z` 时，同步把 `src/Cargo.toml`（经 `[workspace.package]`）的 `version` 改为该版本号。

发布流程：

1. 在 `main` 更新契约并同步到 go / rust 副本，两端跑完整门禁（Go: gofmt/test/build/vet；
   Rust: cargo test + `scripts/lint.sh`）。
2. 提交并推送三个分支，核对三份规范文档哈希一致。
3. 打 tag 并推送：
   ```bash
   git tag go/v0.3.0   <go 分支提交>
   git tag rust/v0.3.0 <rust 分支提交>
   git tag spec-v1.2.0 <main 分支提交>
   git push origin --tags
   ```
4. 建 GitHub Release，附变更说明与对齐的契约版本。

版本与契约映射示例：`go/v0.3.0` → CONTRACT/UI_SPEC v1.2；`rust/v0.3.0` → v1.2；
`spec-v1.2.0` → 规范 v1.2 本身。规范升级不强制两端立即发版，各自按节奏声明对齐版本。

---

## 5. 未采用的其他方案

| 方案 | 不采用的原因 |
| --- | --- |
| 全局单一 `vX.Y.Z` | 三条平行分支无法共用一个线性版本；tag 落在哪支都会让另一支语义错误 |
| 用 commit hash 引用 | 精确但无语义，用户无法判断版本新旧与兼容性（分支的 pseudo-version/lockfile 已自动做到锁定，无需手写 hash） |
| monorepo 子目录 + 单分支 | 需重构分支模型，成本高，与"三分支长期并存"约定冲突 |
