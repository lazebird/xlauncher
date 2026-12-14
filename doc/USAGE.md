# xlauncher 统一使用说明

`main` 分支同时提供 Go 与 Rust 两套实现，共同遵循 [接口契约 v1.5](CONTRACT.md) 与
[UI 规范 v1.5](UI_SPEC.md)。本文给出选择指引与参数对照；语言细节见：

- [Go 使用说明](USAGE-go.md)
- [Rust 使用说明](USAGE-rust.md)
- [Rust 实现说明](RUST-IMPLEMENTATION.md)

## 选择哪套实现

| 需求 | 推荐 | 入口 |
| --- | --- | --- |
| 希望库自带进程编排、健康检查与日志 | Go | `xlauncher.Run(config.LauncherConfig)` |
| 已有进程编排，只需嵌入一个状态窗口 | Rust | `xlauncher::run(&LauncherConfig) -> String` |
| 只想复用视图层、自行管理全部行为 | Go 视图层 | `gui.Run(gui.Config)` |

两端都通过单一回调（`Go: OnAction func(Action)` / `Rust: on_action: Arc<dyn Fn(Action)>`）外发按钮意图，
耗时操作由宿主放到后台，不阻塞 GUI 事件循环。

## 参数对照

| 契约参数 | Go 字段 | Rust 字段 | 备注 |
| --- | --- | --- | --- |
| title | `Config.Title` / `LauncherConfig.WindowTitle` | `LauncherConfig.title` | 为空默认 `xlauncher` |
| homepage | `Config.Homepage` / `LauncherConfig.HomePageURL` | `StatusView.home_url` | 空时主页按钮禁用；v1.4 起不渲染地址行 |
| detail | `Config.Detail` / `LauncherConfig.Detail` | `StatusView.detail` | 窗口级全局唯一，非空在信息区显示 |
| note | `Config.Note` / `LauncherConfig.Note` | `LauncherConfig.note` | 非空在末行显示（灰色 11px） |
| log_dir | `Config.LogDir` / `LauncherConfig.LogDir` | `LauncherConfig.log_dir` | 空时日志按钮禁用 |
| icon | `Config.IconPath`（文件路径） | `LauncherConfig.icon: Option<Vec<u8>>`（PNG 字节） | 库不内嵌图标 |
| statuses | `Config.Status() []ProgramStatus` | `LauncherConfig.status: Arc<Mutex<StatusView>>` | Go 拉取 / Rust 共享快照 |
| on_action | `Config.OnAction func(Action)` | `LauncherConfig.on_action` | 统一单回调 |

`ProgramView` 字段：`id / cmd / state / text / tone / url / detail`（`detail` 自 v1.2 弃用）。
状态键 `starting / running / stopping / stopped / failed`；色调键 `ok / warn / fail / idle`。

## v1.5 视觉约定

- 状态文本按色调键着色（圆点色与文字色两套映射，均为高对比深色），命令行与补充信息保持正常前景色。
- 所有文本框为普通可编辑文本框（可选中、Ctrl+C 复制、水平拖动查看超长内容），但去除边框与底色。
- 按钮为标准按钮外观，按状态显示/隐藏，隐藏不占宽，顺序固定为 启动 → 停止 → 重启 → 打开。

## 样例：同一份逻辑，Go / Rust 双版本

所有用例的标题、主页、日志目录、补充信息、提示行与程序列表都定义在**单一事实来源**
[`src/examples/scenarios.txt`](../src/examples/scenarios.txt)。两端宿主读取同一份文件，
分别调用 `xlauncher.Run`（Go）与 `xlauncher::run`（Rust），因此**同一用例打开后界面与功能几乎一致**：

| 场景 | 服务 | Go 宿主 | Rust 宿主 |
| --- | --- | --- | --- |
| `node-service` | Node.js HTTP 服务（4101） | `dist/example-go-host` | `dist/example-rust-host` |
| `go-service` | Go HTTP 服务（4102） | 同上 | 同上 |
| `multi-app` | 后端 + 前端双服务（4103 / 4104） | 同上 | 同上 |

```bash
bash scripts/build-all.sh   # 一次编译两端宿主 + 共用服务二进制 + 复制场景文件
# 同一用例分别用两端打开（在仓库根目录执行）：
./dist/example-go-host    multi-app dist/scenarios.txt
./dist/example-rust-host  multi-app dist/scenarios.txt
```

Go 版由库自带进程池负责启停与健康检查；Rust 版由 `src/examples/rust-host/src/runtime.rs`
在回调中真实拉起/停止子进程并做 TCP 探活（500ms × 10 次，与 Go 侧一致）。
`bash scripts/test-all.sh` 的最后一环会逐场景比对两端 `--print` 的规范字段，确保解析逻辑一致。

历史独立示例（`01-node-service` / `02-go-service` / `03-multi-app`，内嵌二进制的单文件分发形态）仍保留。

构建与验证：

```bash
bash scripts/test-all.sh       # 全量统一验证（含双端场景一致性）
bash scripts/build-examples.sh # 仅构建历史独立 Go 样例
```
