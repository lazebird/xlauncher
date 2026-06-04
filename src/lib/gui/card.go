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

type statusStyle struct {
	dot  color.Color
	text string
}

var statusStyles = map[string]statusStyle{
	"starting": {dot: color.NRGBA{R: 255, G: 152, B: 0, A: 255}, text: "Starting"},
	"running":  {dot: color.NRGBA{R: 76, G: 175, B: 80, A: 255}, text: "Running"},
	"stopped":  {dot: color.NRGBA{R: 158, G: 158, B: 158, A: 255}, text: "Stopped"},
}

func statusStyleFor(s string) statusStyle {
	if st, ok := statusStyles[s]; ok {
		return st
	}
	return statusStyle{dot: color.NRGBA{R: 33, G: 150, B: 243, A: 255}, text: "Unknown"}
}

type programCard struct {
	id      string
	prog    ProgramStatus
	widget  fyne.CanvasObject
	dot     *canvas.Circle
	label   *widget.Label
	stop    *widget.Button
	restart *widget.Button
	openBtn *widget.Button
}

func newProgramCard(prog ProgramStatus, onStop func(string), onRestart func(string), onOpen func(string)) *programCard {
	title := widget.NewLabelWithStyle(prog.ID, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	cmdL := widget.NewLabel(prog.Cmd)
	cmdL.TextStyle = fyne.TextStyle{Monospace: true}

	st := statusStyleFor(prog.Status)
	dot := &canvas.Circle{
		FillColor:   st.dot,
		StrokeColor: st.dot,
		StrokeWidth: 0,
	}
	dot.Resize(fyne.NewSize(12, 12))

	label := widget.NewLabel(st.text)

	isRunning := prog.Status == "running"

	stop := widget.NewButtonWithIcon("Stop", theme.MediaStopIcon(), func() {
		if onStop != nil {
			onStop(prog.ID)
		}
	})
	if !isRunning {
		stop.Disable()
	}

	restart := widget.NewButtonWithIcon("Restart", theme.MediaReplayIcon(), func() {
		if onRestart != nil {
			onRestart(prog.ID)
		}
	})
	if !isRunning {
		restart.Disable()
	}

	openBtn := widget.NewButtonWithIcon("Open", theme.NavigateNextIcon(), func() {
		if onOpen != nil {
			onOpen(prog.ID)
		}
	})
	if prog.Port == 0 {
		openBtn.Disable()
	}

	top := container.NewHBox(dot, title, layout.NewSpacer())
	mid := container.NewHBox(cmdL, layout.NewSpacer(), label)
	btm := container.NewHBox(layout.NewSpacer(), openBtn, restart, stop)
	inner := container.NewBorder(top, nil, nil, nil, container.NewVBox(mid, btm))

	bg := canvas.NewRectangle(color.White)
	bg.CornerRadius = 8
	card := container.NewStack(bg, container.NewPadded(container.NewPadded(inner)))
	card = container.NewPadded(container.NewVBox(card))

	return &programCard{
		id:      prog.ID,
		prog:    prog,
		widget:  card,
		dot:     dot,
		label:   label,
		stop:    stop,
		restart: restart,
		openBtn: openBtn,
	}
}

func (c *programCard) updateStatus(s string) {
	st := statusStyleFor(s)
	c.dot.FillColor = st.dot
	c.label.SetText(st.text)
	c.dot.Refresh()
	if s == "running" {
		c.stop.Enable()
		c.restart.Enable()
	} else if s == "stopped" {
		c.stop.Disable()
		c.restart.Enable()
	} else {
		c.stop.Disable()
		c.restart.Disable()
	}
}
