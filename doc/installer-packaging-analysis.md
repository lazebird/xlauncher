# LunaTV 采用安装程序打包方式的详细分析

## 一、先行澄清：NetDiskBox 的实际打包方式

首先纠正上一份报告中的一个不准确表述。

### NetDiskBox 实际支持四种打包方式

| 打包方式 | 状态 | 本质 | 是否安装程序 |
|---------|------|------|------------|
| **ZIP** | ✅ 生产使用 | 便携式目录（解压即用） | ❌ 否 |
| **AppImage** | ✅ 生产使用 | 单文件运行（FUSE 挂载 squashfs） | ❌ 否，属便携式 |
| **DEB** | ✅ 已实现 | 传统 Linux 安装包（含 systemd 服务） | ✅ 是 |
| **NSIS** | ✅ 已实现 | Windows 安装程序 | ✅ 是 |

因此，**NetDiskBox 确实有安装程序打包方式**（DEB 和 NSIS），用户指出的正确。

### 方案 C 完全不依赖 Electron

方案 C 的安装程序打包方式本质是：

```
┌─────────────────────────────────────────────────┐
│              安装程序 (Installer)                  │
│                                                   │
│  Windows: NSIS / InnoSetup / MSI                 │
│  Linux:   DEB / RPM / AppImage                   │
│  macOS:   DMG / PKG                              │
│                                                   │
│  Electron 只是其中一种"壳"（electron-builder      │
│  底层用的也是 NSIS/AppImage/DMG）                  │
└─────────────────────────────────────────────────┘
```

Electron 与原生安装程序的关系：
- Electron 应用 = Chromium + Node.js + 你的 HTML/JS
- electron-builder 将"Electron 应用"打包成 NSIS/AppImage/DMG
- 而**我们讨论的方案 C 是用 Go+Fyne 替代 Electron 壳**，安装程序仍然是 NSIS/AppImage/DMG

所以：**方案 C 完全不需要 Electron**，但也不是 Go 单二进制嵌入。它是"Go Fyne 启动器 + 后端文件 → 安装程序打包"。

---

## 二、LunaTV 当前的分发现状

LunaTV 目前**同时存在两条并行分发路线**：

```
LunaTV 项目
├── Go 路线（当前主力）
│   ├── 构建: go-launcher/build.js （多阶段）
│   ├── 产物: release/lunatv-v6.6.0-linux-x64/
│   │   ├── lunatv         ← 单二进制（内嵌 Node.js + tar.gz + GUI）
│   │   ├── launcher       ← Shell 启动脚本
│   │   └── data/           ← 运行时数据目录
│   └── 特点: 一个文件就是全部
│
└── Electron 路线（旧方案/保留）
    ├── 构建: electron-builder
    ├── 产物: release/linux-unpacked/
    │   ├── lunatv          ← Electron 壳（Chromium + Node.js）
    │   └── resources/
    │       └── app/        ← standalone/（Next.js 服务端代码）
    └── 特点: Electron 壳 + Next.js 作为 extraResources
```

关键观察：**Electron 路线本质上已经是"安装程序打包"方案**。`electron-builder` 将 Electron 壳和 Next.js 服务端文件打包成 NSIS/AppImage/DEB/DMG。Go 启动器路线则试图用一个自包含二进制替代这一切。

---

## 三、LunaTV 采用安装程序打包（方案 C）的架构

如果 LunaTV 采用方案 C，用 Go+Fyne 替代 Electron 壳，但不嵌入资源：

### 3.1 目录结构

```
安装前（打包时）:
┌──────────────────────────────────────┐
│  installer/                           │
│  ├── lunatv          ← Go Fyne 启动器 │
│  ├── standalone/      ← Next.js 服务端 │
│  │   ├── server.js                    │
│  │   ├── .next/                       │
│  │   ├── public/                      │
│  │   └── node_modules/                │
│  └── data/           ← 默认配置        │
└──────────────────────────────────────┘

安装后（Windows 示例）:
C:\Program Files\LunaTV\
├── lunatv.exe        ← Go Fyne 启动器（无嵌入）
├── standalone/       ← Next.js 服务端（不解压，直接使用）
│   ├── server.js
│   ├── .next/
│   ├── public/
│   └── node_modules/
└── data/             ← 运行时数据
    ├── lunatv.db
    ├── lunatv.log
    └── segment-cache/
```

### 3.2 启动器代码变化

```go
// 方案 C 的 main.go — 不再嵌入任何资源
func main() {
    // 1. 获取程序所在目录（而非解压临时目录）
    execPath, _ := os.Executable()
    appDir := filepath.Dir(execPath)

    // 2. 直接定位文件系统上的资源（不解压）
    nodePath := findSystemNode()                    // 使用系统 Node.js
    serverDir := filepath.Join(appDir, "standalone") // 直接指向安装目录

    // 3. 启动服务
    cmd := exec.Command(nodePath, filepath.Join(serverDir, "server.js"))
    cmd.Dir = serverDir
    cmd.Env = buildEnv(appDir)
    // ...

    // 4. GUI 直接嵌入启动器本身（不再需要子进程）
    showGUI(cfg)
}
```

**与当前方案的关键区别：**

| 方面 | 当前（go:embed 嵌入） | 方案 C（安装程序打包） |
|------|---------------------|---------------------|
| Node.js | 嵌入 gz，运行时解压 | 系统 Node.js 或安装时部署 |
| standalone | 嵌入 tar.gz，运行时解压到 tmpdir | 直接安装在程序目录 |
| 临时目录 | 需要，用完清理 | 不需要 |
| 启动速度 | 慢（解压 ~70MB tar.gz） | 快（文件已在磁盘上） |
| 二进制体积 | ~100MB（含所有嵌入） | ~10MB（仅启动器） |

---

## 四、控制台窗口隐藏详细分析

这是安装程序方案最需要关注的工程细节。

### 4.1 需要隐藏控制台的场景

```
启动器启动时
├── 启动器本身的控制台窗口 ← 编译时 -H=windowsgui 解决
├── Node.js 子进程的控制台  ← 需显式抑制
│   ├── Windows: CREATE_NO_WINDOW / HideWindow
│   └── Unix: 继承父进程，无独立窗口问题
└── 异常时的错误弹窗        ← Windows: MessageBoxW
```

### 4.2 两种方案的隐藏差异

**当前 Go 自包含方案**：
```
┌─ 用户双击 lunatv.exe ─────────────────────┐
│                                            │
│  1. lunatv.exe 启动                         │
│     -H=windowsgui → 无控制台窗口 ✅          │
│                                            │
│  2. 解压 Node.js + standalone → tmpdir      │
│     （纯文件操作，无窗口）                    │
│                                            │
│  3. 启动 Node.js server.js                  │
│     HideWindow=true → 无控制台窗口 ✅         │
│                                            │
│  4. 解压 lunatv-gui → tmpdir                │
│     启动 GUI 子进程                          │
│     HideWindow=true → 无控制台窗口 ✅         │
│                                            │
│  5. FreeConsole() → 释放控制台 ✅            │
│                                            │
│  结果: 全程无控制台 ✅                        │
└────────────────────────────────────────────┘
```

**方案 C（安装程序打包）**：
```
┌─ 用户双击 lunatv.exe ───────────────────────┐
│                                              │
│  1. lunatv.exe 启动                           │
│     -H=windowsgui → 无控制台窗口 ✅            │
│                                              │
│  2. 定位 appDir（不需要解压）                   │
│     （纯文件操作，无窗口）                      │
│                                              │
│  3. 启动 Node.js server.js                    │
│     问题: Node.js 是控制台子系统程序           │
│     默认会弹出控制台窗口 ⚠️                     │
│                                              │
│  4. 解决方案:                                 │
│     cmd.SysProcAttr.HideWindow = true ✅       │
│     + CREATE_NO_WINDOW = 0x08000000 ✅         │
│                                              │
│  5. FreeConsole() → 释放控制台 ✅              │
│                                              │
│  结果: 控制台隐藏方案完全相同 ✅                │
└────────────────────────────────────────────┘
```

**结论：控制台隐藏方式完全没有差异。** 两方案使用完全相同的机制：
1. `-H=windowsgui` 链接器标志（禁用启动器自身控制台）
2. `HideWindow=true` + `CREATE_NO_WINDOW`（抑制子进程控制台）
3. `FreeConsole()`（初始化后释放）

这些已经在 `console_windows.go` 中实现，可完全复用。

### 4.3 Unix 上的差异

Unix 上控制台隐藏不是问题，但**方案 C 的方案带来一个新优势**：

方案 C 不需要解压临时目录，因此在 Unix 上也无需担心解压路径暴露问题。同时，因为文件直接在安装目录中，用户可以通过 `ls` 直接看到服务端文件，对技术用户更透明。

---

## 五、方案 C 的详细优缺点分析

### 5.1 优点 ✅

#### 1. 启动速度大幅提升
```
当前方案: 点击 → 解压 Node.js (~3s) → 解压 tar.gz (~5s) → 启动服务
方案 C:   点击 → 启动服务（0 延迟）
```
安装程序方案去掉了所有解压步骤，启动时间从 ~8-10 秒降为瞬时。

#### 2. 内存占用更低
当前方案将整个 standalone.tar.gz (~70MB) 解压到 tmpdir，意味着至少额外占用 70MB 磁盘空间 + 解压内存开销。方案 C 直接在安装目录读取。

#### 3. 构建大幅简化
当前 Go 构建脚本 `build.js` 有 627 行，其中 ~70% 的代码与打包/压缩/嵌入相关：
- 符号链接扫描与修补（200+ 行）
- tar.gz 创建与二进制补丁（100+ 行）
- Node.js gzip 压缩（50+ 行）
- 多阶段编译和资源复制（150+ 行）

方案 C 的构建脚本可以缩减到 ~50 行：
```bash
#!/bin/bash
# 1. pnpm build
# 2. 复制 standalone/ 到打包目录
# 3. 编译 Go 启动器（无嵌入）
# 4. 调用 makensis / dpkg-deb / appimagetool
```

#### 4. 调试更方便
当前方案中，Node.js 进程运行在随机 tmpdir 中，用户很难直接访问。方案 C 中所有文件都在安装目录下，用户可以：
- 直接编辑 standalone/.env
- 查看 node_modules 排查问题
- 直接运行 server.js 测试

#### 5. 更新更灵活
安装程序方案支持增量更新（仅替换 changed files），当前单二进制方案每次都要替换整个 ~100MB 文件。

#### 6. go:embed 不再需要
不再需要嵌入任何大型二进制，启动器本身就是一个瘦壳（~10MB），编译更快，CI 更简单。

### 5.2 缺点 ❌

#### 1. 运行时非单文件
这是最大的降级。用户看到的不是单个 `lunatv.exe`，而是一个包含 `standalone/` + `data/` 的安装目录。对于希望"一个文件搞定"的用户，这是体验倒退。

#### 2. 需要安装步骤
用户需要运行安装程序（NSIS/DEB），而不是直接双击二进制的便携式体验。虽然可以额外提供便携式 zip 包（像 NetDiskBox 那样），但增加了维护复杂度。

#### 3. 路径依赖
启动器必须知道安装路径。便携式 zip 包场景下，如果用户移动目录，相对路径可能失效。当前方案由于所有东西在 tmpdir，没有这个问题。

#### 4. 系统 Node.js 依赖（或额外部署）
LunaTV 的 Next.js 服务端需要 Node.js。如果采用"系统 Node.js"方式（如 Electron 版 `server.js` 中的 `which node`），要求用户预装 Node.js。这将极大增加使用门槛。

有两种选择：

| 选择 | 正面 | 反面 |
|------|------|------|
| **A: 依赖系统 Node.js** | 安装包更小（~10MB） | 用户必须预装 Node.js |
| **B: 安装程序部署 Node.js** | 用户无需额外操作 | 安装包增大 ~50MB |

#### 5. 跨平台安装程序维护
每个平台需要不同的安装程序：
- Windows: NSIS 脚本 / InnoSetup 配置
- Linux: DEB 控制文件 / AppImage 配置
- macOS: DMG 配置

每个都是独立的技能点。

#### 6. 权限问题
安装到 `C:\Program Files` 或 `/opt` 需要管理员权限。运行时数据目录 `data/` 可能需要重定向到用户目录。

### 5.3 对比汇总

| 评价维度 | 当前单二进制 (go:embed) | 安装程序打包 (方案 C) |
|---------|----------------------|-------------------|
| **启动速度** | ❌ 慢（需解压） | ✅ 快（直接运行） |
| **运行时单文件** | ✅ 是 | ❌ 否 |
| **分发单文件** | ✅ 是 | ✅ 是（安装程序） |
| **便携式使用** | ✅ 放 U 盘即用 | ❌ 需要安装 |
| **构建复杂度** | ❌ 高（627 行 build.js） | ✅ 低（~50 行） |
| **调试方便性** | ❌ 文件在 tmpdir | ✅ 文件在安装目录 |
| **更新方式** | ❌ 替换整个二进制 | ✅ 可增量更新 |
| **Node.js 处理** | ✅ 自带嵌入 | ⚠️ 系统或安装时部署 |
| **用户门槛** | ✅ 双击即可 | ❌ 需运行安装程序 |
| **跨平台维护** | ✅ 一份 Go 构建脚本 | ❌ 各平台安装程序不同 |

---

## 六、折中方案：混合模式（推荐）

从 LunaTV 的实际需求出发，最佳方案可能不是二选一，而是**两种模式共存**：

```
LunaTV 发布产物
├── lunatv-6.6.0-win-x64.exe         ← 单二进制便携版（当前 Go 方案）
│   （内嵌 Node.js + standalone，双击即用）
│
├── LunaTV-Setup-6.6.0-win-x64.exe   ← NSIS 安装程序（方案 C）
│   （启动器 + 解压的 standalone，安装后使用）
│
├── lunatv-6.6.0-linux-x64.AppImage  ← AppImage（Linux 单文件）
│   （FUSE 挂载运行，无需安装）
│
└── lunatv-6.6.0-linux-x64.deb       ← DEB 安装包
    （传统 Linux 安装）
```

### 6.1 启动器代码共享

两种模式共享同一个 Go 启动器代码，通过编译条件区分：

```go
//go:build embed_backend

package main

//go:embed standalone.tar.gz
var standaloneArchive []byte

//go:embed node-linux-x64.gz
var nodeBinaryData []byte

func locateServerDir() string {
    // 嵌入模式：解压到临时目录
    tmpDir, _ := os.MkdirTemp("", "lunatv-")
    extractTarGz(standaloneArchive, tmpDir)
    return filepath.Join(tmpDir, "standalone")
}
```

```go
//go:build !embed_backend

package main

func locateServerDir() string {
    // 安装模式：直接使用程序所在目录
    execPath, _ := os.Executable()
    return filepath.Join(filepath.Dir(execPath), "standalone")
}
```

### 6.2 构建脚本共享

```makefile
# Makefile 统一构建入口

# 便携单二进制版
build-portable:
    go build -tags embed_backend -o lunatv .

# 安装程序版（不带嵌入）
build-installer:
    go build -o lunatv .
    makensis install.nsi    # Windows
    dpkg-deb --build ...    # Linux
```

---

## 七、方案 C 对 LunaTV 的具体适用性评估

### 7.1 LunaTV 与 NetDiskBox 的结构差异

LunaTV 采用安装程序方案面临一个 NetDiskBox 没有的问题——**Node.js 运行时依赖**。

| | NetDiskBox | LunaTV |
|---|---|---|
| 后端语言 | Go（静态编译） | Node.js（需要运行时） |
| 单二进制所需 | 编译后端 → gzip → embed | 下载 Node.js → gzip → embed + 打包 standalone |
| 安装方案所需 | 只需部署后端二进制 | 需部署 Node.js（系统预装或自带） |

### 7.2 Node.js 依赖的三种处理方式

**方案 C-1：依赖系统 Node.js**
```go
func findNode() string {
    // 按优先级查找
    candidates := []string{
        os.Getenv("NODE"),
        "C:\\Program Files\\nodejs\\node.exe",  // Windows
        "/usr/local/bin/node",                   // Linux/macOS
        "/usr/bin/node",
    }
    for _, path := range candidates {
        if fileExists(path) { return path }
    }
    return "node"  // 寄希望于 PATH
}
```
- ✅ 安装包最小
- ❌ 用户必须预装 Node.js（对非技术用户是门槛）
- ❌ Node.js 版本不一致可能出问题

**方案 C-2：安装程序部署 Node.js**
```
NSIS 安装脚本:
  1. 复制 lunatv.exe → $INSTDIR
  2. 复制 standalone\* → $INSTDIR\standalone\
  3. 复制 node-v22.14.0-win-x64\node.exe → $INSTDIR\node.exe
```
- ✅ 用户无感知
- ✅ 版本可控
- ❌ 安装包体积增大 ~50MB（压缩后 ~20MB）
- ❌ 便携版仍需要（总有人想要便携版）

**方案 C-3：Go 重写后端（最根本的解决）**
将 LunaTV 的 Next.js 后端逻辑用 Go 重写（参考 NetDiskBox），彻底消除 Node.js 依赖。
- ✅ 安装包小（~15MB）
- ✅ 无运行时依赖
- ❌ 工作量巨大（需要重写全部后端 API 和业务逻辑）

### 7.3 推荐策略

```
短期：保留现有单二进制方案 + 尝试安装程序方案
      ├── 启动器抽象为独立库（已分析可行）
      ├── 单二进制版：保持不变
      └── 安装程序版：部署 Node.js 到安装目录

长期：后端逐步 Go 化
      └── 消除 Node.js 依赖后，安装方案的优势完全释放
```

---

## 八、最终结论

### 8.1 关于"方案 C 是否需要 Electron"

**完全不需要。** 
- 方案 C 的核心是"启动器与资源文件分离，由安装程序负责部署"
- Windows 上可以用 NSIS（免费、轻量、脚本化）
- Linux 上可以用 DEB/AppImage
- macOS 上可以用 DMG
- Electron 只是历史上用过的壳，Go+Fyne 完全可以替代

### 8.2 控制台隐藏结论

**安装程序方案在控制台隐藏方面与当前方案没有差异。** 两方案使用完全相同的 Windows API：
- `-H=windowsgui`（链接器）
- `HideWindow` + `CREATE_NO_WINDOW`（子进程）
- `FreeConsole()`（运行时释放）
- 代码可直接复用

### 8.3 方案适用性判断

| 场景 | 推荐方案 |
|------|---------|
| 普通用户、便携使用 | 单二进制（当前方案） |
| 企业部署、系统集成 | 安装程序（方案 C） |
| 技术用户、开发者 | 两者都要提供 |
| macOS 用户 | 安装程序（DMG 是标准做法） |

**对 LunaTV 而言，合理的策略不是"二选一"，而是"两者皆有"——启动器代码共享，构建时通过 build tag 切换模式。** 当前的单二进制方案用户体验好（双击即用），适合主流场景；安装程序方案便于企业部署和系统集成，适合进阶场景。

两个方案的成本差异主要在构建系统（当前 627 行 build.js vs 简单 make + 安装程序配置），而不是在启动器代码本身。因此抽象为独立库后，同时维护两种模式的实际成本是可控的。
