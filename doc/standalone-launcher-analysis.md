# 独立 GUI 启动器可行性分析报告

## 概述

本文分析将 LunaTV 和 NetDiskBox 的 Go+Fyne GUI 启动器功能抽象为**独立可复用模块**的可行性，并回答"LunaTV 能否采用 NetDiskBox 的非嵌入式方案同时保持单文件分发"这一核心问题。

---

## 一、现有实现比较

### 1.1 两种架构模式

| 维度 | LunaTV（嵌入式） | NetDiskBox（非嵌入式） |
|------|-----------------|----------------------|
| **二进制数量** | 1 个（单文件） | 3+ 个（GUI + 后端 + 搜索服务） |
| **资源存储** | `//go:embed` 编译时嵌入 | 文件系统路径搜索 |
| **CGO 依赖** | 仅 GUI 子模块需要 | GUI 主程序需要（Fyne） |
| **启动速度** | 慢（需解压 tar.gz + gz） | 快（直接执行） |
| **构建复杂度** | 高（多阶段 + 符号链接修补） | 低（各组件独立编译） |
| **控制台隐藏** | `-H=windowsgui` + `FreeConsole` | `CREATE_NO_WINDOW` + `-H=windowsgui` |

### 1.2 启动器功能矩阵

| 功能点 | LunaTV | NetDiskBox | 复用度 |
|--------|--------|------------|--------|
| 启动子进程 | ✅ Node.js server.js | ✅ Go 后端 | 高（抽象子进程接口） |
| GUI 窗口 | ✅ 3 按钮 + 状态 | ✅ 2 按钮 + 状态 | 高（可配置按钮） |
| 主页按钮 (URL) | ✅ 硬编码 localhost:3001 | ✅ 硬编码 localhost:5000 | 高（参数化 URL） |
| 日志目录按钮 | ✅ 硬编码 data/ | ✅ 硬编码 data/ | 高（参数化路径） |
| 文件日志 | ✅ stdout/stderr → 文件 | ❌ stdout/stderr → 终端 | 中（日志轮转） |
| 状态监控 | ❌ 无 | ✅ 每2秒端口检查 | 中（健康检查接口） |
| 控制台模式 | ✅ `--console` 标志 | ❌ 仅 GUI | 高（可选特性） |
| 控制台隐藏 | ✅ 平台特定实现 | ✅ 平台特定实现 | 高（复用代码） |
| 进程清理 | ✅ 基本 kill | ✅ Job Object / 进程组 | 高（生命周期管理） |
| 跨平台文件 | 16 个条件编译文件 | 4 个条件编译文件 | 中（合并公共逻辑） |

---

## 二、核心抽象设计

### 2.1 抽象架构

```
┌─────────────────────────────────────────────────────┐
│                Launcher Core (通用库)                  │
│                                                       │
│  ┌─────────────┐  ┌─────────────┐  ┌──────────────┐  │
│  │ Config       │  │ Process     │  │ GUI          │  │
│  │ 配置管理      │  │ 子进程管理    │  │ 窗口界面      │  │
│  │ - CLI flags  │  │ - 启动/停止  │  │ - 状态标签    │  │
│  │ - 配置文件    │  │ - 监控/重启  │  │ - 主页按钮    │  │
│  │ - 编译时嵌入   │  │ - 日志捕获   │  │ - 日志按钮    │  │
│  │              │  │ - 信号处理   │  │ - 停止按钮    │  │
│  └──────┬───────┘  └──────┬──────┘  └──────┬───────┘  │
│         │                │                │           │
│  ┌──────┴────────────────┴────────────────┴───────┐  │
│  │              Platform Layer                      │  │
│  │  ┌──────────┐  ┌──────────┐  ┌──────────────┐   │  │
│  │  │ Windows  │  │ Linux    │  │ macOS        │   │  │
│  │  │ - Job    │  │ - 进程组  │  │ - launchd   │   │  │
│  │  │   Object │  │ - pkill  │  │ - open      │   │  │
│  │  │ - 控制台  │  │ - 终端   │  │ - 控制台    │   │  │
│  │  │ - 注册表  │  │ - AppImg │  │ - .app包   │   │  │
│  │  └──────────┘  └──────────┘  └──────────────┘   │  │
│  └──────────────────────────────────────────────────┘  │
└─────────────────────────────────────────────────────┘
         ▲                    ▲                    ▲
         │                    │                    │
  ┌──────┴──────┐   ┌────────┴────────┐   ┌──────┴──────┐
  │  Backend    │   │  Embedding     │   │  Installer   │
  │  集成方式    │   │  集成方式       │   │  集成方式     │
  │ (NetDiskBox)│   │ (LunaTV)       │   │ (NSIS/DMG)   │
  └─────────────┘   └───────────────┘   └─────────────┘
```

### 2.2 核心接口定义

```go
// LauncherConfig 启动器配置（所有字段均为可选项，有默认值）
type LauncherConfig struct {
    // 主服务配置
    BackendCmd     string   // 子进程命令（默认: "backend"）
    BackendArgs    []string // 子进程参数
    BackendPort    int      // 健康检查端口（0=不检查）
    BackendEnv     []string // 额外环境变量

    // GUI 配置
    WindowTitle    string   // 窗口标题（默认: "App Launcher"）
    WindowWidth    int      // 窗口宽度（默认: 400）
    WindowHeight   int      // 窗口高度（默认: 260）

    // 按钮配置
    HomepageURL    string   // 主页 URL（空则不显示按钮）
    DataDir        string   // 数据目录路径（空则不显示按钮）
    DataDirLabel   string   // 数据目录按钮文字（默认: "数据目录"）

    // 日志配置
    LogDir         string   // 日志目录（空=不写文件日志）
    LogPrefix      string   // 日志文件名前缀（默认: "app"）

    // 行为配置
    ConsoleMode    bool     // 是否支持 --console 标志
    AutoOpenURL    bool     // 启动后自动打开浏览器
    ExitOnBackendExit bool  // 后端退出时是否退出启动器
}

// BackendManager 子进程管理器接口
type BackendManager interface {
    Start() error                    // 启动子进程
    Stop() error                     // 停止子进程
    Restart() error                  // 重启子进程
    Status() ProcessStatus           // 查询状态
    HealthCheck() bool               // 健康检查
    SetOutputWriter(w io.Writer)     // 设置输出写入器（用于日志捕获）
}

// LogManager 日志管理器
type LogManager interface {
    Init(logDir, prefix string) error // 初始化日志文件
    GetWriter() io.Writer            // 获取日志写入器
    GetLogDir() string               // 获取日志目录路径
    Rotate() error                   // 日志轮转
}
```

### 2.3 GUI 布局定义（可配置 UI 模板）

```go
// CreateLauncherWindow 创建标准启动器窗口
// 根据 Config 中的设置决定显示哪些按钮
func CreateLauncherWindow(a fyne.App, cfg LauncherConfig) fyne.Window {
    w := a.NewWindow(cfg.WindowTitle)
    w.Resize(fyne.NewSize(cfg.WindowWidth, cfg.WindowHeight))

    statusLabel := widget.NewLabel("正在启动...")
    statusLabel.Alignment = fyne.TextAlignCenter

    var buttons []fyne.CanvasObject
    spacer := widget.NewLabel("    ")

    if cfg.HomepageURL != "" {
        btn := widget.NewButtonWithIcon("主页", theme.HomeIcon(), func() {
            openURL(cfg.HomepageURL)
        })
        btn.Importance = widget.HighImportance
        buttons = append(buttons, container.NewHBox(spacer, btn, spacer))
    }

    if cfg.DataDir != "" {
        btn := widget.NewButtonWithIcon(cfg.DataDirLabel, theme.FolderOpenIcon(), func() {
            openFileManager(cfg.DataDir)
        })
        buttons = append(buttons, container.NewHBox(spacer, btn, spacer))
    }

    content := container.NewVBox(
        widget.NewLabel(""),
        statusLabel,
        widget.NewLabel(""),
        container.NewVBox(buttons...),
        widget.NewLabel(""),
    )
    w.SetContent(content)
    return w
}
```

---

## 三、核心问题回答：LunaTV 能否用非嵌入式方案同时保持单文件分发？

**结论：可以。有三种可行方案，推荐方案 A。**

### 方案 A：go:embed 嵌入后端二进制（推荐 ✅）

#### 原理
将后端编译为静态二进制 → `//go:embed` 嵌入 → 运行时解压到临时目录 → 执行。

#### 工作流
```
编译时:
  go build -o backend ./apps/backend     ← 编译后端（CGO_ENABLED=0）
  gzip -9 backend → backend.gz            ← 压缩
                                        ← 通过 //go:embed 嵌入

运行时:
  解压 backend.gz → tmpdir/backend       ← 解压
  启动 tmpdir/backend 作为子进程           ← 执行
```

#### 实现方式
```go
//go:embed backend.gz
var backendBinary []byte

func startBackend(tmpDir string) (*exec.Cmd, error) {
    binPath := filepath.Join(tmpDir, "backend")
    if err := decompressGzip(backendBinary, binPath); err != nil {
        return nil, err
    }
    os.Chmod(binPath, 0755)

    cmd := exec.Command(binPath)
    cmd.Dir = tmpDir
    return cmd, cmd.Start()
}
```

#### 优势
- ✅ **单文件输出**：后端二进制完全嵌入启动器中
- ✅ **已在 LunaTV 中验证**：当前就是这么嵌入 Node.js 的
- ✅ **无额外依赖**：纯 Go 标准库实现
- ✅ **跨平台友好**：每个平台编译对应后端即可
- ✅ **可 UPX 压缩**：进一步减小体积

#### 代价
- ❌ 启动时需解压（但后端二进制通常 < 50MB，解压仅需数百毫秒）
- ❌ 多阶段构建（先编译后端，再编译启动器）
- ❌ 临时目录需清理

#### 针对 LunaTV 的应用
LunaTV 当前嵌入的是 Node.js + Next.js standalone（整套数百 MB）。如果改用 Go 重写后端（像 NetDiskBox），嵌入的二进制体积会从 ~200MB 降到 ~50MB。

```
LunaTV 当前: [Node.js 20MB gz] + [standalone.tar.gz 70MB] + [GUI 5MB] ≈ 95MB 嵌入
方案 A 改进: [Go 后端 15MB gz] + [静态前端 5MB gz] + [GUI 5MB] ≈ 25MB 嵌入
           + 启动速度从 "解压 70MB tar.gz" 变为 "解压 20MB gz"
```

### 方案 B：Zip/Tar 附加到二进制尾部

#### 原理
将后端二进制 + 前端静态文件打包为 zip/tar.gz，**追加到启动器二进制文件末尾**，运行时读取自身文件尾部数据。

```
┌──────────────────────┐
│  启动器 ELF/PE 头部   │
├──────────────────────┤
│  启动器代码 + 数据     │
├──────────────────────┤
│  文件大小标记 (8字节)  │  ← 在编译后写入
├──────────────────────┤
│  压缩负载 (zip/tar.gz)│  ← 构建时从文件末尾读取
│  ├─ backend binary   │
│  ├─ static files     │
│  └─ config files     │
└──────────────────────┘
```

#### 实现方式
```go
func extractEmbeddedArchive() ([]byte, error) {
    exe, _ := os.Executable()
    f, _ := os.Open(exe)
    defer f.Close()

    fi, _ := f.Stat()
    size := fi.Size()

    // 读取末尾 8 字节获取负载大小
    var payloadSize int64
    f.Seek(size-8, io.SeekStart)
    binary.Read(f, binary.LittleEndian, &payloadSize)

    // 读取负载
    payload := make([]byte, payloadSize)
    f.Seek(size-8-payloadSize, io.SeekStart)
    io.ReadFull(f, payload)
    return payload, nil
}
```

#### 优势
- ✅ 单文件
- ✅ 构建极简单（编译后 `cat payload >> launcher`）
- ✅ 任意类型资源均可嵌入

#### 代价
- ❌ **严重：触发杀毒软件误报**（EXE 尾部附加数据是常见病毒行为）
- ❌ 需要自定义打包/解包工具
- ❌ 无法使用标准 `//go:embed`，需额外的构建脚本
- ❌ macOS 代码签名会失效

### 方案 C：安装程序打包（NSIS/AppImage/DMG）

#### 原理
启动器本身不嵌入后端，而是由安装程序（NSIS/AppImage/DMG）在安装时将所有文件解压到目标目录。

```
安装程序:
  ├─ launcher.exe (GUI 启动器)
  ├─ backend.exe  (后端)
  ├─ static/      (前端文件)
  └─ data/        (默认配置)

安装后:
  C:\Program Files\App\
  ├─ launcher.exe  ← 用户双击这个
  ├─ backend.exe   ← 启动器找到并执行
  └─ static/
```

#### 优势
- ✅ 构建最简单（各组件独立编译）
- ✅ 启动最快（无需解压）
- ✅ 杀毒软件无误报
- ✅ 用户体验标准（有安装/卸载程序）

#### 代价
- ❌ **运行时不是单文件**
- ❌ 需要维护安装程序配置

### 三方案对比

| 指标 | 方案 A (go:embed) | 方案 B (尾部追加) | 方案 C (安装程序) |
|------|------------------|------------------|-----------------|
| **运行时单文件** | ✅ 是 | ✅ 是 | ❌ 否 |
| **分发单文件** | ✅ 是 | ✅ 是 | ✅ 是 |
| **构建复杂度** | 中 | 低 | 低 |
| **启动速度** | 中（需解压） | 中（需解压） | 快 |
| **杀毒误报** | 无 | ⚠️ 有风险 | 无 |
| **代码签名** | 正常 | ⚠️ 可能失效 | 正常 |
| **资源灵活性** | 仅 Go 二进制 | 任意文件 | 任意文件 |
| **跨平台** | ✅ | ⚠️ 需平台适配 | ✅ (各平台不同) |
| **现有实践** | LunaTV 已验证 | 无 | Electron 方案 |
| **推荐度** | ⭐⭐⭐⭐⭐ | ⭐⭐ | ⭐⭐⭐⭐ |

---

## 四、详细技术分析

### 4.1 配置机制设计

配置需要分三个层次，满足不同使用场景：

```go
// 优先级: CLI 参数 > 配置文件 > 编译时默认值

type ConfigSource int
const (
    ConfigDefault    ConfigSource = iota // 编译时硬编码
    ConfigFile                           // 运行时配置文件
    ConfigCLI                            // 命令行参数
)

// 配置加载顺序
func LoadConfig() LauncherConfig {
    cfg := DefaultConfig()           // 1. 编译时默认值
    cfg.MergeFromFile("launcher.conf") // 2. 配置文件覆盖
    cfg.MergeFromCLI()               // 3. CLI 参数覆盖最高优先级
    return cfg
}
```

**配置文件格式（launcher.conf，可选）：**
```ini
# 启动器配置
homepage_url = http://localhost:3001
log_dir = ./data/logs
backend_port = 3001
backend_cmd = server
backend_args = --port 3001
```

**CLI 参数：**
```
launcher --homepage-url=http://localhost:3001 --log-dir=./data/logs
```

### 4.2 控制台隐藏（跨平台）

从两个项目中提取最佳实践：

```go
// Windows: 三种机制协同
// 1. 编译时: -H=windowsgui (避免默认控制台)
// 2. 运行时: FreeConsole (初始化后释放)
// 3. 子进程: HideWindow=true (避免子进程创建新窗口)

// --- main_windows.go ---
func init() {
    // 如果用户传了 --console，则附加/分配控制台
    if hasFlag("--console") {
        kernel32.AttachConsole(ATTACH_PARENT_PROCESS)
        return
    }
}

func hideGUIWindow() {
    // 初始化完成后释放控制台
    if !isConsoleMode() {
        kernel32.FreeConsole()
    }
}

// 子进程隐藏窗口
func hideChildWindow(cmd *exec.Cmd) {
    cmd.SysProcAttr = &syscall.SysProcAttr{
        HideWindow: true,                    // 不显示控制台窗口
        CreationFlags: CREATE_NO_WINDOW,     // 无窗口子系统
    }
}

// --- main_unix.go ---
// Unix 上继承父终端，默认无控制台窗口问题
// 如果从终端启动，stderr 输出；如果从 GUI 启动，无终端
func setupUnixConsole() {
    // 检查是否在终端中运行
    if isTerminal() && !hasFlag("--console") {
        // 静默模式，stderr 重定向到日志文件
        redirectToLog()
    }
}
```

### 4.3 子进程生命周期管理

融合两项目的最佳实践：

```go
type ProcessManager struct {
    cmd       *exec.Cmd
    ctx       context.Context
    cancel    context.CancelFunc
    outputBuf bytes.Buffer
    logWriter io.Writer
    port      int         // 健康检查端口
    exitHook  func()      // 退出回调
}

func (pm *ProcessManager) Start(path string, args []string) error {
    pm.cmd = exec.CommandContext(pm.ctx, path, args...)

    // 平台特定：进程组设置
    setupProcessGroup(pm.cmd)

    // 日志捕获：stdout/stderr → 文件
    pm.cmd.Stdout = io.MultiWriter(&pm.outputBuf, pm.logWriter)
    pm.cmd.Stderr = io.MultiWriter(&pm.outputBuf, pm.logWriter)

    if err := pm.cmd.Start(); err != nil {
        return err
    }

    // 等待服务就绪（端口检查）
    if pm.port > 0 {
        if err := pm.waitForPort(pm.port, 30*time.Second); err != nil {
            pm.Stop()
            return fmt.Errorf("服务启动超时: %w", err)
        }
    }

    // 启动监控协程
    go pm.monitor()
    return nil
}

func (pm *ProcessManager) waitForPort(port int, timeout time.Duration) error {
    deadline := time.After(timeout)
    for {
        select {
        case <-deadline:
            return fmt.Errorf("超时")
        default:
            conn, err := net.DialTimeout("tcp",
                fmt.Sprintf("localhost:%d", port), time.Second)
            if err == nil {
                conn.Close()
                return nil
            }
            time.Sleep(500 * time.Millisecond)
        }
    }
}

func (pm *ProcessManager) monitor() {
    err := pm.cmd.Wait()
    if err != nil && pm.ctx.Err() == nil {
        // 异常退出：尝试重启
        log.Printf("子进程异常退出: %v，正在重启...", err)
        if restartErr := pm.restart(); restartErr != nil {
            log.Printf("重启失败: %v", restartErr)
            if pm.exitHook != nil {
                pm.exitHook()
            }
        }
    }
}

func (pm *ProcessManager) Stop() error {
    if pm.cancel != nil {
        pm.cancel()
    }
    // 平台特定：进程组终止
    killProcessGroup(pm.cmd.Process.Pid)
    return nil
}
```

### 4.4 日志架构

```go
type RotatingLogWriter struct {
    dir        string
    prefix     string
    maxSize    int64  // 单文件最大字节（默认 10MB）
    maxFiles   int    // 保留历史文件数（默认 3）
    current    *os.File
    currentSize int64
    mu         sync.Mutex
}

func (w *RotatingLogWriter) Init(dir, prefix string) error {
    os.MkdirAll(dir, 0755)
    w.dir = dir
    w.prefix = prefix
    w.maxSize = 10 * 1024 * 1024  // 10MB
    w.maxFiles = 3
    return w.openNewFile()
}

func (w *RotatingLogWriter) Write(p []byte) (n int, err error) {
    w.mu.Lock()
    defer w.mu.Unlock()

    if w.currentSize+int64(len(p)) > w.maxSize {
        w.rotate()
    }

    n, err = w.current.Write(p)
    w.currentSize += int64(n)
    return
}

func (w *RotatingLogWriter) rotate() {
    w.current.Close()
    // 轮转: app.log → app.1.log → app.2.log → 删除
    for i := w.maxFiles - 1; i >= 0; i-- {
        old := filepath.Join(w.dir, fmt.Sprintf("%s.%d.log", w.prefix, i))
        new := filepath.Join(w.dir, fmt.Sprintf("%s.%d.log", w.prefix, i+1))
        if i == 0 {
            old = filepath.Join(w.dir, fmt.Sprintf("%s.log", w.prefix))
        }
        os.Rename(old, new) // 忽略错误
    }
    w.openNewFile()
}
```

### 4.5 平台特定代码结构

建议采用 **NetDiskBox 的文件结构模式**（比 LunaTV 更简洁）：

```
launcher/
├── launcher.go          ← 公共接口 + 类型定义
├── config.go            ← 配置管理
├── process.go           ← 子进程管理器（公共逻辑）
├── window.go            ← GUI 窗口构建
├── logging.go           ← 文件日志
│
├── launcher_unix.go     ← Unix 特定（进程组、信号、终端检测）
├── launcher_windows.go  ← Windows 特定（Job Object、控制台 API）
│
├── process_unix.go      ← Unix 进程管理
├── process_windows.go   ← Windows 进程管理
│
├── openurl_unix.go      ← 打开浏览器/文件管理器（Unix）
├── openurl_windows.go   ← 打开浏览器/文件管理器（Windows）
│
├── go.mod
└── go.sum
```

**总文件数约 12 个**（LunaTV 有 29 个文件，NetDiskBox GUI 有 7 个文件，合并优化后约 12 个）。

### 4.6 现有功能点复用分析

| 功能 | 来源 | 复用策略 |
|------|------|----------|
| 子进程启动 | 两项目皆有 | 抽取为 `ProcessManager` |
| 进程组/Job Object | NetDiskBox | 直接复用，放 process_unix/windows.go |
| 信号转发 | LunaTV | 复用，放 launcher_unix/windows.go |
| 控制台 Attach/Free | LunaTV (Windows) | 直接复用 |
| CREATE_NO_WINDOW | NetDiskBox (Windows) | 直接复用 |
| 终端检测 + 自动打开 | LunaTV (Unix) | 复用，放 launcher_unix.go |
| 端口健康检查 | NetDiskBox | 复用 |
| 文件日志 | LunaTV | 增强为轮转日志 |
| 中文字体 | NetDiskBox | 保留为可选主题 |
| 图标嵌入 (.syso) | LunaTV | 复用 |
| UPX 压缩 | LunaTV | 推荐保留 |
| 密码自动生成 | LunaTV | 非启动器职责，删除 |
| .env 文件加载 | LunaTV | 轻量级保留（可选） |

---

## 五、推荐的启动器模块 API

### 5.1 最小化使用示例

```go
package main

import (
    "github.com/xxx/launcher"
)

func main() {
    // 1. 配置
    cfg := launcher.LauncherConfig{
        BackendCmd:     "myapp-server",
        BackendPort:    8080,
        HomepageURL:    "http://localhost:8080",
        DataDir:        "./data",
        LogDir:         "./data/logs",
        WindowTitle:    "My App",
    }

    // 2. 启动
    launcher.Run(cfg)
}
```

### 5.2 高级使用（嵌入后端）

```go
package main

import (
    _ "embed"
    "github.com/xxx/launcher"
)

//go:embed backend.gz
var backendData []byte

func main() {
    cfg := launcher.LauncherConfig{
        BackendData: backendData,        // 嵌入的后端二进制
        BackendPort: 8080,
        HomepageURL: "http://localhost:8080",
        // ...
    }
    launcher.Run(cfg)
}
```

---

## 六、迁移路径分析

### 6.1 LunaTV 采用非嵌入式方案的步骤

```
Phase 1: 提取独立启动器库（不影响现有功能）
  └── 从两个项目中提取公共代码，创建独立的 Go 模块
  └── LunaTV 和 NetDiskBox 均可 import 替换原有代码

Phase 2: LunaTV 后端 Go 化（可选）
  └── 将 Next.js 后端逻辑迁移到 Go（参考 NetDiskBox 模式）
  └── 前端保持不动（但输出改为静态文件，由 Gin 托管）

Phase 3: 单文件打包
  └── 方案 A: go:embed 嵌入 Go 后端二进制
  └── 或保持现有 Node.js 嵌入模式但使用新的启动器库
```

### 6.2 建议优先级

| 优先级 | 任务 | 工作量 | 收益 |
|--------|------|--------|------|
| P0 | 提取独立启动器库 | 2-3 天 | 两项目立即受益 |
| P1 | 引入配置机制 | 1 天 | 可配置 URL/路径 |
| P2 | 引入文件日志 | 0.5 天 | 便于问题排查 |
| P3 | 引入健康检查 | 0.5 天 | 用户可见状态反馈 |
| P4 | LunaTV 后端 Go 化 | 数周 | 大幅减小体积 |
| P5 | 新增平台支持 | 按需 | macOS 完善 |

---

## 七、结论

### 回答核心问题

> **LunaTV 能否使用 NetDiskBox 的非嵌入式方案，同时保持单文件分发？**

**能。推荐方案 A：go:embed 嵌入后端二进制。**

这个方案在 LunaTV 中已经得到验证（当前就是这么嵌入 Node.js 的）。关键优势：

1. **构建可靠**：标准 `//go:embed` + `gzip` 压缩，无黑科技
2. **跨平台**：每个平台独立编译，启动器自动选择对应平台的嵌入数据
3. **体积可控**：Go 后端二进制通常 < 50MB，gzip 后 < 15MB
4. **安全无副作用**：不会触发杀毒软件误报
5. **兼容 UPX**：可进一步压缩 50-70%

### 可行性评估

| 评估项 | 结论 |
|--------|------|
| **技术可行性** | ✅ 完全可行，已在 LunaTV 中验证 |
| **构建复杂度** | 🟡 中等（需多阶段构建） |
| **用户体验** | ✅ 启动器感觉比 Webview 方案更快 |
| **维护成本** | ✅ 独立库后两项目共享维护 |
| **风险** | 🟢 低风险，渐进式迁移 |

### 最终建议

1. **立即行动**：提取独立启动器库，统一两项目的启动器代码
2. **LunaTV 保持嵌入模式**：但使用新库重构，将 Node.js 嵌入逻辑抽象到库中
3. **NetDiskBox 可选择性嵌入**：库同时支持嵌入和非嵌入模式
4. **优先关注日志和可配置性**：这是两个项目目前都缺失的
5. **Go 化是可选优化**：不应作为启动器提取的前置条件
