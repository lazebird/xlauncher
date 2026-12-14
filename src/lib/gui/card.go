package gui

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"
)

// 程序行栅格常量（UI 规范 4.2，宽 600px）。
const (
	dotSlotW      float32 = 20
	idColW        float32 = 92
	cmdColW       float32 = 110
	btnW          float32 = 62
	btnGap        float32 = 6
	btnGroupW     float32 = 4*btnW + 3*btnGap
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

type programCard struct {
	prog   ProgramStatus
	widget fyne.CanvasObject
	dot    *canvas.Circle
	// v1.4：状态文本、命令行均为普通 widget.Entry（可选中、Ctrl+C 复制、
	// 单行超长时内建鼠标水平滚动/拖动查看完整内容），不再使用只读输入框。
	label   *widget.Entry
	cmd     *widget.Entry
	start   *widget.Button
	stop    *widget.Button
	restart *widget.Button
	open    *widget.Button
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

	// 命令行：普通文本框 + 等宽字体。Fyne 默认单行 Entry 在内容超宽时
	// 内建横向滚动，鼠标拖动可选中，Ctrl+C 可复制完整路径；无需 hover。
	cmd := widget.NewEntry()
	cmd.SetText(prog.Cmd)
	cmd.TextStyle = fyne.TextStyle{Monospace: true}

	tone := ToneColor(prog.tone())
	dot := &canvas.Circle{FillColor: tone, StrokeColor: tone, StrokeWidth: 0}
	dot.Resize(fyne.NewSize(12, 12))
	dotHolder := container.NewCenter(dot)

	// 状态文本：普通文本框，正常字体颜色，可选中复制。
	label := widget.NewEntry()
	label.SetText(prog.text())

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

	// 单行按钮只用文字（规范未要求图标），避免图标挤占 62px 导致「打开」被截断。
	start := widget.NewButton(LabelStart, dispatch(ActionStart, nil))
	stop := widget.NewButton(LabelStop, dispatch(ActionStop, cfg.OnStop))
	restart := widget.NewButton(LabelRestart, dispatch(ActionRestart, cfg.OnRestart))
	open := widget.NewButton(LabelOpen, dispatch(ActionOpen, cfg.OnOpen))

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
		fixedCol(cmdColW, cmd),
		fixedCol(statusColW, label),
		layout.NewSpacer(),
		buttonsRow,
	)

	bg := canvas.NewRectangle(color.NRGBA{R: rowBgShade, G: rowBgShade, B: rowBgShade, A: 255})
	card := container.NewStack(bg, row)

	c := &programCard{
		prog:    prog,
		widget:  card,
		dot:     dot,
		label:   label,
		cmd:     cmd,
		start:   start,
		stop:    stop,
		restart: restart,
		open:    open,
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

func (c *programCard) update(prog ProgramStatus) {
	c.prog = prog
	fill := ToneColor(prog.tone())
	c.dot.FillColor = fill
	c.dot.StrokeColor = fill
	if c.label.Text != prog.text() {
		c.label.SetText(prog.text())
	}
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

// newInfoRow 创建信息区的一行：左侧标签 + 右侧普通文本框（可选中复制）。
func newInfoRow(name string) (*widget.Entry, fyne.CanvasObject) {
	key := widget.NewLabel(name)
	value := widget.NewEntry()
	row := container.NewBorder(nil, nil, container.New(layout.NewGridWrapLayout(
		fyne.NewSize(idColW, rowH)), key), nil, value)
	return value, row
}

// newNoteLabel 创建提示行：显式 rgb(110,110,110) / 11px（UI 规范 v1.3）。
func newNoteLabel() *canvas.Text {
	note := canvas.NewText("", NoteColor())
	note.TextSize = NoteFontSize()
	note.Alignment = fyne.TextAlignLeading
	return note
}
