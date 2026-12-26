package app

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// 通过舞台最外层 box 的 Element.Touches() 直接读取原始手指触点（覆盖画面及按钮、字幕等所有子层）。
// 每帧 build 阶段读取；touchTracker 在一帧内若发生多次 pass，未变化的触点 Phase 为 TouchStationary。
//
// 手势模型：单指单击显隐控制栏 / 双击播放暂停 / 横拖进度 / 上下滑切台 / 亮度音量（可选）；
// 多指落下时取消单指手势并短暂静默，避免误触发。

func (a *app) touchConsumeFingers(c *ui.Context, fingers []ui.Touch, w, h float32, active bool) {
	if len(fingers) > 0 {
		a.tr.lastFingerTouchAt = time.Now()
	}
	cfg := a.touchCfg()
	if !active {
		if a.tr.fingerTouchesActive && a.tr.mach != nil {
			a.execTouchActions(c, a.tr.mach.cancelGesture())
		}
		a.tr.fingerTouchesActive = false
		return
	}
	if !cfg.EnableTouchGestures || a.settingsOpen {
		return
	}

	// 多指（>=2）：取消单指手势并进入静默窗口，避免双指手势被误判为单指纵向拖动（切台）。
	if len(fingers) >= 2 {
		if a.tr.fingerTouchesActive && a.tr.mach != nil {
			a.execTouchActions(c, a.tr.mach.cancelGesture())
		}
		a.tr.fingerTouchesActive = false
		a.tr.activeFingerID = 0
		a.tr.pinchActive = true
		a.tr.pinchUntil = time.Now().Add(350 * time.Millisecond)
		return
	}
	if len(fingers) == 0 {
		return
	}

	// 刚松开双指后的短静默窗口内忽略残留单指触点，避免松手误触发单击/切台。
	if a.tr.pinchActive {
		if time.Now().Before(a.tr.pinchUntil) {
			for _, f := range fingers {
				if f.Phase == ui.TouchBegan {
					return
				}
			}
		}
		a.tr.pinchActive = false
	}

	if a.tr.mach == nil {
		a.tr.mach = newTouchMachine(cfg)
	}
	// 选择第一根主手指（或仍在跟踪的那根 ID）。
	var chosen *ui.Touch
	for i := range fingers {
		f := &fingers[i]
		if a.tr.activeFingerID != 0 && f.ID == a.tr.activeFingerID {
			chosen = f
			break
		}
		if chosen == nil && f.Phase != ui.TouchStationary {
			chosen = f
		}
	}
	if chosen == nil {
		return
	}

	now := time.Now()
	pos, dur, canSeek, _ := a.touchSeekMeta()
	album := false
	if s := a.shownVideo(); s != nil && len(s.photos()) > 1 {
		album = true
	}
	in := touchInput{
		X: chosen.X, Y: chosen.Y, StageW: w, StageH: h, Time: now,
		CanSeek: canSeek,
		Pos:     pos, Duration: dur, Album: album, Device: touchDevFinger,
		Brightness: cfg.BrightnessFactor, Volume: a.volume,
	}

	switch chosen.Phase {
	case ui.TouchBegan:
		if a.tr.mach.phase != tgIdle {
			a.execTouchActions(c, a.tr.mach.cancelGesture())
		}
		a.tr.fingerTouchesActive = true
		a.tr.activeFingerID = chosen.ID
		a.pictureTap.pending = false
		in.Kind = tInDown
	case ui.TouchMoved:
		if !a.tr.fingerTouchesActive {
			return
		}
		in.Kind = tInMove
	case ui.TouchEnded:
		if !a.tr.fingerTouchesActive {
			return
		}
		a.tr.fingerTouchesActive = false
		a.tr.activeFingerID = 0
		in.Kind = tInUp
	case ui.TouchCanceled:
		if !a.tr.fingerTouchesActive {
			return
		}
		a.tr.fingerTouchesActive = false
		a.tr.activeFingerID = 0
		in.Kind = tInCancel
	default:
		// TouchStationary：手指没动，不喂给状态机。
		return
	}
	acts := a.tr.mach.handle(in)
	a.execTouchActions(c, acts)
	// 单击延迟确认（区分单击/双击）需要 250ms 后触发一次 tick；用墙钟定时器驱动。
	a.touchArmTapTimer()
}

// touchArmTapTimer 调度单击延迟确认的 tick（250ms 后确认不是双击）。
func (a *app) touchArmTapTimer() {
	if a.tr.mach == nil || a.win == nil || !a.tr.mach.tapPending {
		return
	}
	at := a.tr.mach.tapAt.Add(touchTapWindow)
	d := time.Until(at)
	if d < 5*time.Millisecond {
		d = 5 * time.Millisecond
	}
	a.tr.timerGen++
	gen := a.tr.timerGen
	time.AfterFunc(d, func() {
		a.win.Update(func() {
			if a.tr.timerGen != gen || a.tr.mach == nil || !a.tr.mach.tapPending {
				return
			}
			acts := a.tr.mach.handle(touchInput{Kind: tInTick, Time: time.Now()})
			a.execTouchActions(nil, acts)
		})
	})
}

// touchHandleStageBoxInput 在抖音舞台外层 box.HandleInput 中调用（返回 true 表示已消费）。
// 手指滑动产生的手势已由 box.Touches() 状态机处理，这里拦截 mygo TouchGesture 补发的
// PointerTouch 精准滚动以免重复切台；同时根据「上下滑动切视频」开关决定手指滑动能否切台。
func (a *app) touchHandleStageBoxInput(ev ui.InputEvent) bool {
	cfg := a.touchCfg()
	if !cfg.EnableTouchGestures {
		return false
	}
	// 多指手势静默窗口内：吞掉滚动/缩放，避免被当成上下滑切台。
	if a.tr.pinchActive && time.Now().Before(a.tr.pinchUntil) {
		return true
	}
	if ev.Kind == ui.InputScroll {
		// 物理鼠标滚轮：非精准滚轮（传统滚轮步进）或明确的 PointerMouse 直接放行主线。
		if !ev.Precise && ev.Pointer != ui.PointerTouch {
			return false
		}
		if !a.touchFingerRecentlyActive() {
			// 非近期手指触点产生的精准滚动（如触控板双指滑动）：主线原行为完全保留。
			return false
		}
		// 手指滑动窗口内：若手势状态机当前正在处理本次按压（含刚切过台），吞掉 TouchGesture 补发的
		// Precise 滚动防止双切；若状态机空闲（例如部分区域 Touches 未接管），让主线原生滑动切台兜底。
		if cfg.VerticalStep {
			busy := a.tr.mach != nil && (a.tr.mach.busy() || a.tr.mach.phase != tgIdle)
			return busy
		}
		// 「上下滑动切视频」开关关闭：拦截手指纵向精准滚动，彻底禁止手指上下滑切台。
		return true
	}
	// 捏合缩放功能已删除：吞掉 InputZoom，避免触控板/触屏捏合被当成滚动切台。
	if ev.Kind == ui.InputZoom {
		return true
	}
	return false
}

func (a *app) touchFingerRecentlyActive() bool {
	return a.tr.fingerTouchesActive || (!a.tr.lastFingerTouchAt.IsZero() && time.Since(a.tr.lastFingerTouchAt) < 450*time.Millisecond)
}
