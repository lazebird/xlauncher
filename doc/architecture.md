# xlauncher 架构设计

> 统一多程序启动器库 — 简化版架构
>
> 适用版本：重构后

---

## 一、设计目标

1. **多程序启动**：同时管理 N 个子进程，启动后监控存活
2. **平台抽象**：一套 API 覆盖 Windows/Linux/macOS，进程创建/隐藏/存活检测/URL 打开封装
3. **零外部依赖（核心库）**：核心库仅使用标准库，不依赖 Fyne 或其他第三方包
4. **GUI 分离**：Fyne GUI 作为独立二进制嵌入，修改 GUI 代码不影响业务逻辑编译速度
5. **最小必要**：只实现两个源项目（LunaTV、NetDiskBox）实际需要的功能，不做推测性设计

---

## 二、总体架构

```
┌───────────────────────────────────────────────────────────┐
│                   app （独立二进制）                        │
│  src/app/main.go                                          │
│  YAML 配置驱动，导入核心库                                   │
│  保留备用，不参与核心设计                                    │
└──────────────────────┬────────────────────────────────────┘
                       │ import
┌──────────────────────▼────────────────────────────────────┐
│                src/lib 核心库（零外部依赖）                  │
│                                                           │
│  xlauncher.go    Run() 顶层 API                           │
│                                                           │
│  process/        多程序启动/停止/状态查询                    │
│                  并行启动，无状态机，无自动重启               │
│                                                           │
│  health.go       TCP/HTTP 健康检查                         │
│                                                           │
│  platform/       跨平台 exec + IsProcessAlive + OpenURL    │
│                                                           │
│  log/            多路日志（每程序独立文件，无轮转）           │
│                                                           │
│  config/         类型定义（LauncherConfig 等）              │
│                                                           │
│  embed/          解压 + 临时目录工具                        │
│                                                           │
│  gui/            //go:embed 嵌入的独立 Fyne 二进制          │
│                  启动时释放到临时目录 → 子进程运行            │
└───────────────────────────────────────────────────────────┘
```

### 分层原则

| 层 | 职责 | 外部依赖 |
|----|------|---------|
| **config** | 纯类型定义 | **无** |
| **platform** | OS 差异封装（exec/存活检测/open） | 标准库 |
| **health** | TCP/HTTP 端口健康检查 | 标准库 |
| **process** | 多程序启动/停止/状态 | config, platform, health |
| **log** | 多路日志写入 | 标准库 |
| **embed** | gzip 解压、临时目录 | 标准库 |
| **gui** | 独立 Fyne 二进制（嵌入） | `fyne.io/fyne/v2`（仅此模块） |

---

## 三、进程管理简化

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
     │                      │ 已停止   │ ← 记录退出，不再重启
     │                      └─────────┘
     └── Stop() 主动停止 ──→ ┌─────────┐
                            │ 已停止   │
                            └─────────┘
```

仅 3 个状态：**启动中** → **运行中** → **已停止**。无 restarting/error 状态机。

### 3.2 多程序并行

- 所有程序**同时启动**（goroutine per program）
- 无依赖顺序，无拓扑排序
- 每个程序独立等待健康检查
- `StopAll()` 同时停止所有程序

### 3.3 GUI 状态获取

核心库在启动每个程序后，将程序信息写入**临时状态文件**（JSON）：

```json
{
  "programs": [
    {"id": "node-api", "pid": 12345, "port": 4101, "health_type": "http", "health_url": "http://localhost:4101/health"},
    {"id": "go-api", "pid": 12346, "port": 4102, "health_type": "tcp"}
  ]
}
```

GUI 子进程：
1. 启动时接收状态文件路径作为 CLI 参数
2. 轮询 `platform.IsProcessAlive(pid)` + 可选端口健康检查
3. 更新界面状态

---

## 四、GUI 分离策略

借鉴 LunaTV 模式：

```
编译时：
  src/lib/gui/main.go      → 独立编译为 Fyne 二进制
  go build -o gui_embed.bin ./
  
运行时：
  核心库通过 //go:embed 嵌入 gui_embed.bin
  Run() 时：
    1. 将所有程序状态写入临时 JSON 文件
    2. 将 gui_embed.bin 释放到临时目录
    3. 启动子进程：gui_embed.bin --status-file=/tmp/xxx/status.json
    4. 等待 GUI 子进程退出
```

优势：
- 修改 GUI 代码只需重编 gui 目录，核心库不变
- 核心库不导入 Fyne，编译快，零外部依赖
- 不需要 GUI 的消费者可以不嵌入 GUI 二进制

---

## 五、核心接口

### 5.1 顶层 API

```go
// Run 启动所有程序。如果配置了 GUI 模式，启动嵌入的 GUI 子进程。
func Run(cfg config.LauncherConfig) error

// RunHeadless 启动所有程序，无 GUI，等待信号退出。
func RunHeadless(cfg config.LauncherConfig) error
```

### 5.2 config — 类型定义

```go
type LauncherConfig struct {
    Programs    []ProgramDef
    LogDir      string
    HomePageURL string
    GUIMode     bool
    WindowTitle string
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
    URL    string           // HTTP 检查地址
    Port   int              // TCP 检查端口
}

type HealthCheckType string

// ProcessStatus 程序运行状态
type ProcessStatus int

const (
    StatusStarting ProcessStatus = iota
    StatusRunning
    StatusStopped
)
```

去掉了：`RestartDef`、`Duration`、`StatusChangeEvent`、`DependsOn`、`validate.go`、`duration.go`。

### 5.3 process — 进程管理

```go
// Manager 管理单个程序
type Manager struct { /* ... */ }

func NewManager(def config.ProgramDef, logW io.Writer) *Manager
func (m *Manager) Start(ctx context.Context) error
func (m *Manager) Stop() error
func (m *Manager) Status() config.ProcessStatus
func (m *Manager) PID() int
func (m *Manager) WaitReady(ctx context.Context) error
func (m *Manager) Wait()  // 等待进程退出

// Pool 管理多个程序
type Pool struct { /* ... */ }

func NewPool(logger io.Writer) *Pool
func (p *Pool) Add(cfg config.ProgramDef, logW io.Writer) error
func (p *Pool) StartAll(ctx context.Context) error
func (p *Pool) StopAll(ctx context.Context) error
func (p *Pool) ManagerByID(id string) *Manager
func (p *Pool) Managers() map[string]*Manager
```

去掉了：`Subscribe()`、`Restart()`、`shouldRestart()`、`runLoop()` 中的重启逻辑。

### 5.4 platform — 跨平台层

```go
// StartProcess 启动程序
func StartProcess(cmdPath string, args, env []string, workDir string, stdWriter io.Writer) (*ProcessHandle, error)

// IsProcessAlive 检测进程是否存活（跨平台）
func IsProcessAlive(pid int) bool

// OpenURL 打开 URL
func OpenURL(url string) error

// OpenDir 打开目录
func OpenDir(dir string) error
```

新增 `IsProcessAlive`，各平台实现：
- Unix: `syscall.Kill(pid, syscall.Signal(0))` — signal 0 仅检测存活
- Windows: `OpenProcess` + `GetExitCodeProcess` → 检查 `STILL_ACTIVE(259)`

### 5.5 log — 日志

```go
// MultiLogger 管理多个日志文件
type MultiLogger struct { /* ... */ }

func NewMultiLogger(dir string) *MultiLogger
func (m *MultiLogger) Get(programID, logFile string) (io.Writer, error)
func (m *MultiLogger) Close() error
```

去掉了：`RotatingLogger`、`CleanOldBackups`、`rotateIfNeeded`。每个程序独立文件，但无大小轮转。

### 5.6 embed — 解压工具

保持不变，仅辅助函数。

---

## 六、依赖图

```
xlauncher.Run()
    │
    ▼
  app.New()
    ├── config (纯类型，零依赖)
    ├── platform (标准库)
    ├── process → config + platform + health + log
    ├── health (标准库 net/http)
    └── log (标准库 + os)
    
  GUI（独立二进制）
    ├── fyne.io/fyne/v2
    ├── 读取状态文件 → platform.IsProcessAlive() + net.DialTimeout
    └── 不导入核心库
```

### 外部依赖

| 组件 | 依赖 | 说明 |
|------|------|------|
| 核心库 | **无** | 全部标准库 |
| gui/ | `fyne.io/fyne/v2` | 独立二进制，不污染核心库 |
| src/app/ | `gopkg.in/yaml.v3` | 独立二进制，YAML 解析 |

---

## 七、文件结构（重构后）

```
xlauncher/
├── go.mod
│
├── src/
│   ├── lib/                     ← 核心库
│   │   ├── xlauncher.go         ← Run(), RunHeadless()
│   │   ├── config/              ← 类型定义（零外部依赖）
│   │   ├── process/             ← 多程序启动/停止/状态
│   │   │   ├── manager.go       ← 单进程生命周期
│   │   │   └── pool.go          ← 多程序聚合
│   │   ├── log/                 ← 多路日志（无轮转）
│   │   │   └── multi.go
│   │   ├── platform/            ← 跨平台 exec + IsProcessAlive
│   │   │   ├── exec.go
│   │   │   ├── exec_unix.go
│   │   │   ├── exec_windows.go
│   │   │   └── open.go
│   │   ├── health.go            ← TCP/HTTP 健康检查
│   │   ├── embed/               ← gzip 解压、临时目录
│   │   └── gui/                 ← 独立 Fyne 二进制
│   │       └── main.go
│   │
│   ├── app/                     ← 独立二进制入口（保留备用）
│   │   ├── main.go
│   │   └── internal/yamlcfg/
│   │       └── yaml.go
│   │
│   ├── examples/                ← 使用示例
│   │   ├── 01-node-service/     ← 启动 Node.js HTTP 服务
│   │   │   ├── main.go + node_*.go + build.sh + server/
│   │   ├── 02-go-service/       ← 启动 Go HTTP 服务
│   │   │   ├── main.go + build.sh + server/
│   │   └── 03-multi-app/        ← 同时启动 backend + frontend
│   │       ├── main.go + build.sh + backend/ + web/
│   │
│   ├── scripts/build-examples.sh     ← 逐个调用各示例 build.sh
│   └── dist/                    ← 构建输出（.gitignore）
│
└── doc/
    ├── architecture.md
    ├── architecture-review.md
    └── launcher-comparison.md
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
