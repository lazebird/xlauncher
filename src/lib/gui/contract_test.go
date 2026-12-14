package gui

import (
	"testing"

	"fyne.io/fyne/v2"
)

func TestControlsFollowContract(t *testing.T) {
	tests := []struct {
		state  string
		hasURL bool
		want   Controls
	}{
		{StateStarting, true, Controls{Stop: true, Open: true}},
		{StateRunning, false, Controls{Stop: true, Restart: true}},
		{StateStopping, true, Controls{Open: true}},
		{StateStopped, false, Controls{Start: true}},
		{StateFailed, true, Controls{Start: true, Open: true}},
	}
	for _, tt := range tests {
		if got := ControlsFor(tt.state, tt.hasURL); got != tt.want {
			t.Errorf("ControlsFor(%q, %v) = %+v, want %+v", tt.state, tt.hasURL, got, tt.want)
		}
	}
}

func TestStateToneAndText(t *testing.T) {
	cases := map[string]struct{ tone, text string }{
		StateStarting: {ToneWarn, TextStarting},
		StateRunning:  {ToneOK, TextRunning},
		StateStopping: {ToneWarn, TextStopping},
		StateStopped:  {ToneIdle, TextStopped},
		StateFailed:   {ToneFail, TextFailed},
	}
	for state, want := range cases {
		if got := StateTone(state); got != want.tone {
			t.Errorf("StateTone(%q) = %q, want %q", state, got, want.tone)
		}
		if got := StateText(state); got != want.text {
			t.Errorf("StateText(%q) = %q, want %q", state, got, want.text)
		}
	}
}

func TestUnknownStateFallsBackToStopped(t *testing.T) {
	if got := ResolveState("unknown"); got != StateStopped {
		t.Errorf("ResolveState(unknown) = %q, want %q", got, StateStopped)
	}
	if got := StateText("unknown"); got != TextStopped {
		t.Errorf("StateText(unknown) = %q, want %q", got, TextStopped)
	}
}

func TestPaletteMatchesSpec(t *testing.T) {
	if got := ToneColor(ToneOK); got.R != 76 || got.G != 175 || got.B != 80 {
		t.Errorf("ok color = %+v", got)
	}
	if got := ToneColor(ToneFail); got.R != 176 || got.G != 0 || got.B != 32 {
		t.Errorf("fail color = %+v", got)
	}
}

func TestLayoutConstantsMatchSpecV12(t *testing.T) {
	// UI 规范 v1.2：提示行 rgb(110,110,110) / 11px，程序行间距 8px。
	if c := NoteColor(); c.R != 110 || c.G != 110 || c.B != 110 || c.A != 255 {
		t.Errorf("NoteColor = %+v, want rgb(110,110,110) opaque", c)
	}
	if got := NoteFontSize(); got != 11 {
		t.Errorf("NoteFontSize = %v, want 11", got)
	}
	if got := RowGap(); got != 8 {
		t.Errorf("RowGap = %v, want 8", got)
	}
}

func TestLayoutConstantsMatchSpecV13(t *testing.T) {
	// v1.3：按钮槽位 4×62 + 3×6 = 266，状态列 = 600 - 20 - 92 - 110 - 266。
	if got := btnGroupW; got != 266 {
		t.Errorf("btnGroupW = %v, want 266", got)
	}
	if got := statusColW; got != 112 {
		t.Errorf("statusColW = %v, want 112", got)
	}
}

func TestTextFieldsArePlainEditableEntries(t *testing.T) {
	// v1.4：状态文本、命令行、补充信息均为普通 widget.Entry。
	// 普通 Entry 可选中、Ctrl+C 复制、单行超长内建横向滚动，且可编辑（非只读拦截）。
	card := newProgramCard(ProgramStatus{
		ID: "svc", Cmd: "/a/very/long/path/to/service --flag value", State: StateRunning,
	}, Config{})

	if card.label == nil || card.cmd == nil {
		t.Fatal("status/cmd text field is nil")
	}
	if got := card.label.Text; got != TextRunning {
		t.Errorf("status text = %q, want %q", got, TextRunning)
	}
	if got := card.cmd.Text; got != "/a/very/long/path/to/service --flag value" {
		t.Errorf("cmd text = %q", got)
	}
	// 普通 Entry 的 Wrapping 默认 TextTruncateClip（单行横向滚动），不是只读拦截。
	if card.cmd.Wrapping != fyne.TextWrap(fyne.TextTruncateClip) {
		t.Errorf("cmd wrapping = %v, want TextTruncateClip (horizontal scroll)", card.cmd.Wrapping)
	}

	// 状态更新时命令行文本同步写回。
	card.update(ProgramStatus{ID: "svc", Cmd: "/new/path", State: StateStopped})
	if got := card.cmd.Text; got != "/new/path" {
		t.Errorf("cmd text after update = %q", got)
	}
	if got := card.label.Text; got != TextStopped {
		t.Errorf("status text after update = %q, want %q", got, TextStopped)
	}
}

func TestInfoRowIsPlainEntry(t *testing.T) {
	// 信息区的值控件是普通 Entry，可选中复制，不再是只读输入框。
	value, row := newInfoRow("补充信息")
	if value == nil || row == nil {
		t.Fatal("info row is nil")
	}
	value.SetText("hello")
	value.TypedRune('x') // 普通 Entry 可编辑，不被拦截
	if got := value.Text; got != "xhello" && got != "hellox" {
		t.Errorf("plain entry text = %q, want editable text containing x", got)
	}
}
