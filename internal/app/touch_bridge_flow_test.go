//go:build windows

package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// 模拟 Windows 原生桥事件流（笔/无签名触摸路径）：按下 → 抬起应正常走单击判定，
// 不再有长按快进 tick。
func TestTouchNativeBridgeSingleTapFlow(t *testing.T) {
	p := stub("推荐", 2)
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

	st := &touchSubclassState{hwnd: 0, appRef: a}
	a.tr.picBounds = ui.Rect{W: 1280, H: 820}
	a.tr.stageZoom = 1

	a.touchHandleNativeQueued(st, touchQueuedEvent{kind: tInDown, dev: touchDevFinger, cx: 640, cy: 400, time: time.Now()})
	if a.tr.mach == nil || a.tr.mach.phase != tgPressing {
		t.Fatalf("bridge down must start pressing, got mach=%v phase=%v", a.tr.mach, a.tr.mach.phase)
	}
	// Up after a still hold -> treated as a normal tap (no boost anymore).
	a.touchHandleNativeQueued(st, touchQueuedEvent{kind: tInUp, dev: touchDevFinger, cx: 640, cy: 400, time: time.Now()})
	if a.tr.mach.phase != tgIdle {
		t.Fatalf("bridge up must return machine to idle, got phase=%v", a.tr.mach.phase)
	}
}
