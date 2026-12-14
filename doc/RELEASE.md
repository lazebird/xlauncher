# 分支定位与版本策略

> 三条分支长期并存，**职责各异，不是主线与特性分支的关系**：
> - `main`：样例 + 契约/UI 规范（本分支，不含启动器实现）
> - `go`：Go/Fyne 启动器实现（视图层 UI 规范 v1.9 / 接口契约 v1.6）
> - `rust`：Rust/FLTK 启动器实现（视图层 UI 规范 v1.9 / 接口契约 v1.6，LunaTV 等项目依赖此分支）
>
> UI 规范与契约由 `main` 维护为权威副本，两端实现各自遵循。

---

## 1. 结论先行

**启动器实现按语言引用对应分支，不引用 `main`。** `main` 只提供样例与规范，不是启动器库来源。

| 用途 | 引用方式 | 解析结果 | 是否锁定 |
| --- | --- | --- | --- |
| Go 启动器 | `go get .../src/lib@go` | pseudo-version（写入 `go.mod`/`go.sum`） | 固定 |
| Rust 启动器 | `{ git = "...", branch = "rust" }` | `...?branch=rust#<commit>`（写入 `Cargo.lock`） | 固定 |

`main` 上的样例分别用上述方式引用 `go` / `rust` 分支，验证两端界面与功能一致。

### 避开旧 tag

`v0.1.0` / `v0.2.0` 指向早期单分支 Rust 祖先提交，**不含 `go.mod`**，也不是统一规范后的实现。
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
都需要使用者显式 `go get -u` / `cargo update`。维护一个移动的 `latest` tag 达不到自动更新目的。
**跟随最新用分支 + 显式 update；需要稳定承诺用不可变语义 tag。**

---

## 3. 下游消费方式

### Go（实现在 `go` 分支）

```bash
go get github.com/lazebird/xlauncher/src/lib@go
```

库代码在 `go` 分支的 `src/lib` 子包，`xlauncher.Run(config.LauncherConfig)` 为顶层入口，
自带进程编排。解析产生的 pseudo-version 写入 `go.mod`/`go.sum` 后固定，只有 `go get -u` 才跟随分支推进。

### Rust（实现在 `rust` 分支）

```toml
xlauncher = { git = "https://github.com/lazebird/xlauncher", branch = "rust" }
```

`rust` 分支根为 virtual workspace，crate 位于 `src/`，Cargo 按包名解析 `xlauncher`。
提交 `Cargo.lock` 即锁定版本，`cargo update` 才跟随分支。

---

## 4. 可选：打 tag（需要语义版本时）

按实现命名空间化 tag，避免 `main`（样例分支）与实现版本混淆：

| tag 形式 | 指向 | 语义 | 示例 |
| --- | --- | --- | --- |
| `go/vX.Y.Z` | `go` 分支 | Go 启动器实现版本 | `go/v0.3.0` |
| `rust/vX.Y.Z` | `rust` 分支 | Rust crate 版本 | `rust/v0.3.0` |
| `spec-vX.Y.Z` | `main` | 契约 / UI 规范版本 | `spec-v1.9.0` |

- 打 Rust 实现 tag 时同步把 `rust` 分支 `src/Cargo.toml`（经 `[workspace.package]`）的 `version` 改为该版本号。
- 旧 `v0.1.0` / `v0.2.0` 保留但标注"早期单分支结构、仅 Rust、不含 Go"。
