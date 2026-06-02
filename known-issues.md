# Known Issues & Fixes

## 1. Manager runLoop: 进程在 `Stop()` 时未被杀掉 (Critical)

**症状**: 调用 `mgr.Stop()` 后进程变成孤儿进程继续运行。

**根因**: `runLoop` 的 `case <-ctx.Done()` 分支仅 `return`，未调用 `Kill()` 杀掉当前进程。

```go
// ❌ 旧代码
case <-ctx.Done():
    m.tryEmitLog("stopped by signal")
    return  // 进程变成孤儿！
```

**修复**: `ctx.Done()` 时先 `Kill()` 再等待进程退出，然后通知 StatusStopped。

## 2. Manager runLoop: 重启延迟后未检查 ctx 就启动新进程 (Critical)

**症状**: `Stop()` 调用后，runLoop 在重启延迟结束后仍可能启动新进程。

**根因**: 循环体顶部没有 `ctx.Err()` 检查，重启延迟的 `select` 中 `case <-ctx.Done()` 退出后，for 循环的下一次迭代直接执行 `StartProcess`。

**修复**: 
- 在 for 循环顶部加 `if ctx.Err() != nil { return }`
- 在 `StartProcess` 之后加 `if ctx.Err() != nil { Kill(); return }`

## 3. Manager Stop(): 未设置 StatusStopped (Critical)

**症状**: 进程停止后 GUI 仍显示 "Running"。

**根因**: `Stop()` 在 `<-m.done` 后直接返回，没有更新 status。

**修复**: `Stop()` 末尾加 `m.status = StatusStopped` + `notify()`。

## 4. Manager runLoop: ctx.Done() 路径未通知状态变化 (High)

**症状**: `Stop()` 后 GUI 状态显示未更新。

**根因**: `case <-ctx.Done()` 和重启延迟的 `case <-ctx.Done()` 都直接返回，没有调用 `notify()`。

**修复**: 在返回前设置 StatusStopped 并通知。

## 5. signal.Notify 多次注册累积 (Medium)

**症状**: 多次调用 `Run()` 后信号处理注册累积。

**根因**: `waitSignal()` 每次调用都创建新 channel 并调用 `signal.Notify`，旧注册未清理。

**修复**: 改用 `sync.Once` + 共享 channel，确保 `signal.Notify` 只在 App 生命周期中注册一次。

## 6. 示例 02-go-service 没有 GUI 模式 (Low)

**症状**: 运行后只有日志输出，没有 GUI 窗口。

**根因**: 使用 `RunHeadless()` 且未设置 `GUIMode: true`。

**修复**: 改用 `Run()` + `GUIMode: true` + `WindowTitle`。

## 7. 示例引用的子目录不存在 (Low)

**症状**: `02-go-service` 引用的 `./server/main.go` 和 `03-multi-app` 引用的 `./web/main.go` 不存在，导致 `go run main.go` 失败。

**根因**: 示例代码引用了不存在的子目录。

**修复**: 创建 `server/main.go`（端口 4102 HTTP 服务器）和 `web/main.go`（端口 4104 HTTP 服务器）。

## 8. RotatingLogger: 日志目录不存在导致静默退出 (Critical)

**症状**: 所有示例程序运行后无任何输出、无 GUI 窗口、无错误提示，程序静默退出。

**根因**: `NewRotatingLogger.openFile()` 使用 `os.OpenFile(path, O_CREATE, ...)` 创建日志文件，但 `O_CREATE` 只创建文件、不创建父目录。`LogDir` 设置为 `"./logs"` 但目录不存在时，`openFile` 返回 "no such file or directory" 错误。该错误层层返回至 `xlauncher.Run()`，但示例的 `main()` 忽略了返回值，程序静默退出。

```go
// ❌ 旧代码 - os.OpenFile 不创建父目录
func (l *RotatingLogger) openFile() error {
    path := filepath.Join(l.dir, l.name)
    f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
    // 如果 l.dir 不存在，这里返回 error
}
```

**修复**: `openFile()` 中先调用 `os.MkdirAll(l.dir, 0755)` 确保目录存在。

## 9. GUI: g.window.Close() 从非主 goroutine 调用触发 Fyne 线程警告 (Medium)

**症状**: 运行日志中出现 `*** Error in Fyne call thread, this should have been called in fyne.Do[AndWait] ***`。

**根因**: `app.Run()` 的 GUI goroutine 中直接调用 `g.window.Close()`，该调用从非主 goroutine 执行，Fyne 检测到线程违规并打印警告。

**修复**: 使用 `fyne.DoAndWait()` 将 `g.window.Close()` 路由到主 goroutine 执行。

## 10. 示例 main() 忽略 xlauncher.Run() 错误 (Medium)

**症状**: 任何初始化错误都导致程序静默退出，无任何输出。

**根因**: 所有示例的 `main()` 调用 `xlauncher.Run(cfg)` 后不检查返回值。

**修复**: 添加 `if err := xlauncher.Run(cfg); err != nil { panic(err) }`。

## 11. 日志位置与行为变更 (设计变更)

### 变更 1: 日志目录从 `logs/` 改为 `data/`

- **默认路径**: `data/` (之前: `.`)
- **原因**: 统一数据目录规范，将日志与程序文件分离
- **影响**: 所有示例的 `LogDir` 已从 `"./logs"` 更新为 `"./data"`

### 变更 2: 日志尽早接入 (启动前)

- **改动**: `app.New()` 中日志系统初始化移到 `cfg.Validate()` 之前
- **效果**: 即使 config validation 失败，`xlauncher starting...` 和错误信息也会写入日志文件

### 变更 3: 覆盖模式

- **改动**: `RotatingLogger.openFile()` 的 `O_APPEND` 改为 `O_TRUNC`
- **效果**: 每次 app 启动时日志文件被清空重写，不会累积历史日志

## 12. 示例 WorkDir 路径错误导致进程启动失败 (Critical)

**症状**: `02-go-service` 和 `03-multi-app` 运行后 GUI 显示 Error，日志文件无错误记录。

**根因**: 两个问题叠加：
1. **WorkDir 路径错误**: `WorkDir: "./server"` 和 `WorkDir: "./web"` 相对于进程 CWD 解析。实际 main.go 在 `src/examples/02-go-service/server/main.go`，路径不匹配导致 `go run` 找不到文件。
2. **进程 stdout/stderr 直连终端**: `platform.StartProcess` 的 `cmd.Stdout = os.Stdout; cmd.Stderr = os.Stderr`，编译错误/运行日志只到终端、不进日志文件。

**修复**:
1. 示例改用 `runtime.Caller(0)` 获取自身源码路径，构造绝对 WorkDir：
   ```go
   _, filename, _, _ := runtime.Caller(0)
   base := filepath.Dir(filename)
   WorkDir: filepath.Join(base, "server"),
   ```
2. `platform.StartProcess` 新增 `stdWriter io.Writer` 参数，进程输出写入日志文件
3. `runHealthCheck` 新增 `logWriter io.Writer` 参数，逐次探活错误写入日志
4. `runLoop` 中 `StartProcess` 失敗时调用 `tryEmitLog` 记录原因

**影响文件**: `src/lib/platform/exec.go`、`src/lib/process/health.go`、`src/lib/process/manager.go`、`src/examples/02-go-service/main.go`、`src/examples/03-multi-app/main.go`
