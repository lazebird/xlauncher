# 三个启动器项目对比分析

> 分析日期：2026-06-02
>
> 项目：
> - **LunaTV** `go-launcher/` — 启动 Next.js 独立应用的启动器
> - **NetDiskBox** `video/apps/gui/` — 启动 Go 后端 + 打开 Web 前端的启动器
> - **xlauncher** — 从上述项目提取的通用启动器库

---

## 1. 总体数据对比

| 维度 | LunaTV | NetDiskBox | xlauncher |
|---|---|---|---|
| **Go 代码总量** | ~1015 行 | ~438 行/平台 | 1829 行库 + 56 app + 281 示例 = ~2166 行 |
| **模块数（包）** | 1（单一 main 包） | 1（单一 main 包） | 8 个包（库）+ 1 app + 1 jsoncfg |
| **外部依赖（主二进制）** | **零** | Fyne + golang.org/x/sys | **零**（GUI 在独立模块） |
| **GUI 策略** | 独立子进程（Fyne 在 gui/ 子模块） | 内嵌 Fyne | 内嵌 Fyne（库中） |
| **测试** | 无 | 无 | 3 个测试文件，266 行 |
| **构建脚本** | 1247 行 JS | 未知 | 140 行 bash |
| **进程管理** | exec + Wait（简单） | exec + Wait（简单） | 状态机 + 重启 + 拓扑（复杂） |

---

## 2. 功能实现逐项对比

### 2.1 启动一个子进程

| 细节 | LunaTV | NetDiskBox | xlauncher |
|---|---|---|---|
| **行数** | 2 行：`exec.Command` + `cmd.Start()` | 3 行：`exec.Command` + `cmd.Start()` | **46 行**：`StartProcess()` → `applyPlatformAttributes()` → `cmd.Start()` → `ProcessHandle` |
| **做了什么不同的事** | 直接 exec | 直接 exec | 封装了通用模板，外加 `applyPlatformAttributes()` 平台抽象 |
| **是否值得提取** | — | — | 模板代码有价值，但 46 行 vs 2 行的函数不值得一个包 |

### 2.2 健康检查

| 细节 | LunaTV | NetDiskBox | xlauncher |
|---|---|---|---|
| **方式** | ❌ 无健康检查（启动后直接等待） | `net.DialTimeout` 2 秒轮询 | `probeHTTP` / `probeTCP`，可配置 delay/period/retry |
| **行数** | 0 | 8 行 | **118 行**（`health.go`） |
| **差异化** | — | 简单轮询，硬编码 | 可配置参数，两种检查类型，重试策略 |

xlauncher 的 118 行主要是可配置参数（delay/period/retry）带来的—— 如果硬编码则只需 10 行。

### 2.3 跨平台处理

| 维度 | LunaTV | NetDiskBox | xlauncher |
|---|---|---|---|
| **平台文件数** | 10 个平台文件 | 2 个平台文件（main.go + main_windows.go） | 2 个平台文件（exec_unix.go + exec_windows.go） |
| **隐藏窗口** | `HideWindow` | `HideWindow` | `HideWindow` |
| **进程组** | ❌ 无 | `Setpgid` (Unix) + JobObject (Win) | `Setpgid` (Unix via `applyPlatformAttributes`) |
| **信号处理** | `signal.Notify(SIGINT, SIGTERM)` → 转发给子进程 | 类似 | 在 `app.go` 的 `initSignal()` 中处理 |
| **打开 URL** | 独立 GUI 中 17 行 | 在 `openDirectory()` 中 | `platform/open.go` 41 行（两个函数） |
| **控制台管理** | 完整（console_unix/console_windows） | 无 | 无 |
| **结束清理** | `cmd.Process.Kill()` + `os.RemoveAll(tmpDir)` | 复杂的进程组清理（Unix）+ JobObject/快照（Win） | `cancel()` 上下文 + `Kill()` 强行终止 |

**关键差异**：NetDiskBox 的清理逻辑最复杂（Windows JobObject、快照遍历），但 LunaTV 的跨平台考量最多（10 个平台文件 vs 2 个）。

### 2.4 进程生命周期管理

| 特性 | LunaTV | NetDiskBox | xlauncher |
|---|---|---|---|
| 启动后等待退出 | ✅ | ✅ | ✅（通过 `Manager.runLoop`） |
| 状态追踪 | ❌ | ❌ | ✅（6 个状态：unknown/starting/running/stopped/error/restarting） |
| 自动重启 | ❌ | ❌ | ✅（always/on_fail/never + 重试次数 + 退避延迟） |
| 按依赖顺序启动 | ❌（单进程） | ❌（单进程） | ✅（拓扑排序 + 分批并行启动） |
| 并行启动 | ❌ | ❌ | ✅（同一批次内并行） |
| 停止超时 | ❌ | ✅（2 秒超时 + SIGKILL） | ✅（5 秒超时 + Kill） |
| 事件通知 | ❌ | ❌ | ✅（4 层回调链） |

**结论**：xlauncher 的进程管理比两个源项目**多实现了 4 个它们不需要的功能**（状态追踪、自动重启、拓扑排序、事件通知）。

### 2.5 日志系统

| 特性 | LunaTV | NetDiskBox | xlauncher |
|---|---|---|---|
| **实现** | `os.OpenFile` → `log.SetOutput(f)` | ❌ 无 | `MultiLogger` + `RotatingFileWriter` |
| **行数** | 26 行 | 0 | **207 行** |
| **按程序分流** | ❌ 单文件 | ❌ 无 | ✅ 每个程序 ID 独立日志文件 |
| **日志轮转** | ❌ | ❌ | ✅ 按大小轮转（默认 10MB），可配最大备份数 |
| **关闭清理** | ❌ | ❌ | ✅ Close() 关闭所有 |

两个源项目要么没有专用日志（NetDiskBox），要么只是一个简单的 `os.OpenFile`（LunaTV 26 行）。xlauncher 的 207 行日志系统在两个源项目中都没有对应需求。

### 2.6 配置方式

| 特性 | LunaTV | NetDiskBox | xlauncher |
|---|---|---|---|
| **配置来源** | 硬编码 + `os.Getenv` | `settings.json`（后端管理） | YAML 配置文件 |
| **配置结构** | 无（env 直接使用） | `config.GetSettings()` 调用后端 | `LauncherConfig` + `ProgramDef` + `HealthCheckDef` + `RestartDef` |
| **配置校验** | ❌ | ❌ | ✅ `Validate()` + 循环依赖检测 |
| **序列化** | ❌ | ❌ | ✅ YAML + JSON 序列化（duration.go） |

两个源项目都不需要独立配置系统——LunaTV 直接用环境变量，NetDiskBox 从后端 API 获取配置。xlauncher 的 YAML 配置系统完全是为 `src/app/` 这个消费者设计的。

### 2.7 GUI 实现

| 维度 | LunaTV | NetDiskBox | xlauncher |
|---|---|---|---|
| **界面元素** | 状态标签 + "打开主页" + "打开日志" + "停止服务" | 状态标签 + "主页" + "数据目录" | 每个程序一张状态卡片（状态指示灯 + 启动/停止按钮） |
| **窗口大小** | 400×220，固定 | 400×280 | 520×480 |
| **Fyne 位置** | 独立模块 `gui/go.mod` | **主二进制内** | **库中** |
| **GUI 行数** | 97 行（gui/main.go） | 437 行（+ 381 Windows） | 342 行（gui.go 168 + card.go 112 + theme.go 62） |
| **更新方式** | 无状态轮询 | 2 秒轮询端口 + `SetText` | 4 层事件回调链订阅状态变化 |
| **多程序支持** | ❌ | ❌ | ✅（动态卡片列表） |

**关键发现**：NetDiskBox 也把 Fyne 内嵌在主二进制中。所以 xlauncher 内嵌 Fyne 并非"过度设计"，而是**继承了 NetDiskBox 的模式**。但 LunaTV 选择了不同的路线（Fyne 放独立子进程），且 LunaTV 的主二进制零外部依赖。

---

## 3. 功能重叠分析

### 3.1 三个项目都需要的功能

```mermaid
graph TD
    A["启动子进程 (exec)"] --> D["所有三个"]
    B["运行时路径处理"] --> D
    C["健康检查（端口）"] --> D
```

- **exec 子进程**：所有三个项目都需要。xlauncher 封装为 45 行 `StartProcess`（含 platform 属性设置），本质是 2-3 行 exec.Command 的模板代码。
- **端口健康检查**：LunaTV 没有健康检查（启动就认为成功），NetDiskBox 有 8 行 tcp dial，xlauncher 有 118 行可配置检查。

### 3.2 只需要两个项目需要的功能

- **平台抽象（exec attributes）**：LunaTV + NetDiskBox 都需要。LunaTV 用 `hideChildProcessWindow()`，NetDiskBox 用 `setProcessGroup()` + `Setpgid`/JobObject。
- **进程组清理**：LunaTV（简单 kill）+ NetDiskBox（复杂 JobObject + 快照）

### 3.3 只有 xlauncher 才有的功能（两个源项目都不需要）

```
1. 状态机（6 个状态）
2. 自动重启（always/on_fail/never + 重试次数 + 退避）
3. 拓扑排序启动
4. 先批次内并行、再批次间串行的启动/停止策略
5. 日志轮转（10MB 自动切分）
6. YAML 配置 + 校验 + 循环依赖检测
7. Duration 自定义序列化
8. 4 层事件通知回调链
9. 临时目录管理器（TempManager 32 行）
```

---

## 4. 架构策略对比

### 4.1 依赖管理

```
LunaTV 主二进制:       零外部依赖（7 个标准库包）
LunaTV GUI（单独）:    Fyne（隔离在 gui/ 子模块）
NetDiskBox:            Fyne（主二进制内）+ backend/config + golang.org/x/sys
xlauncher:             **零**（重构后：GUI 分离，YAML→JSON）
```

LunaTV 的架构在依赖管理上最优——零外部依赖的主二进制意味着：
- 极快的编译速度
- 零传递依赖风险
- 只有需要 GUI 时才引入 Fyne

### 4.2 解耦程度

```
LunaTV:    main.go 575 行 ← 所有逻辑内聚，GUI 分离
NetDiskBox: main.go 437 行 ← 所有逻辑内聚，GUl 内嵌
xlauncher: 8 包 × ~230 行 ← 按职责分层
```

### 4.3 每个源项目接入 xlauncher 的实际收益

**如果 LunaTV 使用 xlauncher**：
- **替换的部分**：`exec.Command` + `cmd.Start()` + `cmd.Wait()`（~10 行）→ 用 `xlauncher.Run()` 替换
- **仍然需要维护的**：Node.js 解压（575 行中的 ~200 行）、tar.gz 提取（~80 行）、环境变量构建（~100 行）、控制台管理（~100 行）、信号处理（~25 行）、终端检测（~45 行）
- **收益**：~0%（绝大部分代码不相关）

**如果 NetDiskBox 使用 xlauncher**：
- **替换的部分**：`startBackend()` + `checkPort()` + `findBackend()`（~110 行）→ 用 `xlauncher.Run()` 替换
- **仍然需要维护的**：Fyne GUI（~400 行）、清理逻辑（~100 行）、JobObject 管理（~50 行）
- **收益**：~15%（可替换部分很少，且大部分替换需要用 xlauncher 的 Fyne 替代自己的 Fyne，收益不大）

---

## 5. 核心结论

### 5.1 LunaTV 和 NetDiskBox 的差异大于共性

| 维度 | LunaTV | NetDiskBox |
|---|---|---|
| **管理进程数** | 1（Node.js） | 1（Go 后端） |
| **GUI** | 独立子进程 | 内嵌 Fyne |
| **平台复杂度** | 中（多个终端/控制台） | 高（Windows JobObject + 快照清理） |
| **Node.js 嵌入** | 是 | 否 |
| **配置方案** | 环境变量 + .env | settings.json（后端管理） |

**共性只有：exec.Command + 端口检查（可选）。**

### 5.2 xlauncher 提取的"公共"部分其实是基础设施

```
两个源项目的公共代码：~50 行（exec + tcp dial）
xlauncher 库：1829 行
差额：~1779 行推测性代码（状态机、重启、拓扑、日志轮转、YAML 配置、事件通知）
```

**这些推测性代码在 LunaTV 和 NetDiskBox 中都没有对应需求。**

### 5.3 差异来自架构策略，而非功能

xlauncher 和源项目的差异不是"功能更多"，而是**架构策略不同**：

- **LunaTV**：单文件内聚 + 零外部依赖 + GUI 分离。**"够用就行"**
- **NetDiskBox**：单文件内聚 + Fyne 内嵌。**"够用就行，但有 GUI 需求"**
- **xlauncher**：多层抽象 + 框架式架构。**"万一以后用得上"**

### 5.4 评价

xlauncher 的提取工作是认真的——每个包都有明确的职责划分，代码质量高，有测试覆盖。问题不在代码质量，而在**提取策略本身**：

1. **两个源项目不需要的东西太多**——状态机、重启、拓扑、日志轮转、YAML 配置、事件链。这些是 xlauncher 团队"推测"未来的项目可能需要的。
2. **两个源项目真正需要的东西太少**——exec + 端口检查，加起来 ~50 行。
3. **如果要+50行代码而移除-1829行库**，那对于新项目来说，直接 copy-paste 那 50 行比引入 1829 行库更合理。
4. **只有当 3+ 个项目都需要状态机+重启+日志轮转时**，xlauncher 的当前规模才合理。目前只有两个消费者，且它们都不需要。

**一句话总结**：xlauncher 的问题不是"过度设计"，而是在 **提取范围错了**——提取了源项目不需要的推测性功能，而源项目真正公共的部分又太少，不值得为此建立一个库。
