# xlauncher 架构设计

> 统一多程序启动器库 — 架构设计文档

---

## 一、设计目标

1. **多程序管理**：同时管理 N 个子进程，支持依赖顺序启动、健康检查、自动重启
2. **平台抽象**：一套 API 覆盖 Windows/Linux/macOS，进程隐藏、URL 打开等平台差异封装
3. **分发透明**：库只认 `ProgramDef.Cmd` 字符串路径，不关心二进制是 go:embed 解压来还是安装程序部署来。嵌入与非嵌入的差异完全被消费者消化
4. **可集成**：既可作为 Go 库被项目引用，也可作为独立二进制通过 YAML 配置驱动
5. **零循环依赖**：模块分层清晰，底层包不依赖上层包
6. **最小化外部依赖**：核心库仅依赖 Fyne（GUI 模式），YAML/CLI 解析放在独立二进制内部

---

## 二、总体架构

```
┌────────────────────────────────────────────────────────────────┐
│                        应用层 (App)                              │
│  app.New(cfg) → Run() / RunHeadless()                          │
│  聚合 config + process + gui(可选) + log + platform             │
├────────────────────────────────────────────────────────────────┤
│                                                               │
│  ┌──────────┐  ┌──────────┐  ┌──────────┐               │
│  │  process  │  │   gui    │  │   log    │               │
│  │ 进程管理   │  │ Fyne 界面 │  │ 日志轮转  │               │
│  │          │  │          │  │          │               │
│  │ Pool     │  │ Window   │  │ Rotator  │               │
│  │ Manager  │  │ Card     │  │ Multi    │               │
│  │ Scheduler│  │ Theme    │  │          │               │
│  └────┬─────┘  └────┬─────┘  └────┬─────┘               │
│       │              │             │                     │
│  ┌────▼──────────────▼─────────────▼──────────────────┐  │
│  │                      platform                            │  │
│  │  进程创建 & 隐藏 / URL 打开 / 文件管理器 / 进程组 / 信号  │  │
│  │  exec_unix.go / exec_windows.go / open_unix.go / ...    │  │
│  └────────────────────────┬───────────────────────────────┘  │
│                           │                                  │
│  ┌────────────────────────▼───────────────────────────────┐  │
│  │                      config                             │  │
│  │  LauncherConfig / ProgramDef / HealthCheck / 枚举        │  │
│  │  纯类型定义 + validate()，零外部依赖                      │  │
│  └────────────────────────────────────────────────────────┘  │
└────────────────────────────────────────────────────────────────┘
```

### 分层原则

| 层 | 职责 | 依赖方向 | 外部依赖 |
|----|------|---------|---------|
| **config** | 纯类型定义 + validate() | 无下层依赖 | **无** |
| **platform** | OS 差异封装 | → 标准库 | 无 |
| **process** | 进程生命周期管理 | → config, platform, log | 无 |
| **log** | 日志轮转写入 | → 标准库 | 无 |
| **embed** | 解压、临时目录 | → 标准库 | 无 |
| **gui** | Fyne 图形界面 | → config, process, platform | `fyne.io/fyne/v2` |
| **app** | 聚合所有子系统 | → 所有下层 | 同下层 |
| **src/app** | 独立二进制入口 | → app | 同 app |

**关键约束**：
- `config` 不得导入任何 xlauncher 内部包
- `process` 不得导入 `gui`（保证 headless 模式不依赖 Fyne）
- `gui` 可导入 `process`（读取状态渲染界面）
- `platform` 不得导入 `process` 或 `gui`

### 设计权衡：为什么 config 是独立包

`config` 包的**真实职责**不是"配置管理"，而是**充当库的公共数据类型契约**。它必须独立成包的原因是 Go 依赖图的硬约束：

```
xlauncher.Run(cfg) → app → process → 需要 ProgramDef 类型
                                         ↓
                          ProgramDef 如果在 xlauncher 根包
                                         ↓
                          process → xlauncher → app → process
                                         ↓
                                  ❌ 循环引用！
```

所以 `LauncherConfig` / `ProgramDef` 必须放在一个双方都能引用的独立包里。

**config 包不是什么**：它不是"配置管理系统"——它不内置 YAML 解析、不内置 CLI 参数覆写。这些能力只属于 `src/app` 独立二进制。

---

## 三、核心数据流

### 3.1 启动流程

```
用户
  │
  ├── [库模式] xlauncher.Run(cfg)          ← 代码传入 cfg struct
  │       │                                      (无 YAML/CLI 开销)
  │       ▼
  │  ┌───────────┐
  │  │ Validate  │ ← 校验必需字段、检查循环依赖（所有模式共享）
  │  └─────┬─────┘
  │        │ cfg
  │        ▼
  │
  └── [CLI 模式] xlauncher --config=app.yaml
       │
       ▼
  ┌──────────────┐
  │  cmd/ 内部:   │ ← YAML/CLI 解析只在独立二进制中
  │  LoadYAML()   │   库的公共 API 不暴露这些
  │  + ParseCLI() │
  └──────┬───────┘
         │ cfg
         ▼
  ┌──────────────┐
  │  App.Init    │
  │              │
  │ 1. 初始化日志 │
  │ 2. 创建 Pool │
  │ 3. 注册信号   │
  └──────┬──────┘
         │
         ▼
  ┌────────────────┐
  │  Pool.StartAll │ ← 拓扑排序 → 分批启动
  │                │
  │  Batch 0: [A,B]│── 同时启动 A, B
  │       │        │   等待健康检查
  │  Batch 1: [C]  │── C 依赖 A,B 就绪后启动
  │       │        │   等待健康检查
  │  Batch 2: [D,E]│── ...
  └──────┬────────┘
         │
         ▼
  ┌──────────────┐
  │  GUI / 等待   │ ← GUI 模式：ShowAndRun()
  │              │    Headless 模式：等待信号
  └──────┬──────┘
         │ 退出信号 (Ctrl+C / 窗口关闭 / 所有程序退出)
         ▼
  ┌──────────────┐
  │  Pool.StopAll│ ← 逆序停止（先停依赖方）
  │  + 清理资源  │ ← 删除临时文件
  └──────┬──────┘
         │
         ▼
      退出
```

### 3.2 单个进程生命周期

```
┌─────────┐
│  pending │  ← 已注册但未启动
└────┬────┘
     │ Start()
     ▼
┌──────────┐
│ starting │  ← 进程已创建，等待健康检查
└────┬─────┘
     │ 健康检查通过 / 无健康检查
     ▼
┌──────────┐
│ running  │  ← 正常运行
└────┬─────┘
     │
     ├── 进程主动退出 ────────→ ┌─────────┐
     │                          │ exited  │ ← 永不重启
     │                          └─────────┘
     ├── 进程异常退出 + 可重启 ──→ ┌──────────┐
     │                          │ restart  │ ← 延迟后重试
     │                          └────┬─────┘   │
     │                               └─────────┘ (重启次数 < max)
     │                                         → exited (重启次数 ≥ max)
     ├── 进程挂起(健康检查失败) ──→ ┌──────────┐
     │                             │ hanging  │ ← kill + 重启
     │                             └──────────┘
     └── Stop() 主动停止 ────────→ ┌─────────┐
                                  │ stopped │
                                  └─────────┘
```

### 3.3 日志流

```
程序 A stdout/stderr
        │
        ▼
  ┌──────────┐      ┌──────────────────┐
  │ 时间戳前缀 │ ──→ │ RotatingLogger A │ → /logdir/backend.log
  └──────────┘      └──────────────────┘

程序 B stdout/stderr
        │
        ▼
  ┌──────────┐      ┌──────────────────┐
  │ 时间戳前缀 │ ──→ │ RotatingLogger B │ → /logdir/search.log
  └──────────┘      └──────────────────┘

启动器自身日志
        │
        ▼
  ┌──────────┐      ┌────────────────────┐
  │ log.Printf│ ──→ │ RotatingLogger main │ → /logdir/launcher.log
  └──────────┘      └────────────────────┘
```

---

## 四、核心接口

### 4.1 App — 聚合入口

```go
type App struct {
    config  config.LauncherConfig
    pool    *process.ProcessPool
    window  fyne.Window
    logger  *log.RotatingLogger
    signals chan os.Signal
    cleanup []func() // 退出时需要清理的函数列表
}

func New(cfg config.LauncherConfig) *App
func (a *App) Run() error           // GUI 模式
func (a *App) RunHeadless() error   // 无 GUI 模式
func (a *App) Stop()                // 主动停止
```

### 4.2 ProcessPool — 多程序管理器

```go
type ProcessPool struct {
    managers map[string]*ProcessManager
    config   config.LauncherConfig
    mu       sync.RWMutex
}

func NewPool(cfg config.LauncherConfig) *ProcessPool
func (p *ProcessPool) StartAll() error              // 拓扑排序 → 分批启动
func (p *ProcessPool) StopAll()                     // 逆序停止
func (p *ProcessPool) Get(id string) *ProcessManager
func (p *ProcessPool) Statuses() map[string]ProcessStatus
func (p *ProcessPool) Subscribe() <-chan StatusEvent // 状态变更事件
func (p *ProcessPool) Close()                       // 释放资源
```

### 4.3 ProcessManager — 单进程管理器

```go
type ProcessManager struct {
    def     config.ProgramDef
    cmd     *exec.Cmd
    status  ProcessStatus
    started time.Time
    health  *healthChecker
    restarts int
    ctx     context.Context
    cancel  context.CancelFunc
    logW    io.Writer
    mu      sync.RWMutex
}

func NewManager(def config.ProgramDef, logW io.Writer) *ProcessManager
func (pm *ProcessManager) Start() error
func (pm *ProcessManager) Stop() error      // SIGTERM → 等待 → SIGKILL
func (pm *ProcessManager) Restart() error
func (pm *ProcessManager) Status() ProcessStatus
func (pm *ProcessManager) PID() int
func (pm *ProcessManager) Wait() error      // 等待进程退出
```

### 4.4 Scheduler — 启动调度器

```go
// 拓扑排序输出：每一批是无依赖可并行启动的程序
func ResolveStartOrder(programs []config.ProgramDef) ([][]config.ProgramDef, error)
// 检测循环依赖
func DetectCycle(programs []config.ProgramDef) error
```

### 4.5 GUI 组件

```go
// 构建主窗口
func BuildMainWindow(cfg config.LauncherConfig, pool *process.ProcessPool) fyne.Window

// 程序卡片（widget 接口）
type ProgramCard struct {
    widget.Card
    def     config.ProgramDef
    manager *process.ProcessManager
    status  *widget.Label
    homeBtn *widget.Button
}
func NewProgramCard(def config.ProgramDef, pm *process.ProcessManager) *ProgramCard
```

---

## 五、模块依赖图（包级别）

```
src/app
    │
    ▼
  xlauncher (app)
  │  ├──→ config
  │  ├──→ process ──→ config
  │  │               ──→ platform
  │  │               ──→ log
  │  ├──→ gui ──────→ config
  │  │               ──→ process (只读: Status())
  │  │               ──→ platform
  │  ├──→ log
  │  └──→ platform
  │
  │  src/app ──→ + gopkg.in/yaml.v3   # YAML 只在独立二进制中使用
  │
  └── 标准库 + fyne.io/fyne/v2
```

**无循环引用的保证**：
- `config` 不导入任何 xlauncher 内部包 ✅
- `platform` 不导入任何 xlauncher 内部包 ✅
- `log` 不导入任何 xlauncher 内部包 ✅
- `process` 不导入 `gui` ✅
- `gui` 只读取 `process` 的状态接口（只读方向）✅
- `app` 是唯一下层导入者，不向上导入 ✅

### 嵌入/解压辅助工具（独立于核心库）

`embed/` 目录提供可选的解压辅助函数，**不是核心模块**——库的 `process.ProcessManager` 只认 `ProgramDef.Cmd` 字符串路径，不关心二进制从哪里来。

```
xlauncher/
├── embed/
│   ├── extract.go   ← gzip 解压、临时目录管理
│   └── extract_test.go
│
├── core/            ← 核心库：types + process + gui + platform + log
│   └── ...
```

---

## 六、文件结构

```
xlauncher/
├── go.mod / go.sum / LICENSE / README.md
│
├── src/
│   ├── lib/                     ← 核心库（go get 入口）
│   │   ├── xlauncher.go         ← Run(), RunHeadless() 顶层 API
│   │   ├── config/              ← 类型定义（零外部依赖）
│   │   ├── process/             ← 进程池 / 单进程管理 / 拓扑排序
│   │   ├── log/                 ← 日志轮转 + 按程序路由
│   │   ├── platform/            ← 跨平台抽象（exec/open/console）
│   │   ├── gui/                 ← Fyne GUI（可选）
│   │   ├── app/                 ← 聚合层：组装所有子系统
│   │   └── embed/               ← gzip 解压辅助（可选）
│   │
│   ├── app/                     ← 独立二进制入口（YAML + CLI）
│   └── examples/                ← 使用示例
│       ├── 01-node-service/     ← 启动一个 Node.js HTTP 服务
│       ├── 02-go-service/       ← 启动一个 Go HTTP 服务
│       └── 03-multi-app/        ← Node + Go 同时启动 + GUI 管理
│
└── doc/                         ← 设计文档
    ├── architecture.md
    ├── config-spec.md
    ├── platform-notes.md
    ├── build-and-dist.md
    └── migration-guide.md
```

### 导入路径

```go
// 库引用者:
import "github.com/lazebird/xlauncher/src/lib"              // Run(), RunHeadless()
import "github.com/lazebird/xlauncher/src/lib/config"        // LauncherConfig, ProgramDef
import "github.com/lazebird/xlauncher/src/lib/platform"      // OpenURL, StartProcess
```

### 各文件职责概要

| 文件 | 行数预估 | 核心职责 |
|------|---------|---------|
| `src/lib/xlauncher.go` | ~20 | `Run(cfg)` 和 `RunHeadless(cfg)` 两个顶层函数 |
| `src/lib/config/config.go` | ~30 | `LauncherConfig` 结构体 + 默认值 |
| `src/lib/config/program.go` | ~30 | `ProgramDef` 结构体 |
| `src/lib/config/health.go` | ~25 | `HealthCheckDef` + 类型枚举 |
| `src/lib/config/restart.go` | ~20 | `RestartDef` + 模式枚举 |
| `src/lib/config/status.go` | ~15 | `ProcessStatus` 枚举 (iota) |
| `src/lib/config/validate.go` | ~50 | `Validate()` 必填 + 循环依赖检测 |
| `src/lib/process/pool.go` | ~150 | `ProcessPool` 多程序聚合 |
| `src/lib/process/manager.go` | ~200 | `ProcessManager` 单进程生命周期 |
| `src/lib/process/scheduler.go` | ~60 | 拓扑排序 + 批次分组 |
| `src/lib/log/rotator.go` | ~80 | 按文件大小轮转的日志写入器 |
| `src/lib/gui/window.go` | ~80 | 主窗口布局（多程序卡片列表） |
| `src/lib/gui/card.go` | ~100 | 程序状态卡片 widget |
| `src/lib/platform/*.go` | ~30 各文件 | 每平台 ~30 行 |
| `src/lib/app/app.go` | ~100 | `App.Run()` 组装所有子系统 |
| `src/lib/app/app_test.go` | ~100 | 集成测试 |

### 消费者接入后的项目结构

```
LunaTV/ (迁移后)
├── main.go                   ← 保留: 解压 Node.js + 构建环境
│                               新增: import xlauncher "github.com/lazebird/xlauncher/src/lib"
│                                     xlauncher.Run(cfg)
├── programs/                 ← go:embed 目标
│   ├── node-linux.gz
│   └── standalone-linux.gz
├── go.mod                    ← + require github.com/lazebird/xlauncher
└── (移除 go-launcher/gui/)

NetDiskBox/video/ (迁移后)
├── apps/
│   ├── gui/
│   │   └── main.go           ← 精简为: xlauncher.Run(cfg)
│   ├── backend/              ← 不变
│   └── frontend/             ← 不变
├── go.mod                    ← + require github.com/lazebird/xlauncher
└── (移除 main_windows.go 等平台代码)
```

嵌入模式的使用方式（完全在消费者 main.go 中完成，xlauncher 无感知）：

```go
func main() {
    nodePath := extractGZ(nodeData, tmpDir)    // ← 消费者自己解压
    cfg := config.LauncherConfig{
        Programs: []config.ProgramDef{
            {ID: "node", Cmd: nodePath}, // ← xlauncher 只拿到路径
        },
    }
    xlauncher.Run(cfg)
}
```

---

## 七、跨平台策略

详见 [platform-notes.md](./platform-notes.md)，核心策略：

| 能力 | Windows | Linux | macOS |
|------|---------|-------|-------|
| 进程创建 | `os/exec` | `os/exec` | `os/exec` |
| 隐藏窗口 | `CREATE_NO_WINDOW` + `-H=windowsgui` | 设置 `ProcAttr.Pdeathsig` | `SetProcessGroup` |
| 进程隔离 | `JobObject` | `Setpgid` 进程组 | 进程组 |
| 打开 URL | `cmd /c start` / `ShellExecute` | `xdg-open` | `open` |
| 打开目录 | `explorer` | `xdg-open` | `open` |
| 信号处理 | `SetConsoleCtrlHandler` | `os.Signal` | `os.Signal` |
| GUI 框架 | Fyne + OpenGL | Fyne + X11/Wayland | Fyne + Cocoa |

---

## 八、构建与分发

详见 [build-and-dist.md](./build-and-dist.md)。

核心库不关心分发模式——所有构建方式是消费者的选择：

| 消费者 | 分发方式 | xlauncher 形态 |
|--------|---------|---------------|
| LunaTV 嵌入版 | go:embed Node.js + standalone.tar.gz | `xlauncher.Run(cfg)` — Cmd 路径指向 tmpdir |
| LunaTV 安装版 | NSIS 部署 exe + node + standalone | `xlauncher.Run(cfg)` — Cmd 路径指向安装目录 |
| NetDiskBox | AppImage / NSIS | `xlauncher.Run(cfg)` — Cmd 路径指向同目录 |
| 新项目 — 便携 | go:embed 子二进制 | `xlauncher.Run(cfg)` — 消费者自己解压 |
| 新项目 — 安装 | 安装程序部署文件 | `xlauncher.Run(cfg)` — 直接填路径 |

---

## 九、与现有项目的关系

```
LunaTV go-launcher/  ──────→ 提取 process manager + gui → xlauncher
                                    │
NetDiskBox video/apps/gui/ ──→ 提取 platform 层 → xlauncher
                                    │
新项目                    ──────→ go get xlauncher 直接使用
```

详见 [migration-guide.md](./migration-guide.md)。
