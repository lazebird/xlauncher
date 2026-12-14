package gui

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
)

type xTheme struct{ parent fyne.Theme }

func newXTheme() fyne.Theme {
	return &xTheme{parent: fyne.CurrentApp().Settings().Theme()}
}

// Color 在应用级去掉输入框底色和边框。仅靠每行 Entry 的 ThemeOverride 不够：
// Entry 的 renderer 在容器包裹之前就已按应用主题创建，边框描边宽度由 Layout
// 缓存，Override 后的 Refresh 只更新颜色、不会重新布局，视觉上仍残留下划线。
// 这里从源头把输入控件边框去掉；ColorNamePrimary 保持原样，按钮的
// HighImportance 实心底色不受影响。
func (t *xTheme) Color(c fyne.ThemeColorName, v fyne.ThemeVariant) color.Color {
	switch c {
	case theme.ColorNameInputBackground, theme.ColorNameInputBorder:
		// 用行背景色而非 color.Transparent：Fyne 的 canvas.Rectangle 描边对
		// Transparent 会退化成暗色抗锯齿边，视觉上仍留下输入框下划线。
		return color.NRGBA{R: rowBgShade, G: rowBgShade, B: rowBgShade, A: 255}
	}
	return t.parent.Color(c, v)
}

func (t *xTheme) Font(s fyne.TextStyle) fyne.Resource     { return t.parent.Font(s) }
func (t *xTheme) Icon(n fyne.ThemeIconName) fyne.Resource { return t.parent.Icon(n) }

// Size 把应用级输入框边框宽度归零：Fyne 的 Entry 仍按此尺寸绘制下划线并预留
// 文本 inset，仅透明化颜色在聚焦态会被 Primary 重绘。归零后文本贴合行背景，
// Entry 依然可编辑、可选中、Ctrl+C 复制（UI 规范 v1.5 纯文本观感）。
func (t *xTheme) Size(n fyne.ThemeSizeName) float32 {
	if n == theme.SizeNameInputBorder {
		return 0
	}
	return t.parent.Size(n)
}
