package gui

import (
	"image/color"
	"time"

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
	cmdMaxRunes           = 14 // 110px 列宽内可容纳的命令行字符数（等宽字体）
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

// copyToClipboard 把整行文本写入剪贴板，并发系统通知给出可见反馈。
// v1.6 改为 LowImportance Button 后文本无法拖选，点击复制必须让用户明确感知，
// 否则看起来就像「完全不能复制」。通知标题固定、内容为被复制的完整值。
func copyToClipboard(text string) {
	if text == "" {
		return
	}
	a := fyne.CurrentApp()
	if a == nil {
		return
	}
	a.Clipboard().SetContent(text)
	a.SendNotification(fyne.NewNotification("已复制", text))
}

// flashCopied 在纯文本按钮上短暂显示复制反馈，然后恢复原值。
// 系统通知可能被桌面环境屏蔽，界面内反馈确保用户明确知道点击已生效。
func flashCopied(button *widget.Button, original string) {
	button.SetText("已复制 ✓")
	time.AfterFunc(600*time.Millisecond, func() {
		fyne.Do(func() { button.SetText(original) })
	})
}

// clipRunes 按字符数截断并加省略号，避免纯文本按钮的长内容溢出到相邻列。
func clipRunes(s string, max int) string {
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	return string(runes[:max-1]) + "…"
}

// normalTextColor 是命令行/补充信息的固定前景色。不跟随系统明暗主题，
// 避免暗色主题下白色文字落在浅色行背景上不可见（UI 规范：正常字体色）。
func normalTextColor() color.Color {
	return color.NRGBA{R: 33, G: 33, B: 33, A: 255}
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
	// InputBackground/InputBorder 是常规边框；Primary 是聚焦时的边框色，
	// Error 是校验态边框色。四者全部透明，确保任何交互态都不出现输入框轮廓。
	case theme.ColorNameInputBackground, theme.ColorNameInputBorder:
		return color.NRGBA{R: rowBgShade, G: rowBgShade, B: rowBgShade, A: 255}
	case theme.ColorNamePrimary, theme.ColorNameError:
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

// Size 把 InputBorder 归零。Fyne 的 Entry 仍会按该尺寸绘制 1px 边框并预留文本
// inset：仅把边框色设为透明在聚焦/校验态会被 Primary/Error 覆盖，且残留内边距
// 让文本看起来像在框内。归零后边框不可见、文本贴合行背景，仍是可选中复制的
// 普通 Entry（UI 规范 v1.5「纯文本观感」）。
func (t *plainFieldTheme) Size(n fyne.ThemeSizeName) float32 {
	if n == theme.SizeNameInputBorder {
		return 0
	}
	return t.parent.Size(n)
}

type programCard struct {
	prog   ProgramStatus
	widget fyne.CanvasObject
	dot    *canvas.Circle
	// v1.6：状态文本、命令行改用 LowImportance Button——Fyne 的 Entry 无论
	// 如何覆盖主题都会残留输入框下划线；LowImportance Button 是无框纯文本
	// 外观，点击即把整行文本放入剪贴板，仍满足复制诉求。状态色由 ThemeOverride
	// 的 Foreground 覆盖实现。
	label      *widget.Button
	labelTheme *plainFieldTheme
	cmd        *widget.Button
	cmdFull    string // 完整命令行；显示值截断，点击复制完整文本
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

	// 命令行：LowImportance Button 呈无框纯文本，左对齐、点击复制整行路径。
	// 不用 widget.Entry：Fyne 的 Entry 即使覆盖主题仍会缓存并绘制输入框下划线。
	cmd := widget.NewButton(clipRunes(prog.Cmd, cmdMaxRunes), nil)
	cmd.Importance = widget.LowImportance
	cmd.Alignment = widget.ButtonAlignLeading
	cmdField := container.NewThemeOverride(fixedCol(cmdColW, cmd), newPlainFieldTheme(normalTextColor()))

	tone := ToneColor(prog.tone())
	dot := &canvas.Circle{FillColor: tone, StrokeColor: tone, StrokeWidth: 0}
	dot.Resize(fyne.NewSize(12, 12))
	dotHolder := container.NewCenter(dot)

	// 状态文本：LowImportance Button 纯文本 + 按 tone 文字色着色（v1.5）。
	label := widget.NewButton(prog.text(), nil)
	label.Importance = widget.LowImportance
	label.Alignment = widget.ButtonAlignLeading
	labelTheme := newPlainFieldTheme(ToneTextColor(prog.tone()))
	labelField := container.NewThemeOverride(fixedCol(statusColW, label), labelTheme)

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
		cmdField,
		labelField,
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
		cmdFull:    prog.Cmd,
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
	// 点击纯文本即复制整行内容（替代旧 Entry 的选中 + Ctrl+C）。
	cmd.OnTapped = func() {
		shown := c.cmd.Text
		copyToClipboard(c.cmdFull)
		flashCopied(c.cmd, shown)
	}
	label.OnTapped = func() {
		text := c.label.Text
		copyToClipboard(text)
		flashCopied(c.label, text)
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
	c.cmdFull = prog.Cmd
	shownCmd := clipRunes(prog.Cmd, cmdMaxRunes)
	if c.cmd.Text != shownCmd {
		c.cmd.SetText(shownCmd)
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

// newInfoRow 创建信息区的一行：左侧标签 + 右侧无框纯文本（点击复制）。
func newInfoRow(name string, initial string) (*widget.Button, fyne.CanvasObject) {
	key := widget.NewLabel(name)
	value := widget.NewButton(initial, nil)
	value.Importance = widget.LowImportance
	value.Alignment = widget.ButtonAlignLeading
	value.OnTapped = func() {
		text := value.Text
		copyToClipboard(text)
		flashCopied(value, text)
	}
	keyCell := container.New(layout.NewGridWrapLayout(fyne.NewSize(idColW, rowH)), key)
	row := container.NewThemeOverride(
		container.NewBorder(nil, nil, keyCell, nil, value),
		newPlainFieldTheme(normalTextColor()),
	)
	return value, row
}

// clickableText 在已有 canvas.Text 上叠加透明点击区，不改动灰色 11px 左对齐外观，
// 让提示行也能点击复制整行内容（与路径/状态/补充信息交互一致）。
type clickableText struct {
	widget.BaseWidget
	onTapped func()
}

func newClickableText(cb func()) *clickableText {
	c := &clickableText{onTapped: cb}
	c.ExtendBaseWidget(c)
	return c
}

func (c *clickableText) Tapped(_ *fyne.PointEvent) {
	if c.onTapped != nil {
		c.onTapped()
	}
}

func (c *clickableText) CreateRenderer() fyne.WidgetRenderer {
	return &clickableTextRenderer{bg: canvas.NewRectangle(color.Transparent)}
}

type clickableTextRenderer struct{ bg *canvas.Rectangle }

func (r *clickableTextRenderer) Layout(size fyne.Size) { r.bg.Resize(size) }
func (r *clickableTextRenderer) MinSize() fyne.Size    { return fyne.NewSize(1, 1) }
func (r *clickableTextRenderer) Refresh()              {}
func (r *clickableTextRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{r.bg}
}
func (r *clickableTextRenderer) Destroy() {}

// newNoteLabel 创建提示行：显式 rgb(110,110,110) / 11px（UI 规范 v1.3），
// 并叠加透明点击区支持点击复制。返回 (文本对象, 用于渲染的 Stack 容器)。
func newNoteLabel() (*canvas.Text, fyne.CanvasObject) {
	note := canvas.NewText("", NoteColor())
	note.TextSize = NoteFontSize()
	note.Alignment = fyne.TextAlignLeading
	overlay := newClickableText(func() {
		text := note.Text
		if text == "" {
			return
		}
		copyToClipboard(text)
		note.Text = "已复制 ✓"
		note.Refresh()
		time.AfterFunc(600*time.Millisecond, func() {
			fyne.Do(func() {
				note.Text = text
				note.Refresh()
			})
		})
	})
	return note, container.NewStack(note, overlay)
}
