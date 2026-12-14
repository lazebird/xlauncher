# 独立启动器可行性分析报告

## 概述

基于 LunaTV 和 NetDiskBox 两项目的 Go+Fyne GUI 启动器实践，分析将其抽离为**独立可复用仓库**的可行性。核心目标是创建一个通用的"程序启动器"库，能够托管和管理多个后台程序。

---

## 一、需求分析

### 1.1 功能需求

| # | 需求 | 说明 |
|---|------|------|
| R1 | 多程序管理 | 启动器同时管理多个子进程 |
| R2 | 单文件/单安装包 | 可与其他项目打包成一个可执行文件或安装文件 |
| R3 | GUI 仅界面 | 运行时只显示 GUI，无控制台窗口 |
| R4 | 日志文件 | 每个程序的日志分别写入独立文件 |
| R5 | 主页按钮 | 可配置 URL，点击用默认浏览器打开 |
| R6 | 日志目录按钮 | 可配置路径（默认程序所在目录），点击用文件管理器打开 |

### 1.2 R1 "多程序"的深层含义

"支持启动多个程序"不是简单的 for 循环启动，它涉及：

```
程序间关系：
├── 独立型：程序 A 和 B 无依赖，可同时启动
│   └── 例：Web 服务 + 监控代理
│
├── 依赖型：程序 B 依赖程序 A 先就绪
│   └── 例：API 服务 + 依赖它的附属服务
│
├── 可选型：核心程序必须启动，辅助程序启动失败不影响主流程
│   └── 例：主后端 + 搜索服务（失败可降级）
│
└── 互斥型（罕见）：同一时间只能运行一个
```

**现有项目的映射：**

```
LunaTV:  Launcher（Go + Fyne GUI，主进程）
          └── 启动 → Node.js 服务（子进程）

NetDiskBox: GUI 启动器（主进程，与后端合并分发）
            └── 启动 → 后端（子进程）
                         └── 管理 → pansou 搜索（孙进程）
            实际是两级管理: GUI 启动器 → 后端 → pansou
```

---

## 二、核心架构设计

### 2.1 总体架构

```
┌─────────────────────────────────────────────────────────┐
│                    Launcher App                          │
│                                                          │
│  ┌──────────────────────────────────────────────────┐   │
│  │                  配置层 (Config)                    │   │
│  │  ┌─────────────┐ ┌─────────────┐ ┌─────────────┐ │   │
│  │  │ CLI 参数     │ │ 配置文件     │ │ 编译时嵌入   │ │   │
│  │  │ (高优先级)   │ │ (中优先级)   │ │ (低优先级)   │ │   │
│  │  └─────────────┘ └─────────────┘ └─────────────┘ │   │
│  └───────────────────┬──────────────────────────────┘   │
│                      │                                   │
│  ┌───────────────────▼──────────────────────────────┐   │
│  │                程序管理器 (Manager)                 │   │
│  │                                                   │   │
│  │  ┌──────────┐ ┌──────────┐ ┌──────────┐          │   │
│  │  │ 程序 A   │ │ 程序 B   │ │ 程序 C   │  ...      │   │
│  │  │ 进程管理   │ │ 进程管理   │ │ 进程管理   │          │   │
│  │  │ 健康检查   │ │ 健康检查   │ │ 端口检查   │          │   │
│  │  │ 日志: A   │ │ 日志: B   │ │ 日志: C   │          │   │
│  │  └──────────┘ └──────────┘ └──────────┘          │   │
│  └───────────────────┬──────────────────────────────┘   │
│                      │                                   │
│  ┌───────────────────▼──────────────────────────────┐   │
│  │               GUI 层 (Fyne)                        │   │
│  │  ┌────────────┐ ┌──────────┐ ┌────────────────┐   │   │
│  │  │ 状态面板    │ │ 操作按钮  │ │ 程序卡片列表   │   │   │
│  │  │ (各程序状态)│ │ (主页/日志)│ │ (展开/折叠)    │   │   │
│  │  └────────────┘ └──────────┘ └────────────────┘   │   │
│  └──────────────────────────────────────────────────┘   │
│                                                          │
│  ┌──────────────────────────────────────────────────┐   │
│  │              平台适配层 (Platform)                 │   │
│  │  ┌──────────┐ ┌──────────┐ ┌──────────────────┐ │   │
│  │  │ Windows  │ │ Linux    │ │ macOS            │ │   │
│  │  │ JobObj   │ │ 进程组    │ │ launchd+open     │ │   │
│  │  │ Console  │ │ Terminal │ │ Console          │ │   │
│  │  └──────────┘ └──────────┘ └──────────────────┘ │   │
│  └──────────────────────────────────────────────────┘   │
└─────────────────────────────────────────────────────────┘
```

### 2.2 程序定义（核心数据结构）

```go
// ProgramDef 定义一个受管理的程序
type ProgramDef struct {
    // === 标识 ===
    ID          string `yaml:"id" json:"id"`                   // 唯一标识，如 "backend"
    Name        string `yaml:"name" json:"name"`               // 显示名称，如 "Web 服务"
    Description string `yaml:"desc" json:"desc"`               // 描述

    // === 启动配置 ===
    Cmd         string   `yaml:"cmd" json:"cmd"`               // 可执行文件路径（或名称）
    Args        []string `yaml:"args" json:"args"`             // 命令行参数
    Dir         string   `yaml:"dir" json:"dir"`               // 工作目录（默认程序所在目录）
    Env         []string `yaml:"env" json:"env"`               // 额外环境变量 KEY=VALUE

    // === 依赖与顺序 ===
    DependsOn   []string `yaml:"depends_on" json:"depends_on"` // 依赖的程序 ID 列表
    Optional    bool     `yaml:"optional" json:"optional"`     // true=启动失败不影响主流程
    StartOrder  int      `yaml:"start_order" json:"start_order"` // 启动顺序（小→大）

    // === 健康检查 ===
    HealthCheck HealthCheckDef `yaml:"health_check" json:"health_check"`

    // === 重启策略 ===
    Restart     RestartPolicy `yaml:"restart" json:"restart"`

    // === 日志 ===
    LogFile     string `yaml:"log_file" json:"log_file"`       // 日志文件名（默认 {id}.log）

    // === GUI 显示 ===
    HomepageURL string `yaml:"homepage_url" json:"homepage_url"` // 主页 URL（空=无按钮）
    ShowInGUI   bool   `yaml:"show_in_gui" json:"show_in_gui"`   // 是否在 GUI 中显示（默认 true）
}

// HealthCheckDef 健康检查配置
type HealthCheckDef struct {
    Type     HealthCheckType `yaml:"type" json:"type"`          // none / port / http / custom
    Port     int             `yaml:"port" json:"port"`          // TCP 端口（port 类型时使用）
    URL      string          `yaml:"url" json:"url"`            // HTTP 检查地址（http 类型时使用）
    Timeout  int             `yaml:"timeout" json:"timeout"`    // 超时秒数（默认 30）
    Interval int             `yaml:"interval" json:"interval"`  // 检查间隔秒数（默认 2）
}

// RestartPolicy 重启策略
type RestartPolicy struct {
    Mode       RestartMode `yaml:"mode" json:"mode"`            // never / on-failure / always
    MaxRetries int         `yaml:"max_retries" json:"max_retries"` // 最大重试（默认 3）
    Delay      int         `yaml:"delay" json:"delay"`          // 延迟秒数（默认 2）
}

// LauncherConfig 启动器全局配置
type LauncherConfig struct {
    // === GUI ===
    WindowTitle  string `yaml:"window_title" json:"window_title"`   // 窗口标题（默认 "Launcher"）
    WindowWidth  int    `yaml:"window_width" json:"window_width"`   // 默认 480
    WindowHeight int    `yaml:"window_height" json:"window_height"` // 默认 320

    // === 日志 ===
    LogDir       string `yaml:"log_dir" json:"log_dir"`         // 日志目录（默认程序所在目录）
    LogLevel     string `yaml:"log_level" json:"log_level"`     // launcher 自身日志级别

    // === 程序定义列表 ===
    Programs     []ProgramDef `yaml:"programs" json:"programs"`  // 受管理的程序列表

    // === 行为 ===
    ConsoleMode  bool   `yaml:"console_mode" json:"console_mode"` // 是否支持 --console
    ExitOnAllExit bool  `yaml:"exit_on_all_exit" json:"exit_on_all_exit"` // 所有程序退出时退出
}
```

### 2.3 启动顺序与依赖解析

```go
// ResolveStartOrder 解析程序启动顺序
// 使用拓扑排序处理 depends_on 依赖
func ResolveStartOrder(programs []ProgramDef) ([][]ProgramDef, error) {
    // 构建依赖图
    graph := make(map[string][]string)  // id → dependencies
    byID := make(map[string]ProgramDef)

    for _, p := range programs {
        byID[p.ID] = p
        graph[p.ID] = p.DependsOn
    }

    // Kahn 拓扑排序
    inDegree := make(map[string]int)
    for id, deps := range graph {
        if _, ok := inDegree[id]; !ok {
            inDegree[id] = 0
        }
        for _, dep := range deps {
            inDegree[dep]++
        }
    }

    // 分批次: 每一批是无依赖的并行启动
    var batches [][]ProgramDef
    for len(inDegree) > 0 {
        var batch []ProgramDef
        for id, degree := range inDegree {
            if degree == 0 {
                batch = append(batch, byID[id])
            }
        }
        if len(batch) == 0 {
            return nil, fmt.Errorf("循环依赖: %v", inDegree)
        }
        batches = append(batches, batch)
        for _, p := range batch {
            delete(inDegree, p.ID)
            for _, other := range inDegree {
                for _, dep := range graph[other] {
                    if dep == p.ID {
                        inDegree[other]--
                    }
                }
            }
        }
    }

    // 按 StartOrder 二次排序
    for _, batch := range batches {
        sort.Slice(batch, func(i, j int) bool {
            return batch[i].StartOrder < batch[j].StartOrder
        })
    }
    return batches, nil
}
```

启动流程：
```
Phase 0: 加载配置 → 解析程序定义
Phase 1: 拓扑排序 → 计算启动批次
Phase 2: 逐批次启动:
  Batch 0: [程序A, 程序B]     ← 同时启动（无依赖）
    等待所有就绪（健康检查通过）
  Batch 1: [程序C]             ← 依赖 A 和 B
    等待就绪
  Batch 2: [程序D, 程序E]     ← 依赖 C
Phase 3: 所有启动完成 → 更新 GUI 状态
```

### 2.4 进程管理器（多实例）

```go
// ProcessManager 单个程序的管理器
type ProcessManager struct {
    def    ProgramDef          // 程序定义
    cmd    *exec.Cmd           // 子进程
    ctx    context.Context
    cancel context.CancelFunc
    status ProcessStatus       // 当前状态
    logW   io.Writer           // 日志写入器
    mu     sync.RWMutex
}

// Start 启动单个程序
func (pm *ProcessManager) Start() error {
    pm.mu.Lock()
    defer pm.mu.Unlock()

    // 1. 设置日志写入器
    logFile, err := pm.openLogFile()
    if err != nil {
        return fmt.Errorf("打开日志文件: %w", err)
    }

    // 2. 创建命令
    pm.cmd = exec.CommandContext(pm.ctx, pm.def.Cmd, pm.def.Args...)
    pm.cmd.Dir = pm.def.Dir
    pm.cmd.Env = append(os.Environ(), pm.def.Env...)

    // 3. 捕获输出 → 日志文件
    pm.cmd.Stdout = logFile
    pm.cmd.Stderr = logFile

    // 4. 平台特定：隐藏窗口
    hideChildWindow(pm.cmd)

    // 5. 启动
    if err := pm.cmd.Start(); err != nil {
        return fmt.Errorf("启动失败: %w", err)
    }

    pm.status = StatusStarting

    // 6. 健康检查
    go pm.waitForHealth()
    // 7. 监控退出
    go pm.monitor()
    return nil
}

// ProcessPool 管理所有程序
type ProcessPool struct {
    managers map[string]*ProcessManager
    config   LauncherConfig
    started  bool
}

func (pp *ProcessPool) StartAll() error {
    // 1. 拓扑排序
    batches, err := ResolveStartOrder(pp.config.Programs)
    if err != nil {
        return err
    }

    // 2. 逐批次启动
    for _, batch := range batches {
        var wg sync.WaitGroup
        for _, prog := range batch {
            pm := pp.managers[prog.ID]
            wg.Add(1)
            go func(p *ProcessManager) {
                defer wg.Done()
                if err := p.Start(); err != nil {
                    log.Printf("启动 %s 失败: %v", p.def.ID, err)
                }
            }(pm)
        }
        wg.Wait()

        // 3. 等待本批次所有程序健康检查通过
        for _, prog := range batch {
            pm := pp.managers[prog.ID]
            if pm.def.HealthCheck.Type != HealthCheckNone {
                pm.waitForReady()
            }
        }
    }
    return nil
}

func (pp *ProcessPool) StopAll() {
    // 逆序停止（先停依赖方）
    for i := len(pp.config.Programs) - 1; i >= 0; i-- {
        prog := pp.config.Programs[i]
        if pm, ok := pp.managers[prog.ID]; ok {
            pm.Stop()
        }
    }
}
```

---

## 三、多程序日志系统

### 3.1 日志文件结构

```
{LogDir}/
├── launcher.log        ← 启动器自身日志
├── backend.log         ← 程序 A 的日志
├── search-engine.log   ← 程序 B 的日志
└── monitor.log         ← 程序 C 的日志
```

### 3.2 轮转日志写入器

```go
// RotatingLogger 每个程序一个实例
type RotatingLogger struct {
    filePath string
    maxSize  int64    // 默认 10MB
    maxFiles int      // 默认 3
    file     *os.File
    size     int64
    mu       sync.Mutex
}

// MultiLogger 合并多个程序的日志（用于并发输出场景）
type MultiLogger struct {
    loggers map[string]*RotatingLogger
}

func (ml *MultiLogger) GetWriter(programID string) io.Writer {
    return ml.loggers[programID]
}
```

### 3.3 日志字段约定

每条日志行自动添加前缀以区分来源：

```
[2026-06-02 10:00:01] [backend]    Server started on port 3000
[2026-06-02 10:00:02] [search]     Search engine ready
[2026-06-02 10:00:03] [backend]    Request received: GET /api/data
```

实现：在 `ProcessManager.Start()` 中将 `stdout/stderr` 通过 `io.MultiWriter` 同时写入程序专属日志文件和带时间戳的日志。

---

## 四、GUI 布局设计

### 4.1 窗口布局

```
┌─────────────────────────────────────────────────┐
│  Launcher 标题                           _ □ ×  │
├─────────────────────────────────────────────────┤
│                                                 │
│  ┌─────────────────────────────────────────┐   │
│  │ ●  后端服务    http://localhost:3001  [主页]│   │
│  │     PID: 12345  运行中  (cpu:2% mem:45MB) │   │
│  ├─────────────────────────────────────────┤   │
│  │ ○  搜索服务   端口 8889               (重试)│   │
│  │    未连接                              │   │
│  ├─────────────────────────────────────────┤   │
│  │ ●  监控代理   运行中                    [主页]│   │
│  │    10s 前活跃                          │   │
│  └─────────────────────────────────────────┘   │
│                                                 │
│              [打开日志目录]                       │
│                                                 │
└─────────────────────────────────────────────────┘
```

### 4.2 布局代码结构

```go
// BuildGUI 根据配置动态构建界面
func BuildGUI(cfg LauncherConfig, pool *ProcessPool) fyne.Window {
    win := a.NewWindow(cfg.WindowTitle)
    win.Resize(fyne.NewSize(cfg.WindowWidth, cfg.WindowHeight))

    // 程序卡片列表
    var cards []fyne.CanvasObject
    for _, prog := range cfg.Programs {
        if !prog.ShowInGUI {
            continue
        }
        card := NewProgramCard(prog, pool.managers[prog.ID])
        cards = append(cards, card)
    }

    // 底部通用按钮
    var bottomBtns []fyne.CanvasObject
    if cfg.LogDir != "" {
        btn := widget.NewButtonWithIcon("打开日志目录", theme.FolderOpenIcon(), func() {
            openFileManager(cfg.LogDir)
        })
        bottomBtns = append(bottomBtns, btn)
    }

    content := container.NewBorder(
        nil,                                // top
        container.NewVBox(bottomBtns...),   // bottom
        nil, nil,                           // left, right
        container.NewVBox(cards...),        // center
    )
    win.SetContent(content)
    return win
}

// ProgramCard 单个程序的卡片组件
type ProgramCard struct {
    widget.Card
    manager  *ProcessManager
    status   *widget.Label
    homeBtn  *widget.Button
    refresh  chan struct{}
}

func NewProgramCard(def ProgramDef, pm *ProcessManager) *ProgramCard {
    c := &ProgramCard{
        manager: pm,
        status:  widget.NewLabel("正在启动..."),
        refresh: make(chan struct{}, 1),
    }

    var btns []fyne.CanvasObject
    if def.HomepageURL != "" {
        c.homeBtn = widget.NewButton("主页", func() {
            openURL(def.HomepageURL)
        })
        btns = append(btns, c.homeBtn)
    }

    // 实时状态更新
    go c.watchStatus()

    container.NewVBox(
        widget.NewLabelWithStyle(def.Name, fyne.TextStyle{Bold: true}),
        c.status,
        container.NewHBox(btns...),
    )
    return c
}
```

### 4.3 状态更新机制

```go
// 三种更新方式（按复杂度递增）：

// 方式 1: 定时轮询（简单，推荐初始版本）
func (c *ProgramCard) watchStatus() {
    ticker := time.NewTicker(2 * time.Second)
    for range ticker.C {
        s := c.manager.Status()
        c.status.SetText(s.String())
    }
}

// 方式 2: 事件驱动（更高效）
// ProcessManager 在状态变更时发送事件
// ProgramCard 监听事件树

// 方式 3: 混合模式
// 正常时事件驱动，异常时降级为轮询
```

---

## 五、三种集成模式

抽象启动器库应同时支持三种使用模式，由使用者自行选择。

### 5.1 模式 A：嵌入模式（单二进制）

```go
package main

import (
    _ "embed"
    "github.com/user/launcher"
)

//go:embed backend.gz
var backendData []byte

//go:embed search-engine.gz
var searchData []byte

func main() {
    cfg := launcher.LauncherConfig{
        WindowTitle: "我的应用",
        LogDir:      "./data/logs",
        Programs: []launcher.ProgramDef{
            {
                ID:      "backend",
                Name:    "后端服务",
                Cmd:     "{launcher.tmpdir}/backend",
                Embed:   backendData,          // ← go:embed 数据
                Compress: true,                 // gzip 压缩，运行时解压
                HomepageURL: "http://localhost:8080",
                HealthCheck: HealthCheckDef{
                    Type: HealthCheckPort,
                    Port: 8080,
                },
            },
            {
                ID:      "search",
                Name:    "搜索服务",
                Cmd:     "{launcher.tmpdir}/search-engine",
                Embed:   searchData,
                Compress: true,
                Optional: true,                 // 可选：启动失败不影响主程序
                DependsOn: []string{"backend"},
                HealthCheck: HealthCheckDef{
                    Type: HealthCheckPort,
                    Port: 8889,
                },
            },
        },
    }
    launcher.Run(cfg)
}
```

### 5.2 模式 B：非嵌入模式（安装程序打包）

```go
package main

import "github.com/user/launcher"

func main() {
    cfg := launcher.LauncherConfig{
        WindowTitle: "我的应用",
        LogDir:      "{exe.dir}/logs",             // 程序所在目录
        Programs: []launcher.ProgramDef{
            {
                ID:      "backend",
                Name:    "后端服务",
                Cmd:     "{exe.dir}/backend",      // 安装目录下的文件
                // 没有 Embed——文件由安装程序部署
                HomepageURL: "http://localhost:8080",
            },
            {
                ID:      "search",
                Name:    "搜索服务",
                Cmd:     "{exe.dir}/bin/search-engine",
                Optional: true,
            },
        },
    }
    launcher.Run(cfg)
}
```

### 5.3 模式 C：YAML 配置驱动（最灵活）

```yaml
# launcher.yaml
window_title: "我的应用"
log_dir: "./data/logs"
programs:
  - id: backend
    name: "后端服务"
    cmd: "./backend"
    homepage_url: "http://localhost:8080"
    health_check:
      type: port
      port: 8080
    restart:
      mode: on-failure
      max_retries: 5

  - id: search
    name: "搜索服务"
    cmd: "./bin/search-engine"
    depends_on: ["backend"]
    optional: true
    health_check:
      type: http
      url: "http://localhost:8889/api/health"

  - id: monitor
    name: "监控代理"
    cmd: "node monitor.js"
    health_check:
      type: process       # 仅检查进程存活
    restart:
      mode: always
```

```go
// 使用 YAML 配置驱动
func main() {
    cfg := launcher.LoadConfig("launcher.yaml")
    // 可选：通过 CLI 参数覆盖
    cfg.MergeFromCLI()
    launcher.Run(cfg)
}
```

---

## 六、配置优先级系统

```
高优先级              低优先级
─────────────────────────────────────►

CLI 参数    环境变量     配置文件    编译时默认值
(最高)       (中高)      (中)        (最低)

具体字段覆盖规则:
  ┌──────────────┬──────────┬──────────┬──────────┐
  │ 字段         │ CLI      │ 环境变量  │ 配置文件  │
  ├──────────────┼──────────┼──────────┼──────────┤
  │ WindowTitle  │ --title  │ -        │ launcher │
  │ LogDir       │ --log-dir│ LOG_DIR  │ ./logs   │
  │ Programs     │ -        │ -        │ 必需定义  │
  │ 单程序覆盖    │          │          │          │
  │ .Args        │ +额外参数 │ -        │ 定义中    │
  │ .HomepageURL │ -        │ -        │ 定义中    │
  └──────────────┴──────────┴──────────┴──────────┘
```

**示例：命令行动态覆盖**

```
# 安装程序部署场景：用户可指定不同的配置路径
lunatv --config=C:\Users\me\luna-config.yaml

# 开发者调试：只启动某个程序
lunatv --only=backend --backend-args="--port 4000 --debug"

# 便携版：使用 U 盘上的数据目录
lunatv --log-dir=D:\LunaData\logs
```

---

## 七、控制台隐藏（多程序场景）

多程序场景不改变控制台隐藏的基本机制，唯一区别是**每个子进程都需要独立设置**：

```go
// 单个子进程隐藏控制台
func hideChildWindow(cmd *exec.Cmd) {
    // 通用设置
    cmd.SysProcAttr = &syscall.SysProcAttr{}

    // Windows 特定
    if runtime.GOOS == "windows" {
        cmd.SysProcAttr.HideWindow = true
        cmd.SysProcAttr.CreationFlags = 0x08000000 // CREATE_NO_WINDOW
    }
}

// ProcessManager.Start 中调用
func (pm *ProcessManager) startProcess() error {
    pm.cmd = exec.CommandContext(pm.ctx, pm.def.Cmd, pm.def.Args...)
    hideChildWindow(pm.cmd)  // ← 每个程序都隐藏
    return pm.cmd.Start()
}
```

**不同程序类型的控制台行为：**

| 程序类型 | 控制台行为 | 备注 |
|---------|-----------|------|
| Go 后端（静态编译） | 无需特殊处理 | `-H=windowsgui` 在编译时决定 |
| Node.js 脚本 | 必须 `HideWindow` | Node.js 是控制台子系统 |
| Python 脚本 | 必须 `HideWindow` | Python 也是控制台子系统 |
| Java JAR | 必须 `HideWindow` | java.exe 是控制台子系统 |
| 其他 GUI 程序 | 不需要 | 自身已有窗口 |

---

## 八、单文件分发（嵌入多程序）

### 8.1 多程序嵌入策略

当嵌入多个二进制时，需要注意体积：

```
单二进制包含：
├── 启动器自身 (Go, ~10MB)
├── 程序 A 后端 (Go, ~15MB → gzip ~5MB)
├── 程序 B 搜索服务 (Rust, ~30MB → gzip ~8MB)
├── 程序 C Node.js 运行时 (C++, ~40MB → gzip ~12MB)
└── 程序 D Python 脚本 + 解释器 (打包后 ~30MB → gzip ~10MB)

总计: 10 + 5 + 8 + 12 + 10 ≈ 45MB（压缩嵌入）
运行时解压后: 10 + 15 + 30 + 40 + 30 ≈ 125MB
```

### 8.2 延迟解压优化

为避免启动时解压全部程序的开销，可以按需解压：

```go
type EmbeddedProgram struct {
    ProgramDef
    Data     []byte  // go:embed 数据
    deferred bool    // 是否推迟到首次启动时解压
}

// 按需解压：仅当程序需要启动时才解压
func (pm *ProcessManager) extractIfNeeded() error {
    if pm.extracted {
        return nil
    }
    log.Printf("解压 %s...", pm.def.ID)
    if err := decompressAndExtract(pm.embedData, pm.extractDir); err != nil {
        return err
    }
    pm.extracted = true
    return nil
}
```

### 8.3 go:embed 多文件的组织

```go
// 为每个程序单独一个文件，按平台组织

// programs_prod.go — 生产环境嵌入列表
package main

//go:embed programs/backend-linux.gz
var backend_linux []byte

//go:embed programs/backend-windows.gz
var backend_windows []byte

//go:embed programs/search-linux.gz
var search_linux []byte

//go:embed programs/search-windows.gz
var search_windows []byte

func init() {
    registerProgram("backend", selectByOS(backend_linux, backend_windows, ...))
    registerProgram("search",  selectByOS(search_linux, search_windows, ...))
}
```

---

## 九、可行性评估

### 9.1 技术可行性

| 需求 | 可行性 | 风险等级 | 说明 |
|------|--------|---------|------|
| R1 多程序管理 | ✅ 完全可行 | 🟢 低 | 拓扑排序 + 进程池，模式清晰 |
| R2 单文件分发 | ✅ 完全可行 | 🟢 低 | go:embed 已验证，多嵌入需注意体积 |
| R3 仅 GUI 界面 | ✅ 完全可行 | 🟢 低 | 两项目已验证，机制成熟 |
| R4 多文件日志 | ✅ 完全可行 | 🟢 低 | 每个程序一个 io.Writer |
| R5 主页按钮 | ✅ 完全可行 | 🟢 低 | URL 参数化即可 |
| R6 日志目录按钮 | ✅ 完全可行 | 🟢 低 | 路径参数化即可 |

### 9.2 设计复杂度评估

| 维度 | 单程序启动器（已实现） | 多程序启动器（本方案） | 增量 |
|------|---------------------|---------------------|------|
| 核心接口 | 1 个 ProcessManager | 1 个 ProcessPool + N 个 ProcessManager | 小 |
| 配置定义 | 几个字段 | ProgramDef 结构体 + 拓扑排序 | 中 |
| GUI 复杂度 | 固定布局 | 动态卡片列表 + 状态订阅 | 中 |
| 生命周期 | 启动 → 监控 → 退出 | 批次启动 → 依赖等待 → 逆序停止 | 中 |
| 日志 | 一个日志文件 | N 个日志文件 + 按程序路由 | 小 |
| 错误处理 | 单程序失败 → 整体退出 | 单个程序失败 → 可降级 | 中 |
| 平台代码 | 跨平台文件 | 共享同一套跨平台代码 | 小 |

### 9.3 关键风险

| 风险 | 说明 | 缓解措施 |
|------|------|---------|
| **Fyne 依赖** | Fyne 需要 CGO + 系统图形库（GTK/OpenGL） | 抽象 GUI 接口，允许替换为其他框架 |
| **嵌入体积** | 嵌入多个大体积程序导致启动器膨胀 | 可选非嵌入模式 + 按需解压 |
| **崩溃传染** | 某个子进程崩溃时 GUI 稳定性 | 进程隔离 + goroutine 恢复 |
| **Windows 兼容** | 不同程序类型（Node/Python/Java）的隐藏窗口方式不同 | 统一使用 CREATE_NO_WINDOW |
| **macOS 签名** | 嵌入二进制破坏代码签名 | 非嵌入模式适用于 macOS |

### 9.4 与现有项目的兼容性

| 项目 | 当前架构 | 迁移到新库的路径 |
|------|---------|----------------|
| **LunaTV** | Go 启动器嵌入 Node.js + standalone | 简单：ProgramDef{Cmd: "node", Args: ["server.js"]}，保留嵌入模式 |
| **NetDiskBox** | GUI 搜索后端 + 独立启动 | 简单：ProgramDef{Cmd: "./netdiskbox", Args: ["-data", "data"]}，非嵌入模式 |

---

## 十、与现有设计方案的一致性

### 10.1 与第一版分析（独立启动器库）的关系

| 第一版 | 本版 | 变化 |
|-------|------|------|
| 单程序 `BackendManager` | 多程序 `ProcessPool` | 核心扩展 |
| 单日志文件 | 多日志文件自动路由 | 自然延伸 |
| 硬编码 URL | URL 在 ProgramDef 中配置 | 参数化 |
| 固定 GUI 布局 | 动态卡片列表 | 更灵活 |
| 启动 → 监控 → 清理 | 拓扑排序 → 批次启动 → 依赖等待 → 逆序停止 | 更复杂 |

### 10.2 与第二版分析（安装程序打包）的关系

本报告的多程序方案完全兼容第二版的三种集成模式（嵌入/非嵌入/YAML）。
安装程序方案本质上就是多程序非嵌入模式 + 安装程序外壳。

---

## 十一、建议的仓库结构和开发路线

### 11.1 仓库结构

```
launcher/
├── README.md
├── go.mod
├── example/
│   ├── simple/           ← 最小化使用示例
│   ├── multi/            ← 多程序示例
│   └── yaml-driven/      ← YAML 配置示例
│
├── config.go             ← LauncherConfig, ProgramDef
├── config_test.go
│
├── pool.go               ← ProcessPool (多程序管理器)
├── pool_test.go
│
├── process.go            ← ProcessManager (单程序管理器)
├── process_test.go
│
├── schedule.go           ← 拓扑排序、批次调度
├── schedule_test.go
│
├── window.go             ← GUI 窗口构建（通用部分）
│
├── card.go               ← ProgramCard (程序卡片组件)
│
├── logging.go            ← RotatingLogger, MultiLogger
│
├── openurl.go            ← 打开浏览器/文件管理器
│
├── platform.go           ← 平台接口定义
├── platform_unix.go      ← Unix 实现
├── platform_windows.go   ← Windows 实现
│
├── embed.go              ← 嵌入/解压辅助
│
└── example-programs/     ← 示例程序（供测试用）
    ├── mock-server/
    └── mock-agent/
```

### 11.2 开发路线

```
Phase 1 (1周): 核心抽象
├── ProgramDef 数据结构
├── ProcessManager（启动/停止/监控）
├── ProcessPool（多程序聚合）
├── 拓扑排序调度
└── 单测覆盖

Phase 2 (1周): GUI 适配
├── ProgramCard 动态组件
├── 状态订阅/刷新机制
├── 按钮生成（从 ProgramDef 读取）
├── 窗口布局
└── 多程序状态展示

Phase 3 (3天): 日志系统
├── 每程序独立日志文件
├── 轮转策略
├── 时间戳前缀
└── 日志目录打开功能

Phase 4 (2天): 嵌入/解压
├── go:embed 辅助工具
├── 按需解压（首次启动时）
├── 临时目录管理
└── 清理策略

Phase 5 (2天): 配置体系
├── YAML 配置加载
├── CLI 参数覆盖
├── 路径变量替换 ({exe.dir}, {tmpdir})
└── 示例配置

Phase 6 (按需): 集成到现有项目
├── LunaTV 迁移
├── NetDiskBox 迁移
└── 新项目接入文档
```

---

## 十二、结论

### 12.1 可行性

**完全可行。** 将启动器功能抽离为独立仓库的技术风险极低，因为：

1. **两项目已验证核心机制**：Fyne GUI、子进程管理、控制台隐藏、跨平台适配均已投产
2. **多程序是自然扩展**：在单程序 ProcessManager 上加一层 ProcessPool 即可，不需要改变底层机制
3. **配置驱动**：ProgramDef 结构体可以覆盖所有差异点，无需硬编码

### 12.2 工作量估算

| 阶段 | 工作量 | 产出 |
|------|--------|------|
| Phase 1 | 1 周 | 核心库可用（命令行模式） |
| Phase 2 | 1 周 | GUI 完整可用 |
| Phase 3 | 3 天 | 日志系统 |
| Phase 4 | 2 天 | 嵌入/解压 |
| Phase 5 | 2 天 | 配置体系 |
| Phase 6 | 按需 | 项目集成 |
| **总计** | **~3-4 周** | 独立启动器库 v1.0 |

### 12.3 最终建议

```
✅ 可行
✅ 推荐独立仓库
✅ 支持多程序是正确方向
✅ 三种模式（嵌入/非嵌入/YAML）覆盖所有使用场景
✅ 低风险，两项目已有实践基础
⚠️ 注意嵌入体积管理（按需解压）
⚠️ Fyne 的 CGO 依赖是唯一外部约束
```
