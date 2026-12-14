package gui

import "image/color"

// 本文件集中定义 go 分支的契约常量与推导函数。
// 与 main 分支 doc/CONTRACT.md、doc/UI_SPEC.md 保持一致；修改时两处同步。

// 运行状态键（机器可读，禁止用展示文本做判断）。
const (
	StateStarting = "starting"
	StateRunning  = "running"
	StateStopping = "stopping"
	StateStopped  = "stopped"
	StateFailed   = "failed"
)

// 状态色调键。
const (
	ToneOK   = "ok"
	ToneWarn = "warn"
	ToneFail = "fail"
	ToneIdle = "idle"
)

// 统一中文文案。
const (
	LabelStart   = "启动"
	LabelStop    = "停止"
	LabelRestart = "重启"
	LabelOpen    = "打开"
	LabelHome    = "主页"
	LabelLogs    = "日志"
	LabelQuit    = "退出"

	TextStarting = "启动中"
	TextRunning  = "运行中"
	TextStopping = "停止中"
	TextStopped  = "已停止"
	TextFailed   = "失败"

	// Deprecated: v1.1 删除固定主页地址行，调用方不再需要占位文案。
	HomepageHint = "服务启动后显示地址"
	// Deprecated: v1.1 提示行内容改为调用方通过 Config.Note 提供，库不预设文案。
	CopyHint = "状态文本可选中后按 Ctrl+C 复制；业务页面请在系统默认浏览器中访问。"
)

// ActionKind 是按钮意图的契约值。
type ActionKind string

const (
	ActionStart    ActionKind = "start"
	ActionStop     ActionKind = "stop"
	ActionRestart  ActionKind = "restart"
	ActionOpen     ActionKind = "open"
	ActionOpenHome ActionKind = "open_home"
	ActionOpenLogs ActionKind = "open_logs"
	ActionQuit     ActionKind = "quit"
)

// Action 是视图层转发给宿主的按钮意图；ID 为空表示全局动作。
type Action struct {
	Kind ActionKind
	ID   string
}

// Controls 描述单个程序行的按钮可见性。
type Controls struct {
	Start   bool
	Stop    bool
	Restart bool
	Open    bool
}

// ControlsFor 按状态键与地址可用性推导按钮可见性（契约 2.4）。
func ControlsFor(state string, hasURL bool) Controls {
	switch state {
	case StateStarting:
		return Controls{Stop: true, Open: hasURL}
	case StateRunning:
		return Controls{Stop: true, Restart: true, Open: hasURL}
	case StateStopping:
		return Controls{Open: hasURL}
	case StateFailed:
		return Controls{Start: true, Open: hasURL}
	default:
		return Controls{Start: true, Open: hasURL}
	}
}

// StateTone 按状态键推导色调键（契约 2.1）。
func StateTone(state string) string {
	switch state {
	case StateRunning:
		return ToneOK
	case StateStarting, StateStopping:
		return ToneWarn
	case StateFailed:
		return ToneFail
	default:
		return ToneIdle
	}
}

// StateText 返回状态的默认中文文案（契约 2.1）。
func StateText(state string) string {
	switch state {
	case StateStarting:
		return TextStarting
	case StateRunning:
		return TextRunning
	case StateStopping:
		return TextStopping
	case StateFailed:
		return TextFailed
	default:
		return TextStopped
	}
}

// ToneColor 返回色调键对应的 RGBA 颜色（UI 规范 3）。
func ToneColor(tone string) color.NRGBA {
	switch tone {
	case ToneOK:
		return color.NRGBA{R: 76, G: 175, B: 80, A: 255}
	case ToneWarn:
		return color.NRGBA{R: 255, G: 152, B: 0, A: 255}
	case ToneFail:
		return color.NRGBA{R: 176, G: 0, B: 32, A: 255}
	default:
		return color.NRGBA{R: 158, G: 158, B: 158, A: 255}
	}
}

// ToneTextColor 返回色调键对应的「状态文字色」（UI 规范 v1.5）。
// 与 ToneColor（圆点标准色）不同，这里用高对比深色，确保在浅色行背景上清晰可读。
func ToneTextColor(tone string) color.NRGBA {
	switch tone {
	case ToneOK:
		return color.NRGBA{R: 27, G: 94, B: 32, A: 255} // #1B5E20
	case ToneWarn:
		return color.NRGBA{R: 230, G: 81, B: 0, A: 255} // #E65100
	case ToneFail:
		return color.NRGBA{R: 176, G: 0, B: 32, A: 255} // #B00020
	default:
		return color.NRGBA{R: 97, G: 97, B: 97, A: 255} // #616161
	}
}

// ResolveState 把旧 Status 字段或未知值归一为契约状态键。
func ResolveState(status string) string {
	switch status {
	case StateStarting, StateRunning, StateStopping, StateStopped, StateFailed:
		return status
	default:
		return StateStopped
	}
}
