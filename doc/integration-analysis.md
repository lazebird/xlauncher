# xlauncher 集成架构分析

> 从业务项目的实际集成视角，分析 xlauncher 当前架构的问题并提出改进方案。
>
> 核心理念：业务项目只需一次 `go build`，得到一个包含 GUI + 进程管理的单文件 .exe。
>
> ✅ **已实施**: 本文档的分析直接促成了 2026-06-04 的单进程架构重构。当前 xlauncher 已采用单进程方案，详见 [architecture.md](./architecture.md)。本文保留作为决策过程的历史记录。

---

## 一、业务项目的集成需求

### 1.1 典型场景

以 LunaTV / NetDiskBox 为例，业务项目需要：

```
myapp.exe (单文件分发)
  ├── Fyne GUI 窗口            ← 显示状态、控制按钮
  ├── 进程管理器               ← 启动/停止/重启子服务
  ├── 健康检查 + 日志          ← 监控子服务存活
  └── 嵌入的子服务二进制       ← //go:embed 打包
       ├── node.exe + server.js
       ├── backend-server
       └── web-ui
```

用户期望的构建方式：

```bash
# 一次编译 → 一个 .exe
go build -ldflags="-H=windowsgui -s -w" -o myapp.exe .
```

### 1.2 基础事实

> **xlauncher 从设计上就是纯 GUI 启动器**，不存在任何无 GUI 的使用场景。`x` 代表 GUI。
>
> 所有"核心库保持零外部依赖"、"第三方无 GUI 使用"等假设都不成立。

业务项目对 xlauncher 的集成需求只有一条：**导入一个包，调用一个函数，得到一个单文件 .exe**。

### 1.3 当前使用方式

xlauncher 暴露的 API：

```go
import "codeup.aliyun.com/.../xlauncher/src/lib"

cfg := config.LauncherConfig{...}
xlauncher.Run(cfg)  // 启动进程 + 启动 GUI 子进程
```

从 API 看，业务项目确实只需要调用一个函数。但内部实现隐藏了两个进程：

```
myapp.exe (业务项目)
  └── import xlauncher.Run(cfg)
        └── src/lib/app.Run()
              ├── pool.StartAll()          ← 启动子服务
              ├── runWithGUI()
              │     ├── findGUIBinary()    ← 寻找 xlauncher-gui.exe
              │     ├── 创建临时 status file
              │     ├── 创建临时 cmd dir
              │     └── exec.Command("xlauncher-gui.exe", ...) ← 第二个进程
              │           └── 文件轮询 IPC
              └── wait GUI exit
```

业务项目的 `go build` 只编译了 `myapp.exe`，但运行时还需要 `xlauncher-gui.exe`。

**问题：既然 GUI 是必选项，为什么 GUI 被拆成了独立进程？**

---

## 二、当前架构的问题

### 2.1 两进程分离没有解决任何实际需求

xlauncher 没有"无 GUI 的第三方消费者"，不存在"核心库必须零外部依赖"的需求。

当前两进程架构的"理由"实际上都是不存在的假设场景：

| 声称的目的 | 实际情况 |
|-----------|---------|
| "核心库保持零外部依赖" | ❌ 不存在非 GUI 的第三方消费者 |
| "不需要 GUI 的可以不装 CGO" | ❌ GUI 是必选项，CGO 绕不开 |
| "GUI 独立二进制可被多个项目复用" | ❌ 每个业务项目按需编译，不存在"复用 GUI 二进制"的场景 |

**结论：两进程分离解决的是一个不存在的问题。**

### 2.2 两进程引入的实际问题

| 问题 | 代价 |
|------|------|
| 窗口无法前台 (issue #13) | Windows 前景锁阻止子进程 SetForegroundWindow |
| 文件 IPC | status file 1s 轮询 + cmd file 写入，竞态、延迟、临时文件残留 |
| 需要分发两个文件 | 业务项目需同时打包 xlauncher.exe + xlauncher-gui.exe |
| GUI 二进制查找 | `findGUIBinary()` 搜索 PATH 和 exe 目录，不可靠 |
| 信号协调 | 父进程退出需 kill 子进程，反之亦然 |
| 进程间状态同步复杂 | 两边的 status 定义、cmd 协议需保持一致 |
| 调试困难 | 两个进程的日志分开，IPC 竞态问题难以复现 |

### 2.3 当前 API 与实现的不匹配

```go
// 表面：一个简单的调用
xlauncher.Run(cfg)

// 实际：启动了两个进程 + 文件 IPC + 进程间信号协调
```

这种"看起来简单，内部复杂"的架构，把复杂性从业务项目转移到了 xlauncher 内部，但转移得不彻底——业务项目仍然需要处理 GUI 二进制分发的问题。

---

## 三、正确方案：单进程架构

### 3.1 架构对比

```
当前 (两进程):
┌─────────────────────┐    文件 IPC      ┌──────────────────────┐
│ xlauncher.exe       │ ──────────────→  │ xlauncher-gui.exe   │
│ process.Manager     │  status.json     │ Fyne Window          │
│ platform.StartProcess│ ←────────────── │ status polling       │
│                      │  cmd.json       │ cmd writing          │
│                      │                 │ process NOT here     │
└─────────────────────┘                  └──────────────────────┘

改进 (单进程):
┌─────────────────────────────────────────┐
│ myapp.exe (一个进程)                     │
│                                         │
│  ├── Fyne 主循环 (goroutine)            │
│  │     └── 窗口创建、事件处理            │
│  ├── process.Manager (goroutine)        │
│  │     ├── 子进程启动/停止               │
│  │     ├── 健康检查                     │
│  │     └── 日志处理                     │
│  ├── 状态同步 (channel, 无需文件)        │
│  └── 信号处理                           │
└─────────────────────────────────────────┘
```

### 3.2 核心变化

| 维度 | 两进程 | 单进程 |
|------|--------|--------|
| 状态同步 | 文件 (status.json, 1s 轮询) | Go channel (实时) |
| 命令传递 | 文件 (cmd.json) | 函数调用 / channel |
| 窗口生命周期 | 子进程独立管理 | 主 goroutine 管理 |
| 构建产物 | 2 个 .exe | 1 个 .exe |
| 前景窗口 | 子进程受前景锁限制 | 本进程直接 SetForegroundWindow |
| 编译命令 | 两步 (build-app.sh) | 一步 `go build` |

### 3.3 业务项目集成示例

```go
// myapp/main.go — 业务项目的入口
package main

import (
    "embed"
    "os"
    "path/filepath"

    "codeup.aliyun.com/.../xlauncher"  // ← 唯一的 import
)

//go:embed services/backend services/frontend
var serviceBinaries embed.FS

func main() {
    // 解压嵌入的服务
    backendPath := extract("services/backend")
    frontendPath := extract("services/frontend")

    // 单进程运行：GUI + 进程管理
    xlauncher.Run(xlauncher.Config{
        WindowTitle: "MyApp",
        HomePageURL: "http://localhost:8080",
        Programs: []xlauncher.Program{
            {ID: "backend", Cmd: backendPath, Port: 8080},
            {ID: "frontend", Cmd: frontendPath, Port: 3000},
        },
    })
}
```

构建：

```bash
go build -ldflags="-H=windowsgui -s -w" -o myapp.exe .
# → 单个 myapp.exe，包含全部内容
```

### 3.4 包结构变化

**前提**：xlauncher 是纯 GUI 启动器，不存在非 GUI 场景。所有包都在同一个 module 下，Fyne 直接作为 xlauncher 的依赖。

```
当前:
xlauncher/
  go.mod            ← 无 Fyne 依赖
  go.mod            ← src/lib/gui/go.mod 有 Fyne 依赖 (独立 module)
  src/
    lib/            ← 核心库 (process, platform, config, log)
      gui/          ← 独立 module + package main，编译为独立二进制
    app/            ← xlauncher.exe 入口 (纯进程管理，无 GUI)

改进:
xlauncher/
  go.mod            ← 直接依赖 fyne.io/fyne/v2 (唯一 module)
  process/          ← 进程管理 (不导入 Fyne，纯内部实现)
  platform/         ← 平台抽象
  config/           ← 配置类型
  log/              ← 日志
  gui/              ← Fyne 组件 (导入 Fyne)
    window.go
    theme.go
    card.go
  run.go            ← Run() 入口: 组合 process + gui (导入 Fyne)
  cmd/xlauncher/main.go  ← 3行转发
```

`process/`、`platform/` 这些包不导入 Fyne，但这不是设计目标——只是它们不需要 Fyne 的功能而已。整个 xlauncher 就是一个整体。

---

## 四、集成流程对比

### 4.1 当前流程

```
业务项目开发:
  1. 编写 main.go，调用 xlauncher.Run(cfg)
  2. 编译业务二进制: go build -o myapp.exe .
  3. 编译 xlauncher-gui: go build -C src/lib/gui -o xlauncher-gui.exe
  4. 分发: myapp.exe + xlauncher-gui.exe + 配置文件
  5. 用户运行 myapp.exe
       └─ 搜索 xlauncher-gui.exe (路径/PATH)
       └─ 创建临时文件
       └─ 启动 xlauncher-gui.exe (子进程)
       └─ 等待子进程退出
```

问题：步骤 2-3 需要两个构建命令，步骤 4-5 需要两个文件在运行时正确配对。

### 4.2 改进流程

```
业务项目开发:
  1. 编写 main.go，调用 xlauncher.Run()
  2. 一步编译: go build -ldflags="-H=windowsgui" -o myapp.exe .
  3. 分发: myapp.exe (单文件)
  4. 用户运行 myapp.exe
       └─ 创建 Fyne 窗口 (同进程)
       └─ 启动子服务 (同进程 goroutine)
       └─ 状态通过 channel 实时同步
       └─ 窗口关闭 → 停止所有子服务 → 退出
```

---

## 五、分析与结论

### 5.1 两进程分离的起源

两进程架构是为了将 Fyne 的 CGO 依赖从进程管理代码中"隔离"出去。但 xlauncher 是纯 GUI 启动器，不存在非 GUI 场景，这种隔离没有实际意义。

Fyne 只是一个 Go 库，直接 `import` 就能用，不需要子进程。Go 的静态编译保证：Fyne 依赖只影响最终链接的二进制，不影响编译过程。

### 5.2 为什么现在要改

1. **业务项目需要单文件分发** — 这是真实需求，两进程架构违背了它
2. **窗口前景问题** (issue #13) — 两进程架构的直接后果
3. **IPC 复杂度** — 不必要的文件轮询和竞态隐患
4. **没有非 GUI 场景** — 分离的前提就不存在

### 5.3 改造成本

| 工作项 | 难度 | 影响范围 |
|--------|------|---------|
| 整合 GUI 窗口到主进程 | 中 | src/lib/gui/ → 移入主二进制 |
| 移除文件 IPC | 中 | src/lib/app/app.go 重写 runWithGUI |
| 移除 findGUIBinary | 低 | 直接删除 |
| 移除 GUIBinaryPath 配置 | 低 | config.go 去掉该字段 |
| GUI 代码保持 package main | 低 | 改为可导入的 package |
| 构建脚本简化 | 低 | build-app.sh/build-all.sh 合并为一步 |

---

## 六、推荐方案

### 方案：单进程架构（推荐）

将 GUI 代码从独立二进制改为 xlauncher module 下的普通 gui 包。业务项目只 import `xlauncher`，所有依赖在同一 module。

```
myapp.exe
  └── xlauncher.Run()
        ├── pool.StartAll()          ← goroutine 管理子进程
        └── gui.Run()                ← 同进程 Fyne 主循环
              ├── 实时状态 (channel)
              └── 操作命令 (直接调用)
```

核心改动：

1. **`src/lib/gui/`** 从独立 module + `package main`，改为 `package gui`，归入 xlauncher 主 module
2. **`src/lib/app/app.go`** 不再 spawn 子进程，改为 goroutine 运行 GUI
3. **状态同步** 从 `status.json` 文件轮询改为 `chan StatusUpdate`
4. **命令传递** 从 `cmd.json` 写入改为直接调用 `pool.Restart(id)` / `pool.Stop(id)`

```go
// xlauncher/run.go — 唯一的入口
func Run(cfg Config) error {
    pool := process.NewPool(cfg.Programs)
    
    return gui.Run(gui.Config{
        Title:  cfg.WindowTitle,
        Status: pool.StatusChan(),  // ← chan StatusUpdate
        Commands: gui.CommandHandlers{
            Stop:    pool.Stop,
            Restart: pool.Restart,
        },
    })
}
```

### 预备方案：保持两进程但解决焦点问题

如果暂时不改，至少需修复 issue #13：

```go
// src/lib/app/app.go
import "golang.org/x/sys/windows"

func allowGUIForeground() {
    mod := windows.NewLazyDLL("user32.dll")
    proc := mod.NewProc("AllowSetForegroundWindow")
    proc.Call(windows.ASFW_ANY)
}

func (a *App) runWithGUI(...) error {
    allowGUIForeground()  // ← 在 Start() 前调用
    guiCmd.Start()
    // ...
}
```

但这只是打补丁，不解决根本架构问题。

---

## 七、总结

| 维度 | 当前架构 | 建议架构 |
|------|---------|---------|
| 进程数 | 2 | 1 |
| 构建步骤 | 2 步 | 1 步 |
| 分发文件 | 2 个 | 1 个 |
| 状态同步 | 文件轮询 (1s) | Go channel (实时) |
| 操作延迟 | ~500ms (文件轮询) | 即时 (函数调用) |
| 窗口焦点 | 有 bug (issue #13) | 无此问题 |
| 调用 API | `xlauncher.Run(cfg)` | `xlauncher.Run(cfg)` (不变) |
