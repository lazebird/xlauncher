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

type programCard struct {
	prog    ProgramStatus
	widget  fyne.CanvasObject
	dot     *canvas.Circle
	label   *widget.Label
	detail  *widget.Label
	start   *widget.Button
	stop    *widget.Button
	restart *widget.Button
	open    *widget.Button
}

func newProgramCard(prog ProgramStatus, cfg Config) *programCard {
	title := widget.NewLabelWithStyle(prog.ID, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	cmdL := widget.NewLabel(prog.Cmd)
	cmdL.TextStyle = fyne.TextStyle{Monospace: true}

	tone := ToneColor(prog.tone())
	dot := &canvas.Circle{FillColor: tone, StrokeColor: tone, StrokeWidth: 0}
	dot.Resize(fyne.NewSize(12, 12))
	label := widget.NewLabel(prog.text())
	detail := widget.NewLabel(prog.Detail)
	detail.TextStyle = fyne.TextStyle{Italic: true}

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

	// 单行栅格与 main 分支 UI_SPEC 4.2 对齐：圆点 → ID → 命令行 → 状态文本 → 按钮组。
	top := container.NewHBox(dot, title, cmdL, layout.NewSpacer(), label)
	btm := container.NewHBox(layout.NewSpacer(), start, stop, restart, open)
	inner := container.NewVBox(top, detail, btm)

	bg := canvas.NewRectangle(color.White)
	bg.CornerRadius = 8
	card := container.NewStack(bg, container.NewPadded(inner))
	card = container.NewPadded(card)

	c := &programCard{
		prog:    prog,
		widget:  card,
		dot:     dot,
		label:   label,
		detail:  detail,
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
	c.label.SetText(prog.text())
	c.detail.SetText(prog.Detail)

	controls := ControlsFor(prog.state(), prog.URL != "")
	setEnabled(c.start, controls.Start)
	setEnabled(c.stop, controls.Stop)
	setEnabled(c.restart, controls.Restart)
	setEnabled(c.open, controls.Open)

	c.dot.Refresh()
}

func setEnabled(button *widget.Button, enabled bool) {
	if enabled {
		button.Enable()
	} else {
		button.Disable()
	}
}
