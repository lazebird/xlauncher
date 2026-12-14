# 项目长期约定

## 分支结构（GitHub 远端）
- `main`（当前统一主线；v1.7 UI 修复已推送，最新提交号以 git log 为准）：含 Go 实现（go.mod、src/lib、src/app）+ Rust 实现（Cargo.toml、src/Cargo.toml、src/src）+ 双版本样例（共享场景 + Go/Rust 两宿主 + 历史 Go×3）+ 文档 + 脚本；可在 main 下一次构建、统一验证。
- `go`、`rust`：历史平行分支，保留原有实现与 USAGE.md，不再作为开发主线；规范以 main 为准。
- 文档：`doc/USAGE.md` 为统一说明，`doc/USAGE-go.md` / `doc/USAGE-rust.md` 为语言细节；CONTRACT.md / UI_SPEC.md 以 main 版本为准（CONTRACT 当前 v1.6 / UI_SPEC 当前 v1.9）。
- 目录共存要点：Go 用 `src/lib`、`src/app`、`src/examples`；Rust 用根 `Cargo.toml`（workspace members = ["src", "src/examples/rust-host"]）+ `src/Cargo.toml` + `src/src/`，无路径冲突。
- 双版本样例：`src/examples/scenarios.txt` 是 Go/Rust 宿主共享的单一事实来源（零依赖纯文本，三用例 node/go/multi）；Go 宿主 `src/examples/go-host` 复用库进程池，Rust 宿主 `src/examples/rust-host` 用 runtime.rs 真实管理子进程 + TCP 探活。`build-all.sh` 一次编译两端宿主（dist/example-go-host、dist/example-rust-host）+ 共用服务二进制 dist/services/；`test-all.sh` 的 [8/8] 逐场景 diff 两端 --print 字段确保解析一致。同一用例两端界面/功能几乎一致。

## 统一视图层契约（数据 v1.6 / 呈现 v1.9，当前版本）
- 状态键：starting / running / stopping / stopped / failed；未知按 stopped。
- 色调键：ok / warn / fail / idle → #4CAF50 / #FF9800 / #B00020 / #9E9E9E（圆点标准色）；状态文字色（v1.5，高对比深色）→ #1B5E20 / #E65100 / #B00020 / #616161。两套映射并存：圆点用标准色，状态文本用文字色。
- 数据：ProgramView{id, cmd, state, text, tone, url, detail}；Go 用 `Status()` 拉取，Rust 用 `Arc<Mutex<StatusView>>`。
- 动作：Start/Stop/Restart/Open 均带 String ID，另有 OpenHome/OpenLogs/Quit；统一单回调（Go OnAction / Rust on_action），耗时操作由宿主放后台。
- 图标由调用方注入，库不内嵌；Go 传路径，Rust 传 PNG 字节。
- v1.3 变更：状态文本用正常字体颜色（对比度），tone 仅用于状态圆点；按钮按状态**显示/隐藏**（不占宽、不重排、右对齐），不得仅置灰；「打开」文案必须完整显示。字段/Action 不变，兼容 v1.2。
- v1.4 变更：状态文本/命令行/补充信息统一为**普通文本框**（可编辑、可选中、Ctrl+C 复制、正常字体色），淘汰 readOnlyEntry / Output 只读框；命令行超长截断但须鼠标水平滚动/拖动查看选中完整内容，**不做 hover**；主页地址行删除（homepage 仅控制全局主页按钮启用态与 OpenHome）。字段/Action 不变，兼容 v1.3。
- v1.5 变更（覆盖 v1.3 正常字体色约定）：状态文本**按 tone 文字色着色**（高对比深色），圆点仍标准色；所有文本框须**去输入框边框/底色**（融入行背景的纯文本观感，而非灰色只读框）；按钮须**标准按钮外观**（Go HighImportance+主题图标、Rust FLTK Button），不得退化成纯文本。命令行/补充信息仍正常前景色。字段/Action 不变，兼容 v1.4。
- v1.6 呈现调整（2026-12-14，不改数据契约）：Go 文本区**弃用 Entry 改 LowImportance Button**（Fyne Entry 覆盖主题仍残留下划线，任何容器包裹都会触发；自定义 renderer 隐藏 border 会让文本一起消失，不可行）；无框纯文本、左对齐、点击复制完整内容，命令行超长截断 14 字符但复制完整值。Rust 补充信息/全局栏/提示行**统一贴底**（bottom_layout 纯坐标函数 + 单测），按钮新增与 Fyne 同款 SVG 图标（`src/src/icons.rs`）。两端均不再支持鼠标拖选部分文本，改为点击复制整行（v1.4 的 Ctrl+C 选中方案已废止，Rust Input 仍可选中 + Ctrl+C）。
- v1.7 呈现修复（2026-12-14，不改数据契约）：两端点击文本即复制完整值并短暂显示「已复制 ✓」600ms（Go 另有系统通知）；Go 提示行用 canvas.Text + `clickableText` 透明层，Rust 提示行用 `src/src/note.rs` 的 `bind_note_copy()` 给 Frame 注册 `handle()`。Rust 按钮加 `Align::ImageNextToText` 让图标文案同行、`button_group_spacer()` 动态前置 spacer 保持按钮组右对齐、note 显式 `Align::Left`。
- v1.8 / 契约 v1.6 变更（2026-12-14，不改字段与 Action）：**按需显示覆盖全部值驱动元素**。程序行「打开」按 `url`、全局「主页」按 `Homepage`/`home_url`、「日志」按 `LogDir`/`log_dir`、补充信息按 `detail`、提示行按 `note`；空值时完全隐藏、不占位，退出始终靠右。全局主页/日志由「置灰禁用」改为 Show/Hide，可见性每次刷新重新判定。
- **Fyne 布局坑**：`Container.Resize` 遇到相同尺寸直接 return，隐藏子控件后不会重排；全局栏可见性变化后必须 `actionBar.Refresh()`（其 Refresh 会调 layout）才能让 HBox 跳过隐藏控件。程序行按钮则是从 `buttons.Objects` 移除（不是 Hide），单测要检查 cells 引用而非 `Visible()`。
- Rust 全局栏已抽到 `src/src/action_bar.rs`（`ActionBarControls` / `build_action_bar` / `action_bar_spacer(extra)`，spacer = `ROW_W - (extra+1)*(BUTTON_W+GAP)`，extra 为可见主页/日志数，退出恒可见）；view.rs 的 `pub(crate)` 常量/helper 供其复用。
- **FLTK Pack 顺序坑（v1.9）**：全局栏控件创建顺序必须是 `主页 → 日志 → spacer → 退出`；spacer 若放最前面会把主页/日志一起推到右侧（v1.8 曾引入此回归）。主页/日志按需隐藏后动态收缩 spacer 让退出仍靠右。
- **FLTK 事件坑**：`app::event_mouse_button()` 对非鼠标事件返回无效值会 transmute panic（exit 134，窗口一启动就 abort）；必须用 `app::event_button()`（i32）+ 先判 `Event::Push` 短路再读按钮。
- v1.9 边距策略（用户拍板）：**两端上下贴边、留白 0**。Go 用 Border 铺满 640×400（middle 顶 y=0、bottom 底 y=400），Rust 用 `CONTENT_TOP=0`/`CONTENT_BOTTOM=400`；左右仍各 20px（Go 卡片栅格 600 宽、Rust `CONTENT_X=20`）。曾短暂给 Go 加四边 20px padding 试图对齐旧 Rust，但用户要的是 Rust 收紧而非 Go 变大，已回退。

## 布局规范（UI_SPEC v1.9）
- 窗口 640×400，内容宽 600（左右边距 20），上下贴边、留白 0。
- 固定分区只有程序区与全局栏的「退出」；信息区、提示行、全局主页/日志与程序行「打开」均按需显示，空内容不占位。
- 分区顺序：① 程序区（行高 30、间距 8）→ ② 信息区（按需，仅补充信息 26px，无框纯文本点击复制；v1.4 删除主页地址行）→ ③ 全局栏(32) → ④ 提示行（按需 26px，note 非空才显示，左对齐，两端可点击复制）。
- v1.1 删除：固定主页地址行、汇总行、homepage hint 参数；HomepageHint/COPY_HINT 常量标记 Deprecated 但保留兼容。
- 程序行栅格：圆点槽 20 + ID 92 + 命令行 110 + 状态 112 固定列 + 按钮组 266（容器固定 4×62+3×6；v1.5 单按钮 68px，最多同时 3 个=216<266）；按钮顺序固定 启动→停止→重启→打开；状态/命令行普通文本框，命令行可横向滚动查看完整路径。
- 全局栏：主页 → 日志 → 弹性间隔 → 退出（主页/日志靠左、退出恒显示且靠右）；主页/日志对应地址为空时**隐藏且不占位**（v1.8）；文案统一中文。spacer 必须在主页/日志之后，否则三者全挤右侧（v1.9 修复）。
- 配置字段：Go `Config.Detail` / `Note`，Rust `StatusView.detail` / `LauncherConfig.note`。
- v1.2 澄清/新增：
  - `detail` 为窗口级全局唯一（信息区只显示一条），`ProgramView.detail` / `ProgramStatus.Detail` 弃用但不参与渲染。
  - 全局「主页」「日志」按钮可见性须每次刷新按 home_url/log_dir 内容重新判定（v1.8 起空→隐藏、非空→显示，取代旧的禁用/启用），不得只首帧判定。
  - 提示行显式 rgb(110,110,110)/11px（Go 用 canvas.Text，Rust 用 Frame set_label_color/size）；程序行间距显式 8px（Go 用 layout.NewCustomPaddedVBoxLayout）。
  - v1.3 实现要点：Go 按钮行用零 padding HBox + fixedGap（4×62+3×6=266），按 Controls 重组可见按钮；Rust 用 status_text_color()=Foreground。
  - v1.4 实现要点：Go 用普通 widget.Entry（默认 TextTruncateClip 内建单行横向滚动 + 拖动选中 + 复制，cmd 设等宽字体）；Rust 用普通 Input（Font::Courier，去掉 set_readonly/FlatBox/ROW_BG）；两端 infoArea 只放补充信息，非空才占位。
  - v1.5 实现要点：Go 加 plainFieldTheme + container.NewThemeOverride 包 Entry（InputBackground/InputBorder→Transparent 去框感，Foreground 可覆盖为状态色；ColorForWidget→widget.Theme→ThemeOverride 链路生效），labelTheme.fg 随 tone 更新；ToneTextColor 映射高对比深色；按钮 emphasisButton=NewButtonWithIcon+HighImportance（MinSize 68×36）。Rust 用 tone_text_color(tone) 给 status Input set_text_color，shown_tone 变化才写回。
  - dist/ 二进制陷阱：dist 下 xlauncher/example-* 是 2026-06-15 旧版（含英文 Stop/Running、无中文），不含任何 UI 改动；排查"改动没生效"先确认用户跑的是自编译新版还是旧二进制。

## 版本与发布（doc/RELEASE.md）
- **默认无需打 tag**：统一 main 可直接作 dep——Go `go get github.com/lazebird/xlauncher/src/lib@main`；Rust `{ git="...", branch="main" }`（workspace 根在仓库根、crate 在 src/）。解析后由 go.mod / Cargo.lock 锁定具体 commit，可复现。历史 `@go` / `branch="rust"` 仍可用。
- 旧 tag v0.1.0/v0.2.0 指向早期 Rust 祖先、不含 go.mod，不要按旧 tag 取依赖；Cargo.toml 仍是 0.1.0。
- 可选 tag：主线用 `vX.Y.Z`；历史兼容用 `go/vX.Y.Z`、`rust/vX.Y.Z`；规范用 `spec-vX.Y.Z`（当前 spec-v1.5.0）。旧 tag 保留但标注旧结构；打 tag 时同步 Cargo version。
- 打 tag / 建 Release 属对外发布动作，尚未执行，需维护者确认。

## 工程约束
- 所有进程退出路径必须记录退出原因日志（Rust 侧 `system::append_exit_reason`）。
- **统一门禁 `bash scripts/test-all.sh`**：一次验证 gofmt / go vet / go test / go build(lib+app) / Go 样例编译（内嵌二进制齐备时）/ cargo fmt+test --workspace（含 rust-host）/ clippy pedantic + 圈复杂度 + 文件规模，要求全绿零告警。单独 Rust 门禁为 `scripts/lint.sh`。
- Go 未必在默认 PATH，脚本会自动补 `/usr/local/go/bin`。
- 离线 cargo：当前缓存下 `rm Cargo.lock && cargo test --workspace --offline` 可自举；旧的 find-msvc-tools --precise 0.1.17 workaround 已失效勿用。
- GitHub SSH 需 `GIT_SSH_COMMAND='ssh -F /dev/null -o StrictHostKeyChecking=accept-new'` 绕过系统 ssh_config 权限问题。
