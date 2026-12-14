# Go 实现接口使用说明

> 本实现以 `main` 分支的 [接口契约 v1.6](CONTRACT.md) 与 [UI 规范 v1.9](UI_SPEC.md) 为基础。
> 两份文档随本分支一同保留，便于离线查阅；**规范冲突时以 main 分支为准**。
> 本文只描述 Go 特有的参数、API 与构建方式。

## 1. 定位

Go 实现既提供视图层，也自带进程编排：

- `github.com/lazebird/xlauncher/src/lib`：顶层入口 `xlauncher.Run`，校验配置、启动进程池、运行 GUI。
- `src/lib/config`：零外部依赖的类型契约 `LauncherConfig` / `ProgramDef`。
- `src/lib/process`：进程池、健康检查、日志。
- `src/lib/gui`：Fyne 视图层，`gui.Run(gui.Config)` 是契约覆盖的接口。

## 2. 快速使用（推荐）

```go
package main

import (
    "log"

    "github.com/lazebird/xlauncher/src/lib"
    "github.com/lazebird/xlauncher/src/lib/config"
)

func main() {
    cfg := config.LauncherConfig{
        WindowTitle:  "xlauncher - demo",
        HomePageURL:  "http://127.0.0.1:4040",
        Detail:       "监听 4040 端口", // 可选；非空时在信息区显示
        Note:         "业务页面请在系统默认浏览器中打开。", // 可选；非空时在末行显示
        LogDir:       "data",
        IconPath:     "assets/logo.png", // 可选；库不内嵌图标
        Programs: []config.ProgramDef{
            {
                ID:      "backend",
                Cmd:     "./server",
                Args:    []string{"--port", "4040"},
                WorkDir: "./server",
                URL:     "http://127.0.0.1:4040",
            },
        },
    }
    if err := xlauncher.Run(cfg); err != nil {
        log.Fatal(err) // 退出原因必须记录
    }
}
```

配置也会从 `config.json` 加载，见 `src/app/main.go`；文件不存在时会写出 `default-config.json`。

## 3. 视图层单独使用（与 Rust 对齐的接口）

如果宿主自行管理进程，可以直接调用视图层，接口与 Rust 分支的 `run(&LauncherConfig)` 对齐：

```go
import "github.com/lazebird/xlauncher/src/lib/gui"

err := gui.Run(gui.Config{
    Title:    "xlauncher - demo",
    Homepage: "http://127.0.0.1:4040",
    Detail:   "监听 4040 端口", // 可选；非空时在信息区显示
    Note:     "业务页面请在系统默认浏览器中打开。", // 可选；非空时在末行显示
    LogDir:   "data",
    Status: func() []gui.ProgramStatus {
        return []gui.ProgramStatus{{
            ID: "backend", Cmd: "./server --port 4040",
            URL: "http://127.0.0.1:4040",
            State: gui.StateRunning, // starting/running/stopping/stopped/failed
        }}
    },
    OnAction: func(a gui.Action) {
        // Action{Kind: start|stop|restart|open|open_home|open_logs|quit, ID: ...}
        // 耗时操作请放到 goroutine，勿阻塞 Fyne 事件循环
    },
})
```

### 参数对照

| 契约参数 | Go 字段 | 备注 |
| --- | --- | --- |
| title | `Config.Title` / `LauncherConfig.WindowTitle` | 为空默认 `xlauncher` |
| homepage | `Config.Homepage` / `LauncherConfig.HomePageURL` | 为空时主页按钮隐藏且不占位；不在信息区显示；可见性随内容变化动态同步 |
| detail | `Config.Detail` / `LauncherConfig.Detail` | 窗口级全局唯一，非空时在信息区显示，为空则整行不占位；不逐程序展示 |
| note | `Config.Note` / `LauncherConfig.Note` | 非空时在末行显示（rgb(110,110,110)/11px），为空则不创建该行 |
| log_dir | `Config.LogDir` / `LauncherConfig.LogDir` | 为空时日志按钮隐藏且不占位；非空时显示 |
| icon | `Config.IconPath` / `LauncherConfig.IconPath` | Go 传文件路径；Rust 传 PNG 字节 |
| statuses | `Config.Status() []ProgramStatus` | Go 用拉取函数；Rust 用 `Arc<Mutex<StatusView>>` |
| on_action | `Config.OnAction func(Action)` | 统一为单回调 |

`ProgramStatus` 支持契约的 `State` / `Text` / `Tone` 字段；旧的 `Status` 与 `Detail` 字段仍可用但已弃用，
补充信息统一由**窗口级**的 `Config.Detail` 提供（信息区只显示一条，不逐程序展示），`ProgramStatus.Detail` 不参与渲染。
新代码应使用 `State`。`OnStop` / `OnRestart` / `OnOpen` 仅在 `OnAction` 为空时生效。

布局遵循 UI 规范 v1.9：固定分区只有程序区与全局栏的「退出」；程序行「打开」、全局「主页」「日志」、
信息区（补充信息）与提示行均按对应值是否存在显示，不占位；不再有固定的主页地址行与汇总行。

## 4. Go 特有能力

- 进程池：`ProgramDef` 支持 `Cmd` / `Args` / `Env` / `WorkDir` / `HealthCheck` / `URL`。
- 健康检查：`HealthCheckDef{Period, Retry}`；未显式配置时在设置 `URL` 后自动启用。
- 退出：GUI 关闭后 `Run` 统一调用 `pool.StopAll`（10s 超时），错误由调用方记录。

## 5. 构建与验证

```bash
go test ./src/lib/...
go build ./src/app
```

构建脚本见 `scripts/`；平台差异见 `doc/platform-notes.md`。
