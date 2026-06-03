package main

import (
	"image/color"

	"fyne.io/fyne/v2"
)

type xTheme struct{ parent fyne.Theme }

func newXTheme() fyne.Theme {
	return &xTheme{parent: fyne.CurrentApp().Settings().Theme()}
}

func (t *xTheme) Color(c fyne.ThemeColorName, v fyne.ThemeVariant) color.Color {
	return t.parent.Color(c, v)
}
func (t *xTheme) Font(s fyne.TextStyle) fyne.Resource     { return t.parent.Font(s) }
func (t *xTheme) Icon(n fyne.ThemeIconName) fyne.Resource  { return t.parent.Icon(n) }
func (t *xTheme) Size(n fyne.ThemeSizeName) float32        { return t.parent.Size(n) }
