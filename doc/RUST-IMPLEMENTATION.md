# xlauncher Rust 实现说明

> 规范来源：本实现以 `main` 分支的 [接口契约 v1.5](CONTRACT.md) 与 [UI 规范 v1.5](UI_SPEC.md) 为基础。
> 语言特有的使用方式见 [USAGE-rust.md](USAGE-rust.md)；规范冲突时以 main 分支为准。

## 定位

`xlauncher` 是通用 FLTK（fltk 1.5）服务管理启动器窗口库，与业务领域解耦：

- `model`：状态快照 `StatusView` / 契约列表 `ProgramView`、按钮意图 `Action`、
  配置 `LauncherConfig`（状态由调用方注入，窗口只读轮询 + 回调外发，不阻塞 FLTK 事件循环）。
- `view`：窗口渲染与定时器刷新；每个程序行挂本行专属的启动/停止/重启/打开按钮；
  主页/日志/退出全局按钮；状态色调按统一调色板映射。
- `system`：跨平台原生原语——打开默认浏览器 / 打开目录（Windows 走 ShellExecuteW，
  无控制台闪烁），以及退出原因日志（GUI 子系统无 stderr，所有退出路径必须留痕）。

## 消费方式

```toml
xlauncher = { git = "https://github.com/lazebird/xlauncher", branch = "rust" }
```

- 首次构建需联网（clone git 源 + 拉 crates.io 依赖）；`Cargo.lock` 锁定具体提交，
  之后离线构建可复现。升级必须显式改分支/tag 并 review lock 变更。
- 窗口图标由调用方通过 `LauncherConfig.icon` 注入 PNG 字节，库不内嵌任何默认图标。

## 质量门禁

`./scripts/lint.sh` 严格零告警：cargo fmt --check → clippy pedantic（`-W clippy::pedantic`，
跨仓库依赖告警被过滤）→ 圈复杂度（默认 ≤20）→ 单文件行数（默认 ≤800）。
改动后先跑 `cargo test`，再跑 `lint.sh`。
