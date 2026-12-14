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

## 6. (已过时) 示例的 GUI 问题 (Low)

> `xlauncher` 重构后 `Run()` 始终启动 GUI，`RunHeadless` 和 `GUIMode` 已移除。此 issue 不再适用。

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

## 13. Windows: xlauncher-gui 窗口启动后不能自动到前台 (Medium)

**状态**: ✅ 已修复 — 通过单进程架构重构（方案 C）彻底解决

**修复方式**: 2026-06-04 将 xlauncher 从两进程分离架构重构为单进程架构。GUI（Fyne 窗口）由主进程直接创建，自然继承 Windows 前台特权，不再受前景锁定策略限制。详见下方"解决方案"中的方案 C。

**症状**: xlauncher-gui.exe 启动后窗口显示在任务栏，但窗口本身在桌面背景层（被其他窗口遮挡），需要用户手动点击任务栏或 Alt+Tab 切换。

### 问题分析

这是一个 **Windows 前景窗口锁定策略**与 **Fyne/GLFW 窗口显示机制** 共同作用的问题。

#### 1. 进程架构

```
xlauncher.exe (console/GUI 子系统)
  └── exec.Command.Start() ──→ xlauncher-gui.exe (GUI 子系统, -H=windowsgui)
                                    └── Fyne v2.7.4 → GLFW v3.3 → Win32
```

xlauncher.exe 作为父进程通过 `exec.CommandContext` 启动 xlauncher-gui.exe，两者通过文件（status file + cmd file）进行 IPC。

#### 2. Windows 前景窗口锁定策略

Windows 的 `SetForegroundWindow()` 受前景锁定策略（Foreground Lock）约束。一个进程只有在以下条件之一满足时才能成功设置前台窗口：
- 该进程本身就是前台进程
- 该进程曾是最近接收输入的进程
- 当前前台进程是该进程的**子进程**
- 没有任何窗口在前台
- 当前前台进程刚被该进程启动（短暂的时间窗口内）

#### 3. GLFW 的窗口显示机制

go-gl/glfw v3.3 的 `_glfwPlatformShowWindow` 调用 `ShowWindow(hwnd, SW_SHOWNA)`：
```c
void _glfwPlatformShowWindow(_GLFWwindow* window) {
    ShowWindow(window->win32.handle, SW_SHOWNA);
}
```

**`SW_SHOWNA` (Show No Activate) 显示窗口但不激活它**——这是 GLFW 对 Windows 前景锁的妥协：直接激活可能会失败，所以它只显示不激活，安全但被动。

创建窗口时（`window_create`），GLFW 随后会调用 `_glfwPlatformFocusWindow`：
```c
void _glfwPlatformFocusWindow(_GLFWwindow* window) {
    BringWindowToTop(window->win32.handle);
    SetForegroundWindow(window->win32.handle);
    SetFocus(window->win32.handle);
}
```

`SetForegroundWindow` 的成功与否取决于调用进程的前景特权。

#### 4. Fyne 的窗口创建流程

Fyne v2.7.4 桌面窗口的创建链路：

```
Show()
  └─ create()
       ├─ glfw.WindowHint(glfw.Visible, glfw.False)  → 创建隐藏窗口
       ├─ glfw.CreateWindow(...)                       → GLFW 创建 Win32 HWND
       └─ 设置各种回调（resize, close, focus, key, etc.）
  └─ view.Show()                                       → GLFW → ShowWindow(hwnd, SW_SHOWNA)
  └─ (无后续 Focus() 调用)
```

关键点：Fyne 在 `Show()` 中只调用了 `view.Show()`，**没有紧接着调用 `view.Focus()`** 来尝试将窗口前置。`RequestFocus()` 方法存在但仅在用户代码主动调用时触发。

#### 5. 根因链路

```
Windows 前景锁策略
  ↓
xlauncher.exe 是控制台程序（或 GUI 程序），创建子进程 xlauncher-gui.exe
  ↓
子进程继承受限的前景特权
  ↓
Fyne → GLFW → ShowWindow(hwnd, SW_SHOWNA)  // 窗口显示但不激活
  ↓
GLFW → SetForegroundWindow(hwnd)           // Windows 策略拒绝，静默失败
  ↓
Fyne 没有在 Show() 后调用 Focus()
  ↓
窗口出现在背景层，需要用户手动切换
```

#### 6. 构建脚本的差异

`build-app.sh` 与 `build-all.sh` 对 xlauncher.exe 的构建参数不一致：

| 脚本 | xlauncher.exe | xlauncher-gui.exe |
|------|--------------|-------------------|
| `build-app.sh` | **console** 子系统 (`-H=windowsgui` 未设) | GUI 子系统 (`-H=windowsgui`) |
| `build-all.sh` | GUI 子系统 (`-H=windowsgui`) | GUI 子系统 (`-H=windowsgui`) |

当 xlauncher.exe 为控制台子系统时（`build-app.sh`），Windows 控制台窗口可能在前台，子进程更难以获得前景特权。

### 解决方案

#### 方案 A：父进程调用 AllowSetForegroundWindow（推荐）

在 xlauncher.exe 启动 xlauncher-gui.exe **之前**，调用 `AllowSetForegroundWindow(ASFW_ANY)` 或指定子进程 PID。这允许子进程调用 `SetForegroundWindow` 成功。

```go
//go:build windows

package app

import (
    "syscall"
    "unsafe"
)

var (
    user32               = syscall.NewLazyDLL("user32.dll")
    procAllowSetForegroundWindow = user32.NewProc("AllowSetForegroundWindow")
)

const ASFW_ANY = ^uint32(0)

func allowGUIForeground() {
    procAllowSetForegroundWindow.Call(uintptr(ASFW_ANY))
}
```

在 `runWithGUI` 中启动 GUI 进程前调用：
```go
allowGUIForeground()
guiCmd := exec.CommandContext(ctx, guiPath, "--status-file", statusPath, "--cmd-dir", cmdDir)
guiCmd.Start()
```

#### 方案 B：在 GUI 进程中延迟调用 Focus

在 Fyne 的 GUI 代码中，窗口显示后延迟调用 `RequestFocus()`：

```go
func (g *GUI) Run() {
    // ... 现有代码 ...

    g.window.ShowAndRun()
    // ShowAndRun 阻塞，所以不能放这里
}

// 在 pollLoop 第一次 refresh 后请求焦点
func (g *GUI) pollLoop(cardList *fyne.Container) {
    // 首次延迟 200ms 后请求焦点
    time.AfterFunc(200*time.Millisecond, func() {
        fyne.Do(func() {
            g.window.RequestFocus()
        })
    })
    // ...
}
```

但这在 Windows 前景锁下不一定有效——`RequestFocus()` 调用 `GLFW FocusWindow` → `SetForegroundWindow`，如果进程没有特权一样会被拒绝。

#### 方案 C：合并进程，消除进程间 IPC

将 xlauncher-gui 的功能直接编译进 xlauncher.exe，消除跨进程启动和 IPC。这样 GUI 窗口由主进程直接创建，自然继承前台特权。

```bash
# 单个二进制，GUI 子系统，直接创建 Fyne 窗口
go build -ldflags="-s -w -H=windowsgui" -o xlauncher.exe ./src/app
```

这是最彻底的方案，但需要重构代码结构。

#### 方案 D：使用 SW_SHOW 替代 SW_SHOWNA（不推荐）

修改 GLFW 源码使 `ShowWindow(hwnd, SW_SHOW)` 而非 `SW_SHOWNA`。但这仍然受 Windows 前景锁约束，且需要维护 GLFW fork，不推荐。

### 推荐（历史存档）

**2026-06-04 已实施方案 C**：单进程架构重构已完成，窗口焦点问题已彻底解决。

实施前的推荐方案（供其他项目参考）：
- **短期**：方案 A（`AllowSetForegroundWindow`），改动量最小，能解决多数场景。
- **长期**：方案 C（单进程架构），消除进程间通信的复杂性和此类平台兼容问题。

### 参考资料

- [Windows Foreground Activation - Microsoft Docs](https://docs.microsoft.com/en-us/windows/win32/api/winuser/nf-winuser-setforegroundwindow)
- [AllowSetForegroundWindow function](https://docs.microsoft.com/en-us/windows/win32/api/winuser/nf-winuser-allowsetforegroundwindow)
- GLFW v3.3: `src/win32_window.c` → `_glfwPlatformShowWindow` (SW_SHOWNA), `_glfwPlatformFocusWindow` (SetForegroundWindow)
- Fyne v2.7.4: `internal/driver/glfw/window.go` → `Show()`, `window_desktop.go` → `create()`

---

## 14. Manager.Start(): waitExit 前错误路径泄漏 m.done channel (Critical)

**症状**: LunaTV 的 xlauncher 中点击 Restart 按钮后无响应，GUI 完全冻结。

**根因**: `Manager.Restart()` 调用 `Stop()` 后创建新的 `m.done` channel，然后调用 `Start()`。但 `Start()` 在启动 `waitExit` goroutine **之前**有 3 个错误返回路径，这些路径均未关闭 `m.done`：

| 路径 | 触发条件 | 影响 |
|------|----------|------|
| ① `StartProcess` 失败 | Node.js 二进制不存在、权限不足等 | `m.done` 永不关闭 |
| ② `ctx.Err()` 检查 | StartProcess 期间 ctx 被取消 | `m.done` 永不关闭 |
| ③ **健康检查失败** | Node.js 启动超时、端口未就绪 | `m.done` 永不关闭 |

当 `m.done` 泄漏后，后续任何 `Stop()` 调用（包括再次点击 Restart 触发的 `Restart() → Stop()`）在 `<-m.done` 处**永久阻塞**。由于 Fyne 按钮回调在主 goroutine 执行，阻塞导致 GUI 完全冻结，表现为"点击后未响应"。

**最常触发的场景**: Restart 后 Node.js 重启较慢，TCP 健康检查探活超时（初始 500ms + 10 次 × 2.5s ≈ 25.5s），进程被杀死，channel 泄漏。

**修复方案**: 在三个错误路径中分别 `close(m.done)`，确保 channel 在 `waitExit` 未启动时也被关闭，后续 Stop() 不会阻塞。

```go
// 修复前 — 三个路径均缺少 close(m.done)
// 修复后
// 路径①
close(m.done)
// 路径②
m.mu.Lock()
close(m.done)
m.mu.Unlock()
// 路径③
close(m.done)
```

**影响文件**: `src/lib/process/manager.go` — `Manager.Start()`

---

## 15. Windows: waitExit 中 Process.Kill() 错误被忽略，exitCh 永久阻塞 (Critical)

**症状**: 在 Windows 上点击 Restart 后进程被杀但 GUI 永久卡死（"Not Responding"），Linux 正常工作。

**根因**: `waitExit` 中 `Process.Kill()` 返回值被忽略。在 Windows 上 `TerminateProcess` 可能因进程正在退出、权限不足等原因失败（返回 `ERROR_ACCESS_DENIED`）。错误被忽略后进程未被杀死，`Process.Wait()` 永不返回，`<-exitCh` 永久阻塞，`m.done` 不关闭，后续 `Stop()` 挂起。

```go
// ❌ 旧代码
case <-ctx.Done():
    m.tryEmitLog("stopped by signal")
    handle.Cmd.Process.Kill()  // 错误被忽略！
    <-exitCh                   // Kill 失败后永久阻塞
```

**修复**:
1. **记录 Kill() 错误**：失败时写入日志，便于调试
2. **exitCh 超时保护**：添加 `select` 超时（5s），确保即使 Kill 失败 waitExit 也能完成，m.done 被关闭

```go
// ✅ 修复后
case <-ctx.Done():
    m.tryEmitLog("stopped by signal")
    if err := handle.Cmd.Process.Kill(); err != nil {
        m.tryEmitLog("kill failed: %v", err)
    }
    select {
    case <-exitCh:
    case <-time.After(5 * time.Second):
        m.tryEmitLog("timeout waiting for process exit after kill")
    }
```

**影响文件**: `src/lib/process/manager.go` — `Manager.waitExit()`

---

## 16. Windows: OnRestart 回调同步阻塞 Fyne 主线程 (Critical)

**症状**: 在 Windows 上点击 Restart 按钮后 GUI 窗口立即显示"Not Responding"，数秒后恢复或永久卡死。Linux 上从未出现。

**根因**: `OnRestart` 回调在 Fyne 主 goroutine（消息泵）中同步执行 `Manager.Restart()`。Restart 流程：
1. `Stop()` → 取消 ctx → 通过 syscall.Kill 发 SIGTERM → 等待 m.done（失败可能阻塞）
2. `Start()` → 创建新进程 → 健康检查探活（最长 ~25.5s）

整个 Restart 过程中 Fyne 主 goroutine 被阻塞，Win32 消息泵无法处理窗口消息。Windows 窗口管理器检测到消息泵未响应后，在标题栏添加"Not Responding"。如果 Restart 最终完成则恢复；如果被 issue #15（exitCh 阻塞）级联卡死则永久无响应。

```go
// ❌ 旧代码 — 在 Fyne 主 goroutine 中同步执行
OnRestart: func(id string) {
    mgr := a.pool.ManagerByID(id)
    mgr.Restart(context.Background())  // 阻塞长达 25s
},
```

**修复**: 将 Restart 执行移到后台 goroutine，Fyne 主 goroutine 立即返回，消息泵继续处理窗口事件：

```go
// ✅ 修复后
OnRestart: func(id string) {
    go func() {
        mgr := a.pool.ManagerByID(id)
        if mgr != nil {
            if err := mgr.Restart(context.Background()); err != nil {
                fmt.Fprintf(a.logw, "restart %q: %v\n", id, err)
            }
        }
    }()
},
```

**影响文件**: `src/lib/app/app.go` — `App.Run()` 中的 `GUI.Cfg.OnRestart`

**关联问题**: 
- Issue #14：m.done channel 泄漏会导致 Restart 永久卡死（已修复）
- Issue #15：waitExit Kill() 失败导致 exitCh 阻塞（已修复）

---

## 17. Windows: pollLoop 从非主 goroutine 直接更新 Fyne UI (Medium)

**症状**: 在 Windows 上偶发 GUI 绘制异常、程序崩溃，Linux 上从未出现。

**根因**: `GUI.refresh()` 由 `pollLoop` goroutine 每隔 1 秒调用一次。`refresh()` 中直接操作 Fyne widget（`Enable()`, `Disable()`, `SetText()`, `Refresh()`, `Add()` 等），这些方法应仅在主 goroutine（Fyne 事件循环线程）上调用。Windows 上 GLFW/Win32 对线程亲和性检查比 Linux/X11 更严格，非主线程直接调用 Win32 API 可能导致未定义行为。

```go
// ❌ 旧代码 — pollLoop goroutine 直接更新 UI
func (g *GUI) refresh(cardList *fyne.Container) {
    g.homeBtn.Enable()      // Win32 API 调用，需在主线程
    g.statusL.SetText(...)  // 同上
    cardList.Add(...)       // 同上
    g.window.Content().Refresh()
}
```

**修复**: 将 UI 更新操作通过 `fyne.Do()` 路由到 Fyne 主 goroutine 执行。只将从 `g.cfg` 读取的数据操作留在外部（这些是纯 Go 内存操作，不涉及 Fyne widget）：

```go
// ✅ 修复后
func (g *GUI) refresh(cardList *fyne.Container) {
    progs := g.cfg.Status()
    // ... 无 UI 调用的数据读取 ...
    fyne.Do(func() {
        // 所有 Fyne widget 操作在 main goroutine 中执行
        g.homeBtn.Enable()
        g.statusL.SetText(...)
        cardList.Add(...)
        g.window.Content().Refresh()
    })
}
```

**影响文件**: `src/lib/gui/gui.go` — `GUI.refresh()`

---

## 18. embed.FS 递归遍历：filepath.Join 在 Windows 上产生反斜杠路径导致 ReadDir 失败 (Critical)

**症状**: 嵌入的目录资源在 Windows 上提取失败，报 `open dist\assets: file does not exist`，程序启动即崩溃。Linux/macOS 正常。

**根因**: `embed.FS.ReadDir()` 要求路径始终使用正斜杠（`/`），不感知操作系统原生分隔符。但 `filepath.Join()` 在 Windows 上返回反斜杠路径（`dist\assets`），导致 `embed.FS.ReadDir("dist\\assets")` 查找失败。

```go
// ❌ 旧代码 — Windows 上 src 变成 "dist\assets"
src := filepath.Join(base, e.Name())
sub, err := fs.ReadDir(src)  // Windows: ReadDir("dist\assets") → 找不到
```

```go
// ✅ 修复后 — path.Join 始终使用正斜杠
src := path.Join(base, e.Name()) // embed.FS 始终使用正斜杠
sub, err := fs.ReadDir(src)      // 所有平台: ReadDir("dist/assets") → 正常
```

**规则**:
- `embed.FS` 的路径操作（`ReadDir`、`ReadFile`、`Open`）必须用 `path.Join`（正斜杠）
- OS 文件操作（`os.MkdirAll`、`os.WriteFile`）继续用 `filepath.Join`（OS 原生分隔符）

**影响文件**: 任何递归遍历 `embed.FS` 的代码（如 `xgame-desktop/main.go` 的 `extractFromFS`）

---

## 19. Manager.Start(): 重复调用对已关闭的 m.done 执行 close 导致 launcher 进程 panic 退出 (Critical)

**症状**: 托管子进程（如 backend）启动失败后（进程秒退 + 健康检查失败），
GUI 点击「启动」按钮再次调用 `Start()` 时，整个 launcher 进程 panic 退出，
所有子进程被连带杀掉。

**根因**: `Start()` 的三个失败路径都会 `close(m.done)`，但 `NewManager` 创建
的 done channel 只 close 一次即失效。上一次生命周期失败/退出后 done 已关闭，
下次 `Start()` 走失败路径时再次 `close(m.done)` 触发
`panic: close of closed channel`；即使走成功路径，旧 goroutine 的
`defer close(m.done)` 也会 panic。

```go
// ❌ 旧代码 — 假设 m.done 始终未关闭
if err := runHealthCheck(ctx, m.cfg, m.logger); err != nil {
    ...
    m.mu.Lock()
    close(m.done)  // 上次生命周期已 close → panic 整个进程
    m.mu.Unlock()
}
```

**修复**:
1. `NewManager` 初始状态改为 `StatusStopped`（尚未启动，语义正确）。
2. `Start()` 顶部先校验状态：非 stopped 拒绝重入（防并发重入）；
   随后 `resetLifecycle()` 重建 `done`/`cancel`/`proc`（旧 done 泄漏是
   有意的，避免 close 已关闭 channel）。
3. `waitExit`/`Stop`/`Wait` 改为锁内取快照再操作，避免读到被重建的 channel。
4. `Stop()` 在从未启动（cancel==nil && proc==nil）时直接返回 nil。
5. `Restart()` 简化为 `Stop() → Start()`（Stop 幂等，无需预判）。

**回归测试**: `lib/process/manager_test.go` 的 `TestStartAfterProcessExited`
—— 连续两次 `Start` 必须不 panic 不挂起，且 `Stop` 幂等。

**影响文件**: `src/lib/process/manager.go`
