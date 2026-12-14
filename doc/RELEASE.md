# 版本与发布策略

> 本文是 `main` 分支的说明性文档，给 go / rust 两个实现分支共同的发布提供依据。
> 它描述**应当如何做**，不承诺某个 tag 已存在；实际发布动作由维护者执行。

---

## 1. 结论先行

**需要新 tag / Release，且现有 tag 不可继续作为"最新版本"使用。**

原因：

1. 现有 `v0.1.0`、`v0.2.0` 都指向 rust 与 main 的**共享祖先提交**（`34407e4` / `069057e`），
   那批提交是早期的单分支 Rust 结构，**不含 `go.mod`**。
2. `go` 分支是从 `f85dcd3` 起独立演化的，**不包含上述两个提交**——因此 Go 实现从未被任何 tag 覆盖。
3. Rust 的 `Cargo.toml` 仍写 `version = "0.1.0"`，与 tag 已到 `v0.2.0` 不一致，语义混乱。
4. 契约已演进到 v1.2，但远端无任何 tag 指向 v1.2 的实现提交。

下游若按 tag 取依赖，要么拿到无 Go 代码的旧提交，要么拿到落后两个规范版本的 Rust 代码。
因此需要在当前对齐后的 HEAD 上重新发布。

---

## 2. tag 命名模型

三条分支长期并存，一个全局递增的 `vN.N.N` 无法表达"哪个语言实现"。
推荐**按实现分支命名空间化 tag**，契约/文档版本单独标记：

| tag 形式 | 指向分支 | 语义 | 示例 |
| --- | --- | --- | --- |
| `go/vX.Y.Z` | `go` | Go 实现版本（库 + 进程池 + Fyne 窗口） | `go/v0.3.0` |
| `rust/vX.Y.Z` | `rust` | Rust crate 版本（可嵌入 FLTK 窗口） | `rust/v0.3.0` |
| `spec-vX.Y.Z` | `main` | 契约 / UI 规范版本（纯文档，不含代码） | `spec-v1.2.0` |

要点：

- **go 与 rust 独立版本号**：两条实现线 API 与能力不同（Go 自带进程编排，Rust 只做窗口），
  不应被同一个版本号强制同步。各自按语义化版本独立递增。
- **规范版本用 `spec-` 前缀**：`CONTRACT.md` / `UI_SPEC.md` 头部的 `v1.2` 是契约版本，
  与实现版本解耦。一次实现发布应在 Release 说明里注明它对齐的契约版本。
- **旧 tag 处理**：`v0.1.0` / `v0.2.0` 建议保留（删除已发布的 tag 会破坏已有引用），
  但在 Release 页标注为"旧单分支结构、仅 Rust、不含 Go 代码"，避免误用。

---

## 3. 下游消费方式

发布 tag 后，各语言用户即可锁定到可复现版本，而不再依赖移动的分支 HEAD。

### Go

```bash
# 锁定到 Go 实现的某个版本
go get github.com/lazebird/xlauncher/src/lib@go/v0.3.0

# 未打 tag 时只能跟分支 HEAD（不可复现，仅开发期使用）
go get github.com/lazebird/xlauncher@go
```

Go module 的路径是 `github.com/lazebird/xlauncher`，模块根在 `go` 分支。
带斜杠的 tag（`go/v0.3.0`）对根模块有效，Go 会把 `go/` 视为版本前缀而非子包路径。

### Rust

```toml
# 锁定 tag（推荐，可复现）
xlauncher = { git = "https://github.com/lazebird/xlauncher", tag = "rust/v0.3.0" }

# 未打 tag 时跟分支 HEAD
xlauncher = { git = "https://github.com/lazebird/xlauncher", branch = "rust" }
```

同时把 `src/Cargo.toml`（经 `[workspace.package]`）的 `version` 更新为该 tag 的版本号，
使 crate 自描述版本与 git tag 一致。

---

## 4. 版本号与契约版本映射

每次发布在 Release 说明中写清三者的对应关系：

| 实现 tag | 分支 HEAD（发布时） | 对齐契约 |
| --- | --- | --- |
| `go/v0.3.0` | go 分支 | CONTRACT / UI_SPEC v1.2 |
| `rust/v0.3.0` | rust 分支 | CONTRACT / UI_SPEC v1.2 |
| `spec-v1.2.0` | main 分支 | 规范 v1.2 本身 |

后续规范升级（如 v1.3）不强制两端立即发版；实现方在自己的节奏里发版，并声明所对齐的契约版本。

---

## 5. 发布流程

1. **先更新契约**：在 `main` 改 `CONTRACT.md` / `UI_SPEC.md`，升版本号，同步到 go / rust 的副本。
2. **对齐实现**：两端按新契约改代码，跑完整门禁（Go: gofmt/test/build/vet；Rust: cargo test + `scripts/lint.sh`）。
3. **提交并推送**三个分支，核对三份规范文档哈希一致。
4. **打 tag**（各自指向对应分支的发布提交）：
   ```bash
   git tag go/v0.3.0   <go 分支提交>
   git tag rust/v0.3.0 <rust 分支提交>
   git tag spec-v1.2.0 <main 分支提交>
   git push origin --tags
   ```
5. **建 GitHub Release**：每个 tag 一条，附变更说明与对齐的契约版本；Go / Rust 两条 Release 标明"当前推荐版本"。
6. **更新 Rust crate 版本字段**，使其与 `rust/vX.Y.Z` 对齐。

---

## 6. 未采用的其他方案

| 方案 | 不采用的原因 |
| --- | --- |
| 全局单一 `vX.Y.Z` | 三条平行分支无法共用一个线性版本；tag 落在哪支都会让另一支语义错误 |
| 只用分支 HEAD（当前做法） | 不可复现，构建随分支推进而变化，无法作为稳定依赖 |
| 用 commit hash 引用 | 精确但无语义，用户无法判断版本新旧与兼容性 |
| monorepo 子目录 + 单分支 | 需重构分支模型，成本高，与"三分支长期并存"约定冲突 |
