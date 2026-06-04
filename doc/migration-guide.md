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
    │  xlauncher.Run(cfg)                  │
    │    ├─ process/    进程池管理         │
    │    ├─ gui/        Fyne 窗口          │
    │    ├─ platform/   跨平台 exec        │
    │    └─ config/     类型定义           │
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
    ├── gui/               ← 由 xlauncher 的 gui 包替代
    ├── build.js           ← 由 xlauncher 的构建脚本替代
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

    // 4. 启动 Fyne GUI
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
    "codeup.aliyun.com/60e7f4fa52743a5162b61dd9/lazebird/xlauncher/src/lib/config"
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
                Cmd:  "{tmpdir}/lunatv/node",
                Args: []string{"server.js"},
                Env:  env,
                Port: 3000,
            },
            {
                ID:  "standalone",
                Cmd: "{tmpdir}/lunatv/server.js",
                Env: env,
            },
        },
    }
    xlauncher.Run(cfg)
}
```

> **注意**: 迁移后 xlauncher 的模块导入路径为 `codeup.aliyun.com/.../xlauncher`（根包名为 xlauncher），`config` 包为 `.../xlauncher/src/lib/config`。

### 2.4 迁移检查清单

| 项目 | 迁移前 | 迁移后 |
|------|--------|--------|
| 解压 Node.js | `main.go` 手动解压 | **保留**（xlauncher 不管理嵌入） |
| 环境变量构建 | `main.go` `buildEnv()` | **保留**（业务逻辑不变） |
| 启动 Node.js | `main.go` `exec.Command` | `xlauncher.Run()` 内部处理 |
| Fyne 窗口 | `gui/main.go` 自建 | xlauncher 内置 Fyne 窗口 |
| 状态更新 | `gui/main.go` 手动绑定 | xlauncher 自动轮询更新 |
| 构建脚本 | `build.js` 627 行 | `go build ./src/app` |

---

## 三、NetDiskBox 迁移方案

### 3.1 当前架构

```
NetDiskBox (video/apps/gui/)
├── main.go               ← Fyne GUI + 搜索后端进程 + 浏览器打开
├── main_windows.go       ← Windows Job Object + CREATE_NO_WINDOW

NetDiskBox (video/apps/backend/process/)
├── manager.go            ← pansou 搜索的内部进程管理器
│                           自动重启 + 健康检查（HTTP）
```

### 3.2 迁移目标

```
video/apps/gui/main.go
  └── 精简为 xlauncher.Run(cfg)
       └── (移除)
           ├── main_windows.go    ← 由 xlauncher/platform 替代
           ├── 进程管理逻辑        ← 由 xlauncher/process 替代
           └── Fyne 直接操作      ← 由 xlauncher 内置 GUI 替代
```

### 3.3 迁移后 main.go

```go
package main

import (
    "codeup.aliyun.com/60e7f4fa52743a5162b61dd9/lazebird/xlauncher"
    "codeup.aliyun.com/60e7f4fa52743a5162b61dd9/lazebird/xlauncher/src/lib/config"
)

func main() {
    cfg := config.LauncherConfig{
        WindowTitle: "NetDiskBox",
        LogDir:      "{exe.dir}/logs",
        HomePageURL: "http://localhost:8080",
        Programs: []config.ProgramDef{
            {
                ID:   "backend",
                Cmd:  "{exe.dir}/netdiskbox-backend",
                Port: 8080,
                HealthCheck: &config.HealthCheckDef{
                    Type: config.HealthCheckTCP,
                    Port: 8080,
                },
            },
        },
    }
    xlauncher.Run(cfg)
}
```

---

## 四、迁移步骤通用模板

### 4.1 步骤

```
Step 1: 引入依赖
  go get codeup.aliyun.com/60e7f4fa52743a5162b61dd9/lazebird/xlauncher@latest

Step 2: 替换进程管理
  原: exec.Command / os.StartProcess / 手动监控
  新: xlauncher.Run(cfg) 内部使用 process.Pool

Step 3: 移除自建 GUI
  原: 手动 Fyne 窗口 + 按钮 + 状态标签
  新: 由 xlauncher 内置 GUI 替代（自动创建 Fyne 窗口）

Step 4: 替换构建
  原: build.js / 手动打包
  新: go build ./src/app（单步构建，单二进制输出）
```

### 4.2 go.mod 依赖

```
require (
    codeup.aliyun.com/60e7f4fa52743a5162b61dd9/lazebird/xlauncher latest
    fyne.io/fyne/v2 v2.7.4
)
```

---

## 五、不兼容变更记录

| 变更 | 影响 |
|------|------|
| Fyne 窗口布局从硬编码变为 xlauncher 自动管理 | 自定义样式需通过 Theme 覆盖 |
| 日志文件命名从自定义变为 `{id}.log` | 可通过 `ProgramDef.LogFile` 自定义 |
| 环境构建逻辑需保留在项目 main.go 中 | 无，保持原有 `buildEnv()` 调用 |
| `GUIBinaryPath` 配置移除 | 不再需要，GUI 内置在进程中 |
| `src/lib/embed` 包移除 | 嵌入逻辑完全由消费者自己处理 |

---

## 六、回滚方案

如果迁移出现问题，可以：

1. **渐进迁移**：先只迁移进程管理（使用 `process.Pool`），GUI 层后续再迁
2. **回退**：xlauncher 的 `Run()` 封装了完整流程，回退为直接 `exec.Command` 即可恢复原状
