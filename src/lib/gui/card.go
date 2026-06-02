package gui

import (
	"fmt"
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	"github.com/lazebird/xlauncher/src/lib/config"
)

type programCard struct {
	id       string
	prog     config.ProgramDef
	widget   fyne.CanvasObject
	dot      *canvas.Circle
	statusL  *widget.Label
	stopBtn  *widget.Button
	onStop   func(id string)
}

func newProgramCard(prog config.ProgramDef, onStop func(string)) *programCard {
	title := widget.NewLabelWithStyle(prog.ID, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	var portStr string
	if prog.Port > 0 {
		portStr = fmt.Sprintf("Port: %d", prog.Port)
	} else {
		portStr = "No port"
	}
	portL := widget.NewLabel(portStr)
	portL.TextStyle = fyne.TextStyle{Italic: true}

	cmdL := widget.NewLabel(prog.Cmd)
	cmdL.TextStyle = fyne.TextStyle{Monospace: true}

	st := statusStyleFor(config.StatusUnknown)
	dot := &canvas.Circle{
		FillColor:   st.dot,
		StrokeColor: st.dot,
		StrokeWidth: 0,
	}
	dot.Resize(fyne.NewSize(12, 12))

	statusL := widget.NewLabel(st.text)

	stopBtn := widget.NewButtonWithIcon("Stop", theme.MediaStopIcon(), func() {
		if onStop != nil {
			onStop(prog.ID)
		}
	})

	topRow := container.NewHBox(
		dot,
		title,
		layout.NewSpacer(),
		portL,
	)

	infoRow := container.NewHBox(cmdL, layout.NewSpacer(), statusL)

	btnRow := container.NewHBox(
		layout.NewSpacer(),
		stopBtn,
	)

	content := container.NewBorder(
		topRow,
		nil,
		nil,
		nil,
		container.NewVBox(infoRow, btnRow),
	)

	bg := canvas.NewRectangle(color.White)
	bg.CornerRadius = 8

	card := container.NewBorder(nil, nil, nil, nil, container.NewStack(bg, container.NewPadded(container.NewPadded(content))))
	card = container.NewPadded(container.NewVBox(card))

	return &programCard{
		id:      prog.ID,
		prog:    prog,
		widget:  card,
		dot:     dot,
		statusL: statusL,
		stopBtn: stopBtn,
		onStop:  onStop,
	}
}

func (c *programCard) updateStatus(s config.ProcessStatus) {
	st := statusStyleFor(s)
	c.dot.FillColor = st.dot
	c.statusL.SetText(st.text)
	c.dot.Refresh()
	// Enable the Stop button only when the process is running.
	c.setStoppable(s == config.StatusRunning)
}

func (c *programCard) setStoppable(v bool) {
	if v {
		c.stopBtn.Enable()
	} else {
		c.stopBtn.Disable()
	}
}


