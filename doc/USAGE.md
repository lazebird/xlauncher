# xlauncher 统一使用说明

`main` 分支同时提供 Go 与 Rust 两套实现，共同遵循 [接口契约 v1.6](CONTRACT.md) 与
[UI 规范 v1.9](UI_SPEC.md)。本文给出选择指引与参数对照；语言细节见：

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
| homepage | `Config.Homepage` / `LauncherConfig.HomePageURL` | `StatusView.home_url` | 空时主页按钮隐藏且不占位；v1.4 起不渲染地址行 |
| detail | `Config.Detail` / `LauncherConfig.Detail` | `StatusView.detail` | 窗口级全局唯一，非空在信息区显示 |
| note | `Config.Note` / `LauncherConfig.Note` | `LauncherConfig.note` | 非空在末行显示（灰色 11px） |
| log_dir | `Config.LogDir` / `LauncherConfig.LogDir` | `LauncherConfig.log_dir` | 空时日志按钮隐藏且不占位 |
| icon | `Config.IconPath`（文件路径） | `LauncherConfig.icon: Option<Vec<u8>>`（PNG 字节） | 库不内嵌图标 |
| statuses | `Config.Status() []ProgramStatus` | `LauncherConfig.status: Arc<Mutex<StatusView>>` | Go 拉取 / Rust 共享快照 |
| on_action | `Config.OnAction func(Action)` | `LauncherConfig.on_action` | 统一单回调 |

`ProgramView` 字段：`id / cmd / state / text / tone / url / detail`（`detail` 自 v1.2 弃用）。
状态键 `starting / running / stopping / stopped / failed`；色调键 `ok / warn / fail / idle`。

## v1.5 视觉约定（含 v1.6 / v1.7 呈现调整、v1.8 按需显示与 v1.9 边距对齐）

- 状态文本按色调键着色（圆点色与文字色两套映射，均为高对比深色），命令行与补充信息保持正常前景色。
- **v1.6**：命令行、状态文本与补充信息改为**无框纯文本**（Go 用 LowImportance Button，
  Rust 用无边框 Input）。Go 侧点击文本即把完整内容放入剪贴板；超长命令行显示省略号，
  复制仍取完整值。此前用可编辑 Entry 覆盖主题的方式会在 Fyne 中残留输入框下划线，
  已弃用。
- 按钮为标准按钮外观且**两端均带图标**（Go 用 Fyne 主题图标，Rust 内嵌同款 SVG），
  按状态显示/隐藏，隐藏不占宽，顺序固定为 启动 → 停止 → 重启 → 打开。
- **v1.6**：补充信息、全局栏与提示行统一贴窗口底部；内容为空时不占位。
- **v1.7**：两端路径/状态/补充信息/提示行点击即复制完整值，并有界面内「已复制 ✓」短暂提示
  （Go 另发系统通知；Rust 文本框仍可选中 + Ctrl+C）。Rust 按钮图标与文案水平并排、
  程序区按钮右对齐、提示行左对齐且支持左键点击复制。
- **v1.8**：全部值驱动元素按需显示——程序行「打开」按 `url`、全局「主页」按 `homepage`/`home_url`、
  「日志」按 `log_dir`、信息区按 `detail`、提示行按 `note`；未设置对应值时完全隐藏、不占位，
  且每次刷新重新判定（隐藏后退出仍靠右）。
- **v1.9**：两端上下贴边（留白 0）——Go 用 Border 铺满 640×400，Rust 用 `CONTENT_TOP=0` /
  `CONTENT_BOTTOM=400`（左右仍各 20px）；全局栏 spacer 移至主页/日志之后，主页/日志靠左、
  退出靠右（修复 v1.8 把它们一起推到右侧的回归）。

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
