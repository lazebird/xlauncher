# xlauncher — Rust 实现

本分支是 xlauncher 的 Rust/FLTK 实现，分支平行并存关系与统一规范见 [`main`](https://github.com/lazebird/xlauncher/tree/main) 分支。

- 接口契约与 UI 规范以 main 分支为基础，本地副本：[CONTRACT v1.1](doc/CONTRACT.md)、[UI_SPEC v1.1](doc/UI_SPEC.md)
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
