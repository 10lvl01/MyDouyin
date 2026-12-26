//go:build windows

package app

// Native touch/pen bridge on Windows via WndProc subclassing of MyGoSurface.
// Intercepts the *synthesized* mouse messages that touch and pen generate before
// they reach mygo's surface window procedure:
//   - GetMessageExtraInfo() carries MI_WP_SIGNATURE (0xFF515700). Bit 0x80 set =>
//     finger touch, clear => pen. No signature => physical mouse (never touched).
//   - Unclaimed input is forwarded to mygo unchanged (zero behavior change).
//   - Claimed input (on the video picture, or button-hold boost zone) is swallowed
//     cleanly in our subclass proc so mygo never pairs delayed synthetic taps and
//     never scrolls TouchGesture; events are queued and dispatched to the UI
//     state machine immediately on this same thread (mygo's owner thread).

import (
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	tbWMNCDestroy     = 0x0082
	tbWMCancelMode    = 0x001F
	tbWMKillFocus     = 0x0008
	tbWMMouseMove     = 0x0200
	tbWMLButtonDown   = 0x0201
	tbWMLButtonUp     = 0x0202
	tbWMLButtonDblClk = 0x0203
	tbWMRButtonDown   = 0x0204
	tbWMRButtonUp     = 0x0205
	tbWMTabletQuery   = 0x02CC

	tbGWLPWndProc = ^uintptr(3) // -4

	// Tablet gesture flags: press-and-hold, touch-switch, flicks, smooth scrolling.
	tbTabletGestures = 0x00000001 | 0x00008000 | 0x00010000 | 0x00080000

	tbIWPenTouchSig = 0xFF515700
	tbSigMask       = 0xFFFFFF00
	tbTouchBit      = 0x80

	tbPtTouch = 2
	tbPtPen   = 3

	tbWMDrainTouch = uint32(0x0400 + 0x2B7) // WM_APP + 695
)

type tbPoint struct{ X, Y int32 }

var (
	tbUser32 = windows.NewLazySystemDLL("user32.dll")

	tbProcSetWindowLongPtrW   = tbUser32.NewProc("SetWindowLongPtrW")
	tbProcCallWindowProcW     = tbUser32.NewProc("CallWindowProcW")
	tbProcGetMessageExtraInfo = tbUser32.NewProc("GetMessageExtraInfo")
	tbProcGetPointerType      = tbUser32.NewProc("GetPointerType")
	tbProcSetPropW            = tbUser32.NewProc("SetPropW")
	tbProcRemovePropW         = tbUser32.NewProc("RemovePropW")
	tbProcScreenToClient      = tbUser32.NewProc("ScreenToClient")
	tbProcPostMessageW        = tbUser32.NewProc("PostMessageW")
	tbProcSendMessageW        = tbUser32.NewProc("SendMessageW")
	tbProcFindWindowExW       = tbUser32.NewProc("FindWindowExW")
	tbProcGetDpiForWindow     = tbUser32.NewProc("GetDpiForWindow")

	tbPropName, _ = windows.UTF16PtrFromString("MyDouyin.TouchSubclass")

	tbSubclassMu    sync.Mutex
	tbSubclassPrev  = map[uintptr]uintptr{}
	tbSubclassProcs sync.Map // hwnd -> *touchSubclassState

)

func init() { tbWndProcCb = syscall.NewCallback(tbWndProc) }

var tbWndProcCb uintptr

type touchSubclassState struct {
	hwnd   uintptr
	appRef *app // read & written on the UI thread only; set to nil on detach

	// Press claim state (UI thread only).
	claiming bool
	dev      touchDevice
	sawMove  bool
	downPt   tbPoint

	// Last raw WM_POINTER type seen on the UI thread (helps mouse messages that lack
	// MI_WP_SIGNATURE in rare driver paths).
	lastPtrType uint32
	lastPtrTick time.Time

	// Queued events (guarded by mu because PostMessageW is async, though execution is UI thread).
	mu    sync.Mutex
	queue []touchQueuedEvent
}

type touchQueuedEvent struct {
	kind   touchInputKind
	dev    touchDevice
	cx, cy float32 // client DIPs of MyGoSurface
	time   time.Time
}

func touchNativeSurfaceForWindow(topHwnd uintptr) uintptr {
	if topHwnd == 0 {
		return 0
	}
	class, _ := windows.UTF16PtrFromString("MyGoSurface")
	r, _, _ := tbProcFindWindowExW.Call(topHwnd, 0, uintptr(unsafe.Pointer(class)), 0)
	return r
}

func (a *app) touchSyncNative() {
	if a.win == nil || a.win.NativeHandle() == 0 {
		return
	}
	cfg := a.touchCfg()
	surf := touchNativeSurfaceForWindow(a.win.NativeHandle())
	if surf == 0 {
		return
	}
	tbSubclassMu.Lock()
	_, already := tbSubclassPrev[surf]
	tbSubclassMu.Unlock()
	enabled := cfg.EnableTouchGestures && cfg.NativeInputBoost
	if enabled && !already {
		tbAttachSubclass(surf, a)
	} else if !enabled && already {
		tbDetachSubclass(surf)
	}
}

func tbAttachSubclass(hwnd uintptr, a *app) {
	tbSubclassMu.Lock()
	if _, ok := tbSubclassPrev[hwnd]; ok {
		tbSubclassMu.Unlock()
		return
	}
	prev, _, _ := tbProcSetWindowLongPtrW.Call(hwnd, tbGWLPWndProc, tbWndProcCb)
	if prev == 0 {
		tbSubclassMu.Unlock()
		return
	}
	tbSubclassPrev[hwnd] = prev
	tbSubclassMu.Unlock()

	st := &touchSubclassState{hwnd: hwnd, appRef: a}
	tbSubclassProcs.Store(hwnd, st)
	tbProcSetPropW.Call(hwnd, uintptr(unsafe.Pointer(tbPropName)), uintptr(tbTabletGestures))
}

func tbDetachSubclass(hwnd uintptr) {
	tbSubclassMu.Lock()
	prev, ok := tbSubclassPrev[hwnd]
	if ok {
		tbProcSetWindowLongPtrW.Call(hwnd, tbGWLPWndProc, prev)
		delete(tbSubclassPrev, hwnd)
	}
	tbSubclassMu.Unlock()
	if st, ok := tbSubclassProcs.LoadAndDelete(hwnd); ok {
		st.(*touchSubclassState).appRef = nil
		tbProcRemovePropW.Call(hwnd, uintptr(unsafe.Pointer(tbPropName)))
	}
}

func tbPrevProc(hwnd uintptr) uintptr {
	tbSubclassMu.Lock()
	p := tbSubclassPrev[hwnd]
	tbSubclassMu.Unlock()
	return p
}

func tbCallNext(hwnd, m, wp, lp uintptr) uintptr {
	if p := tbPrevProc(hwnd); p != 0 {
		r, _, _ := tbProcCallWindowProcW.Call(p, hwnd, m, wp, lp)
		return r
	}
	return 0
}

func tbClientDipsFloat(hwnd uintptr, sx, sy int32) (float32, float32) {
	dpi, _, _ := tbProcGetDpiForWindow.Call(hwnd)
	if dpi == 0 {
		dpi = 96
	}
	pt := tbPoint{X: sx, Y: sy}
	tbProcScreenToClient.Call(hwnd, uintptr(unsafe.Pointer(&pt)))
	s := float32(dpi) / 96
	return float32(pt.X) / s, float32(pt.Y) / s
}

func tbPointerTypeOf(pid uint32) uint32 {
	var t uint32
	r, _, _ := tbProcGetPointerType.Call(uintptr(pid), uintptr(unsafe.Pointer(&t)))
	if r == 0 {
		return 0
	}
	return t
}

func tbDeviceFromExtra(extra uintptr, st *touchSubclassState) touchDevice {
	if extra&tbSigMask == tbIWPenTouchSig {
		if extra&tbTouchBit != 0 {
			return touchDevFinger
		}
		return touchDevPen
	}
	// Fallback: within 500ms of a WM_POINTER message we saw on this window, trust its type
	// if GetMessageExtraInfo did not carry the MI_WP signature.
	if st != nil && st.lastPtrType != 0 && time.Since(st.lastPtrTick) < 500*time.Millisecond {
		switch st.lastPtrType {
		case tbPtTouch:
			return touchDevFinger
		case tbPtPen:
			return touchDevPen
		}
	}
	return touchDevMouse
}

func (st *touchSubclassState) enqueue(ev touchQueuedEvent) {
	st.mu.Lock()
	if ev.kind == tInMove && len(st.queue) > 0 && st.queue[len(st.queue)-1].kind == tInMove {
		st.queue[len(st.queue)-1] = ev
	} else if len(st.queue) < 256 {
		st.queue = append(st.queue, ev)
	}
	st.mu.Unlock()
	tbProcPostMessageW.Call(st.hwnd, uintptr(tbWMDrainTouch), 0, 0)
}

func (st *touchSubclassState) app() *app {
	if st == nil {
		return nil
	}
	return st.appRef
}

func tbWndProc(hwnd, m, wp, lp uintptr) uintptr {
	if tbSuppressPairDepth > 0 {
		return tbCallNext(hwnd, m, wp, lp)
	}
	stAny, ok := tbSubclassProcs.Load(hwnd)
	if !ok {
		return tbCallNext(hwnd, m, wp, lp)
	}
	st := stAny.(*touchSubclassState)

	switch m {
	case tbWMTabletQuery:
		return uintptr(tbTabletGestures)

	case tbWMNCDestroy:
		tbDetachSubclass(hwnd)
		return tbCallNext(hwnd, m, wp, lp)

	case tbWMKillFocus, tbWMCancelMode:
		if st.claiming {
			st.claiming = false
			st.enqueue(touchQueuedEvent{kind: tInCancel, dev: st.dev, time: time.Now()})
		}

	case 0x0246: // WM_POINTERDOWN
		pt := tbPointerTypeOf(uint32(wp & 0xFFFF))
		if pt == tbPtTouch || pt == tbPtPen {
			st.lastPtrType, st.lastPtrTick = pt, time.Now()
		}

	case tbWMLButtonDown:
		return tbWMLButtonDownBody(hwnd, m, wp, lp, st)

	case tbWMLButtonUp, tbWMLButtonDblClk:
		if st.claiming {
			if m == tbWMLButtonDblClk {
				return 0
			}
			sx := int32(int16(uint16(lp & 0xFFFF)))
			sy := int32(int16(uint16((lp >> 16) & 0xFFFF)))
			cx, cy := tbClientDipsFloat(hwnd, sx, sy)
			st.claiming = false
			st.enqueue(touchQueuedEvent{kind: tInUp, dev: st.dev, cx: cx, cy: cy, time: time.Now()})
			st.flushNow() // process UP synchronously so button replay below can run cleanly after release
			return 0
		}

	case tbWMRButtonDown, tbWMRButtonUp:
		// 触摸/笔按住约 500ms 时 Windows 会合成一次右键（press-and-hold），主线把它当
		// 右键菜单（下载封面等）弹出，打断长按快进。认领期间（我们正在处理触摸手势）
		// 的合成右键一律吞掉；非认领来源的右键照常传给主线。
		if st.claiming {
			return 0
		}

	case uintptr(tbWMDrainTouch):
		st.flushNow()
		return 0

	case tbWMMouseMove:
		if st.claiming {
			sx := int32(int16(uint16(lp & 0xFFFF)))
			sy := int32(int16(uint16((lp >> 16) & 0xFFFF)))
			cx, cy := tbClientDipsFloat(hwnd, sx, sy)
			st.sawMove = true
			st.enqueue(touchQueuedEvent{kind: tInMove, dev: st.dev, cx: cx, cy: cy, time: time.Now()})
			return 0
		}
	}

	return tbCallNext(hwnd, m, wp, lp)
}

func tbWMLButtonDownBody(hwnd, m, wp, lp uintptr, st *touchSubclassState) uintptr {
	extra, _, _ := tbProcGetMessageExtraInfo.Call()
	dev := tbDeviceFromExtra(extra, st)
	if dev.touchLike() {
		sx := int32(int16(uint16(lp & 0xFFFF)))
		sy := int32(int16(uint16((lp >> 16) & 0xFFFF)))
		cx, cy := tbClientDipsFloat(hwnd, sx, sy)
		if a := st.app(); a != nil && a.touchShouldClaimAt(st, cx, cy, dev) {
			// If a previous press was left half-open (should not happen normally), finish it first.
			if st.claiming {
				st.claiming = false
				st.enqueue(touchQueuedEvent{kind: tInUp, dev: st.dev, cx: cx, cy: cy, time: time.Now()})
				st.flushNow()
			}
			st.claiming, st.dev, st.sawMove = true, dev, false
			st.downPt = tbPoint{X: sx, Y: sy}
			st.enqueue(touchQueuedEvent{kind: tInDown, dev: dev, cx: cx, cy: cy, time: time.Now()})
			st.flushNow() // run DOWN immediately on UI thread so long-press timer starts at exact instant
			return 0
		}
	}
	return tbCallNext(hwnd, m, wp, lp)
}

func tbSendClickToSurface(hwnd uintptr, px, py int32) {
	// mygo never saw the touch down (we swallowed it), so its capture/button state is idle.
	// Send a clean synthesized pair in the same thread directly to prev window proc so
	// no GetMessageExtraInfo hooks intercept it; use an internal flag to avoid recursion.
	lp := uintptr(uint16(px)&0xFFFF) | (uintptr(uint16(py)) << 16)
	tbSuppressPairDepth++
	if tbSuppressPairDepth <= 1 {
		tbProcSendMessageW.Call(hwnd, 0x0201, 1, lp) // WM_LBUTTONDOWN
		tbProcSendMessageW.Call(hwnd, 0x0202, 0, lp) // WM_LBUTTONUP
	}
	tbSuppressPairDepth--
}

var tbSuppressPairDepth int

func (st *touchSubclassState) flushNow() {
	st.mu.Lock()
	batch := st.queue
	st.queue = nil
	st.mu.Unlock()
	if len(batch) == 0 {
		return
	}
	if a := st.app(); a != nil {
		for _, q := range batch {
			a.touchHandleNativeQueued(st, q)
		}
	}
}

func (a *app) touchNativeBridgeActive() bool {
	if a.win == nil {
		return false
	}
	surf := touchNativeSurfaceForWindow(a.win.NativeHandle())
	tbSubclassMu.Lock()
	_, ok := tbSubclassPrev[surf]
	tbSubclassMu.Unlock()
	return ok
}

func (a *app) touchNativeBridgeInstalled() bool { return a.touchNativeBridgeActive() }

func (a *app) touchHandleNativeQueued(st *touchSubclassState, q touchQueuedEvent) {
	cfg := a.touchCfg()
	if !cfg.EnableTouchGestures || a.settingsOpen {
		if a.tr.mach != nil && a.tr.mach.busy() {
			a.execTouchActions(nil, a.tr.mach.cancelGesture())
		}
		return
	}
	if a.tr.mach == nil {
		a.tr.mach = newTouchMachine(cfg)
	}
	z := a.tr.stageZoom
	if z <= 0 {
		z = 1
	}
	wx, wy := q.cx/z, q.cy/z
	b := a.tr.picBounds

	pos, dur, canSeek, _ := a.touchSeekMeta()
	now := q.time
	if now.IsZero() {
		now = time.Now()
	}
	in := touchInput{
		X: wx - b.X, Y: wy - b.Y, StageW: b.W, StageH: b.H, Time: now,
		CanSeek: canSeek,
		Pos:     pos, Duration: dur,
		Brightness: cfg.BrightnessFactor, Volume: a.volume,
	}
	feed := false
	switch q.kind {
	case tInDown:
		a.pictureTap.pending = false
		in.Kind, feed = tInDown, true
	case tInMove, tInUp:
		if a.tr.mach.phase != tgIdle || a.tr.mach.tapPending {
			in.Kind, feed = q.kind, true
		}
	case tInCancel:
		in.Kind, feed = tInCancel, true
	}
	if feed {
		acts := a.tr.mach.handle(in)
		a.execTouchActions(nil, acts)
	}
	// 原生桥通过 win.Update 投递到 UI 线程执行，保证重绘（requestFrame）被正确调度。
	if a.win != nil {
		a.win.Update(func() {})
	}
}

func dpiScaleD(hwnd uintptr) float64 {
	dpi, _, _ := tbProcGetDpiForWindow.Call(hwnd)
	if dpi == 0 {
		return 1
	}
	return float64(dpi) / 96.0
}
