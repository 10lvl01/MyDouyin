package app

import (
	"math"
	"strconv"
	"time"
)

// 纯 Go 单指触摸/触控笔手势状态机（「额外扩展」页）。
// 只处理触摸与笔输入，普通鼠标从不进入此状态机；在 UI 线程执行。

type touchDevice uint8

const (
	touchDevNone touchDevice = iota
	touchDevMouse
	touchDevFinger
	touchDevPen
)

func (d touchDevice) touchLike() bool { return d == touchDevFinger || d == touchDevPen }

type touchInputKind uint8

const (
	tInDown touchInputKind = iota
	tInMove
	tInUp
	tInCancel
	tInTick
)

type touchInput struct {
	Kind       touchInputKind
	Device     touchDevice
	X, Y       float32 // 目标区域（舞台 box）内的本地 DIP 坐标
	StageW     float32
	StageH     float32
	Time       time.Time
	CanSeek    bool
	Pos        time.Duration
	Duration   time.Duration
	Album      bool
	Brightness float64
	Volume     float64
}

type touchActionKind uint8

const (
	taNone touchActionKind = iota
	taToggleControls
	taPlayPause
	taLike
	taFullscreen
	taSeekPreview
	taSeekCommit
	taStepVideo
	taStepPhoto
	taBrightness
	taVolume
	taHint
	taHintClear
)

type touchAction struct {
	Kind       touchActionKind
	X, Y       float32
	Target     time.Duration
	Rate       float64
	FromPaused bool
	Preview    bool
	Dir        int
	Value      float64
	Label      string
	Detail     string
}

type touchPhase uint8

const (
	tgIdle touchPhase = iota
	tgPressing
	tgSeek
	tgAlbumSwipe
	tgStep
	tgSwiped // 本次按压已经切过台，余下移动直到抬手不再触发其它手势
	tgLevelDrag
)

const touchTapWindow = 250 * time.Millisecond

// 判定拖动前的位移容差：手指/笔尖物理抖动经常超过 10 DIP，放宽到 26 DIP 防止微颤误触发滑动。
const holdSlop = 26

func touchSeekSpan(dur time.Duration, mode string) time.Duration {
	if dur <= 0 {
		return 60 * time.Second
	}
	if mode == "ratio" {
		return min(max(dur/10, time.Minute), 10*time.Minute)
	}
	return min(dur, 60*time.Second)
}

func touchSeekDelta(dur time.Duration, w, dx float32, mode string) time.Duration {
	if w < 1 || dur <= 0 {
		return 0
	}
	return time.Duration(float64(dx) / float64(w) * float64(touchSeekSpan(dur, mode)))
}

type touchMachine struct {
	cfg touchSettings

	phase        touchPhase
	x0, y0       float32
	lastX, lastY float32
	anchorY      float32
	startAt      time.Time
	startPos     time.Duration
	startDur     time.Duration
	stageW       float32
	stageH       float32
	bright       float64
	vol          float64
	album        bool
	levelBright  bool

	tapPending bool
	tapAt      time.Time
	tapX, tapY float32
}

func newTouchMachine(cfg touchSettings) *touchMachine {
	return &touchMachine{cfg: normalizeTouchSettings(cfg)}
}

func (m *touchMachine) setConfig(cfg touchSettings) {
	m.cfg = normalizeTouchSettings(cfg)
}

// slop() 用于抬手时区分「点按」与「非点按拖动」，保持合理灵敏（14 DIP）。
func (m *touchMachine) slop() float32 { return 14 }

func (m *touchMachine) busy() bool {
	return m.phase == tgSeek || m.phase == tgLevelDrag || m.phase == tgStep || m.phase == tgSwiped
}

func (m *touchMachine) nextTimer() (time.Time, bool) {
	if m.tapPending {
		return m.tapAt.Add(touchTapWindow), true
	}
	return time.Time{}, false
}

func (m *touchMachine) runTap() []touchAction {
	switch m.cfg.TapAction {
	case "play_pause":
		return []touchAction{{Kind: taPlayPause}}
	case "none":
		return nil
	default:
		return []touchAction{{Kind: taToggleControls}}
	}
}

func (m *touchMachine) runDoubleTap() []touchAction {
	switch m.cfg.DoubleTapAction {
	case "like":
		return []touchAction{{Kind: taLike, X: m.tapX, Y: m.tapY}}
	case "fullscreen":
		return []touchAction{{Kind: taFullscreen}}
	case "none":
		return nil
	default:
		return []touchAction{{Kind: taPlayPause}}
	}
}

func (m *touchMachine) handle(in touchInput) []touchAction {
	m.cfg = normalizeTouchSettings(m.cfg)
	switch in.Kind {
	case tInTick:
		return m.tick(in)
	case tInCancel:
		return m.cancelGesture()
	}

	if in.Kind == tInDown {
		m.lastX, m.lastY = in.X, in.Y
		m.phase = tgPressing
		m.x0, m.y0, m.anchorY = in.X, in.Y, in.Y
		m.startAt = in.Time
		m.startPos, m.startDur = in.Pos, in.Duration
		m.stageW, m.stageH = in.StageW, in.StageH
		m.bright, m.vol = in.Brightness, in.Volume
		if m.bright <= 0 {
			m.bright = 1
		}
		m.album = in.Album
		return nil
	}

	m.lastX, m.lastY = in.X, in.Y

	switch m.phase {
	case tgPressing:
		switch in.Kind {
		case tInMove:
			dx, dy := in.X-m.x0, in.Y-m.y0
			adx, ady := float32(math.Abs(float64(dx))), float32(math.Abs(float64(dy)))
			if max(adx, ady) < holdSlop {
				return nil
			}
			m.tapPending = false
			if ady > adx*1.1 {
				if m.cfg.LeftBrightness && m.stageW > 0 && m.x0 < m.stageW*0.5 {
					m.phase = tgLevelDrag
					m.levelBright = true
					m.anchorY = in.Y
					return m.brightnessByDelta(0)
				}
				if m.cfg.RightVolume && m.stageW > 0 && m.x0 >= m.stageW*0.5 {
					m.phase = tgLevelDrag
					m.levelBright = false
					m.anchorY = in.Y
					return m.volumeByDelta(0, m.stageH)
				}
				if m.cfg.VerticalStep {
					m.phase = tgStep
					return m.stepCheck(dy)
				}
				// 上下滑动切视频关闭：不进入状态机其它分支，静默到抬手，且不触发单击。
				m.phase = tgSwiped
				return nil
			}
			if adx > ady*1.1 {
				if m.album {
					m.phase = tgAlbumSwipe
					return nil
				}
				if m.cfg.HorizontalSeek && in.CanSeek && m.startDur > 0 {
					m.phase = tgSeek
					return []touchAction{m.seekPreview(in.X)}
				}
				m.phase = tgSwiped
				return nil
			}
			// 斜向拖动且尚未达到明显方向：保持按压状态。
			return nil
		case tInUp:
			m.phase = tgIdle
			dx, dy := float64(in.X-m.x0), float64(in.Y-m.y0)
			if math.Hypot(dx, dy) > float64(m.slop()) {
				return nil
			}
			return m.tapped(in)
		}

	case tgSeek:
		switch in.Kind {
		case tInMove:
			return []touchAction{m.seekPreview(in.X)}
		case tInUp:
			m.phase = tgIdle
			target := m.targetAt(in.X)
			out := []touchAction{{Kind: taSeekPreview, Preview: false}}
			if math.Abs(float64(in.X-m.x0)) >= 8 {
				out = append(out, touchAction{Kind: taSeekCommit, Target: target})
			}
			return out
		}

	case tgAlbumSwipe:
		if in.Kind == tInUp {
			m.phase = tgIdle
			dx := in.X - m.x0
			if math.Abs(float64(dx)) >= 40 {
				dir := -1
				if dx > 0 {
					dir = 1
				}
				return []touchAction{{Kind: taStepPhoto, Dir: dir}}
			}
		}

	case tgStep:
		switch in.Kind {
		case tInMove:
			return m.stepCheck(in.Y - m.y0)
		case tInUp:
			m.phase = tgIdle
			return []touchAction{{Kind: taHintClear}}
		}

	case tgSwiped:
		if in.Kind == tInUp {
			m.phase = tgIdle
		}
		return nil

	case tgLevelDrag:
		switch in.Kind {
		case tInMove:
			if m.levelBright {
				dy := in.Y - m.anchorY
				m.anchorY = in.Y
				return m.brightnessByDelta(dy)
			}
			dy := in.Y - m.anchorY
			m.anchorY = in.Y
			return m.volumeByDelta(dy, m.stageH)
		case tInUp:
			m.phase = tgIdle
			return nil
		}
	}
	return nil
}

// stepCheck 在手势过程中一旦纵向位移达到 56 DIP 立即切台一次（手机抖音手感），
// 随后进入 tgSwiped 直到抬手，保证一次手势最多切一条。无中途提示。
func (m *touchMachine) stepCheck(dy float32) []touchAction {
	if dy <= -56 {
		m.phase = tgSwiped
		return []touchAction{{Kind: taStepVideo, Dir: 1}}
	}
	if dy >= 56 {
		m.phase = tgSwiped
		return []touchAction{{Kind: taStepVideo, Dir: -1}}
	}
	return nil
}

func (m *touchMachine) tick(in touchInput) []touchAction {
	var out []touchAction
	if m.tapPending && !in.Time.Before(m.tapAt.Add(touchTapWindow)) {
		m.tapPending = false
		m.tapAt = time.Time{}
		out = append(out, m.runTap()...)
	}
	return out
}

func formatRateStr(r float64) string {
	return strconv.FormatFloat(r, 'f', -1, 64) + "×"
}

func (m *touchMachine) tapped(in touchInput) []touchAction {
	if m.cfg.DoubleTapAction != "none" {
		if m.tapPending && in.Time.Sub(m.tapAt) <= touchTapWindow && math.Hypot(float64(in.X-m.tapX), float64(in.Y-m.tapY)) < 40 {
			m.tapPending = false
			m.tapAt = time.Time{}
			return m.runDoubleTap()
		}
		m.tapPending = true
		m.tapAt = in.Time
		m.tapX, m.tapY = in.X, in.Y
		return nil
	}
	m.tapPending = false
	m.tapAt = time.Time{}
	return m.runTap()
}

func (m *touchMachine) targetAt(x float32) time.Duration {
	target := m.startPos + touchSeekDelta(m.startDur, m.stageW, x-m.x0, m.cfg.SeekSpanMode)
	if m.startDur > 0 {
		return min(max(target, 0), m.startDur)
	}
	return max(target, 0)
}

func (m *touchMachine) seekPreview(x float32) touchAction {
	return touchAction{Kind: taSeekPreview, Target: m.targetAt(x), Preview: true}
}

func (m *touchMachine) brightnessByDelta(dy float32) []touchAction {
	const span = float32(260)
	v := min(max(m.bright-float64(dy)/float64(span), 0.25), 1.0)
	m.bright = v
	return []touchAction{{Kind: taBrightness, Value: v}}
}

func (m *touchMachine) volumeByDelta(dy, stageH float32) []touchAction {
	span := stageH * 0.5
	if span < 120 {
		span = 120
	}
	v := min(max(m.vol-float64(dy)/float64(span), 0), 1)
	m.vol = v
	return []touchAction{{Kind: taVolume, Value: v}}
}

func (m *touchMachine) cancelGesture() []touchAction {
	out := make([]touchAction, 0, 2)
	if m.phase == tgSeek {
		out = append(out, touchAction{Kind: taSeekPreview, Preview: false})
	}
	out = append(out, touchAction{Kind: taHintClear})
	cfg := m.cfg
	*m = touchMachine{cfg: cfg}
	return out
}
