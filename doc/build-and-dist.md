# xlauncher 构建与分发

> 构建系统、分发矩阵、嵌入策略、安装程序打包

---

> **核心前提**：嵌入/非嵌入是**消费者的选择**，不是 xlauncher 库的关注点。
> xlauncher 只认 `ProgramDef.Cmd` 字符串路径，二进制来源（解压 vs 安装部署）与库无关。
> 库代码位于 `src/lib/`，独立二进制入口位于 `src/app/`，示例位于 `src/examples/`。
> 以下内容为消费者提供参考——LunaTV 可能选择嵌入模式，NetDiskBox 选择安装模式，新项目自选。

## 一、构建矩阵

### 1.1 输出类型总览

| # | 模式 | 构建命令 | 产出 | 体积 | 适用场景 |
|---|------|---------|------|------|---------|
| A | Go Library | `go get` | 源码 | ~0 | 项目依赖集成 |
| B | 嵌入单文件 | `go build -tags embed` | 单二进制 | 含程序 gz | 便携/U 盘 |
| C | 非嵌入单文件 | `go build` | 单二进制 | 仅启动器 | 安装程序场景 |
| D | Windows NSIS | `makensis setup.nsi` | `Setup.exe` | 含程序 | Windows 分发 |
| E | Linux AppImage | `appimagetool` | `.AppImage` | 含程序 | Linux 分发 |
| F | macOS DMG | `hdiutil` | `.dmg` | 含程序 | macOS 分发 |

### 1.2 构建配置

```json5
// build.json — xlauncher 构建配置文件
{
    "launcher": {
        "go_version": "1.22",
        "min_go": "1.21",
        "module": "codeup.aliyun.com/60e7f4fa52743a5162b61dd9/lazebird/xlauncher"
    },
    "platforms": {
        "windows/amd64": {
            "cc": "x86_64-w64-mingw32-gcc",
            "cxx": "x86_64-w64-mingw32-cxx",
            "ldflags": "-H=windowsgui -s -w",
            "output": "xlauncher.exe"
        },
        "linux/amd64": {
            "ldflags": "-s -w",
            "output": "xlauncher-linux"
        },
        "darwin/amd64": {
            "ldflags": "-s -w",
            "output": "xlauncher-darwin"
        }
    },
    "embed": {
        "compress": "gzip",           // 压缩算法
        "output_dir": "programs",      // 压缩后的程序存放目录
        "input_globs": ["backend", "search-engine", "*.node"]
    }
}
```

---

## 二、嵌入策略

### 2.1 嵌入流程

```
原始二进制                打包后的嵌入文件
─────────────────        ─────────────────
backend (25MB)    ── gzip ──→ programs/backend-linux.gz   (8MB)
                         ──→ programs/backend-windows.gz  (8MB)
search (15MB)     ── gzip ──→ programs/search-linux.gz    (5MB)
                         ──→ programs/search-windows.gz   (5MB)

Node.js (50MB)    ── gzip ──→ programs/node-linux.gz      (15MB)
                         ──→ programs/node-windows.gz     (15MB)
```

### 2.2 消费者嵌入方案

go:embed 是消费者的选择，不是 xlauncher 库的能力。以下示例展示消费者如何在自己的 main.go 中嵌入程序：

```
project/
├── main.go               ← 消费者的 main 包
├── programs/
│   ├── node-linux.gz
│   └── standalone-linux.gz
└── go.mod
```

```go
// main.go — 消费者自己维护嵌入逻辑
package main

import (
    "embed"
    "codeup.aliyun.com/60e7f4fa52743a5162b61dd9/lazebird/xlauncher/src/lib"
    "codeup.aliyun.com/60e7f4fa52743a5162b61dd9/lazebird/xlauncher/src/lib/config"
    "codeup.aliyun.com/60e7f4fa52743a5162b61dd9/lazebird/xlauncher/src/lib/embed"
)

//go:embed programs/node-linux.gz programs/standalone-linux.gz
var programFS embed.FS

func main() {
    tmp := embed.NewTempManager("xlauncher")
    defer tmp.Cleanup()

    nodePath := extractTo(tmp, "programs/node-linux.gz", "node")
    standalonePath := extractTo(tmp, "programs/standalone-linux.gz", "standalone")

    cfg := config.LauncherConfig{
        Programs: []config.ProgramDef{
            {ID: "node", Cmd: nodePath, Args: []string{"--port", "3099"}},
            {ID: "web", Cmd: standalonePath, DependsOn: []string{"node"}},
        },
    }

    xlauncher.Run(cfg)
}

func extractTo(tmp *embed.TempManager, embedPath, id string) string {
    data, _ := programFS.ReadFile(embedPath)
    path, _ := tmp.Extract(id, data)
    return path
}
```

### 2.3 运行时解压（`src/lib/embed`）

xlauncher 库提供 `embed` 辅助包，消费者按需使用：

```
src/lib/embed/
├── extract.go    ← ExtractGZ(): gzip → 磁盘文件
└── tempdir.go    ← TempManager: 临时目录生命周期管理
```

```go
// 消费者使用示例
import xembed "codeup.aliyun.com/60e7f4fa52743a5162b61dd9/lazebird/xlauncher/src/lib/embed"

tmp, _ := xembed.NewTempManager("myapp")
defer tmp.Cleanup()

path := tmp.Path("node")                    // {tmpdir}/node
xembed.ExtractGZ(gzipReader, tmp.Path())    // 解压到临时目录
```

`TempManager` 提供临时目录创建和清理，`ExtractGZ` 负责 gzip 解压。详细的 API 见源码。

### 2.5 嵌入体积管理

嵌入模式下，用 `gzip` 压缩子程序再 `go:embed`。压缩由消费者在构建流程中自行处理：

```bash
# 示例：压缩 Node.js 运行时
gzip -k node node-linux.gz

# 或使用 Go 脚本批量压缩
go run tools/pack.go --input dist/ --output programs/
```

体积参考见第 9 章。

---

## 三、非嵌入模式（安装程序分发）

### 3.1 目录布局

```
安装目录/
├── xlauncher            ← 启动器（src/app 编译产物）
├── backend               ← 后端程序
├── search-engine         ← 搜索程序
├── node/                 ← Node.js 运行时（可选）
│   └── node
├── config.yaml           ← 启动器配置（src/app 使用）
└── logs/                 ← 运行时日志（自动创建）
```

### 3.2 路径配置

非嵌入模式下，`ProgramDef.Cmd` 使用相对于安装目录的路径或绝对路径：

```yaml
# config.yaml
programs:
  - id: backend
    cmd: ./backend
    args: ["--port", "8080"]

  - id: search
    cmd: ./search-engine
    depends_on: ["backend"]

  - id: node
    cmd: ./node/node
    args: ["server.js"]
```

---

## 四、Windows NSIS 安装包

### 4.1 安装脚本模板

```nsis
; xlauncher-installer.nsi
Unicode true
Name "${PRODUCT_NAME}"
OutFile "${OUTPUT}.exe"
InstallDir "$PROGRAMFILES\${PRODUCT_NAME}"

Section "安装"
  SetOutPath "$INSTDIR"
  ; 启动器
  File "xlauncher.exe"
  ; 程序
  File "backend.exe"
  File "search-engine.exe"
  ; 配置
  File /r "config\*.*"
  ; 创建快捷方式
  CreateShortCut "$DESKTOP\${PRODUCT_NAME}.lnk" "$INSTDIR\xlauncher.exe"
  CreateShortCut "$SMPROGRAMS\${PRODUCT_NAME}.lnk" "$INSTDIR\xlauncher.exe"
SectionEnd

Section "卸载"
  Delete "$INSTDIR\xlauncher.exe"
  Delete "$INSTDIR\backend.exe"
  Delete "$INSTDIR\search-engine.exe"
  RMDir /r "$INSTDIR\logs"
  RMDir "$INSTDIR"
SectionEnd
```

### 4.2 控制台隐藏（安装版）

安装版本身不需要额外处理控制台隐藏，因为：
- xlauncher 使用 `-H=windowsgui` 编译，自身不创建控制台
- 子程序统一在 `platform.StartProcess()` 中使用 `CREATE_NO_WINDOW`
- NSIS 安装程序自身是 GUI 程序

---

## 五、Linux AppImage

### 5.1 AppImage 结构

```
MyApp-x86_64.AppImage
├── AppRun                    ← 启动脚本 → exec xlauncher
├── usr/
│   ├── bin/
│   │   ├── xlauncher          ← 启动器
│   │   ├── backend            ← 后端
│   │   └── search-engine      ← 搜索
│   └── share/
│       └── applications/
│           └── myapp.desktop
├── xlauncher.yaml             ← 启动器配置
└── .DirIcon
```

### 5.2 AppRun 脚本

```bash
#!/bin/bash
HERE="$(dirname "$(readlink -f "${0}")")"
export PATH="${HERE}/usr/bin:${PATH}"
exec "${HERE}/usr/bin/xlauncher" --config="${HERE}/xlauncher.yaml"
```

---

## 六、macOS .app + DMG

### 6.1 .app 目录结构

```
MyApp.app/
├── Contents/
│   ├── Info.plist
│   ├── MacOS/
│   │   └── xlauncher      ← 启动器二进制
│   └── Resources/
│       ├── backend         ← 后端
│       ├── search-engine   ← 搜索
│       └── AppIcon.icns
├── xlauncher.yaml          ← 配置
└── logs/                   ← 日志目录（符号链接到 ~/Library/Logs）
```

### 6.2 Info.plist

```xml
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN"
  "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
    <key>CFBundleExecutable</key>
    <string>xlauncher</string>
    <key>CFBundleIdentifier</key>
    <string>com.lazebird.xlauncher</string>
    <key>CFBundleName</key>
    <string>MyApp</string>
    <key>CFBundleIconFile</key>
    <string>AppIcon</string>
    <key>LSUIElement</key>           <!-- 隐藏 Dock 图标和菜单栏 -->
    <true/>
</dict>
</plist>
```

---

## 七、构建工具链

### 7.0 快捷脚本

```
scripts/
├── build-all.sh       # 全量编译（库 + app + 示例）
├── build-lib.sh       # 编译验证库
├── build-app.sh       # 编译独立二进制
├── build-examples.sh  # 编译所有示例程序
└── test.sh            # vet + 测试
```

使用方法：

```bash
./scripts/build-all.sh
./scripts/test.sh
```

### 7.1 构建方法

```
# 编译验证（无产出，仅检查语法和类型）
  go build ./src/lib/...

# 运行测试
  go test ./src/lib/... -v

# ── 以下产生产出文件 ──

# 编译独立二进制
  go build -o xlauncher ./src/app

# 编译示例程序（统一输出到 dist/）
  go build -o dist/example-node   ./src/examples/01-node-service
  go build -o dist/example-go     ./src/examples/02-go-service
  go build -o dist/example-multi  ./src/examples/03-multi-app

# 交叉编译
  GOOS=linux   GOARCH=amd64 go build -o xlauncher-linux   ./src/app
  GOOS=windows GOARCH=amd64 go build -o xlauncher.exe     ./src/app
  GOOS=darwin  GOARCH=amd64 go build -o xlauncher-darwin  ./src/app
```

### 7.2 Makefile

```makefile
.PHONY: all lib app examples test clean

GO ?= go
GOFLAGS ?= -ldflags='-s -w'

# 编译验证（无产出）
lib:
	$(GO) build ./src/lib/...

# 编译独立二进制
app:
	$(GO) build $(GOFLAGS) -o dist/xlauncher ./src/app

# 编译示例程序
examples:
	$(GO) build $(GOFLAGS) -o dist/example-node  ./src/examples/01-node-service
	$(GO) build $(GOFLAGS) -o dist/example-go    ./src/examples/02-go-service
	$(GO) build $(GOFLAGS) -o dist/example-multi ./src/examples/03-multi-app

# 运行测试
test:
	$(GO) test ./src/lib/... -v

# Windows 交叉编译（无 CGO，无 Fyne GUI）
windows:
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
	$(GO) build $(GOFLAGS) -o dist/xlauncher.exe ./src/app

# 全部
all: lib test app examples

clean:
	rm -rf dist/
```

### 7.3 CI/CD 发布流水线

```yaml
# .github/workflows/ci.yml
name: CI
on: [push, pull_request]

jobs:
  test:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-go@v5
        with:
          go-version: '1.21'
      - run: go vet ./src/lib/...
      - run: go test ./src/lib/... -v

  build:
    strategy:
      matrix:
        include:
          - os: ubuntu-latest
            goos: linux
            goarch: amd64
            output: xlauncher-linux
          - os: windows-latest
            goos: windows
            goarch: amd64
            output: xlauncher.exe
          - os: macos-latest
            goos: darwin
            goarch: amd64
            output: xlauncher-darwin
    runs-on: ${{ matrix.os }}
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-go@v5
        with:
          go-version: '1.21'
      - run: go build -ldflags='-s -w' -o dist/${{ matrix.output }} ./src/app
      - uses: actions/upload-artifact@v4
        with:
          name: ${{ matrix.output }}
          path: dist/${{ matrix.output }}
```

---

## 八、版本与兼容性

### 8.1 Go 版本要求

| xlauncher 版本 | Go 最低版本 | 依赖库版本 |
|---------------|------------|-----------|
| v0.1 - v0.5 | Go 1.21 | Fyne v2.4+ |
| v1.0+ | Go 1.22 | Fyne v2.5+ |

### 8.2 兼容性承诺

- **向后兼容**：`LauncherConfig` 字段增加不改删，弃用字段标记 `Deprecated`
- **YAML 兼容**：旧版配置文件在新版 xlauncher 上始终可用
- **API 兼容**：公共接口（`Run`, `RunHeadless`, `NewPool`）签名不变
- **嵌入格式兼容**：`programs/*.gz` 格式稳定后不再更改

---

## 九、体积参考

| 组件 | 裸二进制 | gzip 后 |
|------|---------|---------|
| xlauncher 启动器（Fyne） | ~10-15MB | - |
| Go 后端（简单 HTTP） | ~10-15MB | ~3-5MB |
| Rust 搜索程序 | ~20-30MB | ~5-8MB |
| Node.js 运行时（minimal） | ~40-50MB | ~12-15MB |
| Python 运行时（embedded） | ~10-15MB | ~3-5MB |

> 注：`src/app` 独立二进制默认不含 Fyne GUI（CGO 依赖复杂），GUI 模式仅在消费者自己的 main.go 中可选引入。

**示例：LunaTV 嵌入后总大小**
```
xlauncher 启动器  (无 gui)            ~5MB
Node.js runtime  (压缩)              15MB
standalone.tar.gz                     8MB
──────────────────────────────────────
合计                                  28MB
```
