# xlauncher 跨平台实现要点

> 各平台差异封装策略、进程管理、控制台隐藏、UI 集成

---

## 一、进程创建与隐藏

### 1.1 核心机制

```go
// platform/exec.go — 通用声明
package platform

import "os/exec"

// StartProcess 启动子进程（隐藏窗口 + 进程组隔离）
// 返回 *exec.Cmd（已 Start），调用者可通过 cmd.Wait() 等待
func StartProcess(
    cmd string,
    args []string,
    dir string,
    env []string,
    stdout, stderr interface{}, // io.Writer 或 io.WriteCloser
) (*exec.Cmd, error)
```

### 1.2 Windows 实现

```go
// platform/exec_windows.go
package platform

import (
    "os/exec"
    "syscall"
)

func StartProcess(cmd, args, dir, env, stdout, stderr) (*exec.Cmd, error) {
    c := exec.Command(cmd, args...)
    c.SysProcAttr = &syscall.SysProcAttr{
        HideWindow:    true,
        CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP | 0x08000000, // CREATE_NO_WINDOW
    }
    c.Dir = dir
    c.Env = env
    c.Stdout = stdout
    c.Stderr = stderr
    return c, c.Start()
}
```

**注意事项**：

1. **`CREATE_NO_WINDOW` (0x08000000)**：对控制台子系统的程序（Node.js、Python、Java）有效，阻止其创建控制台窗口
2. **GUI 子系统程序**（Go 编译时 `-H=windowsgui`）：自身就不创建控制台，无需隐藏
3. **Job Object**：对于多程序管理，建议将子进程分配到 Job Object，确保启动器退出时子进程被终止

```go
// 可选：Windows Job Object 集成
type JobObject struct {
    handle syscall.Handle
}

func NewJobObject(name string) (*JobObject, error) {
    // CreateJobObjectW
    // SetInformationJobObject (JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE)
}

func (j *JobObject) Assign(cmd *exec.Cmd) error {
    // AssignProcessToJobObject
}
```

### 1.3 Linux 实现

```go
// platform/exec_unix.go
package platform

import (
    "os/exec"
    "syscall"
)

func StartProcess(cmd, args, dir, env, stdout, stderr) (*exec.Cmd, error) {
    c := exec.Command(cmd, args...)
    c.SysProcAttr = &syscall.SysProcAttr{
        Setpgid: true, // 新进程组，方便 kill 整个组
        // Pdeathsig: syscall.SIGKILL, // 父进程死亡时子进程也退出（可选）
    }
    c.Dir = dir
    c.Env = env
    c.Stdout = stdout
    c.Stderr = stderr
    return c, c.Start()
}
```

**注意事项**：
- **`Setpgid: true`**：创建新进程组，`StopAll()` 时通过 `kill(-pgid, SIGTERM)` 杀死整个组
- **`Pdeathsig`**：Go 1.20+ 支持，父进程崩溃时子进程自动退出，增强健壮性
- **桌面环境**：Fyne 在 Wayland 下可能需要 `GDK_BACKEND=wayland` 或 `x11`

### 1.4 macOS 实现

同 Linux 基本一致，但需要注意：

```go
// platform/exec_darwin.go
func StartProcess(...) (*exec.Cmd, error) {
    c := exec.Command(cmd, args...)
    c.SysProcAttr = &syscall.SysProcAttr{
        Setpgid: true,
    }
    // macOS 不支持 Pdeathsig，需要额外处理
    // ...
    return c, c.Start()
}
```

**macOS 特殊处理**：
- macOS 不支持 `Pdeathsig`，父进程退出时子进程会变成孤儿进程
- 解决方案：启动器退出时主动遍历并 kill 子进程
- `.app` 打包时需通过 `Info.plist` 配置 `LSUIElement` 隐藏 Dock 图标

---

## 二、进程停止策略

### 2.1 标准停止流程

```
Stop() 调用
    │
    ├── 发送 SIGTERM (Windows: CtrlBreak)
    │       │
    │       ├── 等待 ExitTimeout 秒
    │       │       │
    │       │       ├── 进程主动退出 → 完成
    │       │       └── 超时未退出 → 下一步
    │       │
    │       └── 发送 SIGKILL (Windows: TerminateProcess)
    │               │
    │               └── 强制结束
    │
    └── 等待进程退出 → 清理资源
```

### 2.2 多程序停止顺序

```go
func (p *ProcessPool) StopAll() {
    // 1. 获取逆拓扑序
    order := p.reverseStartOrder()

    // 2. 逐批停止（每批可并发）
    for _, batch := range order {
        var wg sync.WaitGroup
        for _, prog := range batch {
            wg.Add(1)
            go func(id string) {
                defer wg.Done()
                p.managers[id].Stop()
            }(prog.ID)
        }
        wg.Wait()
    }
}
```

**停止顺序规则**：
- 按启动顺序的逆序停止（先启动的后停止）
- 同一批次（无依赖关系）并发停止
- 有依赖关系的批次必须等待前一批停止完成

---

## 三、信号处理

### 3.1 主进程信号

```go
func setupSignalHandler(pool *process.ProcessPool) {
    sigs := make(chan os.Signal, 1)
    signal.Notify(sigs, syscall.SIGINT, syscall.SIGTERM)

    // Windows 额外监听
    if runtime.GOOS == "windows" {
        // 使用 SetConsoleCtrlHandler 捕获 Ctrl+C / 关闭窗口
        signal.Notify(sigs, os.Interrupt)
    }

    go func() {
        <-sigs
        log.Println("收到退出信号，正在停止所有程序...")
        pool.StopAll()
        os.Exit(0)
    }()
}
```

### 3.2 Windows 控制台事件

Windows 下关闭控制台窗口时默认会终止进程，但 Fyne GUI 模式（`-H=windowsgui`）下没有控制台窗口。需要额外处理：

```go
// platform/console_windows.go
package platform

import "syscall"

// SetConsoleCtrlHandler 注册控制台事件回调
func SetConsoleCtrlHandler(handler func(int) bool) error {
    // 调用 SetConsoleCtrlHandler
    // 处理 CTRL_CLOSE_EVENT / CTRL_C_EVENT
}
```

---

## 四、打开 URL 与文件管理器

### 4.1 URL 打开

```go
// platform/open.go
package platform

// OpenURL 用默认浏览器打开 URL
func OpenURL(url string) error

// OpenDir 用文件管理器打开目录
func OpenDir(path string) error
```

### 4.2 各平台实现

| 平台 | `OpenURL` | `OpenDir` |
|------|-----------|-----------|
| Windows | `cmd /c start <url>` 或 `ShellExecuteW` | `explorer <path>` |
| Linux | `xdg-open <url>` | `xdg-open <path>` |
| macOS | `open <url>` | `open <path>` |

```go
// platform/open_windows.go
func OpenURL(url string) error {
    return exec.Command("cmd", "/c", "start", url).Start()
}

// 或者使用 syscall.ShellExecuteW（更干净，不弹 cmd 窗口）
func OpenURL(url string) error {
    return syscall.ShellExecute(0, "open", url, "", "", syscall.SW_SHOW)
}
```

---

## 五、日志文件路径

### 5.1 各平台默认日志目录

| 平台 | `{exe.dir}` | 建议日志目录 |
|------|-------------|-------------|
| Windows | exe 所在目录 | `{exe.dir}\logs` |
| Linux | exe 所在目录 | `{exe.dir}/logs` 或 `/var/log/<app>` |
| macOS | `.app/Contents/MacOS` | `~/Library/Logs/<app>` |

### 5.2 嵌入式场景的日志路径

嵌入模式下程序运行在临时目录，日志目录应显式配置到持久化路径：

```go
// 嵌入式模式：默认日志在系统临时目录，建议用户覆盖
cfg := config.LauncherConfig{
    LogDir: "{appdata}/myapp/logs",  // Windows: %APPDATA%/myapp/logs
    // 或 Linux: ~/.local/share/myapp/logs
}
```

---

## 六、Fyne GUI 跨平台说明

### 6.1 CGO 依赖

Fyne v2 需要 CGO 和系统图形库：

| 平台 | 依赖 |
|------|------|
| Linux | `libgl1-mesa-dev`, `libegl1-mesa-dev`, `libgles2-mesa-dev`, `libx11-dev` |
| Windows | `mingw-w64`（交叉编译时） |
| macOS | Xcode Command Line Tools |

### 6.2 交叉编译注意事项

```bash
# Linux → Windows（需要 CGO + 交叉编译器）
CC=x86_64-w64-mingw32-gcc \
CXX=x86_64-w64-mingw32-cxx \
GOOS=windows GOARCH=amd64 CGO_ENABLED=1 \
go build -H=windowsgui -ldflags='-s -w' -o xlauncher.exe

# Linux → Linux（静态链接减少依赖）
CGO_ENABLED=1 go build -ldflags='-s -w -linkmode external -extldflags "-static"' \
  -o xlauncher-linux
```

### 6.3 图标与元数据

```go
// Fyne 应用图标
app.SetIcon(resourceAppIcon)

// Windows 需要 .ico 文件
//go:embed icon.ico
var iconData []byte

// macOS 需要 .icns 文件
// 或通过 .app 目录的 Info.plist 指定
```

---

## 七、各平台已知限制

| 限制 | Windows | Linux | macOS |
|------|---------|-------|-------|
| 隐藏 Node.js 窗口 | ✅ `CREATE_NO_WINDOW` | 无窗口（默认） | 无窗口（默认） |
| 隐藏 Python 窗口 | ✅ `CREATE_NO_WINDOW` | 无窗口 | 无窗口 |
| 隐藏 Java 窗口 | ✅ `CREATE_NO_WINDOW` | 无窗口 | 无窗口 |
| Fyne 系统托盘支持 | ✅ | ⚠️ 需要 libappindicator | ⚠️ 有限支持 |
| Fyne 通知 | ✅ | ✅ (D-Bus) | ✅ |
| 单二进制便携 | ✅ `.exe` | ✅ ELF | ⚠️ `.app` 目录结构 |
| 代码签名 | Authenticode | 无需 | ✅ 需 Apple Developer |
| 后台运行 | `-H=windowsgui` | `&` / systemd | `LSUIElement` |

---

## 八、测试策略

### 8.1 跨平台测试矩阵

| 测试项 | Windows | Linux | macOS |
|--------|---------|-------|-------|
| 启动/停止单进程 | CI 测试 | CI 测试 | CI 测试 |
| 多程序依赖启动 | 手动 | CI 测试 | 手动 |
| 进程隐藏 | 手动验证 | N/A | N/A |
| 健康检查(port) | CI 测试 | CI 测试 | CI 测试 |
| 健康检查(http) | CI 测试 | CI 测试 | CI 测试 |
| 自动重启 | CI 测试 | CI 测试 | CI 测试 |
| 打开 URL | 手动 | CI 测试 | 手动 |
| 打开目录 | 手动 | CI 测试 | 手动 |
| GUI 渲染 | 手动 | 手动 | 手动 |

### 8.2 CI 建议

```yaml
# .github/workflows/test.yml
jobs:
  test:
    strategy:
      matrix:
        os: [ubuntu-latest, windows-latest, macos-latest]
    runs-on: ${{ matrix.os }}
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-go@v5
      - name: Install dependencies (Linux)
        if: runner.os == 'Linux'
        run: sudo apt-get install -y libgl1-mesa-dev xorg-dev
      - name: Test
        run: go test ./...
```

### 8.3 模拟测试

对于无法在 CI 完全验证的平台特性（如隐藏窗口），使用接口抽象 + mock：

```go
// process/manager_test.go
type mockPlatform struct {
    hidden bool
}
func (m *mockPlatform) StartProcess(...) (*exec.Cmd, error) {
    m.hidden = true
    return exec.Command("echo", "mock"), nil
}
```
