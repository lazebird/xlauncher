# xlauncher

跨语言的桌面服务管理启动器窗口。本仓库在 `main` 分支下**统一存放** Go/Fyne 与 Rust/FLTK 两套实现、
双版本样例与共同遵循的接口契约与 UI 规范。同一份业务场景定义可编译出 Go / Rust 两个版本，
打开后界面与功能几乎一致；所有实现与样例可在 `main` 下一次构建、统一验证。

## 目录结构

| 路径 | 内容 |
| --- | --- |
| `src/lib/`、`src/app/`、`go.mod` | Go 实现：契约视图层 + 进程池 + 单进程启动器 |
| `src/examples/scenarios.txt` | **共享场景定义**：Go 与 Rust 宿主读取的单一事实来源 |
| `src/examples/go-host/` | Go 统一样例宿主：读共享场景 + 库自带进程池 |
| `src/examples/rust-host/` | Rust 统一样例宿主：读共享场景 + 自实现进程编排 |
| `src/examples/01-node-service/` 等 | 历史独立示例：内嵌二进制的单文件分发形态 |
| `Cargo.toml`、`src/Cargo.toml`、`src/src/` | Rust 实现：可嵌入的 FLTK 窗口库 crate |
| `doc/` | 统一契约、UI 规范、发布策略与各实现/样例使用说明 |
| `scripts/` | 两端构建脚本与**统一测试脚本** `test-all.sh` |

`go` / `rust` 分支仍保留为历史平行分支；`main` 是当前统一的开发主线，包含两端完整代码与样例。

## 统一契约

对外功能、参数与状态语义以以下文档为准（规范冲突时以本文为准）：

- [接口契约 v1.5](doc/CONTRACT.md) — 状态键、色调键、`ProgramView`、配置字段、`Action` 协议
- [UI 规范 v1.5](doc/UI_SPEC.md) — 文案、配色、布局与刷新行为
- [版本与发布策略](doc/RELEASE.md) — 分支引用与可选 tag 命名

两端在 GUI 工具箱与进程管理范围上有差异，但视图层参数、按钮意图与视觉语义一致：

- Go：`xlauncher.Run(config.LauncherConfig)` 自带进程编排；`gui.Run(gui.Config)` 是契约覆盖的视图层。
- Rust：`xlauncher::run(&LauncherConfig) -> String` 是视图层，进程由宿主样例管理。

## 快速开始

```bash
# 统一验证（格式 / 静态检查 / 单元测试 / 编译 / 双端场景一致性，详见 scripts/test-all.sh）
bash scripts/test-all.sh

# 一次编译 Go / Rust 双版本宿主 + 共用服务二进制（dist/example-go-host、dist/example-rust-host）
bash scripts/build-all.sh

# 同一用例分别打开两个版本（界面/功能几乎一致）
./dist/example-go-host    multi-app dist/scenarios.txt
./dist/example-rust-host  multi-app dist/scenarios.txt
```

## 消费方式

```bash
# Go：库代码在 src/lib 子包
go get github.com/lazebird/xlauncher/src/lib@main
```

```toml
# Rust：workspace 根在仓库根，crate 位于 src/
xlauncher = { git = "https://github.com/lazebird/xlauncher", branch = "main" }
```

细节见 [Go 使用说明](doc/USAGE-go.md)、[Rust 使用说明](doc/USAGE-rust.md) 与 [版本与发布策略](doc/RELEASE.md)。

## 使用说明索引

- [统一使用说明](doc/USAGE.md) — 参数对照与样例选择
- [Go 使用说明](doc/USAGE-go.md) — Go 特有的 API、字段与构建
- [Rust 使用说明](doc/USAGE-rust.md) — Rust crate 特有用法与退出留痕
- [Rust 实现说明](doc/RUST-IMPLEMENTATION.md) — 模块划分与设计说明
- [样例设计评审](doc/example-design-review.md) — 各样例的设计背景

## 设计原则

1. **窗口不渲染业务页面**：主页与业务页面交由系统默认浏览器打开。
2. **状态与展示分离**：状态键是机器契约，中文文案只用于展示。
3. **视图层不执行耗时操作**：按钮意图通过回调外发给宿主，由宿主放到后台执行。
4. **退出路径留痕**：所有退出原因必须记录日志，便于 GUI 子系统无控制台时排障。
5. **图标由调用方注入**：库不内嵌品牌资源。
