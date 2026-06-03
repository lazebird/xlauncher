# xlauncher 迁移指南

> 从现有项目迁移到统一 xlauncher 库的方案

---

## 一、迁移总览

```
LunaTV (go-launcher/)       NetDiskBox (video/apps/gui/)
         │                           │
         ▼                           ▼
    ┌─────────────────────────────────────┐
    │         xlauncher (统一库)           │
    │                                     │
    │  提取模式        适配模式             │
    │  process/   ←   main.go 的进程管理    │
    │  gui/       ←   main.go 的 Fyne 界面  │
    │  platform/  ←   两套平台代码合并       │
    │  log/       ←   新建                  │
    │  config/    ←   从硬编码提取           │
    └─────────────────────────────────────┘
```

迁移不改动程序自身的业务逻辑，只将"启动管理"职责委托给 xlauncher。

---

## 二、LunaTV 迁移方案

### 2.1 当前架构

```
LunaTV go-launcher/
├── main.go               ← 入口：嵌入 Node.js + standalone.tar.gz
│                           解压 → 环境构建 → 启动 Node.js → 启动 Fyne GUI
├── gui/main.go           ← Fyne 窗口：状态显示 + 主页/日志目录按钮
├── gui/gui_interrupt.go  ← 中断信号处理
├── build.js              ← 627 行多阶段构建脚本
└── build/                ← Node.js standalone 构建产物
```

### 2.2 迁移目标

```
LunaTV/
├── main.go               ← 保留：嵌入 + 解压 + 环境构建的业务逻辑
│   └── 调用 xlauncher.Run(cfg) 代替手动启动
│
├── programs/              ← go:embed 目标
│   ├── node-linux.gz
│   └── standalone-linux.gz
│
└── (移除)
    ├── gui/               ← 由 xlauncher/gui 替代
    ├── build.js           ← 由 xlauncher/tools/embed-packer 替代
    └── ...
```

### 2.3 main.go 迁移前后对比

**迁移前（LunaTV 原代码伪码）**：
```go
func main() {
    // 1. 解压 Node.js + standalone
    nodePath := extractNodeJS()
    standalonePath := extractStandalone()

    // 2. 构建环境变量
    env := buildEnv(nodePath, standalonePath)

    // 3. 启动 Node.js
    nodeCmd := exec.Command(nodePath, "server.js")
    nodeCmd.Env = env
    nodeCmd.Start()

    // 4. 启动 Fyne GUI（自身进程）
    a := app.New()
    w := a.NewWindow("LunaTV")
    // ... 状态显示、按钮绑定 ...
    w.ShowAndRun()
}
```

**迁移后（使用 xlauncher）**：
```go
package main

import (
    _ "embed"
    "codeup.aliyun.com/60e7f4fa52743a5162b61dd9/lazebird/xlauncher"
    "codeup.aliyun.com/60e7f4fa52743a5162b61dd9/lazebird/xlauncher/config"
)

//go:embed programs/node-linux.gz
var nodeData []byte

//go:embed programs/standalone-linux.gz
var standaloneData []byte

func main() {
    // 保留：环境构建业务逻辑
    env := buildAppEnv()

    cfg := config.LauncherConfig{
        WindowTitle: "LunaTV",
        LogDir:      "{exe.dir}/logs",
        Programs: []config.ProgramDef{
            {
                ID:   "node",
                Name: "Node.js 服务",
                Cmd:  "{tmpdir}/lunatv/node",
                // 嵌入数据由 xlauncher 自动解压管理
                Embedded: config.EmbeddedData{
                    Data:     nodeData,
                    Compress: true,
                },
                Env: env,
                HealthCheck: config.HealthCheckDef{
                    Type: config.HealthCheckPort,
                    Port: 3000,
                },
            },
            {
                ID:   "standalone",
                Name: "业务应用",
                Cmd:  "{tmpdir}/lunatv/server.js",
                Embedded: config.EmbeddedData{
                    Data:     standaloneData,
                    Compress: true,
                },
                Env:         env,
                DependsOn:   []string{"node"},
                HomepageURL: "http://localhost:3000",
            },
        },
    }
    xlauncher.Run(cfg)
}
```

### 2.4 LunaTV 迁移检查清单

| 项目 | 迁移前 | 迁移后 | 备注 |
|------|--------|--------|------|
| 解压 Node.js | `main.go` 手动解压 | `xlauncher/embed.Extract()` | 逻辑简化 |
| 环境变量构建 | `main.go` `buildEnv()` | **保留** | 业务逻辑不变 |
| 启动 Node.js | `main.go` `exec.Command` | `ProcessManager.Start()` | |
| Fyne 窗口 | `gui/main.go` 自建 | `xlauncher/gui.BuildMainWindow()` | |
| 状态更新 | `gui/main.go` 手动绑定 | `ProgramCard` 组件自动订阅 | |
| 主页按钮 | `gui/main.go` 硬编码 URL | `ProgramDef.HomepageURL` 配置化 | |
| 日志目录 | `gui/main.go` 硬编码路径 | `LauncherConfig.LogDir` 配置化 | |
| 构建脚本 | `build.js` 627 行 | `Makefile` + `tools/embed-packer` | 大幅简化 |
| 退出信号 | `gui/gui_interrupt.go` | `App.Run()` 内置信号处理 | |

---

## 三、NetDiskBox 迁移方案

### 3.1 当前架构

```
NetDiskBox (video/apps/gui/)
├── main.go               ← Fyne GUI + 搜索后端进程 + 浏览器打开
├── main_windows.go       ← Windows Job Object + CREATE_NO_WINDOW
│
NetDiskBox (video/apps/backend/process/)
├── manager.go            ← pansou 搜索的内部进程管理器
│                           自动重启 + 健康检查（HTTP）
```

### 3.2 迁移目标

```
video/apps/gui/main.go
  └── main.go ← 精简为 xlauncher.Run(cfg)
       └── (移除)
           ├── main_windows.go    ← 由 xlauncher/platform 替代
           ├── 进程管理逻辑        ← 由 xlauncher/process 替代
           └── Fyne 直接操作      ← 由 xlauncher/gui 替代

video/apps/backend/process/manager.go
  └── 内部保留：pansou 的特殊管理逻辑
  └── 或重构为：使用 xlauncher/process 作为底层
```

### 3.3 两级管理架构处理

NetDiskBox 当前有**两级进程管理**：

```
GUI 启动器 → Start → 后端 (Go Gin) → 内部管理 → pansou 搜索
                                                     │
                                               (自动重启 + 健康检查)
```

两种迁移方案：

**方案 A：保持两级（推荐，改动最小）**

```go
// video/apps/gui/main.go — 迁移后
func main() {
    cfg := config.LauncherConfig{
        WindowTitle: "NetDiskBox",
        LogDir:      "{exe.dir}/logs",
        Programs: []config.ProgramDef{
            {
                ID:   "backend",
                Name: "后端服务",
                Cmd:  "{exe.dir}/netdiskbox-backend",
                HomepageURL: "http://localhost:8080",
                HealthCheck: config.HealthCheckDef{
                    Type: config.HealthCheckPort,
                    Port: 8080,
                },
                // 后端内部管理 pansou，xlauncher 不感知
            },
        },
    }
    xlauncher.Run(cfg)
}
```

**方案 B：拍平为一级（更透明）**

```go
func main() {
    cfg := config.LauncherConfig{
        WindowTitle: "NetDiskBox",
        Programs: []config.ProgramDef{
            {
                ID:   "backend",
                Name: "后端服务",
                Cmd:  "{exe.dir}/netdiskbox-backend",
                HomepageURL: "http://localhost:8080",
            },
            {
                ID:   "pansou",
                Name: "搜索引擎",
                Cmd:  "{exe.dir}/pansou",
                Optional: true,
                DependsOn: []string{"backend"},
                HealthCheck: config.HealthCheckDef{
                    Type: config.HealthCheckHTTP,
                    URL:  "http://localhost:8889/health",
                },
                Restart: config.RestartDef{
                    Mode: config.RestartOnFailure,
                    MaxRetries: 0,  // 无限重试
                },
            },
        },
    }
    xlauncher.Run(cfg)
}
```

### 3.4 NetDiskBox 迁移检查清单

| 项目 | 迁移前 | 迁移后 | 备注 |
|------|--------|--------|------|
| Job Object | `main_windows.go` | `xlauncher/platform/exec_windows.go` | |
| `CREATE_NO_WINDOW` | `main_windows.go` | `platform.StartProcess()` | |
| 进程组 | `main.go` Unix 实现 | `xlauncher/platform/exec_unix.go` | |
| URL 打开 | `main.go` 手动 | `xlauncher/platform.OpenURL()` | |
| 目录打开 | `main.go` 手动 | `xlauncher/platform.OpenDir()` | |
| Fyne 窗口 | `main.go` 自建 | `xlauncher/gui.BuildMainWindow()` | |
| pansou 管理 | `backend/process/manager.go` | 保留（方案A）或平铺（方案B） | |

---

## 四、迁移步骤通用模板

### 4.1 四步迁移法

```
Step 1: 引入依赖
  go get codeup.aliyun.com/60e7f4fa52743a5162b61dd9/lazebird/xlauncher@latest

Step 2: 替换进程管理
  原: exec.Command / os.StartProcess / 手动监控
  新: xlauncher/process.ProcessPool

Step 3: 替换 GUI
  原: 手动 Fyne 窗口 + 按钮 + 状态标签
  新: xlauncher/gui.BuildMainWindow(cfg, pool)

Step 4: 替换构建
  原: build.js / 手动打包
  新: Makefile + xlauncher/tools/embed-packer
```

### 4.2 minigo.mod 依赖

```
require (
    codeup.aliyun.com/60e7f4fa52743a5162b61dd9/lazebird/xlauncher v0.1.0
    fyne.io/fyne/v2 v2.5.0        // 如果使用 GUI 模式
)
```

---

## 五、不兼容变更记录

| 变更 | 影响 | 迁移方式 |
|------|------|---------|
| Fyne 窗口布局从硬编码变为 ProgramCard 动态布局 | GUI 样式可能略变 | 通过 Theme 覆盖样式 |
| 日志文件命名从自定义变为 `{id}.log` | 日志文件名变更 | 通过 `ProgramDef.LogFile` 自定义 |
| 环境构建逻辑需保留在项目 main.go 中 | 无 | 保持原有 `buildEnv()` 调用 |
| 构建脚本从 build.js 变为 Makefile | 构建命令变化 | 适配 CI 配置 |

---

## 六、回滚方案

如果迁移出现问题，可以：

1. **单程序回滚**：xlauncher 的 ProcessManager 与现有代码结构相似，回退为直接 `exec.Command` 代价小
2. **GUI 回滚**：xlauncher/gui 是可选层，退回自建 Fyne 窗口不影响进程管理
3. **渐进迁移**：可以先只迁移 process 层（headless 模式），GUI 层后续再迁
