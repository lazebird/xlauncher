package gui

import (
	"image/color"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// v1.5：纯文本观感要求边框尺寸归零。仅把边框色透明是不够的——Fyne 的
// Entry 仍按 InputBorder 尺寸绘制并预留文本 inset，聚焦时还会用 Primary 重绘。
// v1.6：无框 Button 不能拖选，点击必须把完整值写入剪贴板（含被截断的命令行）。
func TestPlainTextClickCopiesFullValue(t *testing.T) {
	a := test.NewApp()
	fullCmd := "/usr/bin/node /opt/app/server.js --port 4040"
	card := newProgramCard(ProgramStatus{
		ID: "node-service", Cmd: fullCmd, State: "running",
	}, Config{})

	test.Tap(card.cmd)
	if got := a.Clipboard().Content(); got != fullCmd {
		t.Fatalf("命令行点击复制 = %q，期望完整值 %q", got, fullCmd)
	}
	test.Tap(card.label)
	if got := a.Clipboard().Content(); got != "运行中" {
		t.Fatalf("状态点击复制 = %q，期望 运行中", got)
	}

	value, row := newInfoRow("补充信息", "detail full value")
	_ = row
	test.Tap(value)
	if got := a.Clipboard().Content(); got != "detail full value" {
		t.Fatalf("补充信息点击复制 = %q", got)
	}
}

// 提示行保留 canvas.Text 的灰色 11px 左对齐外观，但叠层可点击复制。
func TestNoteClickCopiesFullValue(t *testing.T) {
	a := test.NewApp()
	note, content := newNoteLabel()
	note.Text = "点击文本可复制完整内容"
	stack, ok := content.(*fyne.Container)
	if !ok {
		t.Fatalf("提示行渲染容器 = %T，期望 *fyne.Container", content)
	}
	var overlay *clickableText
	for _, obj := range stack.Objects {
		if c, isOverlay := obj.(*clickableText); isOverlay {
			overlay = c
		}
	}
	if overlay == nil {
		t.Fatal("提示行缺少透明点击层")
	}
	test.Tap(overlay)
	if got := a.Clipboard().Content(); got != "点击文本可复制完整内容" {
		t.Fatalf("提示行点击复制 = %q", got)
	}
}

// 系统通知可能被屏蔽，界面内必须短暂显示「已复制 ✓」再恢复原值。
func TestFlashCopiedShowsFeedbackAndRestores(t *testing.T) {
	_ = test.NewApp()
	button := widget.NewButton("运行中", nil)
	flashCopied(button, "运行中")
	if button.Text != "已复制 ✓" {
		t.Fatalf("点击后文本 = %q，期望 已复制 ✓", button.Text)
	}
	time.Sleep(700 * time.Millisecond)
	if button.Text != "运行中" {
		t.Fatalf("反馈结束后文本 = %q，期望 运行中", button.Text)
	}
}

func TestPlainFieldThemeHasZeroInputBorder(t *testing.T) {
	th := &plainFieldTheme{parent: theme.LightTheme()}
	if got := th.Size(theme.SizeNameInputBorder); got != 0 {
		t.Fatalf("InputBorder 尺寸 = %v，期望 0", got)
	}
	// 其他尺寸沿用父主题，避免影响行高/内边距约定。
	if got, want := th.Size(theme.SizeNameText), theme.LightTheme().Size(theme.SizeNameText); got != want {
		t.Fatalf("Text 尺寸 = %v，期望沿用父主题 %v", got, want)
	}
}

func TestPlainFieldThemeHidesEveryBorderState(t *testing.T) {
	th := &plainFieldTheme{parent: theme.LightTheme()}
	borders := []struct {
		name fyne.ThemeColorName
		desc string
		want color.Color
	}{
		{theme.ColorNameInputBackground, "底色", color.NRGBA{R: rowBgShade, G: rowBgShade, B: rowBgShade, A: 255}},
		{theme.ColorNameInputBorder, "常规边框", color.NRGBA{R: rowBgShade, G: rowBgShade, B: rowBgShade, A: 255}},
		{theme.ColorNamePrimary, "聚焦边框", color.Transparent},
		{theme.ColorNameError, "校验边框", color.Transparent},
	}
	for _, b := range borders {
		if got := th.Color(b.name, theme.VariantLight); got != b.want {
			t.Errorf("%s(%s) = %v，期望 %v", b.desc, b.name, got, b.want)
		}
	}
}

func TestPlainFieldThemeStatusForegroundOverride(t *testing.T) {
	want := color.NRGBA{R: 27, G: 94, B: 32, A: 255}
	th := &plainFieldTheme{parent: theme.LightTheme(), fg: want}
	if got := th.Color(theme.ColorNameForeground, theme.VariantLight); got != want {
		t.Fatalf("状态前景色 = %v，期望 %v", got, want)
	}
	plain := &plainFieldTheme{parent: theme.LightTheme()}
	if got := plain.Color(theme.ColorNameForeground, theme.VariantLight); got != theme.LightTheme().Color(theme.ColorNameForeground, theme.VariantLight) {
		t.Fatalf("未指定前景色时应沿用父主题，实际 %v", got)
	}
}

// 应用级兜底：renderer 在 ThemeOverride 之前创建，需从应用主题源头去掉输入框
// 下划线；同时不能影响 HighImportance 按钮的实心底色。
func TestAppThemeRemovesInputBorderWithoutTouchingButtons(t *testing.T) {
	th := &xTheme{parent: theme.LightTheme()}
	if got := th.Size(theme.SizeNameInputBorder); got != 0 {
		t.Fatalf("应用主题 InputBorder 尺寸 = %v，期望 0", got)
	}
	rowBg := color.NRGBA{R: rowBgShade, G: rowBgShade, B: rowBgShade, A: 255}
	for _, name := range []fyne.ThemeColorName{theme.ColorNameInputBorder, theme.ColorNameInputBackground} {
		if got := th.Color(name, theme.VariantLight); got != rowBg {
			t.Errorf("应用主题 %s = %v，期望行背景色 %v", name, got, rowBg)
		}
	}
	if got := th.Color(theme.ColorNamePrimary, theme.VariantLight); got == color.Transparent {
		t.Error("Primary 不得透明，否则按钮失去 HighImportance 实心底色")
	}
	if got, want := th.Size(theme.SizeNameText), theme.LightTheme().Size(theme.SizeNameText); got != want {
		t.Errorf("非边框尺寸应沿用父主题：%v != %v", got, want)
	}
}

// 集成断言：Entry 真正读到的主题就是覆盖后的主题（Fyne 2.5+ 的 widget theme 机制）。
func TestEntryUsesPlainFieldTheme(t *testing.T) {
	_ = test.NewApp()
	entry := widget.NewEntry()
	_ = container.NewThemeOverride(entry, &plainFieldTheme{parent: theme.LightTheme()})
	if got := entry.Theme().Size(theme.SizeNameInputBorder); got != 0 {
		t.Fatalf("Entry 边框尺寸 = %v，期望 0", got)
	}
	if got := entry.Theme().Color(theme.ColorNamePrimary, theme.VariantLight); got != color.Transparent {
		t.Fatalf("Entry 聚焦边框色 = %v，期望透明", got)
	}
}
