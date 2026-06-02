# xlauncher 构建与分发

> 构建系统、分发矩阵、嵌入策略、安装程序打包

---

> **核心前提**：嵌入/非嵌入是**消费者的选择**，不是 xlauncher 库的关注点。
> xlauncher 只认 `ProgramDef.Cmd` 字符串路径，二进制来源（解压 vs 安装部署）与库无关。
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
        "module": "github.com/lazebird/xlauncher"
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

### 2.2 go:embed 组织

```
xlauncher/
├── programs/
│   ├── backend-linux.gz
│   ├── backend-windows.gz
│   ├── search-linux.gz
│   ├── search-windows.gz
│   └── node-linux.gz
│
├── embed_linux.go      ← //go:build linux
├── embed_windows.go    ← //go:build windows
└── embed_stub.go       ← //go:build !embed
```

```go
// embed_linux.go
//go:build embed && linux
package main

import "embed"

//go:embed programs/backend-linux.gz programs/search-linux.gz programs/node-linux.gz
var programFS embed.FS

func init() {
    register("backend", mustRead("programs/backend-linux.gz"))
    register("search", mustRead("programs/search-linux.gz"))
    register("node", mustRead("programs/node-linux.gz"))
}
```

```go
// embed_windows.go
//go:build embed && windows
package main

import "embed"

//go:embed programs/backend-windows.gz programs/search-windows.gz
var programFS embed.FS

func init() {
    register("backend", mustRead("programs/backend-windows.gz"))
    register("search", mustRead("programs/search-windows.gz"))
}
```

```go
// embed_stub.go
//go:build !embed
package main

func init() {
    // 非嵌入模式：程序由安装程序部署到同目录
    // 无需注册嵌入数据
}
```

### 2.3 运行时解压

```go
// embed/extract.go
package embed

import (
    "compress/gzip"
    "io"
    "os"
    "path/filepath"
)

// Extract 将嵌入的 gzip 数据解压到目标路径
// data: go:embed 的二进制数据
// dest: 解压目标路径（如 {tmpdir}/xlauncher/backend）
// Returns: 解压后的文件路径
func Extract(data []byte, dest string) error {
    // 确保目录存在
    os.MkdirAll(filepath.Dir(dest), 0755)

    // 打开 gzip reader
    gr, err := gzip.NewReader(bytes.NewReader(data))
    if err != nil {
        return err
    }
    defer gr.Close()

    // 写入目标文件
    f, err := os.OpenFile(dest, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0755)
    if err != nil {
        return err
    }
    defer f.Close()

    _, err = io.Copy(f, gr)
    return err
}
```

### 2.4 按需解压优化

```go
// embed/tempdir.go — 临时目录管理
package embed

type TempManager struct {
    baseDir  string          // 基础目录（默认 os.TempDir()/xlauncher-xxx）
    programs map[string]bool // 已解压的程序
}

func NewTempManager(baseDir string) *TempManager {
    if baseDir == "" {
        baseDir = filepath.Join(os.TempDir(), "xlauncher-"+randStr(8))
    }
    return &TempManager{
        baseDir:  baseDir,
        programs: make(map[string]bool),
    }
}

func (tm *TempManager) EnsureExtracted(id string, data []byte) (string, error) {
    if tm.programs[id] {
        return tm.programPath(id), nil
    }
    dest := tm.programPath(id)
    if err := Extract(data, dest); err != nil {
        return "", err
    }
    tm.programs[id] = true
    return dest, nil
}

func (tm *TempManager) Cleanup() {
    os.RemoveAll(tm.baseDir)
}
```

### 2.5 嵌入体积管理

```go
// tools/embed-packer/main.go — 打包工具
//
// 功能：
// 1. 接受多个输入文件 + 目标平台
// 2. gzip 压缩每个文件
// 3. 生成 embed_{platform}.go 文件
// 4. 生成压缩率报告

type PackEntry struct {
    Input   string // 原始文件路径
    ID      string // 程序 ID
    Compress bool  // 是否压缩
}

func main() {
    // go run tools/embed-packer
    // --input backend=./dist/backend-linux
    // --input search=./dist/search-linux
    // --platform linux
    // --output ./programs/
    // 生成:
    //   programs/backend-linux.gz
    //   programs/search-linux.gz
    //   embed_linux.go (自动生成)
}
```

---

## 三、非嵌入模式（安装程序分发）

### 3.1 目录布局

```
安装目录/
├── xlauncher.exe        ← 启动器（非嵌入模式）
├── backend.exe           ← 后端程序
├── search-engine.exe     ← 搜索程序
├── node/                 ← Node.js 运行时（可选）
│   └── node.exe
├── config/
│   └── launcher.yaml     ← 启动器配置
└── logs/                 ← 运行时日志（自动创建）
```

### 3.2 路径约定

非嵌入模式下，程序路径使用 `{exe.dir}` 变量指向安装目录：

```yaml
# config/launcher.yaml
log_dir: "{exe.dir}/logs"

programs:
  - id: backend
    cmd: "{exe.dir}/backend.exe"
    dir: "{exe.dir}"
    homepage_url: "http://localhost:8080"

  - id: search
    cmd: "{exe.dir}/search-engine.exe"
    depends_on: ["backend"]
    optional: true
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

### 7.1 嵌入式构建流水线

```
Step 1: 编译子程序
  go build -o dist/backend-linux   ./cmd/backend
  go build -o dist/search-linux    ./cmd/search

Step 2: 打包嵌入文件
  go run tools/embed-packer \
    --input backend=./dist/backend-linux \
    --input search=./dist/search-linux \
    --platform linux \
    --output ./programs/

Step 3: 编译嵌入版启动器
  go build -tags embed -o xlauncher-embed-linux .
```

### 7.2 Makefile

```makefile
.PHONY: all library embed standalone installer clean

GO ?= go
GOFLAGS ?= -ldflags='-s -w'
EMBED_FLAGS ?= -tags embed

# 编译库（仅验证）
library:
	$(GO) build ./...

# 嵌入版单文件
embed:
	$(GO) build $(GOFLAGS) $(EMBED_FLAGS) -o dist/xlauncher-embed ./src/app

# 非嵌入版单文件
standalone:
	$(GO) build $(GOFLAGS) -o dist/xlauncher ./src/app

# Windows 交叉编译
windows:
	GOOS=windows GOARCH=amd64 CGO_ENABLED=1 \
	CC=x86_64-w64-mingw32-gcc \
	$(GO) build $(GOFLAGS) -H=windowsgui -o dist/xlauncher.exe ./src/app

windows-embed:
	GOOS=windows GOARCH=amd64 CGO_ENABLED=1 \
	CC=x86_64-w64-mingw32-gcc \
	$(GO) build $(GOFLAGS) $(EMBED_FLAGS) -H=windowsgui -o dist/xlauncher-embed.exe ./src/app

# 压缩嵌入文件
pack:
	go run tools/embed-packer --input backend=./dist/backend-linux --platform linux --output ./programs/

# 所有平台
all: linux windows darwin

clean:
	rm -rf dist/ programs/
```

### 7.3 CI/CD 发布流水线

```yaml
# .github/workflows/release.yml
name: Release
on:
  push:
    tags: 'v*'

jobs:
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
      - name: Build
        run: |
          GOOS=${{ matrix.goos }} GOARCH=${{ matrix.goarch }} \
          go build -ldflags='-s -w' -o dist/${{ matrix.output }} ./src/app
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

**示例：LunaTV 嵌入后总大小**
```
xlauncher 启动器  (go:embed 不含 CGO)  7MB
Node.js runtime  (压缩)              15MB
standalone.tar.gz                     8MB
──────────────────────────────────────
合计                                  30MB
```
