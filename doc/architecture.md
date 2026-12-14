# xlauncher 架构设计

> 统一多程序启动器库 — 当前版本（单进程架构）

---

## 一、设计目标

1. **多程序启动**：同时管理 N 个子进程，并行启动后监控存活
2. **平台抽象**：一套 API 覆盖 Windows/Linux/macOS，进程创建/隐藏/存活检测/URL 打开封装
3. **单进程 GUI**：进程池管理 + Fyne GUI 在同一进程中运行，消除跨进程通信开销和平台兼容问题
4. **最小必要**：只实现两个源项目（LunaTV、NetDiskBox）实际需要的功能，不做推测性设计

---

## 二、总体架构

```
┌───────────────────────────────────────────────────────────┐
│                   app（独立二进制）                         │
│  src/app/main.go                                          │
│  JSON 配置驱动，导入核心库                                   │
└──────────────────────┬────────────────────────────────────┘
                       │ import
┌──────────────────────▼────────────────────────────────────┐
│                src/lib 核心库                               │
│                                                           │
│  xlauncher.go    Run() 顶层 API                            │
│                                                           │
│  config/         类型定义（LauncherConfig 等）               │
│                                                           │
│  platform/       跨平台 exec + IsProcessAlive + OpenURL    │
│                                                           │
│  health.go       TCP/HTTP 健康检查                         │
│                                                           │
│  process/        多程序启动/停止/状态查询                    │
│                  并行启动，无自动重启                         │
│                  提供 Snapshot() 供 GUI 读取状态             │
│                                                           │
│  gui/            Fyne 窗口（程序卡片、状态标签、操作按钮）    │
│                  通过回调获取状态、执行命令                   │
└───────────────────────────────────────────────────────────┘
```

### 包依赖关系

| 包 | 职责 | 依赖 |
|----|------|------|
| **config** | 纯类型定义 | 标准库 |
| **platform** | OS 差异封装（exec/存活检测/open） | 标准库 |
| **health** | TCP/HTTP 端口健康检查 | 标准库 |
| **process** | 多程序启动/停止/状态 | config, platform, health |
| **gui** | Fyne 窗口渲染、用户交互 | `fyne.io/fyne/v2` |

---

## 三、进程管理

### 3.1 状态模型

```
┌─────────┐
│ 启动中   │  ← process.Start() 调用后
└────┬────┘
     │ 健康检查通过 / 无健康检查
     ▼
┌─────────┐
│ 运行中   │  ← 正常运行
└────┬────┘
     │
     ├── 进程退出 ────────→ ┌─────────┐
     │                      │ 已停止   │
     │                      └─────────┘
     └── Stop() 主动停止 ──→ ┌─────────┐
                            │ 已停止   │
                            └─────────┘
```

仅 3 个状态：**启动中** → **运行中** → **已停止**。

### 3.2 多程序并行

- 所有程序**同时启动**（goroutine per program）
- 无依赖顺序，无拓扑排序
- 每个程序独立等待健康检查
- `StopAll()` 同时停止所有程序

### 3.3 GUI 状态获取

GUI 通过回调从进程池获取状态快照，无需文件 IPC：

```
app.Run()
  ├── NewPool()                 → 创建进程池
  ├── pool.Add()  x N          → 注册程序
  ├── go pool.StartAll()        → 后台启动所有程序
  ├── gui.Run(cfg)              → 创建 Fyne 窗口（阻塞）
  │     ├── Status callback     → pool.Snapshot() 每秒调用
  │     ├── OnStop callback     → pool.ManagerByID().Stop()
  │     ├── OnRestart callback  → pool.ManagerByID().Restart()
  │     └── OnOpen callback     → 打开程序 URL
  └── pool.StopAll()            → GUI 关闭后清理
```

---

## 四、GUI 设计概述

GUI 是进程池的前端界面，在**同一进程**中运行：

- 通过 `pool.Snapshot()` 获取所有程序状态（goroutine-safe）
- 用户操作（停止/重启/打开）直接调用进程池方法
- Fyne 窗口运行在主 goroutine，状态轮询在后台 goroutine
- 窗口关闭时，进程池停止所有程序

GUI 包提供了 `gui.Run(Config)` 作为唯一入口，`Config` 结构体包含状态获取函数和操作回调。详见 [gui-design.md](gui-design.md)。

---

## 五、核心接口

### 5.1 顶层 API

```go
// Run 启动所有程序和 GUI 窗口，等待窗口关闭后清理。
func Run(cfg config.LauncherConfig) error
```

### 5.2 config — 类型定义

```go
type LauncherConfig struct {
    Programs      []ProgramDef
    LogDir        string
    HomePageURL   string
    WindowTitle   string
}

type ProgramDef struct {
    ID          string
    Cmd         string
    Args        []string
    Env         []string
    WorkDir     string
    Port        int
    HealthCheck *HealthCheckDef
    LogFile     string
}

type HealthCheckDef struct {
    Type   HealthCheckType  // "none" | "tcp" | "http"
    URL    string
    Port   int
}

type ProcessStatus int
const (
    StatusStarting ProcessStatus = iota + 1
    StatusRunning
    StatusStopped
)
```

### 5.3 process — 进程管理

```go
type Manager struct { /* 单进程生命周期 */ }

func NewManager(def config.ProgramDef, logW io.Writer) *Manager
func (m *Manager) Start(ctx context.Context) error
func (m *Manager) Stop() error
func (m *Manager) Restart(ctx context.Context) error
func (m *Manager) Status() config.ProcessStatus
func (m *Manager) Cfg() config.ProgramDef
func (m *Manager) PID() int
func (m *Manager) Wait()

type Pool struct { /* 多程序聚合 */ }

func NewPool(logger io.Writer) *Pool
func (p *Pool) Add(cfg config.ProgramDef, logW io.Writer) error
func (p *Pool) StartAll(ctx context.Context) error
func (p *Pool) StopAll(ctx context.Context) error
func (p *Pool) Snapshot() []SnapshotItem  // 供 GUI 使用的状态快照
func (p *Pool) ManagerByID(id string) *Manager
func (p *Pool) Managers() map[string]*Manager
```

### 5.4 platform — 跨平台层

```go
func StartProcess(cmdPath string, args, env []string, workDir string, stdWriter io.Writer) (*ProcessHandle, error)
func IsProcessAlive(pid int) bool
func OpenURL(url string) error
func OpenDir(dir string) error
```

### 5.5 gui — 窗口界面

```go
type ProgramStatus struct {
    ID          string
    Cmd         string
    Pid         int
    Port        int
    Status      string    // "starting" | "running" | "stopped"
    HealthCheck *struct{ Type string; Port int; URL string }
}

type Config struct {
    Title     string
    Homepage  string
    LogDir    string
    Status    func() []ProgramStatus  // 状态轮询回调
    OnStop    func(id string)
    OnRestart func(id string)
    OnOpen    func(id string)
}

func Run(cfg Config) error  // 创建 Fyne 窗口，阻塞运行
```

---

## 六、依赖图

```
xlauncher.Run()
    │
    ▼
  app.New()
    ├── config (纯类型，标准库)
    ├── platform (标准库)
    ├── process → config + platform + health
    ├── health (标准库 net/http)
    └── gui (fyne.io/fyne/v2)
```

### 外部依赖

| 组件 | 依赖 | 说明 |
|------|------|------|
| config, platform, process, health | **标准库** | 无外部依赖 |
| gui | `fyne.io/fyne/v2 v2.7.4` | Fyne 窗口框架 |

---

## 七、文件结构

```
xlauncher/
├── go.mod
│
├── src/
│   ├── lib/                     ← 核心库
│   │   ├── xlauncher.go         ← Run() 顶层 API
│   │   ├── config/              ← 类型定义
│   │   ├── process/             ← 多程序启动/停止/状态
│   │   │   ├── manager.go       ← 单进程生命周期
│   │   │   ├── pool.go          ← 多程序聚合 + Snapshot()
│   │   │   └── health.go        ← TCP/HTTP 健康检查
│   │   ├── platform/            ← 跨平台 exec + IsProcessAlive
│   │   │   ├── exec.go
│   │   │   ├── exec_unix.go
│   │   │   ├── exec_windows.go
│   │   │   └── open.go
│   │   └── gui/                 ← Fyne 窗口
│   │       ├── gui.go           ← Run() + Config
│   │       ├── card.go          ← 程序卡片组件
│   │       └── theme.go         ← Fyne 主题
│   │
│   ├── app/                     ← 独立二进制入口
│   │   ├── main.go
│   │   └── internal/jsoncfg/
│   │       └── json.go
│   │
│   └── examples/                ← 使用示例
│       ├── 01-node-service/
│       ├── 02-go-service/
│       └── 03-multi-app/
│
├── scripts/
│   ├── build-all.sh
│   ├── build-app.sh
│   └── build-lib.sh
│
└── doc/
    ├── architecture.md
    ├── gui-design.md
    └── config-spec.md
```

---

## 八、跨平台策略

| 能力 | Windows | Linux/macOS |
|------|---------|-------------|
| 进程创建 | `os/exec` | `os/exec` |
| 隐藏窗口 | `HideWindow` | 无需处理 |
| 进程组 | `CREATE_NEW_PROCESS_GROUP` | `Setpgid` |
| 存活检测 | `OpenProcess` + `GetExitCodeProcess` | `syscall.Kill(pid, 0)` |
| 打开 URL | `cmd /c start` | `xdg-open` / `open` |
| 打开目录 | `explorer` | `xdg-open` / `open` |

---

## 九、架构演进

| 版本 | 架构 | 说明 |
|------|------|------|
| v1（两进程） | 主进程 + 独立 Fyne 子进程 + 文件 IPC | 编译两个二进制，通过 JSON 文件通信 |
| **v2（单进程）** | **主进程直接创建 Fyne 窗口 + 回调通信** | **单个二进制，无 IPC 开销，消除窗口焦点问题** |

v2 解决的关键问题：
- **Windows 窗口焦点**：主进程直接创建窗口，不受前景锁定策略限制
- **分发简化**：一个二进制 vs 两个二进制
- **IPC 消除**：文件轮询 → 直接函数调用，无竞态、无残留文件
- **编译简化**：单模块单命令编译
