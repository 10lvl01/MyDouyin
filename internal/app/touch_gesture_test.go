package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func actionKinds(acts []touchAction) []touchActionKind {
	out := make([]touchActionKind, len(acts))
	for i, a := range acts {
		out[i] = a.Kind
	}
	return out
}

func hasKind(acts []touchAction, k touchActionKind) bool {
	for _, a := range acts {
		if a.Kind == k {
			return true
		}
	}
	return false
}

func baseTouchCfg() touchSettings { return defaultTouchSettings() }

func touchBaseInput(cfg touchSettings) touchInput {
	return touchInput{
		Kind: tInDown, Device: touchDevFinger,
		X: 200, Y: 200, StageW: 400, StageH: 600,
		Time:    time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC),
		CanSeek: true,
		Pos:     10 * time.Second, Duration: 120 * time.Second,
		Brightness: cfg.BrightnessFactor, Volume: 0.5,
	}
}

func TestTouchMachineSingleTapTogglesControls(t *testing.T) {
	cfg := baseTouchCfg()
	m := newTouchMachine(cfg)
	in := touchBaseInput(cfg)
	m.handle(in)
	up := in
	up.Kind = tInUp
	up.Time = in.Time.Add(90 * time.Millisecond)
	acts := m.handle(up)
	if len(acts) != 0 {
		t.Fatalf("first tap should wait out double-tap window, got %v", actionKinds(acts))
	}
	tk := in
	tk.Kind = tInTick
	tk.Time = in.Time.Add(380 * time.Millisecond)
	acts = m.handle(tk)
	if !hasKind(acts, taToggleControls) || hasKind(acts, taPlayPause) {
		t.Fatalf("single tap must toggle controls only, got %v", actionKinds(acts))
	}
}

func TestTouchMachineDoubleTapPlayPause(t *testing.T) {
	cfg := baseTouchCfg()
	m := newTouchMachine(cfg)
	in := touchBaseInput(cfg)
	m.handle(in)
	up := in
	up.Kind = tInUp
	up.Time = in.Time.Add(50 * time.Millisecond)
	m.handle(up)
	d2 := in
	d2.Time = in.Time.Add(180 * time.Millisecond)
	m.handle(d2)
	u2 := d2
	u2.Kind = tInUp
	u2.Time = in.Time.Add(220 * time.Millisecond)
	acts := m.handle(u2)
	if !hasKind(acts, taPlayPause) || hasKind(acts, taLike) || hasKind(acts, taToggleControls) {
		t.Fatalf("double tap must play/pause without like or HUD toggle, got %v", actionKinds(acts))
	}
}

func TestTouchMachineHorizontalSeekAndCancel(t *testing.T) {
	cfg := baseTouchCfg()
	m := newTouchMachine(cfg)
	in := touchBaseInput(cfg)
	m.handle(in)
	mv := in
	mv.Kind = tInMove
	mv.X = 300
	mv.Time = in.Time.Add(120 * time.Millisecond)
	acts := m.handle(mv)
	if !hasKind(acts, taSeekPreview) {
		t.Fatalf("horizontal drag must emit seek preview, got %v", actionKinds(acts))
	}
	up := mv
	up.Kind = tInUp
	up.Time = in.Time.Add(300 * time.Millisecond)
	acts = m.handle(up)
	var commit *touchAction
	for i := range acts {
		if acts[i].Kind == taSeekCommit {
			commit = &acts[i]
		}
	}
	if commit == nil {
		t.Fatalf("horizontal drag release must commit seek, got %v", actionKinds(acts))
	}
	want := 10*time.Second + touchSeekDelta(120*time.Second, 400, 100, "fixed60")
	if commit.Target != want {
		t.Fatalf("commit target = %v, want %v", commit.Target, want)
	}
	if m.phase != tgIdle {
		t.Fatal("machine must return to idle after seek")
	}
}

// 单指按住不动不触发任何倍速（长按快进与双指倍速均已按用户要求移除）。
func TestTouchMachineSingleFingerHoldDoesNotBoost(t *testing.T) {
	cfg := baseTouchCfg()
	m := newTouchMachine(cfg)
	in := touchBaseInput(cfg)
	m.handle(in)
	tk := in
	tk.Kind = tInTick
	tk.Time = in.Time.Add(400 * time.Millisecond)
	if acts := m.handle(tk); len(acts) != 0 {
		t.Fatalf("single-finger hold must not emit actions, got %v", actionKinds(acts))
	}
	// Release after a long still hold = normal single tap (toggle controls after tap window).
	up := in
	up.Kind = tInUp
	up.Time = in.Time.Add(600 * time.Millisecond)
	m.handle(up)
	tk2 := in
	tk2.Kind = tInTick
	tk2.Time = in.Time.Add(900 * time.Millisecond)
	acts := m.handle(tk2)
	if !hasKind(acts, taToggleControls) {
		t.Fatalf("still hold release must behave as single tap, got %v", actionKinds(acts))
	}
}

func TestTouchMachineVerticalStepAndMutualExclusion(t *testing.T) {
	cfg := baseTouchCfg()
	m := newTouchMachine(cfg)
	in := touchBaseInput(cfg)
	m.handle(in)
	mv := in
	mv.Kind = tInMove
	mv.Y = in.Y - 80
	mv.Time = in.Time.Add(200 * time.Millisecond)
	acts := m.handle(mv)
	found := false
	for _, a := range acts {
		if a.Kind == taStepVideo && a.Dir == 1 {
			found = true
		}
	}
	if !found {
		t.Fatalf("vertical up swipe of 80 DIP must step next (+1) immediately on move, got %v", actionKinds(acts))
	}
	// Continue moving after a step within the same press: must NOT step again or toggle controls.
	mv2 := mv
	mv2.Y = in.Y - 180
	more := m.handle(mv2)
	if hasKind(more, taStepVideo) || hasKind(more, taToggleControls) {
		t.Fatalf("single gesture must never step twice or toggle controls, got %v", actionKinds(more))
	}
	up := mv2
	up.Kind = tInUp
	actsUp := m.handle(up)
	if hasKind(actsUp, taToggleControls) || hasKind(actsUp, taPlayPause) {
		t.Fatalf("release after step must not trigger tap action, got %v", actionKinds(actsUp))
	}

	// Switch OFF VerticalStep -> vertical swipe must never emit taStepVideo.
	cfg.VerticalStep = false
	m2 := newTouchMachine(cfg)
	m2.handle(in)
	mv3 := in
	mv3.Kind = tInMove
	mv3.Y = in.Y - 100
	actsOff := m2.handle(mv3)
	if hasKind(actsOff, taStepVideo) {
		t.Fatalf("VerticalStep=false must not emit taStepVideo, got %v", actionKinds(actsOff))
	}
	upOff := mv3
	upOff.Kind = tInUp
	upOff.Time = in.Time.Add(200 * time.Millisecond)
	if a2 := m2.handle(upOff); hasKind(a2, taToggleControls) || hasKind(a2, taStepVideo) {
		t.Fatalf("release after suppressed vertical swipe must stay silent, got %v", actionKinds(a2))
	}
}

func TestTouchMachineBrightnessAndVolumeDefaultOff(t *testing.T) {
	cfg := baseTouchCfg()
	m := newTouchMachine(cfg)
	in := touchBaseInput(cfg)
	in.X, in.Y = 40, 200
	m.handle(in)
	mv := in
	mv.Kind = tInMove
	mv.Y = in.Y - 80
	acts := m.handle(mv)
	if hasKind(acts, taBrightness) {
		t.Fatal("left vertical swipe must not change brightness when switch is off (default)")
	}
	cfg2 := baseTouchCfg()
	cfg2.LeftBrightness = true
	m2 := newTouchMachine(cfg2)
	in.Brightness = 0.8
	m2.handle(in)
	mv2 := in
	mv2.Kind = tInMove
	mv2.Y = in.Y - 60
	acts = m2.handle(mv2)
	if !hasKind(acts, taBrightness) {
		t.Fatalf("left vertical swipe must adjust brightness when switch is on, got %v", actionKinds(acts))
	}
}

func TestTouchSettingsDefaultsAndSerialization(t *testing.T) {
	file := t.TempDir() + "/settings.json"
	a := withRoots(&app{pages: []*page{stub("推荐", 1)}})
	a.loadSettings(file)
	got := a.touchCfg()
	if !got.EnableTouchGestures || got.TapAction != "toggle_controls" || got.DoubleTapAction != "play_pause" {
		t.Fatalf("defaults wrong: %+v", got)
	}
	if got.LeftBrightness || got.RightVolume {
		t.Fatal("brightness and volume swipes must default to false")
	}
	got.LeftBrightness = true
	a.setTouchCfg(got)
	if !a.current().Touch.LeftBrightness {
		t.Fatal("current() did not reflect new touch settings")
	}
	if a.current().equal(a.saved) {
		t.Fatal("settings.equal must detect Touch changes")
	}
	var parsed settings
	raw := []byte(`{"touch":{"leftBrightness":true}}`)
	if !parseSettingsJSON(raw, &parsed) {
		t.Fatal("parseSettingsJSON failed")
	}
	if !parsed.Touch.EnableTouchGestures || !parsed.Touch.LeftBrightness {
		t.Fatalf("partial touch JSON lost defaults: %+v", parsed.Touch)
	}
	raw2 := []byte(`{"touch":{"enableTouchGestures":false,"leftBrightness":false}}`)
	parseSettingsJSON(raw2, &parsed)
	if parsed.Touch.EnableTouchGestures {
		t.Fatalf("explicit false not preserved: %+v", parsed.Touch)
	}
}

func TestTouchSettingsPageRendersAndEnglish(t *testing.T) {
	defer setUILang("")
	for _, lang := range []string{"", "en"} {
		setUILang(lang)
		a := withRoots(&app{pages: []*page{stub("推荐", 1)}, settingsOpen: true, settingsWasOpen: true, settingsPage: settingsTouch})
		tt := newTester(a)
		tt.Frame()
		wantTitle := tl("额外扩展")
		if !tt.HasText(wantTitle) {
			t.Fatalf("lang=%q settings page missing %q: %q", lang, wantTitle, tt.Texts())
		}
		if lang == "en" {
			if left := han(tt.Texts(), "作"); len(left) > 0 {
				t.Fatalf("English touch settings page has Chinese: %q", left)
			}
		}
	}
	setUILang("")
	a := withRoots(&app{pages: []*page{stub("推荐", 1)}, settingsOpen: true, settingsWasOpen: true, settingsQuery: "上下滑动"})
	tt := newTester(a)
	tt.Frame()
	if !tt.HasText("上下滑动切视频") {
		t.Fatalf("settings search did not find vertical step row: %q", tt.Texts())
	}
	_ = ui.Rect{}
}
