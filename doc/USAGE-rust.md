# Rust 实现接口使用说明

> 本实现以 `main` 分支的 [接口契约 v1.6](CONTRACT.md) 与 [UI 规范 v1.9](UI_SPEC.md) 为基础。
> 两份文档随本分支一同保留，便于离线查阅；**规范冲突时以 main 分支为准**。
> 本文只描述 Rust crate 特有的 API、消费方式与构建方式。

## 1. 定位

Rust 实现是一个**可嵌入的 FLTK 窗口库**：视图层不管理进程，也不渲染业务页面。
宿主应用负责启动/停止服务，通过共享状态快照把状态交给窗口，并在 `on_action` 回调中执行命令。

与 Go 实现的关系：Go 的 `gui.Run(gui.Config)` 与本 crate 的 `run(&LauncherConfig)` 是契约覆盖的同一层；
Go 额外自带进程池和 `xlauncher.Run` 顶层入口。

## 2. 依赖引用

```toml
[dependencies]
xlauncher = { git = "https://github.com/lazebird/xlauncher", branch = "main" }
```

首构建需联网拉取 git 源与 crates.io 依赖；`Cargo.lock` 锁定具体提交，之后可离线复现。

## 3. 快速使用（契约推荐写法）

```rust
use std::sync::{Arc, Mutex};
use xlauncher::model::{Action, LauncherConfig, ProgramView, StatusView, run_state};

let status = Arc::new(Mutex::new(StatusView {
    programs: vec![ProgramView {
        id: "backend".into(),
        cmd: "./server --port 4040".into(),
        state: run_state::RUNNING.into(),
        url: "http://127.0.0.1:4040".into(),
        ..ProgramView::default()
    }],
    home_url: "http://127.0.0.1:4040".into(),
    detail: "监听 4040 端口".into(), // 可选；非空时在信息区显示
    ..StatusView::new()
}));

let cfg = LauncherConfig {
    title: "xlauncher - demo".into(),
    note: "业务页面请在系统默认浏览器中打开。".into(), // 可选；非空时在末行显示
    log_dir: "data".into(),
    icon: None, // 由调用方注入 PNG 字节；库不内嵌默认图标
    status: Arc::clone(&status),
    on_action: Arc::new(|action| match action {
        Action::Start(id) | Action::Stop(id) | Action::Restart(id) => {
            // 耗时操作必须放到后台线程，不能阻塞 FLTK 事件循环
        }
        Action::Open(id) => { /* 用系统默认浏览器打开该服务 URL */ }
        Action::OpenHome => { /* 打开主页 */ }
        Action::OpenLogs => { /* 打开日志目录 */ }
        Action::Quit => { /* 记录退出原因 */ }
    }),
};

let reason = xlauncher::run(&cfg); // 返回退出原因文本，调用方应记录
```

### 参数对照

| 契约参数 | Rust 字段 | 备注 |
| --- | --- | --- |
| title | `LauncherConfig.title` | 为空时默认 `xlauncher` |
| homepage | `StatusView.home_url` | 为空时主页按钮隐藏且不占位；不在信息区显示；可见性随内容变化动态同步 |
| detail | `StatusView.detail` | **窗口级全局唯一**，非空时在信息区显示，为空则整行不占位；不逐程序展示 |
| note | `LauncherConfig.note` | 非空时在末行显示（rgb(110,110,110)/11px），为空则不创建该行 |
| log_dir | `LauncherConfig.log_dir` | 为空时日志按钮隐藏且不占位；非空时显示 |
| icon | `LauncherConfig.icon: Option<Vec<u8>>` | Rust 传 PNG 字节；Go 传文件路径 |
| statuses | `LauncherConfig.status: Arc<Mutex<StatusView>>` | 共享快照；Go 用拉取函数 |
| on_action | `LauncherConfig.on_action: Arc<dyn Fn(Action)>` | 统一为单回调 |

布局遵循 UI 规范 v1.9：固定分区只有程序区与全局栏的「退出」；程序行「打开」、全局「主页」「日志」、
信息区（补充信息）与提示行均按对应值是否存在显示，不占位；不再有固定的主页地址行与汇总行。

## 4. 数据模型与兼容

- 契约列表：`StatusView.programs: Vec<ProgramView>`，字段为 `id/cmd/state/text/tone/url/detail`；
  其中 `ProgramView.detail` 自 v1.2 起弃用（保留兼容但不参与渲染），补充信息统一用窗口级 `StatusView.detail`。
- 全局按钮可见性（v1.8）：每次刷新按 `home_url` / `log_dir` 内容重新判定，空值隐藏、非空显示；
  隐藏后收缩前置 spacer，`退出` 仍靠右。
- 状态键：`starting / running / stopping / stopped / failed`；未知值按 `stopped` 处理。
- 色调键：`ok / warn / fail / idle`；为空时按状态键推导。
- 旧宿主：`backend_key / backend / frontend_key / frontend / tone` 仍可用。
  当 `programs` 为空时，窗口用旧字段渲染 backend/frontend 两行，ID 分别为 `backend` / `frontend`。
- 旧 `Service` 枚举保留（`Service::Backend.id()` / `Frontend.id()`），
  但 `Action` 已统一为携带 String ID 的变体：`Start(id)/Stop(id)/Restart(id)/Open(id)`。
- 程序行数量在窗口创建时按首次状态快照确定（至少 2 行）；运行中新增超出该数量的程序
  需要重启窗口才能显示。建议在首帧快照中包含所有预期程序。

## 5. 系统原语与退出留痕

`system` 模块提供跨平台原语：

- `open_browser(url)`：Windows 走 `ShellExecuteW`（无控制台黑框），macOS 用 `open`，Linux 用 `xdg-open`/`gio`。
- `open_path(dir)`：用系统文件管理器打开目录。
- `append_exit_reason(log_dir, component, code, reason)`：**所有退出路径必须记录原因**；
  日志目录不可用时回退到系统临时目录。

## 6. 构建与验证

```bash
cargo test
./scripts/lint.sh   # cargo fmt + clippy pedantic + 复杂度 + 文件规模，要求零告警
```

窗口尺寸、文案与配色遵循 main 分支 UI 规范 v1.9；业务页面由系统默认浏览器访问。
