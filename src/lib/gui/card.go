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

// readOnlyEntry 只读可选中的文本框。保持 Enabled 以使用正常字体颜色，
// 屏蔽编辑类输入（字符/退格/删除/剪贴板写入），放行光标移动与复制/全选。
type readOnlyEntry struct {
	widget.Entry
}

func newReadOnlyEntry() *readOnlyEntry {
	e := &readOnlyEntry{}
	e.ExtendBaseWidget(e)
	e.Wrapping = fyne.TextWrapOff
	return e
}

// MinSize 返回固定小尺寸：状态文本在固定宽度的栅格列中渲染，
// 同时避免 Entry.MinSize 内部再次 ExtendBaseWidget(e) 覆盖扩展类型。
func (e *readOnlyEntry) MinSize() fyne.Size { return fyne.NewSize(1, rowH) }

// TypedRune 吞掉字符输入，保持内容只读。
func (e *readOnlyEntry) TypedRune(r rune) {}

// TypedKey 只放行光标移动/选择类按键，拦截退格与删除。
func (e *readOnlyEntry) TypedKey(key *fyne.KeyEvent) {
	switch key.Name {
	case fyne.KeyLeft, fyne.KeyRight, fyne.KeyUp, fyne.KeyDown,
		fyne.KeyHome, fyne.KeyEnd, fyne.KeyPageUp, fyne.KeyPageDown,
		fyne.KeyReturn, fyne.KeyEnter, fyne.KeyTab:
		e.Entry.TypedKey(key)
	}
}

// TypedShortcut 只放行复制与全选，拦截剪切/粘贴/撤销/重做。
func (e *readOnlyEntry) TypedShortcut(shortcut fyne.Shortcut) {
	switch shortcut.(type) {
	case *fyne.ShortcutCopy, *fyne.ShortcutSelectAll:
		e.Entry.TypedShortcut(shortcut)
	}
}

// TappedSecondary 屏蔽右键菜单，避免从菜单粘贴修改只读内容。
func (e *readOnlyEntry) TappedSecondary(pe *fyne.PointEvent) {}

type programCard struct {
	prog    ProgramStatus
	widget  fyne.CanvasObject
	dot     *canvas.Circle
	label   *readOnlyEntry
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
	cmdL := widget.NewLabel(prog.Cmd)
	cmdL.TextStyle = fyne.TextStyle{Monospace: true}
	cmdL.Truncation = fyne.TextTruncateEllipsis

	tone := ToneColor(prog.tone())
	dot := &canvas.Circle{FillColor: tone, StrokeColor: tone, StrokeWidth: 0}
	dot.Resize(fyne.NewSize(12, 12))
	dotHolder := container.NewCenter(dot)

	// 状态文本用只读 Entry：可选中复制，且保持正常字体颜色（不灰白）。
	label := newReadOnlyEntry()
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
		fixedCol(cmdColW, cmdL),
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

// newInfoRow 创建信息区的一行：左侧标签 + 右侧只读可选中值。
func newInfoRow(name string) (*readOnlyEntry, fyne.CanvasObject) {
	key := widget.NewLabel(name)
	value := newReadOnlyEntry()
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
