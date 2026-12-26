package app

import (
	"testing"
	"time"
)

func TestTouchStageIntegrationSwipeSeekAndPinchRemoved(t *testing.T) {
	p := stub("推荐", 3)
	for _, s := range p.list {
		s.v.Duration = 120 * time.Second
		ready(t, s)
		s.dec = &paced{}
	}
	a := withRoots(&app{pages: []*page{p}, paused: false})
	a.touchSettings = defaultTouchSettings()
	tt := newTester(a)
	tt.SetSize(1280, 820)
	tt.Frame()
	tt.Frame()

	cx, cy := float32(640), float32(380)

	// 1) Vertical swipe up (dy = -110) switches to next item once.
	tt.TouchDown(102, cx, cy)
	tt.Frame()
	tt.TouchMove(102, cx+2, cy-110)
	tt.Frame()
	if p.idx != 1 {
		t.Fatalf("vertical swipe up must switch to next video (idx=1), got idx=%d", p.idx)
	}
	tt.TouchUp(102, cx+2, cy-180)
	tt.Frame()
	if p.idx != 1 {
		t.Fatalf("same swipe must not switch twice, got idx=%d", p.idx)
	}

	// 2) Turn VerticalStep OFF -> vertical swipe must not switch videos.
	cfg := a.touchCfg()
	cfg.VerticalStep = false
	a.setTouchCfg(cfg)
	tt.TouchDown(103, cx, cy)
	tt.Frame()
	tt.TouchMove(103, cx, cy-120)
	tt.Frame()
	tt.TouchUp(103, cx, cy-140)
	tt.Frame()
	if p.idx != 1 {
		t.Fatalf("with VerticalStep off, vertical swipe must not switch video, got idx=%d", p.idx)
	}
	cfg.VerticalStep = true
	a.setTouchCfg(cfg)

	// 3) Horizontal drag seek enters preview and closes on release.
	tt.TouchDown(104, cx-100, cy)
	tt.Frame()
	tt.TouchMove(104, cx+100, cy+4)
	tt.Frame()
	if !a.tr.seekPreview {
		t.Fatalf("horizontal drag on stage must show seek preview, got phase=%v", a.tr.mach.phase)
	}
	tt.TouchUp(104, cx+100, cy+4)
	tt.Frame()
	if a.tr.seekPreview || a.tr.mach.phase != tgIdle {
		t.Fatal("seek preview and seek phase must close on release")
	}

	// 4) Pinch zoom feature was removed by user request: InputZoom must be swallowed
	// and must NOT zoom the picture.
	tt.Pinch(cx, cy, 1.5)
	tt.Frame()
	tt.Frame()
	if got := a.effectiveVideoZoom(); got != 1 {
		t.Fatalf("pinch zoom was removed: InputZoom must not change zoom, got %v", got)
	}
}
