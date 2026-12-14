package gui

import "testing"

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

func TestReadOnlyEntryKeepsText(t *testing.T) {
	// 只读 Entry 保持 Enabled，状态文本使用正常字体颜色而非禁用灰。
	e := newReadOnlyEntry()
	e.SetText("运行中")
	e.TypedRune('x')
	if got := e.Text; got != "运行中" {
		t.Errorf("TypedRune modified read-only entry: %q", got)
	}
}
