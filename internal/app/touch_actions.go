package app

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// playerMenuOpen reports whether any player's secondary picker menu (quality,
// speed, volume, subtitles, danmaku settings ...) is currently shown. While one
// is open, the touch single-tap HUD toggle must not run, or it would hide the
// control bar and close the menu right after the button opened it.
func (a *app) playerMenuOpen() bool {
	if a.hg != nil && a.hg.player != nil {
		hp := a.hg.player
		if hp.qualityOpen || hp.speedOpen || hp.volumeOpen || hp.subtitleOpen || hp.dmSettingsOpen {
			return true
		}
	}
	if a.bili != nil && a.bili.player != nil {
		bp := a.bili.player
		if bp.qualityOpen || bp.speedOpen || bp.volumeOpen || bp.subtitleOpen || bp.dmSettingsOpen || bp.chaptersOpen || bp.coinOpen || bp.favOpen {
			return true
		}
	}
	if a.rr != nil && a.rr.player != nil {
		rp := a.rr.player
		if rp.qualityOpen || rp.speedOpen || rp.volumeOpen || rp.subtitleOpen || rp.dmSettingsOpen {
			return true
		}
	}
	if a.scaleOpen { // 抖音画面比例/清晰度 menu
		return true
	}
	return false
}

// execTouchActions executes machine actions (c may be nil outside build).
func (a *app) execTouchActions(c *ui.Context, acts []touchAction) {
	if len(acts) == 0 {
		return
	}
	now := time.Now()
	if c != nil {
		now = c.Now()
	}
	for _, act := range acts {
		switch act.Kind {
		case taToggleControls:
			if a.playerMenuOpen() {
				// 二级菜单（清晰度/倍速等）打开期间不做控制栏显隐，避免把刚点开的菜单藏掉。
				continue
			}
			a.touchToggleHUD()
		case taPlayPause:
			a.pictureTap.pending = false
			a.tr.touchHUDOn = false
			a.tr.touchClearTemp = false
			if fn := a.playPause(false, false); fn != nil {
				fn()
			}
			a.redraw()
		case taLike:
			if s := a.shownVideo(); s != nil && s.v.Live == nil {
				a.likeOn(s)
				a.likeHeartSeq++
				b := a.tr.picBounds
				a.likeHeart = likeHeart{slot: s, x: act.X + b.W/2, y: act.Y + b.H/2, at: now, id: a.likeHeartSeq}
				if b.W > 0 {
					a.likeHeart.x = b.X + act.X
					a.likeHeart.y = b.Y + act.Y
				}
			}
			a.redraw()
		case taFullscreen:
			a.toggleFullScreen()
			a.redraw()
		case taSeekPreview:
			_, dur, _, _ := a.touchSeekMeta()
			if act.Preview {
				if !a.tr.seekPreview {
					pos, d, _, _ := a.touchSeekMeta()
					a.tr.seekFrom = pos
					if dur > 0 {
						d = dur
					}
					a.tr.seekDur = d
				}
			}
			a.tr.seekPreview = act.Preview
			a.tr.seekTarget = act.Target
			if dur > 0 {
				a.tr.seekDur = dur
			}
			a.redraw()
		case taSeekCommit:
			a.tr.seekPreview = false
			if _, _, _, seek := a.touchSeekMeta(); seek != nil {
				seek(act.Target)
			}
			a.redraw()
		case taStepVideo:
			a.tr.touchHUDOn = false
			a.tr.touchClearTemp = false
			if step := a.playerStep(); step != nil {
				step(act.Dir)
			} else {
				a.step(act.Dir)
			}
			a.redraw()
		case taStepPhoto:
			if p := a.cur(); p != nil && p.idx < len(p.list) {
				a.stepPhoto(p.list[p.idx], act.Dir)
			}
			a.redraw()
		case taBrightness:
			cfg := a.touchCfg()
			cfg.BrightnessFactor = act.Value
			a.touchBrightness = act.Value
			a.setTouchCfg(cfg)
			a.saveSettings()
			a.redraw()
		case taVolume:
			a.setVolume(act.Value, false)
			a.indicator = a.volumeIndicator(a.volume)
			a.redraw()
		case taHint:
			a.tr.hintLabel, a.tr.hintDetail = act.Label, act.Detail
			a.tr.hintUntil = now.Add(800 * time.Millisecond)
			a.redraw()
		case taHintClear:
			a.tr.hintLabel, a.tr.hintDetail = "", ""
			a.redraw()
		}
	}
}

var _ = ui.Rect{}
