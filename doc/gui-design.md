# xlauncher GUI 设计

> GUI 窗口布局、交互方式及 IPC 协议设计

---

## 一、概述

xlauncher GUI 是一个独立的 Fyne 二进制（`xlauncher-gui`），通过 JSON 状态文件和命令文件与核心库进程通信。显示所有托管程序的运行状态，并提供操作按钮。

**当前版本**: v2（独立二进制）

---

## 二、整体布局

```
┌──────────────────────────────────────────────┐
│  xlauncher - Go Service                      │ ← 窗口标题（来自 status.window_title）
│                                               │
│  ┌──────────────────────────────────────────┐ │
│  │  ● go-api          Running               │ │
│  │  /path/to/server    [重启] [打开]        │ │ ← 程序卡片（每个程序一张）
│  └──────────────────────────────────────────┘ │
│                                               │
│  ┌──────────────────────────────────────────┐ │
│  │  ● node-api         Starting             │ │
│  │  /path/to/node      [重启] [打开]        │ │
│  └──────────────────────────────────────────┘ │
│                                               │
│  2 / 2 programs running                       │ ← 底部状态栏
│                                               │
│  ┌─────────────┐ ┌─────────────┐ ┌─────────┐ │
│  │  主页       │ │  日志目录   │ │  退出   │ │ ← 全局操作栏
│  └─────────────┘ └─────────────┘ └─────────┘ │
└──────────────────────────────────────────────┘
```

### 2.1 窗口结构

| 区域 | 内容 |
|------|------|
| 标题栏 | Fyne 原生标题（从 status.window_title 读取） |
| 主体 | 纵向滚动列表，每个程序一张卡片 |
| 底部状态栏 | 显示 "X / Y programs running" |
| 全局操作栏 | 主页按钮、日志目录按钮、退出按钮 |

---

## 三、程序卡片

每个托管程序对应一张卡片：

### 3.1 卡片元素

| 元素 | 说明 |
|------|------|
| 状态圆点 | 绿=运行中，橙=启动中，灰=已停止 |
| 程序名称 | 粗体显示（program ID） |
| 命令行 | 等宽字体 |
| 状态标签 | Running / Starting / Stopped |
| **停止按钮** | 发送 stop 命令，非运行态时禁用 |
| **重启按钮** | 发送 restart 命令，非运行态时禁用 |
| **打开按钮** | 在浏览器中打开该程序服务地址 |
| 端口 | 如 4102（若存在） |

### 3.2 卡片交互

| 操作 | 行为 |
|------|------|
| 点击 **停止** | 写入命令文件 `{"action": "stop", "program_id": "xxx"}` |
| 点击 **重启** | 写入命令文件 `{"action": "restart", "program_id": "xxx"}` |
| 点击 **打开** | 调用 `fyne.App.OpenURL()` 打开该程序的 HTTP 地址 |
| 状态变化 | GUI 每秒轮询状态文件，自动刷新卡片状态 |

---

## 四、全局操作按钮

位于窗口底部操作栏：

### 4.1 主页按钮

**条件**: 仅当 `status.homepage_url` 不为空时显示。

| 属性 | 值 |
|------|-----|
| 图标 | `theme.HomeIcon()` |
| 标签 | "主页" |
| 行为 | 调用 `fyne.App.OpenURL(parsed homepageURL)` 在默认浏览器中打开 |
| 禁用条件 | `homepage_url` 为空时按钮禁用或隐藏 |

### 4.2 日志目录按钮

**条件**: 仅当 `status.log_dir` 不为空时显示。

| 属性 | 值 |
|------|-----|
| 图标 | `theme.FolderOpenIcon()` |
| 标签 | "日志目录" |
| 行为 | 调用系统文件管理器打开 `log_dir` 路径 |
| 实现方式 | 使用 `fyne.App.OpenURL()` 打开 `file://` URL，或调用平台命令（`xdg-open`、`open`、`explorer`） |
| 禁用条件 | `log_dir` 为空时按钮禁用或隐藏 |

### 4.3 退出按钮

| 属性 | 值 |
|------|-----|
| 图标 | `theme.CancelIcon()` |
| 标签 | "退出" |
| 行为 | 关闭 GUI 窗口（核心库检测到 GUI 退出后自动停止所有程序并退出） |

---

## 五、IPC 协议

### 5.1 状态文件（核心库 → GUI）

核心库每秒写入 `/tmp/xlauncher-xxx.json`：

```json
{
  "window_title": "xlauncher - Go Service",
  "homepage_url": "http://localhost:4102",
  "log_dir": "/home/user/xlauncher/data",
  "programs": [
    {
      "id": "go-api",
      "cmd": "/tmp/xlauncher-examples/server",
      "pid": 12345,
      "port": 4102,
      "status": "running",
      "health_check": {
        "type": "http",
        "port": 4102,
        "url": "http://localhost:4102/health"
      }
    }
  ]
}
```

GUI 每秒轮询此文件，解析后刷新界面。

### 5.2 命令文件（GUI → 核心库）

GUI 写入 `/tmp/xlauncher-cmd-xxx/cmd.json`，核心库每 500ms 轮询：

**停止命令**:
```json
{"action": "stop", "program_id": "go-api"}
```

**重启命令**:
```json
{"action": "restart", "program_id": "go-api"}
```

核心库处理完命令后删除命令文件。

---

## 六、状态流转

```
┌──────────┐
│ starting │── 健康检查通过 ──→┌─────────┐
└──────────┘                  │ running │
                              └────┬────┘
                              ┌────▼────┐
                              │ stopped │
                              └─────────┘
          restart ──→ 重新从 starting 开始
```

- **starting**: 进程已启动，等待健康检查
- **running**: 健康检查通过（或进程存活且无健康检查）
- **stopped**: 进程已退出或被停止

---

## 七、技术要点

### 7.1 打开日志目录

Fyne 没有内置的"打开文件管理器"API，三种实现方式：

1. **推荐**: `fyne.App.OpenURL()` + `file://` URL — 跨平台，Fyne 内部处理
2. **备用**: 调用平台命令 — `xdg-open` (Linux), `open` (macOS), `explorer` (Windows)
3. **备用**: `os/exec` 直接执行平台打开命令

考虑到跨平台一致性，优先尝试方案 1，若失败则 fallback 到方案 2。

### 7.2 重启命令的可靠性

- 重启操作：Stop 旧进程 → 清除状态 → 等待核心库重新启动程序
- 核心库收到 `restart` 命令后，先 stop 对应程序，再重新 start
- GUI 在重启过程中卡片状态经过 stopped → starting → running

### 7.3 按钮状态一致性

- 按钮启用/禁用需与卡片状态同步
- 重启按钮仅在 `running` 状态启用
- 主页/日志目录按钮在每轮轮询中根据 status 文件字段决定启用/禁用

---

## 八、变更历史

| 版本 | 日期 | 变更 |
|------|------|------|
| v2 | 2026-06-03 | 新增主页按钮、日志目录按钮、重启按钮设计；明确 IPC 协议 |
| v1 | - | 初始设计：状态圆点+停止按钮 |
