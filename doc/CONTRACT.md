# xlauncher 统一接口契约（v1.6）

> v1.6 变更（2026-12-14，不改字段与 Action 协议）：全局「主页」「日志」由「置灰禁用」改为
> **按配置值显示/隐藏**：`homepage` / `home_url` 为空时主页按钮隐藏，`log_dir` 为空时日志按钮隐藏，
> 隐藏后不占位且退出仍靠右，可见性每次刷新重新判定。至此程序行「打开」、全局「主页」「日志」、
> 补充信息、提示行全部遵循按需显示策略。
>
> v1.5 变更（覆盖 v1.3 的「状态文本正常字体色」约定）：状态文本按色调键着色，使用高对比深色值
> （见 [UI_SPEC.md](UI_SPEC.md#3-色调配色)），提升可读性；命令行与补充信息仍用正常字体颜色。
> 所有文本框仍为普通可编辑文本框（可选中、Ctrl+C 复制、支持水平拖动查看），但须去除输入框边框/底色，
> 呈现普通文本观感；单行按钮须为标准按钮外观（不得退化为纯文本）。字段与 Action 协议不变，兼容 v1.4。
>
> v1.4 变更：状态文本、命令行与补充信息改用普通文本框（可编辑、可选中、Ctrl+C 复制、正常字体色），
> 不再使用只读输入框；命令行超长截断但须支持鼠标水平滚动/拖动查看完整内容（不实现 hover）；
> 信息区删除主页地址行，仅补充信息按需显示。字段与 Action 协议不变，兼容 v1.3。
>
> v1.3 变更：明确状态文本使用正常字体颜色（色调仅由圆点表达）；按钮可见性规则由「显示/隐藏或启用/禁用」
> 收紧为**按状态显示/隐藏**，隐藏按钮不占栅格宽度；「打开」按钮文案须完整显示。字段与 Action 协议不变，兼容 v1.2。
>
> v1.2 变更：澄清 `detail` 为**窗口级全局配置**（信息区只展示全局一条），`ProgramView.detail` 标记弃用；
> 明确全局「主页」「日志」按钮的启用态须随地址内容变化**动态同步**（不再是首帧一次性判定）；
> 细化提示行配色/字号，见 [UI_SPEC.md](UI_SPEC.md)。本版本无破坏性字段增删，兼容 v1.1。
>
> v1.1 变更：删除「主页提示」参数；新增 `note`（提示行内容）与 `detail`（补充信息）作为按需展示参数。

本文件是 `go` 与 `rust` 两个实现分支的共同契约源。两个实现对外暴露的**功能、参数与状态语义**以本文为准；
工具链相关的差异（例如 Go 传图标路径、Rust 传 PNG 字节）属于适配层差异，不改变契约本身。

UI 的视觉与文案规范见 [UI_SPEC.md](UI_SPEC.md)。

---

## 1. 分层与职责

| 层 | Go 实现 | Rust 实现 | 说明 |
| --- | --- | --- | --- |
| 进程编排 | `xlauncher.Run(config.LauncherConfig)` | 宿主应用负责 | Go 库自带进程池与健康检查；Rust crate 只做窗口，进程由调用方管理 |
| 视图层 | `gui.Run(gui.Config)` | `xlauncher::run(&LauncherConfig)` | **契约覆盖层**：两边的配置字段、状态模型、Action 协议一致 |

契约覆盖的是视图层。Go 额外拥有进程管理能力，这是实现差异，不要求 Rust 复制。

---

## 2. 统一数据模型

### 2.1 运行状态键（machine state）

状态键是机器可读的契约值：**禁止把中文展示文本当作状态判断依据**。

| 键 | 含义 | 色调 | 默认文案 |
| --- | --- | --- | --- |
| `starting` | 启动中 | `warn` | 启动中 |
| `running` | 运行中 | `ok` | 运行中 |
| `stopping` | 停止中 | `warn` | 停止中 |
| `stopped` | 已停止 | `idle` | 已停止 |
| `failed` | 失败 | `fail` | 失败 |

未知状态一律按 `stopped` 处理（展示为"已停止"，色调 `idle`）。

### 2.2 色调键

`ok` / `warn` / `fail` / `idle`，颜色映射见 [UI_SPEC.md](UI_SPEC.md#3-色调配色)。

### 2.3 单个程序快照 `ProgramView`

视图层只读取快照，不修改业务状态。

| 字段 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `id` | string | 是 | 程序唯一标识；Action 以此定位目标 |
| `cmd` | string | 否 | 命令行展示文本（Go 侧由 `Cmd` 提供） |
| `state` | string | 是 | 2.1 中的状态键 |
| `text` | string | 否 | 状态展示文本；为空时按 state 的默认文案填充 |
| `tone` | string | 否 | 色调键；为空时按 state 推导；同时用于状态圆点色与状态文本文字色（两者均为 tone 映射的高对比深色，见 UI 规范第 3 节） |
| `url` | string | 否 | 服务访问地址；为空时"打开"按钮隐藏 |
| `detail` | string | 否 | **Deprecated（v1.2）**：补充信息统一为窗口级 `Detail`（见第 3 节），此字段保留兼容但不参与渲染 |

### 2.4 按钮可见性规则

由 `state` 唯一决定，与展示文本无关。表中「显示」指控件**可见且可用**，「隐藏」指控件不渲染、不占栅格宽度
（不得仅置灰禁用）；「按 url」表示 url 非空才显示：

| state | 启动 | 停止 | 重启 | 打开 |
| --- | --- | --- | --- | --- |
| `starting` | 隐藏 | 显示 | 隐藏 | 按 url |
| `running` | 隐藏 | 显示 | 显示 | 按 url |
| `stopping` | 隐藏 | 隐藏 | 隐藏 | 按 url |
| `stopped` | 显示 | 隐藏 | 隐藏 | 按 url |
| `failed` | 显示 | 隐藏 | 隐藏 | 按 url |

按钮须呈现为标准按钮外观（有可见背景/边框，可带主题图标），不得退化为纯文本标签；文案须完整可读，
宽高由实现保证不被窗口或固定槽位截断；顺序固定为 启动 → 停止 → 重启 → 打开，可见按钮右对齐。

---

## 3. 对外配置

视图层配置统一包含以下参数（语言命名差异见表后说明）：

| 契约字段 | Go (`gui.Config` / `config.LauncherConfig`) | Rust (`LauncherConfig`) | 说明 |
| --- | --- | --- | --- |
| 标题 | `Title` / `WindowTitle` | `title` | 为空时默认 `xlauncher` |
| 主页地址 | `Homepage` / `HomePageURL` | `home_url`（`StatusView`） | 为空时"主页"按钮**隐藏且不占位**；可见性须随内容变化动态同步；v1.4 起**不在信息区展示** |
| 日志目录 | `LogDir` | `log_dir` | 为空时"日志"按钮**隐藏且不占位**；非空时显示 |
| 窗口图标 | `IconPath` | `icon` | 调用方注入，库不内嵌默认图标 |
| 补充信息 | `Detail` | `detail`（`StatusView`） | **窗口级全局唯一**，非空时在信息区以普通文本框展示（可选中复制），为空则该行不占位；不逐程序展示 |
| 提示行内容 | `Note` | `note` | 由调用方提供，非空时在末行显示，为空则不创建该行 |
| 程序快照 | `Status() []ProgramStatus` | `status: Arc<Mutex<StatusView>>` | Go 用拉取函数，Rust 用共享快照；语义一致 |
| 动作回调 | `OnAction func(Action)` | `on_action: Arc<dyn Fn(Action)>` | 统一为单回调，见第 4 节 |

命名适配说明：Go 使用导出式驼峰字段，Rust 使用 snake_case 字段，属于语言习惯差异。

`detail` / `note` 的展示遵循 UI 规范 4.1 的按需原则：`detail` 控制信息区（非空才显示），
`note` 单独控制提示行；`homepage` 自 v1.4 起不参与信息区展示，仅控制全局「主页」按钮显示/隐藏与 OpenHome 动作。
程序 `url` 控制对应行「打开」按钮；`log_dir` 控制全局「日志」按钮。五者皆不影响程序区与「退出」的固定存在。

---

## 4. Action 协议

所有按钮意图统一为带 ID 的 Action，由视图层转发给宿主的 `on_action` 回调：

| 契约动作 | Go | Rust | 触发来源 |
| --- | --- | --- | --- |
| 启动 | `Action{Kind: ActionStart, ID: id}` | `Action::Start(id)` | 单行"启动" |
| 停止 | `Action{Kind: ActionStop, ID: id}` | `Action::Stop(id)` | 单行"停止" |
| 重启 | `Action{Kind: ActionRestart, ID: id}` | `Action::Restart(id)` | 单行"重启" |
| 打开服务 | `Action{Kind: ActionOpen, ID: id}` | `Action::Open(id)` | 单行"打开" |
| 打开主页 | `Action{Kind: ActionOpenHome}` | `Action::OpenHome` | 全局"主页" |
| 打开日志 | `Action{Kind: ActionOpenLogs}` | `Action::OpenLogs` | 全局"日志" |
| 退出 | `Action{Kind: ActionQuit}` | `Action::Quit` | 全局"退出" / 关闭窗口 |

约束：

- 耗时操作不得在视图事件循环中执行，必须由宿主放到后台线程/goroutine。
- 全局按钮的可见性由配置值决定（v1.6）：`homepage`/`home_url` 为空则「主页」隐藏，`log_dir` 为空则「日志」隐藏；
  **每次刷新都重新判定**，值由空变非空后须自动显示、被清空后须自动隐藏（禁止只在窗口首帧判定一次）。
  隐藏的按钮不占位，退出始终靠右。
- `Quit` 由宿主记录退出原因；视图层只负责触发。
- 兼容旧接口：Go 保留 `OnStop/OnRestart/OnOpen`，Rust 保留 `Service` 枚举与旧状态字段，
  但新代码统一使用上表的 Action 与 `ProgramView`。

---

## 5. 兼容与演进

- 契约版本随文档头部 `vN` 递增；破坏性变更必须升版本并同步两个实现。
- 旧字段标记 `Deprecated` 但至少保留一个版本周期。
- 任一实现新增参数前，先更新本文与 [UI_SPEC.md](UI_SPEC.md)，再改代码。
