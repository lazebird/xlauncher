package gui

import (
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
)

func TestGlobalButtonsShowOnlyWhenConfigured(t *testing.T) {
	_ = test.NewApp()
	home := widget.NewButton(LabelHome, nil)
	logs := widget.NewButton(LabelLogs, nil)
	g := &GUI{homeBtn: home, logBtn: logs, homeShown: true, logShown: true}

	cases := []struct {
		name               string
		homepage, logDir   string
		wantHome, wantLogs bool
	}{
		{"两者都未配置", "", "", false, false},
		{"仅主页", "http://127.0.0.1:4040", "", true, false},
		{"两者都配置", "http://127.0.0.1:4040", "/tmp/log", true, true},
		{"配置被清空", "", "/tmp/log", false, true},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			g.applyGlobalVisibility(tt.homepage, tt.logDir)
			if got := home.Visible(); got != tt.wantHome {
				t.Errorf("主页可见 = %v，期望 %v", got, tt.wantHome)
			}
			if got := logs.Visible(); got != tt.wantLogs {
				t.Errorf("日志可见 = %v，期望 %v", got, tt.wantLogs)
			}
		})
	}
}

func TestHiddenGlobalButtonsDoNotOccupyBar(t *testing.T) {
	_ = test.NewApp()
	home := widget.NewButton(LabelHome, nil)
	logs := widget.NewButton(LabelLogs, nil)
	quit := widget.NewButton(LabelQuit, nil)
	bar := container.NewHBox(home, logs, layout.NewSpacer(), quit)
	spacer := bar.Objects[2]
	g := &GUI{homeBtn: home, logBtn: logs, actionBar: bar, homeShown: true, logShown: true}

	g.applyGlobalVisibility("http://x", "/tmp/log")
	bar.Resize(fyne.NewSize(600, 32))
	if got := quit.Position().X + quit.Size().Width; got != 600 {
		t.Fatalf("三按钮时退出右边缘 = %v，期望贴右 600", got)
	}
	fullSpacer := spacer.Size().Width

	// 配置清空后应通过 Refresh 重排：隐藏按钮不占宽，退出仍贴右。
	g.applyGlobalVisibility("", "")
	bar.Resize(fyne.NewSize(600, 32))
	if got := quit.Position().X + quit.Size().Width; got != 600 {
		t.Errorf("隐藏主页/日志后退出右边缘 = %v，期望仍贴右 600", got)
	}
	if got := spacer.Size().Width; got <= fullSpacer {
		t.Errorf("隐藏后弹性间隔 = %v，应大于三按钮时的 %v（不占位）", got, fullSpacer)
	}
}
