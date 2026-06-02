# Go GUI 启动器分析报告

## 概述

当前目录下存在两个项目，各自实现了基于 Go 语言的 GUI 启动器：

| 项目 | 目录 | 核心功能 | GUI 框架 |
|------|------|----------|----------|
| **LunaTV** | `LunaTV/` | 影视聚合播放平台 | Fyne (lunatv-gui 子进程) |
| **NetDiskBox** | `video/` | 网盘影视资源播放系统 | Fyne (独立启动器) |

两者均使用 **Fyne** 作为桌面 GUI 框架，但架构理念和实现方式有显著差异。

---

## 一、LunaTV Go 启动器

### 1.1 项目定位

LunaTV 是一个基于 Next.js 16 的影视聚合播放平台（从 MoonTV fork），支持 YouTube、B站、Emby、IPTV、豆瓣、Bangumi 等第三方集成。Go 启动器是其**唯一的分发入口**，将整个 Web 应用打包为一个单文件二进制。

### 1.2 架构设计

```
┌─────────────────────────────────────────────────┐
│              lunatv (单文件二进制)                 │
│                                                   │
│  ┌─────────────┐  ┌──────────┐  ┌────────────┐  │
│  │ 主启动器      │  │ Node.js  │  │ standalone │  │
│  │ (Go, 无CGO)  │  │ 二进制   │  │ .tar.gz    │  │
│  │              │  │ (嵌入)   │  │ (Next.js)  │  │
│  └──────┬───────┘  └──────────┘  └────────────┘  │
│         │                                          │
│         │ 运行时解压并启动                          │
│         ▼                                          │
│  ┌─────────────┐  ┌──────────────────┐             │
│  │ Node.js     │  │ lunatv-gui       │             │
│  │ server.js   │  │ (Fyne, 嵌入)     │             │
│  │ (端口 3001) │  │ (子进程)          │             │
│  └─────────────┘  └──────────────────┘             │
└─────────────────────────────────────────────────┘
```

### 1.3 核心功能

#### 1.3.1 单二进制分发
- 通过 `//go:embed` 在编译时嵌入以下内容：
  - **Node.js 二进制**：按平台压缩存储（node-linux-x64.gz 等），运行时解压
  - **Next.js standalone 构建**：`.next/standalone` 目录打包为 `standalone.tar.gz`
  - **GUI 二进制**：先编译 Fyne 子程序，UPX 压缩后嵌入主启动器
- 输出为单个可执行文件（`lunatv` 或 `lunatv.exe`）

#### 1.3.2 启动流程
```
main()
├── ensureConsole()          ← Windows: 附加/分配控制台
├── 创建临时目录 (tmpDir)
├── 解压 Node.js 二进制       ← 优先使用缓存 (UserCacheDir/lunatv/)
├── 解压 standalone.tar.gz   ← standalone/ 到 tmpDir
├── 创建 data/ 软链接
├── buildEnv()               ← 环境变量分层覆盖:
│                              OS环境 → 嵌入 .env → 文件 .env → 硬编码默认值
├── 无密码时生成随机密码
├── 启动 Node.js server.js (子进程)
├── freeConsole()            ← Windows: 释放控制台窗口
├── 解压并启动 lunatv-gui (子进程)
├── 等待 GUI 退出
├── 终止 server 子进程
└── 清理临时目录
```

#### 1.3.3 双重运行模式

**1. GUI 模式（默认）**
- 启动 Node.js 后台服务
- 显示 Fyne 窗口，提供：
  - 服务状态指示（"● LunaTV 服务运行中"）
  - 访问 URL 显示（`http://localhost:3001`）
  - 按钮：打开主页、打开日志目录、停止服务
- 窗口关闭 → 清理所有子进程 → 退出

**2. 控制台模式（`--console`）**
- 在终端中运行，显示服务 banner
- Ctrl+C 触发优雅关闭
- Unix 上支持自动检测终端模拟器（gnome-terminal, xfce4-terminal 等）

#### 1.3.4 跨平台实现

| 特性 | Windows | Linux/macOS |
|------|---------|-------------|
| 控制台 | `AttachConsole`/`AllocConsole` | 继承父终端 |
| 隐藏子进程窗口 | `HideWindow=true` | 无需操作 |
| 错误提示 | `MessageBoxW` | stderr 输出 |
| 图标 | `.syso` 嵌入 (windres) | 无 |
| 信号处理 | `SIGINT` (Ctrl+C) | `SIGINT` + `SIGTERM` |
| Node.js 文件名 | `node.exe` | `node` |

#### 1.3.5 环境变量体系

分层覆盖（从低到高优先级）：
```
1. OS 系统环境变量 (跳过 LUNA_ 前缀)
2. 编译时嵌入的内置配置 (env_config.go, 从 .env 文件生成)
3. standalone/.env 文件 (部署后可手动调整)
4. 硬编码默认值 (HOSTNAME, PORT, SQLITE_DB_PATH 等)
5. 密码自动生成 (未设置 PASSWORD 和 JWT_SECRET 时)
```

### 1.4 构建系统

构建流程 (`go-launcher/build.js`)：

```
build.js
├── [1/5] pnpm build                   ← Next.js 构建
├── [2/5] 后整理                         ← 清理冗余，复制资源
├── [2b/6] 生成 env_config.go           ← 嵌入 .env 配置
├── [2c/6] 记录符号链接                  ← 修复 pnpm 绝对路径
├── [3/6] 创建 standalone.tar.gz        ← 含符号链接二进制补丁
├── [4/6] 生成 Windows 图标 (.syso)     ← 仅 Windows 目标
├── [5a] 编译 GUI 模块 (CGO)            ← lunatv-gui，UPX压缩
├── [5b] 编译主启动器 (无CGO)            ← 嵌入所有资源
└── [6/6] 创建启动脚本
```

### 1.5 Electron 版本（旧方案）

`electron/` 目录保留了 Electron 版启动器的实现：
- 使用 `electron-builder` 构建
- 主窗口 1280x720，支持系统托盘
- 加载 dashboard.html → 注入 auth cookie → 跳转到 Next.js 应用
- 与 Go 方案的核心区别：Go 方案更轻量、无外界运行时依赖

---

## 二、NetDiskBox Go GUI 启动器

### 2.1 项目定位

NetDiskBox 是一个网盘影视资源播放系统，支持阿里云、百度、夸克、115、迅雷等网盘授权和视频播放。Go GUI 是**后端启动控制器**，与后端二进制独立分发。

### 2.2 架构设计

```
┌──────────────────────────────────────────────────┐
│               NetDiskBox 系统                      │
│                                                    │
│  ┌──────────────────┐    ┌───────────────────┐    │
│  │ gui (Fyne 启动器) │    │ netdiskbox (后端)  │    │
│  │  CGO_ENABLED=1   │    │  CGO_ENABLED=0    │    │
│  │  用户交互界面      │    │  Gin HTTP 服务    │    │
│  │  启动/监控/清理    │◄──►│  端口 5000       │    │
│  └────────┬─────────┘    └────────┬──────────┘    │
│           │                        │               │
│           │ 子进程                  │ 子进程          │
│           ▼                        ▼               │
│  ┌──────────────────────────────────────────┐      │
│  │          pansou (搜索服务)                 │      │
│  │          端口 8889                        │      │
│  └──────────────────────────────────────────┘      │
│                                                    │
│  ┌──────────────────────────────────────────┐      │
│  │  前端 (Vue 3, 静态文件)                    │      │
│  │  apps/static/ 由 Gin 托管                 │      │
│  └──────────────────────────────────────────┘      │
└──────────────────────────────────────────────────┘
```

### 2.3 核心功能

#### 2.3.1 GUI 启动器职责
- **定位后端二进制**：多路径搜索（同目录、AppImage 环境、常见路径）
- **启动后端子进程**：传递 `-data` 参数指定数据目录
- **监控后端健康**：每 2 秒 TCP 端口检查
- **进程生命周期管理**：退出时清理所有子进程
- **提供用户操作界面**：主页访问、数据目录打开

#### 2.3.2 启动流程
```
main()
├── InitSettingsManager()     ← 加载 settings.json
├── setupSignalHandler()      ← SIGTERM/SIGINT 处理
├── detectPortable()          ← 检测 AppImage/便携环境
├── 创建 Fyne 窗口 (400x280)
├── startBackend()
│   ├── findBackend()         ← 搜索 netdiskbox/backend 二进制
│   ├── checkPort()           ← 端口是否占用
│   ├── 启动后端子进程
│   ├── 设置进程组 / Job Object
│   └── 确认进程已启动
├── monitorBackendStatus()    ← 后台协程，每2秒检查端口
├── win.ShowAndRun()
└── cleanup()                 ← 窗口关闭时清理
```

#### 2.3.3 GUI 界面

Fyne 窗口（400x280）包含：
- 状态标签：动态显示 "✓ 后端运行中" 或 "✗ 后端未连接"
- "主页" 按钮：调用系统浏览器打开 `http://localhost:5000`
- "数据" 按钮：打开文件管理器到 data/ 目录
- 窗口关闭时触发清理

#### 2.3.4 后端子进程管理

```go
startBackend()
├── 清理残留进程 (pansou/netdiskbox)
├── 创建 Job Object (Windows: KILL_ON_JOB_CLOSE)
├── 启动后端 (CREATE_NO_WINDOW | CREATE_SUSPENDED)
├── 加入 Job Object
├── ResumeThread (恢复进程)
└── 设置 NETDISKBOX_PARENT_PID 环境变量

cleanup()
├── 关闭 pansou (重试3次)
├── SetEvent (通知后端优雅退出)
├── CloseHandle(Job Object)  ← 自动终止后端
├── 强制杀死后端 (备用)
└── 清理所有残留进程
```

#### 2.3.5 跨平台实现

| 特性 | Windows | Linux |
|------|---------|-------|
| 进程隔离 | Job Object `KILL_ON_JOB_CLOSE` | 进程组 `Setpgid` |
| 隐藏窗口 | `CREATE_NO_WINDOW` | 无需 |
| 启动方式 | `CREATE_SUSPENDED` + `ResumeThread` | 直接启动 |
| 中文字体 | 自定义字体 `subsetted.ttf` | 系统字体 |
| 进程枚举 | `Toolhelp32Snapshot` | `pkill -f` |
| 图标加载 | `Fyne.LoadResourceFromPath` | 同前 |

### 2.4 后端架构 (Go/Gin)

```
apps/backend/
├── server/          ← HTTP 路由层 (Gin)
│   ├── server.go    ← 路由注册 + Server 结构
│   ├── share_handler.go
│   ├── proxy.go     ← 视频代理
│   ├── search_handler.go
│   ├── auth_handler.go / unified_auth_handler.go
│   ├── download.go / save_handler.go
│   ├── content.go   ← 短剧内容
│   └── ...
├── disk/            ← 网盘驱动适配器
│   ├── adapter.go   ← DriveManagerInterface 定义
│   └── init.go
├── download/        ← 下载管理 (worker pool)
├── stream/          ← 流处理
├── cache/           ← 文件缓存 (chunk 存储)
├── config/          ← JSON 配置管理
├── process/         ← pansou 子进程管理
└── types/           ← 数据类型

API 路由示例:
GET  /api/shareinfo?url=xxx    → 分享详情
GET  /api/proxy/:title/*path   → 代理播放
GET  /api/search?q=xxx         → 搜索
GET  /api/qrcode?disk=xxx      → 网盘二维码
GET  /api/content?category=short → 短剧
GET  /api/stream/:title/*path  → 视频流
```

### 2.5 构建系统

```
scripts/build-linux.sh
├── build_frontend()      ← Vue 3 → apps/static/
├── build_gui()           ← Fyne (CGO_ENABLED=1)
├── build_backend()       ← Gin (CGO_ENABLED=0)
├── build_pansou()        ← 搜索服务 (CGO_ENABLED=0)
├── 复制 static/ + resource/ + start.sh
└── 打包: zip / AppImage
```

### 2.6 AppImage 打包

- `AppRun` 脚本：设置环境变量 `APPDIR`，配置 Fyne 字体，安装 desktop 文件
- 直接执行 `gui` 二进制作为 AppImage 入口
- 后端 `netdiskbox` 和搜索服务 `pansou` 在 AppDir 内部

---

## 三、对比分析

### 3.1 架构对比

| 维度 | LunaTV | NetDiskBox |
|------|--------|------------|
| **分发方式** | 单文件二进制（自包含） | 多文件打包（zip/AppImage） |
| **运行时依赖** | 无（自带 Node.js） | 无（Go 静态编译） |
| **CGO 使用** | GUI 模块需 CGO，主启动器无 CGO | GUI 需 CGO（Fyne 依赖 GTK/OpenGL） |
| **进程模型** | Go 启动器 → Node.js + GUI | GUI 启动器 → 后端 + pansou |
| **GUI 位置** | 嵌入在主启动器中 | 独立二进制 |
| **前端框架** | Next.js 16 (SSR) | Vue 3 (SPA) |
| **数据存储** | SQLite | JSON 文件 |
| **后端语言** | Node.js (Next.js) | Go (Gin) |

### 3.2 启动器职责对比

| 功能 | LunaTV | NetDiskBox |
|------|--------|------------|
| 自解压运行环境 | ✅ 解压 Node.js + standalone.tar.gz | ❌ 无此需求 |
| 启动主服务 | ✅ Node.js server.js | ✅ Go netdiskbox 后端 |
| 子进程管理 | ⚠️ 基本（启动 + 终止） | ✅ 高级（Job Object/进程组/自动重启） |
| 后端健康监控 | ❌ 无 | ✅ 每2秒端口检查 |
| GUI 界面 | 简单状态 + 3个按钮 | 状态 + 主页/数据 按钮 |
| 密码管理 | ✅ 自动生成随机密码 | ❌ 无 |
| 缓存优化 | ✅ Node.js 缓存复用 | ❌ 无 |
| 残留清理 | ✅ 临时目录清理 | ✅ 进程枚举 + 强制终止 |
| 便携检测 | ❌ 无 | ✅ AppImage/便携目录检测 |
| 父进程监控 | ❌ 无 | ✅ 父进程退出时自关闭 |

### 3.3 构建对比

| 步骤 | LunaTV (build.js) | NetDiskBox (build-linux.sh) |
|------|-------------------|---------------------------|
| 前端构建 | pnpm build (Next.js) | npm run build (Vue 3) |
| 后处理 | 清理冗余 + 符号链接修复 | 直接复制静态文件 |
| 环境嵌入 | 编译时生成 env_config.go | 运行时读取 settings.json |
| GUI 编译 | 嵌入主二进制 (go:embed) | 独立二进制，一同打包 |
| 压缩 | UPX (GUI + 主启动器) | 无 |
| 打包格式 | 目录 + 启动脚本 | zip + AppImage + deb |

### 3.4 代码规模

| 模块 | LunaTV go-launcher | NetDiskBox apps/gui |
|------|-------------------|---------------------|
| 主入口 | `main.go` ~575 行 | `main.go` ~437 行 |
| GUI 子模块 | `gui/main.go` ~97 行 | (同时有 unix/windows 版本) |
| 构建脚本 | `build.js` ~627 行 | `build-linux.sh` ~237 行 |
| 跨平台文件 | 16 个 (node/signal/symlink 等) | 4 个 (main/manager/network) |
| 总规模 | ~1500+ 行 Go + JS | ~800+ 行 Go + Shell |

### 3.5 设计哲学差异

**LunaTV（单二进制一切自包含）：**
- 最终用户只拿到一个文件，双击即可运行
- 编译时把整个 Web 应用、Node.js 运行时、GUI 全部打包
- 适合分发给非技术用户，部署为零
- 代价：构建复杂（符号链接修补、多阶段嵌入），启动慢（解压）

**NetDiskBox（微服务式松散耦合）：**
- GUI、后端、搜索服务各为独立二进制
- 启动器只负责"找到并启动后端"
- 启动快，无解压开销
- 适合技术用户，支持手动启动单个组件
- 代价：分发多个文件，路径查找逻辑复杂

---

## 四、关键代码模式

### 4.1 跨平台条件编译

**LunaTV** - 按功能拆分多个小文件：
```
node_linux_amd64.go    //go:build linux && amd64
node_windows.go        //go:build windows
console_unix.go        //go:build !windows
console_windows.go     //go:build windows
signal_unix.go         //go:build !windows
signal_windows.go      //go:build windows
```

**NetDiskBox** - 主逻辑分离 + 系统调用封装：
```
main.go               //go:build !windows
main_windows.go       //go:build windows
process/manager.go            ← 公共逻辑
process/manager_unix.go       ← Unix 特定
process/manager_windows.go    ← Windows 特定
```

### 4.2 二进制嵌入

**LunaTV**（go:embed + 编译时复制）：
```go
//go:embed standalone.tar.gz
var standaloneArchive []byte

//go:embed node-linux-x64.gz
var nodeBinaryData []byte

//go:embed gui_embed.bin
var embeddedGUIBinary []byte
```

**NetDiskBox** - 不嵌入，运行时搜索：
```go
func findBackend() string {
    candidates := []string{"netdiskbox", "backend", "apps/backend/netdiskbox", ...}
    for _, path := range candidates { ... }
}
```

### 4.3 子进程管理

**LunaTV**（简单转交）：
```go
cmd := exec.Command(nodeBinPath, filepath.Join(serverDir, "server.js"))
cmd.Start()
cmd.Wait()
```

**NetDiskBox**（精细控制）：
```go
// Windows: Job Object + CREATE_SUSPENDED + ResumeThread
BackendCmd.SysProcAttr = &syscall.SysProcAttr{
    CreationFlags: CREATE_SUSPENDED | CREATE_NO_WINDOW,
}
// Unix: 进程组
cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
// 退出按序清理: pansou → 后端（优雅）→ Job Object → 强制杀死
```

---

## 五、总结

| 方面 | LunaTV | NetDiskBox |
|------|--------|------------|
| 目标用户 | 普通用户 | 技术用户 |
| 用户体验 | 双击即可用 | 需要解压或安装 |
| 启动时间 | 较慢（需解压） | 极快 |
| 文件数 | 1 | 10+ |
| 构建复杂度 | 高 | 中 |
| 可维护性 | 中（构建逻辑复杂） | 高（模块清晰） |
| 平台支持 | Linux/Windows/macOS | Linux/Windows (macOS 未实现) |
