# xlauncher 项目 GUI 与服务进程监控机制分析报告

## 1. 概述
`xlauncher` 是一个单进程架构的程序管理器，负责管理多个外部服务进程的生命周期，并通过 Fyne GUI 提供实时状态监控和交互控制。本文档详细分析了其监控与状态查询的内部实现机制。

## 2. 进程监控机制 (Process Monitoring)
监控机制分为两个阶段，确保状态的准确性：

### 2.1 启动期：主动健康检查 (Active Health Check)
在 `src/lib/process/health.go` 中实现：
- **探测策略**：支持 `TCP`（端口可用性）和 `HTTP`（GET 请求，验证 2xx/3xx 状态码）。
- **参数配置**：
  - `healthRetry`: 10 次。
  - `healthPeriod`: 500ms 间隔。
  - `healthTimeout`: 2s。
- **逻辑**：进程启动后，Launcher 会进入探测循环，直到服务响应或达到最大重试次数。只有探测成功，状态才由 `Starting` 切换为 `Running`。

### 2.2 运行期：异步退出监听 (Passive Monitoring)
在 `src/lib/process/manager.go` 中实现：
- **监听方式**：每个进程由一个独立的 `waitExit` 协程负责。
- **核心逻辑**：调用 `handle.Cmd.Process.Wait()` 阻塞等待。
- **状态同步**：当进程因崩溃、被杀或正常退出时，协程捕获到退出信号，立即将 `status` 更新为 `StatusStopped`。

## 3. GUI 状态查询机制 (Status Querying)
GUI 层通过低耦合的轮询模式获取数据，确保界面流畅且不阻塞核心业务。

### 3.1 数据快照 (Snapshot)
在 `src/lib/process/pool.go` 中实现：
- **SnapshotItem**：定义了包含 PID、端口、状态文字（"starting", "running", "stopped"）和健康检查定义的结构体。
- **线程安全**：`Pool.Snapshot()` 方法通过 `sync.RWMutex` 加读锁，遍历所有进程管理器并生成状态副本，避免 GUI 渲染时产生竞态。

### 3.2 GUI 定期轮询 (Polling)
在 `src/lib/gui/gui.go` 中实现：
- **pollLoop**：启动一个 `1s` 间隔的 `time.Ticker`。
- **refresh**：每秒调用配置中的 `Status()` 回调，该回调在 `src/lib/app/app.go` 中被绑定到 `pool.Snapshot()`。
- **UI 更新**：
    - 更新 `programCard` 的颜色点（绿色、橙色、灰色）。
    - 动态启用/禁用 "Stop"、"Restart" 和 "Open" 按钮。
    - 刷新底部状态栏的运行总数。

## 4. 日志集成 (Logging)
- **重定向**：`platform.StartProcess` 将子进程的 `stdout` 和 `stderr` 通过 `io.MultiWriter` 重定向到 `data/{id}.log`。
- **可观测性**：GUI 提供“打开日志目录”按钮，允许用户通过外部编辑器实时查看详细运行行为，作为状态监控的补充。

## 5. 结论
`xlauncher` 的设计平衡了主动探测的准确性和轮询查询的性能：
1. **可靠性**：通过健康检查确保服务真正可用。
2. **解耦**：服务进程无需特殊适配即可被监控。
3. **安全**：单向状态快照机制保证了核心管理逻辑与 GUI 渲染的并发安全性。
