# xlauncher 类型与配置规范

> 核心数据类型定义 + 可选 JSON 配置（仅独立二进制使用）

> ⚠️ 部分内容反映重构前的复杂设计。当前简化后已移除 RestartDef、Duration、DependsOn、Validate 循环检测等。实际类型定义以 [config.go](../src/lib/config/config.go) 为准。

---

## 范围说明

xlauncher 的配置体系分为两层：

```
┌──────────────────────────────────────────────────────────┐
│  层 1：核心类型（config 包）                               │
│                                                          │
│  LauncherConfig / ProgramDef / HealthCheckDef / RestartDef │
│  ProcessStatus 枚举                                        │
│  Validate() 函数                                           │
│                                                          │
│  零外部依赖，所有代码路径共用                                │
│  库引用者只需引入这些类型构建 cfg struct                        │
└──────────────────────────────────────────────────────────┘
                            │
                            ▼ 只有 src/app 需要
                            │
┌──────────────────────────────────────────────────────────┐
│  层 2：JSON 配置（src/app 内部）                     │
│                                                          │
│  jsoncfg.Load()  ← 加载 .json 文件                        │
│                                                          │
│  使用标准库 encoding/json，零外部依赖                       │
│  库引用者不需要（LunaTV、NetDiskBox 直接在代码中写 cfg）    │
└──────────────────────────────────────────────────────────┘
```

**库引用者只需要层 1**——在代码中直接构建 struct：

```go
// LunaTV 迁移后
cfg := config.LauncherConfig{
    WindowTitle: "LunaTV",
    Programs: []config.ProgramDef{
        {ID: "node", Cmd: "{tmpdir}/node", ...},
    },
}
xlauncher.Run(cfg)
```

```go
// NetDiskBox 迁移后
cfg := config.LauncherConfig{
    WindowTitle: "NetDiskBox",
    Programs: []config.ProgramDef{
        {ID: "backend", Cmd: "{exe.dir}/netdiskbox", ...},
    },
}
xlauncher.Run(cfg)
```

> 以下文档先完整定义层 1 核心类型，然后单独说明层 2 的 YAML/CLI 格式（仅对 `src/app` 使用者有效）。

---

## 一、核心类型（config 包，零外部依赖）

### 1.1 LauncherConfig（全局）

```go
// LauncherConfig 启动器全局配置
type LauncherConfig struct {
    // === 窗口 ===
    WindowTitle  string `yaml:"window_title" json:"window_title"`
    WindowWidth  int    `yaml:"window_width" json:"window_width"`     // 默认 480
    WindowHeight int    `yaml:"window_height" json:"window_height"`   // 默认 320

    // === 行为 ===
    Headless     bool   `yaml:"headless" json:"headless"`             // 无 GUI 模式
    ExitOnAllExit bool  `yaml:"exit_on_all_exit" json:"exit_on_all_exit"` // 所有程序退出时退出
    ConsoleMode  bool   `yaml:"console_mode" json:"console_mode"`     // 保留控制台（仅开发调试用）

    // === 日志目录（全局） ===
    LogDir       string `yaml:"log_dir" json:"log_dir"`               // 默认: 可执行文件所在目录

    // === 程序列表 ===
    Programs     []ProgramDef `yaml:"programs" json:"programs"`       // 必需: 至少一个

    // === 高级 ===
    ExitTimeout  int    `yaml:"exit_timeout" json:"exit_timeout"`     // 停止程序超时秒数（默认 10）
}
```

### 1.2 ProgramDef（单个程序）

```go
// ProgramDef 定义一个受管理的程序
type ProgramDef struct {
    // ── 标识 ──
    ID          string   `yaml:"id" json:"id" validate:"required"`           // 唯一标识
    Name        string   `yaml:"name" json:"name"`                           // 显示名称（默认 = ID）
    Description string   `yaml:"desc" json:"desc"`                           // 描述

    // ── 执行 ──
    Cmd         string   `yaml:"cmd" json:"cmd" validate:"required"`         // 命令/可执行文件路径
    Args        []string `yaml:"args" json:"args"`                           // 参数列表
    Dir         string   `yaml:"dir" json:"dir"`                             // 工作目录（默认 = cmd 所在目录）
    Env         []string `yaml:"env" json:"env"`                             // 额外环境变量 KEY=VALUE

    // ── 依赖与顺序 ──
    DependsOn   []string `yaml:"depends_on" json:"depends_on"`               // 依赖的程序 ID
    StartOrder  int      `yaml:"start_order" json:"start_order"`             // 同批次内启动顺序（小→大）
    Optional    bool     `yaml:"optional" json:"optional"`                   // 启动失败不影响主流程

    // ── 健康检查 ──
    HealthCheck HealthCheckDef `yaml:"health_check" json:"health_check"`

    // ── 重启策略 ──
    Restart     RestartDef `yaml:"restart" json:"restart"`

    // ── 日志 ──
    LogFile     string `yaml:"log_file" json:"log_file"`                     // 日志文件名（默认 {id}.log）
    LogStdout   bool   `yaml:"log_stdout" json:"log_stdout"`                 // 是否同时输出到 stdout

    // ── GUI ──
    ShowInGUI   bool   `yaml:"show_in_gui" json:"show_in_gui"`              // 是否在 GUI 显示（默认 true）
    HomepageURL string `yaml:"homepage_url" json:"homepage_url"`             // 主页按钮 URL
}
```

### 1.3 HealthCheckDef

```go
type HealthCheckType string

const (
    HealthCheckNone   HealthCheckType = "none"      // 不检查
    HealthCheckProcess HealthCheckType = "process"   // 仅检查进程存活
    HealthCheckPort   HealthCheckType = "port"       // TCP 端口探测
    HealthCheckHTTP   HealthCheckType = "http"       // HTTP GET 检查
    HealthCheckCustom HealthCheckType = "custom"     // 自定义命令退出码
)

type HealthCheckDef struct {
    Type     HealthCheckType `yaml:"type" json:"type"`          // 默认 "process"
    Port     int             `yaml:"port" json:"port"`          // port 类型: TCP 端口
    URL      string          `yaml:"url" json:"url"`            // http 类型: 完整 URL
    Body     string          `yaml:"body" json:"body"`          // http 类型: 期望响应体包含
    Cmd      string          `yaml:"cmd" json:"cmd"`            // custom 类型: 自定义检查命令
    Timeout  int             `yaml:"timeout" json:"timeout"`    // 超时秒数（默认 30）
    Interval int             `yaml:"interval" json:"interval"`  // 检查间隔秒数（默认 2）
    Retries  int             `yaml:"retries" json:"retries"`    // 失败次数阈值（默认 3）
}
```

### 1.4 RestartDef

```go
type RestartMode string

const (
    RestartNever      RestartMode = "never"        // 从不重启
    RestartOnFailure  RestartMode = "on-failure"    // 失败时重启（默认）
    RestartAlways     RestartMode = "always"        // 始终重启（即使正常退出）
)

type RestartDef struct {
    Mode       RestartMode `yaml:"mode" json:"mode"`               // 默认 "on-failure"
    MaxRetries int         `yaml:"max_retries" json:"max_retries"` // 最大重试次数（默认 3, 0=无限）
    Delay      int         `yaml:"delay" json:"delay"`             // 重启延迟秒数（默认 2）
    Backoff    bool        `yaml:"backoff" json:"backoff"`         // 是否指数退避（默认 true）
}
```

### 1.5 Status 枚举

```go
type ProcessStatus int

const (
    StatusPending  ProcessStatus = iota // 已注册未启动
    StatusStarting                      // 正在启动
    StatusRunning                       // 正常运行
    StatusStopping                      // 正在停止
    StatusStopped                       // 已停止
    StatusExited                        // 已退出
    StatusFailed                        // 启动失败
    StatusHanging                       // 健康检查失败
    StatusRestarting                    // 正在重启
)
```

---

> ⚠️ **以下 YAML/CLI 内容仅适用于 `src/app` 独立二进制使用者。**
> 以库模式引用 xlauncher（LunaTV、NetDiskBox）不需要这些——直接在代码中构建 `config.LauncherConfig` struct 即可。

---

## 二、YAML 配置格式（src/app 专有）

### 2.1 完整示例

```yaml
# xlauncher.yaml
window_title: "我的应用"
window_width: 600
window_height: 400
log_dir: "./logs"
exit_on_all_exit: true

programs:
  - id: backend
    name: "后端服务"
    desc: "Go 编写的 API 服务"
    cmd: "./backend"
    args: ["--port", "8080", "--db", "./data/db.sqlite"]
    dir: "./server"
    env:
      - "LOG_LEVEL=debug"
      - "MODE=production"
    homepage_url: "http://localhost:8080"
    health_check:
      type: port
      port: 8080
      interval: 3
      timeout: 10
    restart:
      mode: on-failure
      max_retries: 5
      delay: 3
      backoff: true

  - id: search
    name: "搜索引擎"
    cmd: "python"
    args: ["search_engine.py", "--port", "8889"]
    dir: "./search"
    depends_on: ["backend"]
    optional: true
    health_check:
      type: http
      url: "http://localhost:8889/health"
      body: "ok"
    restart:
      mode: always
      max_retries: 0      # 无限重试

  - id: monitor
    name: "监控代理"
    cmd: "node"
    args: ["monitor.js"]
    log_file: "monitoring.log"
    show_in_gui: false     # 后台运行，GUI 不显示
    health_check:
      type: process         # 仅检查进程存活

  - id: frontend
    name: "前端页面"
    cmd: "npx"
    args: ["serve", "./dist", "-l", "3000"]
    homepage_url: "http://localhost:3000"
    restart:
      mode: never
    depends_on: ["backend"]
```

### 2.2 最小示例

```yaml
programs:
  - id: app
    cmd: "./my-program"
```

单程序时所有字段取默认值，等同于：

```yaml
window_title: "xlauncher"
window_width: 480
window_height: 320
log_dir: "{exe.dir}"          # 可执行文件所在目录
exit_on_all_exit: false
headless: false

programs:
  - id: app
    name: "app"
    desc: ""
    cmd: "./my-program"
    args: []
    dir: "{exe.dir}"
    env: []
    depends_on: []
    start_order: 0
    optional: false
    log_file: "app.log"
    log_stdout: false
    show_in_gui: true
    homepage_url: ""
    health_check:
      type: process
      interval: 2
      timeout: 30
      retries: 3
    restart:
      mode: on-failure
      max_retries: 3
      delay: 2
      backoff: true
```

### 2.3 路径变量

配置中所有路径字段支持以下变量（运行时替换）：

| 变量 | 含义 | 示例值 |
|------|------|--------|
| `{exe.dir}` | 可执行文件所在目录 | `/opt/myapp/bin` |
| `{exe.path}` | 可执行文件完整路径 | `/opt/myapp/bin/xlauncher` |
| `{cwd}` | 当前工作目录 | `/home/user/projects` |
| `{tmpdir}` | 系统临时目录 | `/tmp` |
| `{home}` | 用户 home 目录 | `/home/user` |
| `{appdata}` | 应用数据目录（Windows） | `C:\Users\user\AppData\Roaming` |
| `{program.id}` | 程序 ID | `backend` |

示例：
```yaml
log_dir: "{exe.dir}/logs"

programs:
  - id: backend
    cmd: "{exe.dir}/backend"
    dir: "{exe.dir}"
    log_file: "{program.id}.log"
```

---

## 三、CLI 参数覆写（src/app 专有）

> ⚠️ CLI 参数解析同样只在 `src/app` 独立二进制中使用。
> 库引用者通过函数参数直接传值，不需要 CLI 解析。

### 3.1 命令行接口

```
xlauncher [全局选项] [程序特定选项]

全局选项:
  --config <file>         加载 YAML 配置文件（默认: ./xlauncher.yaml）
  --headless              无 GUI 模式
  --log-dir <path>        日志目录覆写
  --window-title <text>   窗口标题覆写
  --exit-on-all-exit      所有程序退出时退出
  --console               保留控制台窗口（调试用）
  --help                  显示帮助

程序特定选项:
  --<id>.cmd <path>       覆写指定程序的命令路径
  --<id>.args <string>    覆写指定程序的参数（空格分隔）
  --<id>.dir <path>       覆写指定程序的工作目录
```

### 3.2 覆写优先级

```
高优先级                    低优先级
──────────────────────────────────────────►
CLI 参数                  YAML 配置文件     代码默认值
```

具体规则：

| 字段 | CLI 覆写方式 | 合并策略 |
|------|-------------|---------|
| `LogDir` | `--log-dir` | 完全替换 |
| `WindowTitle` | `--window-title` | 完全替换 |
| `Programs[*].Cmd` | `--<id>.cmd` | 完全替换 |
| `Programs[*].Args` | `--<id>.args` | 完全替换（非追加） |
| `Programs[*].Env` | `--<id>.env` | **追加**到 YAML 定义的 env 之后 |
| `Programs[*].Dir` | `--<id>.dir` | 完全替换 |

### 3.3 使用示例

```bash
# 基础用法：加载默认 ./xlauncher.yaml
xlauncher

# 指定配置文件
xlauncher --config=/etc/myapp/launcher.yaml

# 无 GUI 模式（CI/后台）
xlauncher --headless

# 覆写日志目录
xlauncher --log-dir=/var/log/myapp

# 覆写单个程序的命令和参数
xlauncher --backend.cmd=./backend-v2 --backend.args="--port 4000"

# 调试模式：保留控制台
xlauncher --console
```

---

## 四、配置验证（核心类型的方法）

```go
// LauncherConfig.Validate 校验配置合法性
// 在 xlauncher.Run(cfg) 内部自动调用，无需手动触发
func (c *LauncherConfig) Validate() error
```

### 4.1 必填检查

- `Programs` 不能为空
- 每个 `ProgramDef.ID` 不能为空
- 每个 `ProgramDef.Cmd` 不能为空
- `ProgramDef.ID` 必须唯一

### 4.2 循环依赖检测

```go
// 使用拓扑排序检测循环依赖
// 输入: ProgramDefs 列表
// 输出: error（如果存在循环依赖，返回参与循环的程序 ID 列表）
func ValidatePrograms(programs []ProgramDef) error
```

### 4.3 健康检查参数验证

| HealthCheckType | 必需参数 | 可选参数 |
|----------------|---------|---------|
| `none` | 无 | 无 |
| `process` | 无 | 无 |
| `port` | `Port` (1-65535) | `Timeout`, `Interval`, `Retries` |
| `http` | `URL` (需包含 scheme) | `Body`, `Timeout`, `Interval`, `Retries` |
| `custom` | `Cmd` | `Timeout`, `Retries` |

### 4.4 路径可执行性验证

- 非 `Optional` 的程序，其 `Cmd` 指向的文件应存在（启动时检查，不存在则报错）
- `Dir` 目录应存在（如果配置了该字段）

---

## 五、Go 代码 API（库引用者的使用方式）

### 5.1 库引用模式

```go
package main

import (
    "codeup.aliyun.com/60e7f4fa52743a5162b61dd9/lazebird/xlauncher"
    "codeup.aliyun.com/60e7f4fa52743a5162b61dd9/lazebird/xlauncher/config"
)

func main() {
    cfg := config.LauncherConfig{
        WindowTitle: "我的应用",
        LogDir:      "./logs",
        Programs: []config.ProgramDef{
            {
                ID:  "backend",
                Name: "后端服务",
                Cmd: "./backend",
                HomepageURL: "http://localhost:8080",
                HealthCheck: config.HealthCheckDef{
                    Type: config.HealthCheckPort,
                    Port: 8080,
                },
            },
            {
                ID:    "search",
                Name:  "搜索引擎",
                Cmd:   "./search-engine",
                Optional: true,
                DependsOn: []string{"backend"},
            },
        },
    }
    xlauncher.Run(cfg)
}
```

### 5.2 嵌入模式（go:embed — 全部在消费者代码中完成）

> xlauncher 不感知"嵌入"——解压是消费者的业务逻辑。
> 以下示例展示 LunaTV 如何使用嵌入：解压到 tmpdir，然后把路径传给 `ProgramDef.Cmd`。

```go
package main

import (
    _ "embed"
    "codeup.aliyun.com/60e7f4fa52743a5162b61dd9/lazebird/xlauncher"
    "codeup.aliyun.com/60e7f4fa52743a5162b61dd9/lazebird/xlauncher/config"
    "codeup.aliyun.com/60e7f4fa52743a5162b61dd9/lazebird/xlauncher/embed"   // 可选解压辅助
)

//go:embed programs/node-linux.gz
var nodeData []byte

//go:embed programs/standalone.tar.gz
var standaloneArchive []byte

func main() {
    // 消费者自己解压（xlauncher 不参与）
    tmpDir := extractFiles(nodeData, standaloneArchive)
    env := buildAppEnv()

    // xlauncher 只认路径
    cfg := config.LauncherConfig{
        WindowTitle: "我的应用 (便携版)",
        Programs: []config.ProgramDef{
            {
                ID:   "backend",
                Name: "后端服务",
                Cmd:  filepath.Join(tmpDir, "node"),
                Args: []string{"server.js"},
                Env:  env,
                HomepageURL: "http://localhost:8080",
            },
        },
    }
    xlauncher.Run(cfg)
}
```

### 5.3 YAML + 代码混合（src/app 内部模式）

> 以下示例仅在 `src/app` 独立二进制中有效——库内不暴露 YAML 加载函数。

```go
// src/app/main.go 内部逻辑
package main

import (
    "codeup.aliyun.com/60e7f4fa52743a5162b61dd9/lazebird/xlauncher/config"
    "codeup.aliyun.com/60e7f4fa52743a5162b61dd9/lazebird/xlauncher/app"
)

func main() {
    // 1. 从 YAML 加载基础配置（仅 cmd 内部实现）
    cfg := loadYAML("xlauncher.yaml")

    // 2. CLI 参数覆写（仅 cmd 内部实现）
    applyCLIOverrides(&cfg, os.Args[1:])

    // 3. 校验后启动
    if err := cfg.Validate(); err != nil {
        log.Fatal(err)
    }
    xlauncher.Run(cfg)
}
```

---

## 六、默认值汇总

| 字段 | 类型 | 默认值 | 说明 |
|------|------|--------|------|
| `WindowTitle` | string | `"xlauncher"` | |
| `WindowWidth` | int | `480` | |
| `WindowHeight` | int | `320` | |
| `Headless` | bool | `false` | |
| `ExitOnAllExit` | bool | `false` | |
| `ConsoleMode` | bool | `false` | |
| `LogDir` | string | `"{exe.dir}"` | |
| `ExitTimeout` | int | `10` | 秒 |
| `TempDir` | string | `os.TempDir()` | |
| `ProgramDef.Name` | string | `=ID` | |
| `ProgramDef.Dir` | string | `"{exe.dir}"` | |
| `ProgramDef.LogFile` | string | `"{id}.log"` | |
| `ProgramDef.LogStdout` | bool | `false` | |
| `ProgramDef.ShowInGUI` | bool | `true` | |
| `ProgramDef.StartOrder` | int | `0` | |
| `ProgramDef.Optional` | bool | `false` | |
| `HealthCheck.Type` | string | `"process"` | |
| `HealthCheck.Interval` | int | `2` | 秒 |
| `HealthCheck.Timeout` | int | `30` | 秒 |
| `HealthCheck.Retries` | int | `3` | |
| `Restart.Mode` | string | `"on-failure"` | |
| `Restart.MaxRetries` | int | `3` | |
| `Restart.Delay` | int | `2` | 秒 |
| `Restart.Backoff` | bool | `true` | |
