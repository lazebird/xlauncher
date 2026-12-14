# xlauncher — Go 实现

本分支是 xlauncher 的 Go/Fyne 启动器实现，UI 已对齐统一规范 **v1.9**。分支定位与规范见
[`main`](https://github.com/lazebird/xlauncher/tree/main) 分支（仅样例 + 契约/UI 规范，不内联实现）。

- 接口契约与 UI 规范以 main 分支为准，本地副本：[CONTRACT v1.6](doc/CONTRACT.md)、[UI_SPEC v1.9](doc/UI_SPEC.md)
- **Go 接口使用说明**：[doc/USAGE.md](doc/USAGE.md)
- 架构与设计文档：`doc/`

## 快速开始

```bash
go test ./src/lib/...
go build ./src/app
./app -config config.json   # 配置文件不存在时自动生成默认配置
```

库引用：`go get github.com/lazebird/xlauncher@go`，入口为 `xlauncher.Run(config.LauncherConfig)`。
