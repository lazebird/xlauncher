package gui

import (
	"image/color"

	"fyne.io/fyne/v2"
	"github.com/lazebird/xlauncher/src/lib/config"
)

var (
	statusGreen  = color.NRGBA{R: 76, G: 175, B: 80, A: 255}
	statusRed    = color.NRGBA{R: 244, G: 67, B: 54, A: 255}
	statusOrange = color.NRGBA{R: 255, G: 152, B: 0, A: 255}
	statusGray   = color.NRGBA{R: 158, G: 158, B: 158, A: 255}
	statusBlue   = color.NRGBA{R: 33, G: 150, B: 243, A: 255}
)

type statusStyle struct {
	dot  color.Color
	text string
}

func statusStyleFor(s config.ProcessStatus) statusStyle {
	switch s {
	case config.StatusStarting:
		return statusStyle{dot: statusOrange, text: "Starting"}
	case config.StatusRunning:
		return statusStyle{dot: statusGreen, text: "Running"}
	case config.StatusStopped:
		return statusStyle{dot: statusGray, text: "Stopped"}
	case config.StatusError:
		return statusStyle{dot: statusRed, text: "Error"}
	case config.StatusRestarting:
		return statusStyle{dot: statusOrange, text: "Restarting"}
	default:
		return statusStyle{dot: statusBlue, text: "Unknown"}
	}
}

type xTheme struct {
	parent fyne.Theme
}

func newXTheme() fyne.Theme {
	return &xTheme{parent: fyne.CurrentApp().Settings().Theme()}
}

func (t *xTheme) Color(c fyne.ThemeColorName, v fyne.ThemeVariant) color.Color {
	return t.parent.Color(c, v)
}

func (t *xTheme) Font(style fyne.TextStyle) fyne.Resource {
	return t.parent.Font(style)
}

func (t *xTheme) Icon(name fyne.ThemeIconName) fyne.Resource {
	return t.parent.Icon(name)
}

func (t *xTheme) Size(name fyne.ThemeSizeName) float32 {
	return t.parent.Size(name)
}
