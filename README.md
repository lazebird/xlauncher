# xlauncher

跨语言桌面服务管理启动器窗口的**样例与规范仓库**。本 `main` 分支只保留共享样例与权威规范，
**不内联任何启动器实现**——Go/Fyne 实现在 [`go`](https://github.com/lazebird/xlauncher/tree/go) 分支，
Rust/FLTK 实现在 [`rust`](https://github.com/lazebird/xlauncher/tree/rust) 分支。
样例通过分支依赖引用对应实现，用同一份 `scenarios.txt` 验证两端界面与功能一致（均遵循 UI 规范 v1.9）。

> **分支定位（勿混淆）**：`main` = 样例 + 契约/UI 规范（本分支）；`go` = Go/Fyne 启动器实现；
> `rust` = Rust/FLTK 启动器实现（LunaTV 等项目依赖此分支）。三条分支长期并存，不是主线与特性分支的关系。
> 启动器实现代码与版本演进（含 v1.6–v1.9 UI）在 `go` / `rust` 分支维护；`main` 只消费它们做样例验证。

## 目录结构

| 路径 | 内容 |
| --- | --- |
| `src/examples/scenarios.txt` | **共享场景定义**：Go 与 Rust 宿主读取的单一事实来源 |
| `src/examples/go-host/` | Go 统一样例宿主：读共享场景，依赖 `@go` 分支启动器 |
| `src/examples/rust-host/` | Rust 统一样例宿主：读共享场景，依赖 `@rust` 分支启动器 |
| `src/examples/01-node-service/` 等 | 历史独立示例：内嵌二进制的单文件分发形态 |
| `doc/` | 统一契约、UI 规范与各实现/样例使用说明 |
| `scripts/` | 样例构建脚本与**统一验证脚本** `test-all.sh` |

启动器实现不在本分支：`src/lib/` + `src/app/`（Go）见 `go` 分支，`src/src/`（Rust）见 `rust` 分支。

## 统一契约

对外功能、参数与状态语义以以下文档为准（规范冲突时以本文为准）：

- [接口契约 v1.6](doc/CONTRACT.md) — 状态键、色调键、`ProgramView`、配置字段、`Action` 协议
- [UI 规范 v1.9](doc/UI_SPEC.md) — 文案、配色、布局与刷新行为
- [版本与发布策略](doc/RELEASE.md) — 分支引用与可选 tag 命名

两端在 GUI 工具箱与进程管理范围上有差异，但视图层参数、按钮意图与视觉语义一致：

- Go：`xlauncher.Run(config.LauncherConfig)` 自带进程编排；`gui.Run(gui.Config)` 是契约覆盖的视图层。
- Rust：`xlauncher::run(&LauncherConfig) -> String` 是视图层，进程由宿主样例管理。

## 快速开始

```bash
# 样例统一验证（格式 / vet / test / 双端构建 / 共享场景一致性，详见 scripts/test-all.sh）
bash scripts/test-all.sh

# 编译 Go / Rust 双版本样例宿主 + 共用服务二进制（dist/example-go-host、dist/example-rust-host）
bash scripts/build-all.sh

# 同一用例分别打开两个版本（界面/功能一致）
./dist/example-go-host    multi-app dist/scenarios.txt
./dist/example-rust-host  multi-app dist/scenarios.txt
```

## 启动器依赖方式

样例按语言引用对应实现分支；本仓库不提供可直接 `go get @main` / `branch="main"` 的启动器库。

```bash
# Go：样例经 go.mod 依赖 @go 分支
go get github.com/lazebird/xlauncher/src/lib@go
```

```toml
# Rust：样例 Cargo.toml 依赖 @rust 分支
xlauncher = { git = "https://github.com/lazebird/xlauncher", branch = "rust" }
```

实现细节与消费方式见 [go 分支](https://github.com/lazebird/xlauncher/tree/go)、
[rust 分支](https://github.com/lazebird/xlauncher/tree/rust) 的 README 与 [版本与发布策略](doc/RELEASE.md)。

## 说明文档索引

- [样例使用说明](doc/USAGE.md) — 参数对照、场景选择与样例构建
- [样例设计评审](doc/example-design-review.md) — 各样例的设计背景
- [接口契约 v1.6](doc/CONTRACT.md) / [UI 规范 v1.9](doc/UI_SPEC.md) — 两端实现共同遵循的规范
