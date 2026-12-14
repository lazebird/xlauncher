# xlauncher — Rust 实现

本分支是 xlauncher 的 Rust/FLTK 启动器实现，UI 已对齐统一规范 **v1.9**（LunaTV 等项目依赖本分支）。分支定位与规范见
[`main`](https://github.com/lazebird/xlauncher/tree/main) 分支（仅样例 + 契约/UI 规范，不内联实现）。

- 接口契约与 UI 规范以 main 分支为准，本地副本：[CONTRACT v1.6](doc/CONTRACT.md)、[UI_SPEC v1.9](doc/UI_SPEC.md)
- **Rust 接口使用说明**：[doc/USAGE.md](doc/USAGE.md)
- 实现说明：[doc/README.md](doc/README.md)

## 快速开始

```toml
[dependencies]
xlauncher = { git = "https://github.com/lazebird/xlauncher", branch = "rust" }
```

```bash
cd src && cargo test
```

窗口由宿主通过 `xlauncher::run(&LauncherConfig)` 启动；进程管理、URL/日志目录打开与退出原因记录
均由宿主在 `on_action` 回调中完成。
