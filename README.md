# xlauncher

跨语言的桌面服务管理启动器窗口。**本分支（`main`）只包含说明性内容，不含任何语言特定代码**；
各语言实现按分支隔离，共同遵循一套统一契约。

## 分支

| 分支 | 内容 | GUI |
| --- | --- | --- |
| [`main`](README.md) | 仓库说明、统一接口契约与 UI 规范（当前分支） | — |
| [`go`](https://github.com/lazebird/xlauncher/tree/go) | Go 实现：库 + 进程池 + 示例 + Fyne 窗口 | Fyne |
| [`rust`](https://github.com/lazebird/xlauncher/tree/rust) | Rust 实现：可嵌入的 FLTK 窗口库 crate | FLTK |

三个分支是**长期并存**的平行分支，不是开发主线与特性分支的关系。

## 统一契约

语言实现的对外功能、参数与状态语义以以下文档为准：

- [接口契约 v1.2](doc/CONTRACT.md) — 状态键、色调键、`ProgramView`、配置字段、`Action` 协议
- [UI 规范 v1.2](doc/UI_SPEC.md) — 文案、配色、布局与刷新行为
- [版本与发布策略](doc/RELEASE.md) — 分支引用（无需 tag）、可选 tag 命名与版本锁定

两个实现在 GUI 工具箱与进程管理范围上有差异，但视图层的参数、按钮意图与视觉语义保持一致：

- Go 的 `xlauncher.Run(config.LauncherConfig)` 自带进程编排；`gui.Run(gui.Config)` 是契约覆盖的视图层。
- Rust 的 `xlauncher::run(&LauncherConfig) -> String` 是视图层，进程由宿主应用管理。

## 消费方式

按需要的语言切换到对应分支引用：

```toml
# Rust：作为 git 依赖引入 rust 分支
xlauncher = { git = "https://github.com/lazebird/xlauncher", branch = "rust" }
```

```bash
# Go：拉取 go 分支（库代码在 src/lib 子包）
go get github.com/lazebird/xlauncher/src/lib@go
```

以上分支引用方式**无需打 tag 即可复现**：Go 解析为固定 pseudo-version 写入 `go.mod`，
Rust 由 `Cargo.lock` 锁定到具体 commit（均已实测）。只有在需要语义化版本或稳定性承诺时，
才按 [版本与发布策略](doc/RELEASE.md) 打 `go/vX.Y.Z`、`rust/vX.Y.Z` tag。首次构建需联网拉取源码与依赖。

## 设计原则

1. **窗口不渲染业务页面**：主页与业务页面交由系统默认浏览器打开。
2. **状态与展示分离**：状态键是机器契约，中文文案只用于展示。
3. **视图层不执行耗时操作**：所有按钮意图通过回调外发给宿主，由宿主放到后台执行。
4. **退出路径留痕**：所有退出原因必须记录日志，便于 GUI 子系统无控制台时排障。
5. **图标由调用方注入**：库不内嵌品牌资源。
