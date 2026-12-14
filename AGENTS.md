# xlauncher — AGENTS.md

本文件只记录**必须始终遵守的仓库规范**，目的是避免分支定位混淆。具体细节见 README 与 `doc/`。

## 1. 三条分支的定位（不要混淆）

| 分支 | 内容 | 是否含启动器实现 |
| --- | --- | --- |
| `main` | 共享样例（`src/examples/`）+ 权威契约/UI 规范（`doc/`） | **否** |
| `go` | Go/Fyne 启动器实现（`src/lib/`、`src/app/`、`go.mod`） | 是 |
| `rust` | Rust/FLTK 启动器实现（virtual workspace，crate 在 `src/src/`） | 是 |

- 三条分支**长期并存、职责不同**，不是"主线 + 特性分支"的关系。
- **启动器实现代码与 UI 演进只在 `go` / `rust` 分支维护**；`main` 不内联任何实现。
  - 注意历史：2026-12-14 曾有提交（`928fb6d`）把两端实现合并进 `main` 并在此基础上演进出 UI v1.6–v1.9，
    随后已回退——那些 UI 成果已同步回 `go` / `rust` 分支，`main` 重新只保留样例与规范。
- 消费启动器时**按语言引用实现分支**，不要引用 `main`：
  - Go：`go get github.com/lazebird/xlauncher/src/lib@go`
  - Rust：`xlauncher = { git = "https://github.com/lazebird/xlauncher", branch = "rust" }`
- LunaTV 等下游项目依赖的是 **`rust` 分支**；判断"最新启动器布局"要看 `go` / `rust` 分支的实现与
  `main` 的 UI 规范是否一致，不要用 `main` 是否含某段实现代码来判断。

## 2. 规范与版本的唯一来源

- 接口契约（状态键、色调键、`ProgramView`、配置字段、`Action` 协议）以 `main:doc/CONTRACT.md` 为准。
- UI 规范（文案、配色、布局、刷新行为）以 `main:doc/UI_SPEC.md` 为准。
- 当前版本：契约 **v1.6**、UI 规范 **v1.9**。两端实现分支各自带一份规范副本，冲突时以 `main` 为准。
- `main` 的样例通过分支依赖引用实现，用同一份 `src/examples/scenarios.txt` 验证两端界面/功能一致。

## 3. 修改规范时的强制同步

改动 `CONTRACT.md` / `UI_SPEC.md`（尤其布局、按钮、状态语义）时，**必须**：

1. 同时更新 `go` 与 `rust` 两个实现分支的代码，使其符合新规范；
2. 把新规范副本同步到两个实现分支的 `doc/`；
3. 各分支分别跑验证：`go` 分支 `go test ./src/lib/...` + `go vet`；`rust` 分支 `cargo fmt --check` + `cargo test`；
4. `main` 分支跑 `bash scripts/test-all.sh` 验证样例两端场景一致性。

只改规范不改实现、或只改一端实现，都会造成"截图/布局不一致"的混乱，禁止。

## 4. 验证入口

- `main` 样例统一验证：`bash scripts/test-all.sh`（Go 样例 + Rust 样例 + 共享场景一致性）。
- `main` 样例构建：`bash scripts/build-all.sh`（生成 `dist/example-go-host`、`dist/example-rust-host`）。
- 实现分支各自的质量门禁见其分支 README。
- Go 工具链在 `/usr/local/go/bin`（未必在 PATH）。
- push 到 github remote 需 `GIT_SSH_COMMAND='ssh -F /dev/null -o StrictHostKeyChecking=accept-new'`，
  否则系统 ssh_config 会报权限错误。
