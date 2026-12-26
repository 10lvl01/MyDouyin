package app

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

// touchRun 是「额外扩展」触摸与笔手势在 app 上的运行状态（普通结构体字段，随 *app 回收，绝不进全局 map）。
type touchRun struct {
	mach *touchMachine

	// touchHUDOn：手指/笔单击点亮的控制栏（覆盖主线的被动自动隐藏直到再次单击或切台）。
	touchHUDOn bool
	// touchHIDEForce：触摸主动把控制栏藏起来（即使鼠标光标还停在画面上也不弹出来），
	// 下一次触摸单击或鼠标点击/移动后清除。
	touchHideForce bool
	touchClearTemp bool // 清屏模式下触摸临时显示控制栏，不改动 a.clear 用户偏好本身

	// seek preview overlay state
	seekPreview bool
	seekFrom    time.Duration
	seekTarget  time.Duration
	seekDur     time.Duration

	// hint capsule
	hintLabel  string
	hintDetail string
	hintUntil  time.Time

	// picture bounds in mygo content DIPs (before contentZoom), refreshed each frame
	picBounds ui.Rect
	stageZoom float32 // c.Zoom() of current frame (default 1)

	// native bridge coordinate origin: stage box top-left in content DIPs
	nativeBoxOK bool

	// last raw pointer type seen by native bridge
	lastTouchStamp time.Time

	// last tick due marker to deduplicate
	lastTickDue time.Time

	fingerTouchesActive bool
	activeFingerID      uint64
	lastFingerTouchAt   time.Time
	pinchActive         bool
	pinchUntil          time.Time

	// timer generation for async timers
	timerGen uint64
}

// touchControllerFrame is called once per view() frame to sync settings/timers and clean stale state.
func (a *app) touchControllerFrame(c *ui.Context) {
	// Reset per-frame geometry: stages re-record during this frame's build.
	// If a page leaves video, picBounds becomes zero immediately so the
	// native subclass bridge never claims presses on pages that no longer render a stage.
	a.tr.picBounds = ui.Rect{}
	cfg := a.touchCfg()
	if a.tr.mach == nil {
		a.tr.mach = newTouchMachine(cfg)
	} else {
		a.tr.mach.setConfig(cfg)
	}
	if !cfg.EnableTouchGestures {
		a.touchDisableImmediate()
		a.touchSyncNative()
		return
	}
	a.tr.stageZoom = c.Zoom()
	if a.tr.stageZoom <= 0 {
		a.tr.stageZoom = 1
	}
	// 单击延迟确认（区分单击/双击）：用统一墙钟。
	now := time.Now()
	if at, ok := a.tr.mach.nextTimer(); ok {
		left := at.Sub(now)
		if left <= 0 {
			if !a.tr.lastTickDue.Equal(at) {
				a.tr.lastTickDue = at
				acts := a.tr.mach.handle(touchInput{Kind: tInTick, Time: now})
				a.execTouchActions(c, acts)
			}
		} else {
			c.After(left)
		}
	}
	a.touchSyncNative()
	// Expire transient HUD hint.
	if a.tr.hintLabel != "" && !a.tr.hintUntil.IsZero() {
		if left := a.tr.hintUntil.Sub(now); left <= 0 {
			a.tr.hintLabel, a.tr.hintDetail = "", ""
		} else {
			c.After(left)
		}
	}
	// Rebuild pin flags onto stageHUD & hgStageHUD structs via our helper fields.
	a.applyTouchHUDFlags(c)
}

// touchDisableImmediate stops any temporary boost and resets touch states when master switch turns off.
func (a *app) touchDisableImmediate() {
	if a.tr.mach != nil {
		acts := a.tr.mach.cancelGesture()
		a.execTouchActions(nil, acts)
		a.tr.mach = newTouchMachine(a.touchCfg())
	}
	a.tr.touchHUDOn, a.tr.touchHideForce, a.tr.touchClearTemp = false, false, false
	a.tr.hintLabel, a.tr.hintDetail = "", ""
	a.tr.seekPreview = false
	a.applyTouchHUDFlags(nil)
	a.touchSyncNative()
}

func (a *app) touchSeekMeta() (pos, dur time.Duration, canSeek bool, seek func(time.Duration)) {
	switch {
	case a.isShortVideo():
		if s := a.shownVideo(); s != nil && s.v.Live == nil && !s.v.IsAlbum() {
			d := slotDuration(s)
			return s.at(), d, (s.dec != nil || (s.live != nil && s.v.Live == nil)), func(t time.Duration) {
				if s2 := a.shownVideo(); s2 != nil {
					a.seek(s2, t)
				}
			}
		}
	case a.hgPlaying() && a.hg != nil && a.hg.player != nil:
		hp := a.hg.player
		return hp.at(), hp.duration(), hp.pl.vp != nil && hp.duration() > 0, func(t time.Duration) { a.hgSeek(hp, t) }
	case a.biliPlaying() && a.bili != nil && a.bili.player != nil:
		bp := a.bili.player
		return bp.currentPos(), bp.duration(), bp.pl.vp != nil && bp.duration() > 0, func(t time.Duration) { a.biliSeek(bp, t) }
	case a.ytPlaying() && a.yt != nil && a.yt.player != nil:
		yp := a.yt.player
		return yp.at(), yp.duration(), yp.pl.vp != nil && yp.duration() > 0, func(t time.Duration) { yp.jump(t) }
	case a.rrPlaying() && a.rr != nil && a.rr.player != nil:
		rp := a.rr.player
		return rp.currentPos(), rp.duration(), rp.pl.vp != nil && rp.duration() > 0, func(t time.Duration) { a.rrSeek(rp, t) }
	case a.tvPlaying() && a.tv != nil && a.tv.player != nil:
		tp := a.tv.player
		return tp.currentPos(), tp.duration(), tp.pl.vp != nil && tp.duration() > 0, func(t time.Duration) { a.tvSeek(tp, t) }
	}
	return 0, 0, false, nil
}

func (a *app) touchToggleHUD() {
	if a.tr.touchHUDOn {
		// Currently shown by touch: hide it (and hold it hidden until next touch tap or mouse move).
		a.tr.touchHUDOn = false
		a.tr.touchClearTemp = false
		a.tr.touchHideForce = true
	} else {
		a.tr.touchHUDOn = true
		a.tr.touchHideForce = false
		a.tr.touchClearTemp = a.clear
	}
	// Cancel any pending mouse single-tap pause so touch tap never triggers delayed pause.
	a.pictureTap.pending = false
	a.picturePress = picturePress{}
	a.redraw()
}

func (a *app) applyTouchHUDFlags(c *ui.Context) {
	pin := a.tr.touchHUDOn
	hide := a.tr.touchHideForce
	// Short-video stage HUD
	a.stageHUD.touchPin = pin
	a.stageHUD.touchHide = hide
	// Long-video player HUDs
	for _, h := range []*hgStageHUD{
		a.playerHUDFor(modeHongguo), a.playerHUDFor(modeBili), a.playerHUDFor(modeYouTube),
		a.playerHUDFor(modeRenren), a.playerHUDFor(modeTVBox),
	} {
		if h != nil {
			h.touchPin = pin
			h.touchHide = hide
		}
	}
}

func (a *app) playerHUDFor(m appMode) *hgStageHUD {
	switch m {
	case modeHongguo:
		if a.hg != nil && a.hg.player != nil {
			return &a.hg.player.hud
		}
	case modeBili:
		if a.bili != nil && a.bili.player != nil {
			return &a.bili.player.hud
		}
	case modeYouTube:
		if a.yt != nil && a.yt.player != nil {
			return &a.yt.player.hud
		}
	case modeRenren:
		if a.rr != nil && a.rr.player != nil {
			return &a.rr.player.hud
		}
	case modeTVBox:
		if a.tv != nil && a.tv.player != nil {
			return &a.tv.player.hud
		}
	}
	return nil
}

// touchShouldClaimAt decides whether a touch/pen press at surface content-DIP point (wx, wy)
// belongs to our gesture engine (vs mainline controls / text / menus).
func (a *app) touchShouldClaimAt(st any, cx, cy float32, dev touchDevice) bool {
	cfg := a.touchCfg()
	if !cfg.EnableTouchGestures || a.settingsOpen {
		return false
	}
	// Stage bounds in window DIPs = picBounds (content DIPs) * zoom.
	z := a.tr.stageZoom
	if z <= 0 {
		z = 1
	}
	b := a.tr.picBounds
	if b.W < 40 || b.H < 40 {
		return false
	}
	// Only claim while a stage picture is actually visible on screen.
	wx, wy := cx/z, cy/z
	if wx < b.X || wx > b.X+b.W || wy < b.Y || wy > b.Y+b.H {
		return false
	}

	// 底部控制栏和右侧按钮区不拦截，直接交给主线按钮正常点击，避免按钮失灵或误回放。
	// 高度对齐主线控制栏的 72 DIP（栏高 66 时也无害），确保栏内所有按钮都不被手势接管。
	relY := wy - b.Y
	relX := wx - b.X
	inBar := relY >= b.H-72 && b.H > 140
	inRail := relX >= b.W-72 && relY > b.H*0.25 && relY < b.H-72
	if inBar || inRail {
		return false
	}
	return true
}

// touchDispatchNativeActions runs actions coming from native bridge events (which lack *ui.Context).
func (a *app) touchDispatchNativeActions(acts []touchAction) {
	a.execTouchActions(nil, acts)
}

// touchStageHandle handles pointer events that reach picture.HandleInput (used when native bridge is
// off or on non-Windows, plus pen fallback).
func (a *app) touchStageHandle(c *ui.Context, p *page, ev ui.InputEvent, orig func(ui.InputEvent) bool) bool {
	cfg := a.touchCfg()
	if !cfg.EnableTouchGestures {
		if a.tr.mach != nil && a.tr.mach.busy() {
			a.touchDisableImmediate()
		}
		return orig(ev)
	}
	// 捏合缩放功能已删除：InputZoom 一律吞掉，避免触屏/触控板捏合被误当成上下滑切台。
	if ev.Kind == ui.InputZoom {
		return true
	}
	// 鼠标左键一律走主线原逻辑（普通鼠标绝不受影响）。
	if ev.Pointer == ui.PointerMouse || ev.Pointer == 0 {
		if ev.Kind == ui.InputPointerDown && (a.tr.touchHideForce || a.tr.touchHUDOn) {
			a.tr.touchHideForce, a.tr.touchHUDOn = false, false
		}
		// 触摸近期活跃时的精准滚动手势在 box 外层已处理，这里不重复拦截。
		return orig(ev)
	}
	// 笔与未被子类化桥/Touches() 接管的触摸事件：若桥或 Touches 活跃，TouchGesture 补发的 PointerTouch
	// 点击/滚动全部吞掉，避免一次手势重复触发两次。
	if ev.Pointer == ui.PointerTouch && (a.touchFingersLive() || cfg.NativeInputBoost && a.touchNativeBridgeActive()) {
		return true
	}
	if ev.Kind == ui.InputScroll {
		return false // 滚动交给外层舞台 box 处理
	}
	dev := touchDeviceFromInput(ev)
	if dev == touchDevPen && cfg.NativeInputBoost && a.touchNativeBridgeActive() {
		return true
	}
	if dev.touchLike() {
		return a.touchFallbackEvent(c, ev, dev)
	}
	return orig(ev)
}

func (a *app) touchFallbackEvent(c *ui.Context, ev ui.InputEvent, dev touchDevice) bool {
	cfg := a.touchCfg()
	if a.tr.mach == nil {
		a.tr.mach = newTouchMachine(cfg)
	}
	now := ev.Time
	if now.IsZero() {
		now = time.Now()
	}
	a.tr.lastTouchStamp = now
	b := a.tr.picBounds
	pos, dur, canSeek, _ := a.touchSeekMeta()
	in := touchInput{
		X: ev.X, Y: ev.Y, StageW: b.W, StageH: b.H, Time: now,
		CanSeek: canSeek,
		Pos:     pos, Duration: dur, Brightness: cfg.BrightnessFactor, Volume: a.volume,
	}
	switch ev.Kind {
	case ui.InputPointerDown:
		if ev.Button != 0 {
			return false
		}
		a.pictureTap.pending = false
		in.Kind = tInDown
		// Swallow Down so pictureInput's mouse logic never sees it.
		acts := a.tr.mach.handle(in)
		a.execTouchActions(c, acts)
		return true
	case ui.InputPointerMove:
		if a.tr.mach.phase == tgIdle && !a.tr.mach.tapPending {
			return true
		}
		in.Kind = tInMove
		acts := a.tr.mach.handle(in)
		a.execTouchActions(c, acts)
		return true
	case ui.InputPointerUp:
		if ev.Button != 0 {
			return false
		}
		if a.tr.mach.phase == tgIdle {
			return true // swallow touch up so mainline never toggles pause
		}
		in.Kind = tInUp
		if ev.Canceled {
			in.Kind = tInCancel
		}
		acts := a.tr.mach.handle(in)
		a.execTouchActions(c, acts)
		return true
	case ui.InputScroll:
		// TouchGesture scrolls from fingers: swallow so mainline doesn't wheel-step during touch mode.
		if dev.touchLike() || cfg.EnableTouchGestures {
			return true
		}
	}
	return false
}

func touchDeviceFromInput(ev ui.InputEvent) touchDevice {
	switch ev.Pointer {
	case ui.PointerPen:
		return touchDevPen
	case ui.PointerTouch:
		return touchDevFinger
	default:
		return touchDevMouse
	}
}

func (a *app) touchRecentlyTouched() bool {
	return !a.tr.lastTouchStamp.IsZero() && time.Since(a.tr.lastTouchStamp) < 500*time.Millisecond
}

// touchFingersLive reports whether Element.Touches() delivered finger contacts recently,
// meaning mygo's own TouchGesture output must be swallowed rather than re-fed.
func (a *app) touchFingersLive() bool {
	return a.tr.fingerTouchesActive || (!a.tr.lastFingerTouchAt.IsZero() && time.Since(a.tr.lastFingerTouchAt) < 700*time.Millisecond)
}

// touchWrapPictureInput wraps any videoInput / biliPictureInput function for long-video players.
func (a *app) touchWrapPictureInput(orig func(ui.InputEvent) bool) func(ui.InputEvent) bool {
	return func(ev ui.InputEvent) bool {
		cfg := a.touchCfg()
		if !cfg.EnableTouchGestures {
			return orig(ev)
		}
		// 捏合缩放功能已删除：InputZoom 一律吞掉。
		if ev.Kind == ui.InputZoom {
			return true
		}
		if ev.Pointer == ui.PointerMouse || ev.Pointer == 0 {
			return orig(ev)
		}
		if ev.Kind == ui.InputScroll {
			return false
		}
		if cfg.NativeInputBoost && a.touchNativeBridgeActive() {
			// 已被原生桥处理的笔/无签名触摸事件在 picture 层吞掉补发事件，防重复。
			return true
		}
		dev := touchDeviceFromInput(ev)
		if dev.touchLike() {
			return a.touchFallbackEvent(nil, ev, dev)
		}
		return orig(ev)
	}
}

// touchEscape handles Esc: hides touch-pinned controls or cancels an active touch boost first.
func (a *app) touchEscape() bool {
	if a.tr.touchHUDOn || a.tr.touchHideForce {
		a.tr.touchHUDOn, a.tr.touchHideForce, a.tr.touchClearTemp = false, false, false
		a.applyTouchHUDFlags(nil)
		a.redraw()
		return true
	}
	return false
}

// touchOverlayRender draws brightness veil, seek preview OSD and hint capsule inside stage box.
func (a *app) touchOverlayRender(c *ui.Context) {
	cfg := a.touchCfg()
	if !cfg.EnableTouchGestures {
		return
	}
	br := cfg.BrightnessFactor
	if br <= 0 {
		br = 1
	}
	if cfg.LeftBrightness && br < 0.995 {
		alpha := min(max((1-br)*0.85, 0), 0.75)
		ui.Box(c.Key("touch-bright-veil")).Absolute().Top(0).Left(0).Right(0).Bottom(0).
			Background(ui.RGBA(0, 0, 0, float32(alpha))).PassThrough().ZIndex(36)
	}
	if a.tr.seekPreview {
		from, to, dur := a.tr.seekFrom, a.tr.seekTarget, a.tr.seekDur
		diffSec := int64((to - from) / time.Second)
		sign := "+"
		if diffSec < 0 {
			sign = "-"
			diffSec = -diffSec
		}
		label := clock(to) + " / " + clock(dur) + "  (" + sign + fmtTouchClockSec(diffSec) + ")"
		frac := float32(0)
		if dur > 0 {
			frac = min(max(float32(to)/float32(dur), 0), 1)
		}
		ui.Column(c.Key("touch-seek-osd")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Justify(ui.Center).AlignItems(ui.Center).PassThrough().ZIndex(46).Children(func() {
			ui.Column(c).Padding(12, 18, 14, 18).Gap(8).Radius(14).Background(ui.RGBA(18, 20, 28, 0.88)).Border(1, ui.RGBA(255, 255, 255, 0.16)).AlignItems(ui.Center).Children(func() {
				ui.Text(c, label).FontSize(14).FontWeight(boldWeight(600)).TextColor(white).SingleLine()
				ui.Box(c).Width(220).Height(4).Radius(2).Background(ui.RGBA(255, 255, 255, 0.2)).Children(func() {
					ui.Box(c).Width(220 * frac).Height(4).Radius(2).Background(pal.accent)
				})
			})
		})
	}
	if a.tr.hintLabel != "" {
		ui.Column(c.Key("touch-hint-osd")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Justify(ui.Center).AlignItems(ui.Center).PassThrough().ZIndex(47).Children(func() {
			ui.Column(c).Padding(12, 20, 12, 20).Gap(4).Radius(18).Background(ui.RGBA(18, 20, 28, 0.86)).Border(1, ui.RGBA(255, 255, 255, 0.14)).AlignItems(ui.Center).Children(func() {
				ui.Text(c, tl(a.tr.hintLabel)).FontSize(14).FontWeight(boldWeight(600)).TextColor(white).SingleLine()
				if a.tr.hintDetail != "" {
					ui.Text(c, tl(a.tr.hintDetail)).FontSize(11.5).TextColor(ui.RGBA(255, 255, 255, 0.72)).SingleLine()
				}
			})
		})
	}
}

func fmtTouchClockSec(s int64) string {
	if s >= 3600 {
		return itoaT(s/3600) + ":" + pad2T(s%3600/60) + ":" + pad2T(s%60)
	}
	return itoaT(s/60) + ":" + pad2T(s%60)
}

func itoaT(v int64) string {
	s := ""
	if v == 0 {
		return "0"
	}
	for v > 0 {
		s = string(rune('0'+v%10)) + s
		v /= 10
	}
	return s
}

func pad2T(v int64) string {
	if v < 10 {
		return "0" + itoaT(v)
	}
	return itoaT(v)
}

var _ = math.Abs
