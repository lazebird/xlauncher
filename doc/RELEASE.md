# 版本与发布策略

> 本文说明 `main`（统一主线，含两套实现与样例）与历史 `go` / `rust` 分支的依赖引用方式。
> 它描述**应当如何做**，实际发布动作由维护者执行。

---

## 1. 结论先行

**默认直接引用分支即可，无需打 tag。** 统一后 `main` 同时含有 Go module 与 Rust workspace，
可直接作为两条依赖链的来源：

| 语言 | 引用方式 | 解析结果 | 是否锁定 |
| --- | --- | --- | --- |
| Go | `go get .../src/lib@main` | pseudo-version（写入 `go.mod`/`go.sum`） | 固定 |
| Rust | `{ git = "...", branch = "main" }` | `...?branch=main#<commit>`（写入 `Cargo.lock`） | 固定 |

历史 `go` / `rust` 分支仍可继续引用（见第 3 节），但 `main` 现在是包含两端实现、样例与统一门禁的唯一主线。

### 避开旧 tag

`v0.1.0` / `v0.2.0` 指向早期单分支 Rust 祖先提交，**不含 `go.mod`**，也不包含统一后的 `main` 代码。
**不要按这两个旧 tag 取依赖**。

---

## 2. 取舍：直接引用分支 vs 打 tag

| 维度 | 直接用分支 | 打 tag |
| --- | --- | --- |
| 可复现 | ✅ pseudo-version / lockfile 锁定具体 commit | ✅ 锁定到 tag 指向的 commit |
| 语义版本 | ❌ pseudo-version 不表达兼容性 | ✅ `v0.3.0` 表达兼容边界 |
| 稳定性承诺 | 弱：分支可推进 | 强：tag 不可变 |
| 更新方式 | `go get -u` / `cargo update` | 显式改版本号 |
| 维护成本 | 零 | 打 tag + Release + 同步 crate 版本 |

**建议**：内部使用、消费者少 → 直接用分支，不打 tag；对外分发或需要兼容性承诺 → 打 tag。两者可并存。

### 关于"让使用者保持更新"

一旦解析结果写入 `go.mod` / `Cargo.lock`，引用即固定在具体 commit。**分支和 tag 的更新行为相同**——
都需要使用者显式 `go get -u` / `cargo update`。维护一个移动的 `latest` tag 达不到自动更新目的，
且 Go 的 `@latest` 会忽略非语义 tag、proxy 会永久缓存 tag→commit。**保持跟随最新用分支 + 显式 update；
需要稳定承诺用不可变语义 tag。**

---

## 3. 下游消费方式

### Go

```bash
# 推荐：统一主线（库代码在 src/lib 子包）
go get github.com/lazebird/xlauncher/src/lib@main

# 历史分支（仍可用）
go get github.com/lazebird/xlauncher/src/lib@go
```

Go module 路径为 `github.com/lazebird/xlauncher`，模块根在 `main`，库代码在 `src/lib`；
解析产生的 pseudo-version 写入 `go.mod`/`go.sum` 后固定，只有 `go get -u` 才跟随分支推进。

### Rust

```toml
# 推荐：统一主线（virtual workspace 根在仓库根，crate 在 src/）
xlauncher = { git = "https://github.com/lazebird/xlauncher", branch = "main" }

# 历史分支（仍可用）
# xlauncher = { git = "https://github.com/lazebird/xlauncher", branch = "rust" }
```

Cargo 自动定位 `src/Cargo.toml` 中的 `xlauncher` crate。提交 `Cargo.lock` 即锁定版本；
`cargo update` 才跟随分支。

---

## 4. 可选：打 tag（需要语义版本时）

统一后推荐**单一主线版本**；如需同时服务历史分支消费者，可保留按实现命名空间化的 tag：

| tag 形式 | 指向 | 语义 | 示例 |
| --- | --- | --- | --- |
| `vX.Y.Z` | `main` | 统一主线版本（两端 + 样例 + 契约） | `v0.3.0` |
| `go/vX.Y.Z` | `main` 中的 Go 部分（历史兼容） | Go 实现版本 | `go/v0.3.0` |
| `rust/vX.Y.Z` | `main` 中的 Rust 部分（历史兼容） | Rust crate 版本 | `rust/v0.3.0` |
| `spec-vX.Y.Z` | `main` | 契约 / UI 规范版本 | `spec-v1.9.0` |

- 打 tag 时同步把 `src/Cargo.toml`（经 `[workspace.package]`）的 `version` 改为该版本号。
- 旧 tag 保留但标注"早期单分支结构、仅 Rust、不含 Go"。
- 规范升级不强制两端立即发版；Release 说明里注明对齐的契约版本。

发布流程：

1. 在 `main` 更新代码/契约，运行 `bash scripts/test-all.sh` 全绿。
2. 提交并推送 `main`。
3. 按需打 tag 并推送：`git tag vX.Y.Z <main 提交>` / `git tag spec-vX.Y.Z <main 提交>`。
4. 建 GitHub Release，附变更说明与对齐的契约版本。

---

## 5. 未采用的其他方案

| 方案 | 不采用的原因 |
| --- | --- |
| 全局主线 `vX.Y.Z` 与历史分支 tag 混用 | 明确区分：主线用 `vX.Y.Z`，历史兼容用 `go/` `rust/` 前缀，避免歧义 |
| 用 commit hash 引用 | 精确但无语义；分支的 pseudo-version/lockfile 已自动锁定，无需手写 hash |
| 浮动 `latest` tag | 用户提交 lock 后仍需显式 update；Go `@latest` 忽略非语义 tag 且 proxy 永久缓存；移动 tag 破坏稳定性与 bug 复现 |
