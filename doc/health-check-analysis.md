# 健康探测功能分析报告

## 概述

xlauncher 的健康探测（health check）机制负责验证托管进程是否已就绪。配置了 `URL` 的程序会自动启用 TCP 端口探测，无需显式配置 `HealthCheck` 块。探测失败时进程会被终止，GUI 显示 `Stopped` 状态。

## 架构数据流

```
App.Run()
  └─ go pool.StartAll(ctx)              ← 异步 goroutine，不阻塞 GUI 启动
       └─ go m.Start(ctx)               ← 每个 Manager 独立 goroutine，并行启动
            ├─ platform.StartProcess()   ← 操作系统级启动进程
            ├─ runHealthCheck(ctx, cfg)  ← 同步阻塞，直到成功或重试耗尽
            │    └─ probeLoop            ← 通用重试循环
            │         └─ probeTCP       ← TCP 端口连通性探测（唯一方式）
            │    └─ 全部失败 → 返回 error
            ├─ success → status=Running  ← GUI 轮询到绿色状态
            └─ fail → kill 进程 → status=Stopped  ← GUI 显示红色
```

## 核心参数

`src/lib/process/health.go`：

```go
const (
    healthPeriod = 500 * time.Millisecond   // 重试间隔（包级默认）
    healthRetry  = 10                        // 最大探测次数（包级默认）
)
```

| 参数 | 默认值 | 用途 |
|---|---|---|
| `healthPeriod` | 500ms | 两次 probe 之间的固定间隔，也可通过 `HealthCheckDef.Period` 覆盖 |
| `healthRetry` | 10 | 最大重试次数，耗尽后判定进程不健康，可通过 `HealthCheckDef.Retry` 覆盖 |

### 总等待时间

```
无延迟首次探测 + (retry - 1) × period

默认: 0 + 9 × 500ms = 4.5s  (最后一次 probe 还要吃掉 probeTimeout，实际 ~5s)
```

## 探测方式

### TCP 探测（唯一方式）

```go
func probeTCP(cfg config.ProgramDef, timeout time.Duration) error {
    addr, _ := addrFromURL(cfg.URL)                    // 从 URL 提取 host:port
    conn, err := net.DialTimeout("tcp", addr, timeout) // 超时 = period
    if err != nil {
        return fmt.Errorf("tcp probe %s: %w", addr, err)
    }
    conn.Close()
    return nil
}
```

- 使用 URL 中的主机地址和端口（不再硬编码 127.0.0.1）
- URL 未指定端口时根据 scheme 推断：http→80，https→443
- 只检测端口是否可连接（TCP handshake 成功），不关心上层协议
- 超时返回 `connection refused`（端口未监听）或 `i/o timeout`（防火墙丢弃）
- 成功后立即 `Close()`，不保持连接

## 自动启用逻辑

```go
func runHealthCheck(ctx context.Context, cfg config.ProgramDef, logWriter io.Writer) error {
    if cfg.URL == "" {
        return nil                      // 没有 URL，跳过探测
    }
    period := healthPeriod              // 包级默认 500ms
    retry := healthRetry                // 包级默认 10
    if hc := cfg.HealthCheck; hc != nil {
        if hc.Period > 0 {
            period = hc.Period          // 按程序覆盖
        }
        if hc.Retry > 0 {
            retry = hc.Retry            // 按程序覆盖
        }
    }
    return probeLoop(ctx, cfg, logWriter, period, retry)
}
```

行为规则：
1. **URL 为空** → 跳过探测
2. **URL 非空 + 未配置 HealthCheck** → 自动启用探测，使用包级默认参数
3. **URL 非空 + 配置 HealthCheck** → 使用 Period/Retry 覆盖值

## 配置项

### ProgramDef（程序定义）

```go
type ProgramDef struct {
    ID          string            // 唯一标识
    Cmd         string            // 可执行路径
    Args        []string          // 命令行参数
    Env         []string          // 环境变量
    WorkDir     string            // 工作目录
    URL         string            // 程序访问 URL；非空自动启用健康探测
    LogFile     string            // 日志文件名
    HealthCheck *HealthCheckDef   // 可选，覆盖探测参数（Period/Retry）
}
```

`URL` 同时服务于：
- **GUI Open 按钮**：直接打开该 URL
- **健康探测端口**：TCP 探测从此 URL 中解析端口
- **自动启用触发**：`URL` 非空且未设置 HealthCheck 块时，自动启用 TCP 端口探测

### HealthCheckDef（探测参数覆盖）

```go
type HealthCheckDef struct {
    Period time.Duration    // 重试间隔覆盖（0 = 使用包级默认 500ms）
    Retry  int              // 重试次数覆盖（0 = 使用包级默认 10）
}
```

配置示例（默认行为，无需 HealthCheck）：

```yaml
programs:
  - id: node
    url: "http://localhost:3000"
    # 自动启用 TCP 探测，500ms 间隔，10 次重试
```

覆盖默认参数（慢启动场景）：

```yaml
programs:
  - id: node
    url: "http://localhost:3000"
    health_check:
      period: 1s     # 重试间隔 1s（默认 500ms）
      retry: 30      # 重试 30 次（默认 10）
```

## 执行流程详解

```
t=0     m.Start() 调用 platform.StartProcess()
        ↓
        runHealthCheck(ctx, cfg):
            │
            if cfg.URL == "" → return nil (跳过)
            │
            probeLoop(ctx, cfg, logWriter, period, retry):

            for i := 0; i < retry; i++ {
                ↓ 立即执行首次 probe，无延迟
                addrFromURL(cfg.URL)                ← 提取 host:port，默认端口支持
                probeTCP(cfg, period)               ← 超时 = period
                ↓
                成功 → return nil → status=Running
                ↓ 失败
                log: "health probe 1/N failed: ..."
                ↓
                if i < retry-1:
                    timer := time.NewTimer(period)
                    select {
                    case <-ctx.Done():  → 被外部取消，return
                    case <-timer.C:     → 等 period，继续循环
                    }
            }
            ↓ retry 全部耗尽
            return error → kill 进程 → status=Stopped
```

### 关键特征

1. **完全同步阻塞**：`runHealthCheck` 不返回前，Manager 不认为进程"已启动"
2. **无初始延迟**：进程启动后立即发起首次探测，没有 `healthDelay` 缓冲期
3. **固定间隔**：每次失败的 probe 之间固定等 `period`，无指数退避
4. **上下文感知**：每次探测和等待前检查 `ctx.Done()`，支持外部取消
5. **日志输出**：每次失败写 `health probe N/M failed: 错误详情` 到程序日志文件
6. **零配置**：仅需 `URL`，自动启用探测

## 与 GUI 的交互

```go
// app.go: Status 回调由 GUI 框架轮询
Status: func() []gui.ProgramStatus {
    items := a.pool.Snapshot()
    for i, item := range items {
        progs[i] = gui.ProgramStatus{
            ID:     item.ID,
            URL:    item.URL,      // 直接使用 URL，Open 按钮打开此地址
            Status: item.StatusText, // "starting" | "running" | "stopped"
            Pid:    item.Pid,
        }
    }
    return progs
}
```

| GUI 状态 | 含义 | 用户操作 |
|---|---|---|
| Starting... | 进程已启动，健康检查进行中 | 等待 |
| Running (绿色) | 健康检查通过，服务可用 | 可正常使用，Open 按钮可用 |
| Stopped (红色) | 进程退出或健康检查失败 | 点击 Restart |

## 性能分析

### 资源消耗

- **每次 probe**：1 次 TCP 连接（`net.DialTimeout`）+ 立即 `Close()`，无内存泄漏
- **默认 10 次**：最多 10 个短暂的 TIME_WAIT socket，对系统无影响

### 失败恢复

```
启动失败 → (retry-1) × period 内判定 → 进程 kill → GUI 红色
用户点 Restart → 重新走完整流程
```

重试期间进程若突然就绪（端口通了），下一次 probe 立即通过，不会浪费剩余重试次数。

## 适用场景与推荐参数

| 场景 | 推荐 retry | 推荐 period | 说明 |
|---|---|---|---|
| 本地快速启动 (Node.js ≤1s) | 5 | 500ms | 快速失败，尽早反馈 |
| 正常 Web 服务 (3-5s) | 10 | 500ms | 默认值，覆盖大部分情况 |
| Windows 冷启动 (Defender) | 30 | 500ms | 15s 等待，避开反病毒扫描窗口 |
| 慢启动服务 (JVM) | 20 | 1s | 20s 等待，减少探测频率 |
| 容器化服务 | 5-10 | 500ms | 容器启动通常一致性高 |

### 已知局限

1. **无指数退避**：固定间隔不能区分"刚启动"和"可能起不来"
2. **应用级健康不可见**：只测端口通，无法验证业务就绪
3. **无启动进度反馈**：`Starting...` 到 `Running`/`Stopped` 之间 GUI 无中间状态

## 相关文件

| 文件 | 作用 |
|---|---|
| `src/lib/process/health.go` | 核心探测逻辑（probeTCP / probeLoop / portFromURL / runHealthCheck） |
| `src/lib/process/manager.go` | 进程生命周期管理，调用 runHealthCheck |
| `src/lib/process/pool.go` | 多进程池，SnapShot 供给 GUI |
| `src/lib/app/app.go` | 顶层编排，异步 StartAll + GUI 轮询 |
| `src/lib/config/config.go` | 类型定义（ProgramDef / HealthCheckDef）+ Validate |
| `src/lib/gui/gui.go` | GUI 状态轮询，Open 按钮直接使用 URL |
