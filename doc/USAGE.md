# xlauncher 样例使用说明

`main` 分支提供共享样例与权威规范，**不含启动器实现**。样例通过分支依赖引用实现：
Go 样例依赖 [`go`](https://github.com/lazebird/xlauncher/tree/go) 分支，
Rust 样例依赖 [`rust`](https://github.com/lazebird/xlauncher/tree/rust) 分支。
两端实现共同遵循 [接口契约 v1.6](CONTRACT.md) 与 [UI 规范 v1.9](UI_SPEC.md)。

## 选择哪套实现

| 需求 | 推荐分支 | 入口 |
| --- | --- | --- |
| 希望库自带进程编排、健康检查与日志 | `go` | `xlauncher.Run(config.LauncherConfig)` |
| 已有进程编排，只需嵌入一个状态窗口 | `rust` | `xlauncher::run(&LauncherConfig) -> String` |
| 只想复用视图层、自行管理全部行为 | `go` 视图层 | `gui.Run(gui.Config)` |

两端都通过单一回调（`Go: OnAction func(Action)` / `Rust: on_action: Arc<dyn Fn(Action)>`）外发按钮意图，
耗时操作由宿主放到后台，不阻塞 GUI 事件循环。语言细节见各实现分支的 README。

## 共享场景定义

`src/examples/scenarios.txt` 是两端样例的单一事实来源。同一场景用 Go / Rust 宿主分别打开，
界面与功能一致（均遵循 UI 规范 v1.9）。格式：

```text
[场景名]
title=窗口标题
homepage=主页 URL（为空则隐藏主页按钮）
log_dir=日志目录（为空则隐藏日志按钮）
detail=补充信息
note=提示行
program=逻辑ID|命令名|主页 URL|参数
```

`build-all.sh` 会把该文件复制到 `dist/`，宿主默认读取同目录的 `scenarios.txt`。

## 参数对照

| 契约参数 | Go 字段 | Rust 字段 | 备注 |
| --- | --- | --- | --- |
| title | `Config.Title` / `LauncherConfig.WindowTitle` | `LauncherConfig.title` | 为空默认 `xlauncher` |
| homepage | `Config.Homepage` / `LauncherConfig.HomePageURL` | `LauncherConfig.home_url` | 为空隐藏主页按钮，不在信息区显示 |
| log_dir | `Config.LogDir` | `LauncherConfig.log_dir` | 为空隐藏日志按钮 |
| detail | `Config.Detail` | `LauncherConfig.detail` | 补充信息，为空不占位 |
| note | `Config.Note` | `LauncherConfig.note` | 提示行，为空不占位 |
| programs | `Config.Programs` | `LauncherConfig.programs` | 程序行列表 |

完整状态键、色调键与 `Action` 协议见 [接口契约 v1.6](CONTRACT.md)。

## 构建与验证

```bash
bash scripts/test-all.sh   # Go + Rust 样例构建 + 共享场景一致性
bash scripts/build-all.sh  # 生成 dist/example-go-host、dist/example-rust-host

./dist/example-go-host    multi-app dist/scenarios.txt
./dist/example-rust-host  multi-app dist/scenarios.txt
```

Go 样例的 `@go` 依赖与 Rust 样例的 `branch="rust"` 依赖分别解析到对应实现分支的具体提交，
写入 `go.sum` / `Cargo.lock` 后固定。详见 [分支定位与版本策略](RELEASE.md)。
