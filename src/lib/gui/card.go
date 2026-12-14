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
	btnW          float32 = 62
	btnGap        float32 = 6
	btnGroupW     float32 = 4*btnW + 3*btnGap
	rowH          float32 = 30
	rowGap        float32 = 8
	rowBgShade            = 248
	noteGrayShade         = 110
	noteFontSize  float32 = 11
)

// UI 规范 v1.2：提示行显式 rgb(110,110,110) / 11px，不依赖主题默认值。
func NoteColor() color.NRGBA {
	return color.NRGBA{R: noteGrayShade, G: noteGrayShade, B: noteGrayShade, A: 255}
}

func NoteFontSize() float32 { return noteFontSize }

// RowGap 返回程序行显式间距（UI 规范 4.2：8px，不依赖主题 padding）。
func RowGap() float32 { return rowGap }

type programCard struct {
	prog    ProgramStatus
	widget  fyne.CanvasObject
	dot     *canvas.Circle
	label   *widget.Entry
	start   *widget.Button
	stop    *widget.Button
	restart *widget.Button
	open    *widget.Button
	shown   Controls
	inited  bool
}

// fixedCol 把控件放进固定宽度的格子，保证栅格列宽不随内容变化。
func fixedCol(w float32, obj fyne.CanvasObject) fyne.CanvasObject {
	return container.New(layout.NewGridWrapLayout(fyne.NewSize(w, rowH)), obj)
}

// fixedGap 生成固定宽度的间隔控件。
func fixedGap(w float32) fyne.CanvasObject {
	sp := canvas.NewRectangle(color.Transparent)
	sp.SetMinSize(fyne.NewSize(w, rowH))
	return sp
}

func newProgramCard(prog ProgramStatus, cfg Config) *programCard {
	title := widget.NewLabelWithStyle(prog.ID, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	title.Truncation = fyne.TextTruncateEllipsis
	cmdL := widget.NewLabel(prog.Cmd)
	cmdL.TextStyle = fyne.TextStyle{Monospace: true}
	cmdL.Truncation = fyne.TextTruncateEllipsis

	tone := ToneColor(prog.tone())
	dot := &canvas.Circle{FillColor: tone, StrokeColor: tone, StrokeWidth: 0}
	dot.Resize(fyne.NewSize(12, 12))
	dotHolder := container.NewCenter(dot)

	// 状态文本用只读 Entry，保证可选中复制（Ctrl+C）；去除边框融入行背景。
	label := widget.NewEntry()
	label.SetText(prog.text())
	label.Disable()
	label.TextStyle = fyne.TextStyle{}
	label.Resize(fyne.NewSize(160, rowH))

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

	start := widget.NewButtonWithIcon(LabelStart, theme.MediaPlayIcon(), dispatch(ActionStart, nil))
	stop := widget.NewButtonWithIcon(LabelStop, theme.MediaStopIcon(), dispatch(ActionStop, cfg.OnStop))
	restart := widget.NewButtonWithIcon(LabelRestart, theme.MediaReplayIcon(), dispatch(ActionRestart, cfg.OnRestart))
	open := widget.NewButtonWithIcon(LabelOpen, theme.NavigateNextIcon(), dispatch(ActionOpen, cfg.OnOpen))

	// 按钮组：4×62 + 3×6，顺序固定 启动→停止→重启→打开。
	buttons := container.NewHBox(
		fixedCol(btnW, start), fixedGap(btnGap),
		fixedCol(btnW, stop), fixedGap(btnGap),
		fixedCol(btnW, restart), fixedGap(btnGap),
		fixedCol(btnW, open),
	)
	buttonsRow := container.New(layout.NewGridWrapLayout(fyne.NewSize(btnGroupW, rowH)), buttons)

	// 单行栅格：圆点 → ID → 命令行 → 状态文本（弹性）→ 按钮组。
	row := container.NewHBox(
		fixedCol(dotSlotW, dotHolder),
		fixedCol(idColW, title),
		fixedCol(cmdColW, cmdL),
		label,
		layout.NewSpacer(),
		buttonsRow,
	)

	bg := canvas.NewRectangle(color.NRGBA{R: rowBgShade, G: rowBgShade, B: rowBgShade, A: 255})
	card := container.NewStack(bg, container.NewPadded(row))

	c := &programCard{
		prog:    prog,
		widget:  card,
		dot:     dot,
		label:   label,
		start:   start,
		stop:    stop,
		restart: restart,
		open:    open,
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

	controls := ControlsFor(prog.state(), prog.URL != "")
	if !c.inited || controls != c.shown {
		setEnabled(c.start, controls.Start)
		setEnabled(c.stop, controls.Stop)
		setEnabled(c.restart, controls.Restart)
		setEnabled(c.open, controls.Open)
		c.shown = controls
		c.inited = true
	}

	c.dot.Refresh()
}

func setEnabled(button *widget.Button, enabled bool) {
	if enabled {
		button.Enable()
	} else {
		button.Disable()
	}
}

// newInfoRow 创建信息区的一行：左侧标签 + 右侧只读可选中值。
func newInfoRow(name string) (*widget.Entry, fyne.CanvasObject) {
	key := widget.NewLabel(name)
	value := widget.NewEntry()
	value.Disable()
	value.Wrapping = fyne.TextWrapOff
	row := container.NewBorder(nil, nil, container.New(layout.NewGridWrapLayout(
		fyne.NewSize(idColW, rowH)), key), nil, value)
	return value, row
}

// newNoteLabel 创建提示行：显式 rgb(110,110,110) / 11px（UI 规范 v1.2）。
// 用 canvas.Text 而非 widget.Label，避免依赖主题的 LowImportance 颜色与默认字号。
func newNoteLabel() *canvas.Text {
	note := canvas.NewText("", NoteColor())
	note.TextSize = NoteFontSize()
	note.Alignment = fyne.TextAlignLeading
	return note
}
