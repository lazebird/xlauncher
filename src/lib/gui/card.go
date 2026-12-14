package gui

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// 程序行栅格常量（UI 规范 4.2，宽 600px）。
const (
	dotSlotW      float32 = 20
	idColW        float32 = 92
	cmdColW       float32 = 110
	btnW          float32 = 68 // 带图标按钮实测最小宽 68px（4 字中文+主题图标+padding）
	btnGap        float32 = 6
	btnGroupW     float32 = 266 // 按钮组容器固定占栅格；最多同时显示 3 个按钮（216px），余量给 spacer 右对齐
	rowH          float32 = 30
	rowGap        float32 = 8
	rowBgShade            = 248
	noteGrayShade         = 110
	noteFontSize  float32 = 11
	statusColW    float32 = 600 - 20 - 92 - 110 - 266
)

// UI 规范 v1.3：提示行显式 rgb(110,110,110) / 11px，不依赖主题默认值。
func NoteColor() color.NRGBA {
	return color.NRGBA{R: noteGrayShade, G: noteGrayShade, B: noteGrayShade, A: 255}
}

func NoteFontSize() float32 { return noteFontSize }

// RowGap 返回程序行显式间距（UI 规范 4.2：8px，不依赖主题 padding）。
func RowGap() float32 { return rowGap }

// plainFieldTheme 让普通 Entry 看起来像融入行背景的纯文本：
// 输入框底色与边框透明，前景色按需要覆盖为状态文字色（Go 侧 ThemeOverride）。
type plainFieldTheme struct {
	parent fyne.Theme
	fg     color.Color // nil 表示沿用父主题前景色（命令行/补充信息）
}

func newPlainFieldTheme(fg color.Color) *plainFieldTheme {
	parent := fyne.CurrentApp().Settings().Theme()
	if parent == nil {
		parent = theme.LightTheme()
	}
	return &plainFieldTheme{parent: parent, fg: fg}
}

func (t *plainFieldTheme) Color(n fyne.ThemeColorName, v fyne.ThemeVariant) color.Color {
	switch n {
	case theme.ColorNameInputBackground, theme.ColorNameInputBorder:
		return color.Transparent
	case theme.ColorNameForeground:
		if t.fg != nil {
			return t.fg
		}
	}
	return t.parent.Color(n, v)
}
func (t *plainFieldTheme) Font(s fyne.TextStyle) fyne.Resource     { return t.parent.Font(s) }
func (t *plainFieldTheme) Icon(n fyne.ThemeIconName) fyne.Resource { return t.parent.Icon(n) }
func (t *plainFieldTheme) Size(n fyne.ThemeSizeName) float32       { return t.parent.Size(n) }

// plainField 把 Entry 包进 ThemeOverride：去输入框框感，可选按 fg 着色。
func plainField(e *widget.Entry, fg color.Color) fyne.CanvasObject {
	return container.NewThemeOverride(e, newPlainFieldTheme(fg))
}

type programCard struct {
	prog   ProgramStatus
	widget fyne.CanvasObject
	dot    *canvas.Circle
	// v1.5：状态文本、命令行均为普通 widget.Entry（可选中、Ctrl+C 复制、
	// 单行超长时内建鼠标水平滚动/拖动查看完整内容）。外层 ThemeOverride
	// 去掉输入框底色/边框（纯文本观感），并给状态文本按 tone 着色。
	label      *widget.Entry
	labelTheme *plainFieldTheme
	cmd        *widget.Entry
	start      *widget.Button
	stop       *widget.Button
	restart    *widget.Button
	open       *widget.Button
	// 按钮槽位与间隔对象由 update 按可见性重组：隐藏按钮不占宽度，
	// 前置 spacer 让剩余按钮保持右对齐。
	cells   [4]fyne.CanvasObject
	gaps    [3]fyne.CanvasObject
	spacer  fyne.CanvasObject
	buttons *fyne.Container
	shown   Controls
	inited  bool
}

// fixedCol 把控件放进固定宽度的格子，保证栅格列宽不随内容变化。
func fixedCol(w float32, obj fyne.CanvasObject) fyne.CanvasObject {
	return container.New(layout.NewGridWrapLayout(fyne.NewSize(w, rowH)), obj)
}

// fixedGap 生成固定宽度的间隔控件（透明矩形）。
func fixedGap(w float32) fyne.CanvasObject {
	sp := canvas.NewRectangle(color.Transparent)
	sp.SetMinSize(fyne.NewSize(w, rowH))
	return sp
}

func newProgramCard(prog ProgramStatus, cfg Config) *programCard {
	title := widget.NewLabelWithStyle(prog.ID, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	title.Truncation = fyne.TextTruncateEllipsis

	// 命令行：普通文本框 + 等宽字体 + 去输入框框感。Fyne 默认单行 Entry
	// 在内容超宽时内建横向滚动，鼠标拖动可选中，Ctrl+C 可复制完整路径；无需 hover。
	cmd := widget.NewEntry()
	cmd.SetText(prog.Cmd)
	cmd.TextStyle = fyne.TextStyle{Monospace: true}
	cmdField := plainField(cmd, nil)

	tone := ToneColor(prog.tone())
	dot := &canvas.Circle{FillColor: tone, StrokeColor: tone, StrokeWidth: 0}
	dot.Resize(fyne.NewSize(12, 12))
	dotHolder := container.NewCenter(dot)

	// 状态文本：普通文本框 + 去输入框框感 + 按 tone 文字色着色（v1.5）。
	label := widget.NewEntry()
	label.SetText(prog.text())
	labelTheme := newPlainFieldTheme(ToneTextColor(prog.tone()))
	labelField := container.NewThemeOverride(label, labelTheme)

	dispatch := func(kind ActionKind, legacy func(string)) func() {
		return func() {
			if cfg.OnAction != nil {
				cfg.OnAction(Action{Kind: kind, ID: prog.ID})
				return
			}
			if legacy != nil {
				legacy(prog.ID)
			}
		}
	}

	// v1.5：标准按钮外观——主题图标 + HighImportance 实心底色，
	// 避免退化为纯文本样式。按钮文案完整可读（图标不挤占文案宽度）。
	start := emphasisButton(LabelStart, theme.MediaPlayIcon(), dispatch(ActionStart, nil))
	stop := emphasisButton(LabelStop, theme.MediaStopIcon(), dispatch(ActionStop, cfg.OnStop))
	restart := emphasisButton(LabelRestart, theme.MediaReplayIcon(), dispatch(ActionRestart, cfg.OnRestart))
	open := emphasisButton(LabelOpen, theme.NavigateNextIcon(), dispatch(ActionOpen, cfg.OnOpen))

	// 零 padding 的 HBox：按钮间距完全由 fixedGap 控制，4×62 + 3×6 = 266 精确匹配栅格。
	spacer := layout.NewSpacer()
	buttons := container.New(layout.NewCustomPaddedHBoxLayout(0), spacer)
	buttonsRow := container.New(layout.NewGridWrapLayout(fyne.NewSize(btnGroupW, rowH)), buttons)

	// 单行栅格：圆点 → ID → 命令行 → 状态文本（固定列）→ 按钮组。
	// 零 padding：20 + 92 + 110 + 112 + 266 = 600，避免默认 theme padding
	// 累加让最右侧「打开」按钮被窗口裁切。
	row := container.New(layout.NewCustomPaddedHBoxLayout(0),
		fixedCol(dotSlotW, dotHolder),
		fixedCol(idColW, title),
		fixedCol(cmdColW, cmdField),
		fixedCol(statusColW, labelField),
		layout.NewSpacer(),
		buttonsRow,
	)

	bg := canvas.NewRectangle(color.NRGBA{R: rowBgShade, G: rowBgShade, B: rowBgShade, A: 255})
	card := container.NewStack(bg, row)

	c := &programCard{
		prog:       prog,
		widget:     card,
		dot:        dot,
		label:      label,
		labelTheme: labelTheme,
		cmd:        cmd,
		start:      start,
		stop:       stop,
		restart:    restart,
		open:       open,
		cells: [4]fyne.CanvasObject{
			fixedCol(btnW, start), fixedCol(btnW, stop),
			fixedCol(btnW, restart), fixedCol(btnW, open),
		},
		gaps:    [3]fyne.CanvasObject{fixedGap(btnGap), fixedGap(btnGap), fixedGap(btnGap)},
		spacer:  spacer,
		buttons: buttons,
	}
	c.update(prog)
	return c
}

// emphasisButton 构造带主题图标的标准按钮。HighImportance 提供可见实心底色，
// 避免按钮与行背景融为一体而退化为纯文本样式。
func emphasisButton(label string, icon fyne.Resource, tapped func()) *widget.Button {
	b := widget.NewButtonWithIcon(label, icon, tapped)
	b.Importance = widget.HighImportance
	return b
}

func (c *programCard) update(prog ProgramStatus) {
	c.prog = prog
	fill := ToneColor(prog.tone())
	c.dot.FillColor = fill
	c.dot.StrokeColor = fill
	if c.label.Text != prog.text() {
		c.label.SetText(prog.text())
	}
	// v1.5：圆点色与状态文字色同步随 tone 变化。
	c.labelTheme.fg = ToneTextColor(prog.tone())
	c.label.Refresh()
	if c.cmd.Text != prog.Cmd {
		c.cmd.SetText(prog.Cmd)
	}

	controls := ControlsFor(prog.state(), prog.URL != "")
	if !c.inited || controls != c.shown {
		c.applyControls(controls)
		c.shown = controls
		c.inited = true
	}

	c.dot.Refresh()
}

// applyControls 只渲染可见按钮：隐藏的按钮连同其前置/后置间隔一并移除，
// 剩余按钮靠 spacer 保持右对齐，按钮组总宽不超过 266px。
func (c *programCard) applyControls(controls Controls) {
	visible := [4]bool{controls.Start, controls.Stop, controls.Restart, controls.Open}
	objects := []fyne.CanvasObject{c.spacer}
	count := 0
	for i, on := range visible {
		if !on {
			continue
		}
		if count > 0 {
			objects = append(objects, c.gaps[count-1])
		}
		objects = append(objects, c.cells[i])
		count++
	}
	c.buttons.Objects = objects
	c.buttons.Refresh()
}

// setEnabled 仅用于全局按钮（主页/日志）的可用性控制。
func setEnabled(button *widget.Button, enabled bool) {
	if enabled {
		button.Enable()
	} else {
		button.Disable()
	}
}

// newInfoRow 创建信息区的一行：左侧标签 + 右侧普通文本框（可选中复制、去输入框框感）。
func newInfoRow(name string) (*widget.Entry, fyne.CanvasObject) {
	key := widget.NewLabel(name)
	value := widget.NewEntry()
	row := container.NewBorder(nil, nil, container.New(layout.NewGridWrapLayout(
		fyne.NewSize(idColW, rowH)), key), nil, plainField(value, nil))
	return value, row
}

// newNoteLabel 创建提示行：显式 rgb(110,110,110) / 11px（UI 规范 v1.3）。
func newNoteLabel() *canvas.Text {
	note := canvas.NewText("", NoteColor())
	note.TextSize = NoteFontSize()
	note.Alignment = fyne.TextAlignLeading
	return note
}
