# xlauncher 可复用代码分析

> 分析日期：2026-06-08
> 分析项目：LunaTV `go-launcher/`、NetDiskBox `video/apps/gui/`
> 分析目标：识别两项目使用 xlauncher 时的共同模式，定位可抽象进 xlauncher 的通用逻辑

---

## 分析方法

直接对比两项目调用 xlauncher 的实际代码，区分：

- **共同点**：两项目都做了的事 → 值得抽象进 xlauncher
- **非共同点**：只有一个项目做的事 → 不值得抽象

---

## 两项目使用 xlauncher 的实际代码

### LunaTV

```go
func main() {
    // === 准备阶段（项目特有）===
    execPath, _ := os.Executable()
    binaryDir := filepath.Dir(execPath)
    tmpDir, _ := os.MkdirTemp("", "lunatv-")
    defer os.RemoveAll(tmpDir)

    // 提取 embedded Node.js
    decompressNode(nodeBinaryData, nodeBinPath)
    cacheNodeBinary(nodeBinPath)

    // 提取 embedded standalone.tar.gz
    cacheDir, _ := getStandaloneCacheDir(standaloneArchive)
    extractTarGz(standaloneArchive, tmpDir)

    // 构建分层环境变量
    env := buildEnv(serverDir, binaryDir, port)

    // === 使用 xlauncher（共同点）===
    cfg := config.LauncherConfig{
        WindowTitle: "LunaTV",
        Programs: []config.ProgramDef{{
            ID:  "node",
            Cmd: nodeBinPath,
            Env: env,
            HealthCheck: &config.HealthCheckDef{
                Type: config.HealthCheckTCP,
                Port: portInt,
            },
        }},
    }
    xlauncher.Run(cfg)
}
```

### NetDiskBox

```go
func main() {
    // === 准备阶段（项目特有）===
    detectPortable()          // 检测 AppImage/go run 模式
    backendPath := findBackend()
    pansouPath := findPansou()
    iconPath := findIcon()

    // === 使用 xlauncher（共同点）===
    cfg := config.LauncherConfig{
        WindowTitle: "NetDiskBox",
        IconPath:    iconPath,
        HomePageURL: fmt.Sprintf("http://localhost:%d/", BackendPort),
        Programs: []config.ProgramDef{{
            ID:  "backend", Cmd: backendPath,
            HealthCheck: &config.HealthCheckDef{
                Type: config.HealthCheckTCP, Port: BackendPort,
            },
        }, {
            ID:  "pansou", Cmd: pansouPath,
            HealthCheck: &config.HealthCheckDef{
                Type: config.HealthCheckTCP, Port: PansouPort,
            },
        }},
    }
    xlauncher.Run(cfg)
}
```

---

## 共同点 vs 非共同点

### 共同点（已在 xlauncher 中）

| 共同行为 | LunaTV 代码 | NetDiskBox 代码 | xlauncher 支持 |
|----------|------------|----------------|---------------|
| 构造 `LauncherConfig` | ✅ | ✅ | `config.LauncherConfig` |
| 定义 `ProgramDef`（ID/Cmd/Env/Port） | ✅ | ✅ | `config.ProgramDef` |
| TCP 健康检查 | ✅ | ✅ | `HealthCheckDef{Type: TCP}` |
| 调用 `xlauncher.Run(cfg)` | ✅ | ✅ | `xlauncher.Run()` |

**全部共同点 = xlauncher 现有的全部 API。已完美覆盖。**

### 非共同点（项目特有，不值得抽象）

| 能力 | LunaTV | NetDiskBox | 项目间重复？ |
|------|--------|-----------|:----------:|
| 二进制解压（gzip） | decompressNode | ❌ | ❌ |
| 归档解压（tar.gz + symlink） | extractTarGz | ❌ | ❌ |
| 内容缓存（SHA256） | getStandaloneCacheDir | ❌ | ❌ |
| 环境变量构建（5层优先级） | buildEnv | ❌ | ❌ |
| .env 文件解析 | loadDotEnv | ❌ | ❌ |
| Windows junction | symlink_windows_native.go | ❌ | ❌ |
| 文件复制 | copyFile/copyDir | ❌ | ❌ |
| 多位置二进制查找 | ❌ | findBackend/findPansou | ❌ |
| 运行时模式检测 | ❌ | detectPortable/isGoRun | ❌ |
| 图标查找 | ❌（固定路径） | findIcon | ❌ |
| 项目根检测（go.work） | ❌ | findProjectRoot | ❌ |
| 扩展名处理 | ✅（build tags） | ✅（if runtime.GOOS） | ✅（唯一重复，仅 2 行 if） |

**12 项能力中只有 1 项（扩展名处理）在两个项目间重复，且简单到不值得抽象。**

---

## 结论

| 层次 | xlauncher 当前状态 | 判断 |
|------|------------------|------|
| **进程启动 + 管理 + 健康检查** | `config.LauncherConfig` + `xlauncher.Run()` | ✅ **共同点，已抽象完** |
| **其余所有** | 各项目自己实现 | ❌ **非共同点，不值得抽象** |

两项目使用 xlauncher 的共同模式是**构造 config → 调用 Run**，这已经是 xlauncher 的全部功能。剩下的差异不是"xlauncher 缺失了什么"，而是"两个项目需要的东西本来就不同"：

- LunaTV 需要 **embedded 资源管理**（解压、缓存、symlink）
- NetDiskBox 需要 **磁盘资源发现**（查找、路径检测、portable 适配）

这两组需求没有交集，强行抽象会重蹈 `launcher-comparison.md`（2026-06-02）指出的覆辙——提取推测性功能。

**xlauncher 当前边界是正确的：管启动 + 进程管理 + 健康检查，项目特有的准备工作留给各项目自己。**
