package app

import (
	"encoding/json"
	"slices"
	"strconv"

	"github.com/egoist/mygo/ui"
)

// 设置页「额外扩展」与全部新增功能参数。
const touchPageName = "额外扩展"

var iconSettingsTouch = strokeIcon(`<line x1="21" y1="4" x2="14" y2="4"/><line x1="10" y1="4" x2="3" y2="4"/><line x1="21" y1="12" x2="12" y2="12"/><line x1="8" y1="12" x2="3" y2="12"/><line x1="21" y1="20" x2="16" y2="20"/><line x1="12" y1="20" x2="3" y2="20"/><circle cx="12" cy="4" r="2"/><circle cx="10" cy="12" r="2"/><circle cx="14" cy="20" r="2"/><circle cx="19" cy="16" r="1.6" fill="currentColor" stroke="none"/>`)

// touchSettings 是一个全部字段可比较的 struct，settings.equal 只需一行 ==。
// 所有开关默认合并官方主线友好：EnableTouchGestures 总开关打开即启用触摸方案；
// 关闭总开关后，触摸/笔完全回到主线默认行为，所有覆盖主线手势的功能一并失效。
type touchSettings struct {
	EnableTouchGestures bool `json:"enableTouchGestures"` // 总开关：触摸/笔手势适配（默认开）
	PenHoverControls    bool `json:"penHoverControls"`    // 笔悬停唤醒控制栏（默认开）
	NativeInputBoost    bool `json:"nativeInputBoost"`    // Windows 子类化原始指针输入增强（默认开）

	TapAction       string `json:"tapAction"`       // toggle_controls(默认) | play_pause | none
	DoubleTapAction string `json:"doubleTapAction"` // play_pause(默认) | like | fullscreen | none
	HorizontalSeek  bool   `json:"horizontalSeek"`  // 左右拖动调进度（默认开）
	SeekSpanMode    string `json:"seekSpanMode"`    // fixed60(默认) | ratio
	VerticalStep    bool   `json:"verticalStep"`    // 上下滑动切视频（默认开）

	LeftBrightness   bool    `json:"leftBrightness"`   // 左半屏上下滑亮度（默认关）
	RightVolume      bool    `json:"rightVolume"`      // 右半屏上下滑音量（默认关）
	BrightnessFactor float64 `json:"brightnessFactor"` // 当前亮度系数 0.25..1（默认 1）

}

func defaultTouchSettings() touchSettings {
	return touchSettings{
		EnableTouchGestures: true,
		PenHoverControls:    true,
		NativeInputBoost:    true,
		TapAction:           "toggle_controls",
		DoubleTapAction:     "play_pause",
		HorizontalSeek:      true,
		SeekSpanMode:        "fixed60",
		VerticalStep:        true,
		LeftBrightness:      false,
		RightVolume:         false,
		BrightnessFactor:    1,
	}
}

func normalizeTouchSettings(t touchSettings) touchSettings {
	if !slices.Contains([]string{"toggle_controls", "play_pause", "none"}, t.TapAction) {
		t.TapAction = "toggle_controls"
	}
	if !slices.Contains([]string{"play_pause", "like", "fullscreen", "none"}, t.DoubleTapAction) {
		t.DoubleTapAction = "play_pause"
	}
	if !slices.Contains([]string{"fixed60", "ratio"}, t.SeekSpanMode) {
		t.SeekSpanMode = "fixed60"
	}
	if t.BrightnessFactor <= 0 || t.BrightnessFactor > 1 {
		t.BrightnessFactor = 1
	}
	return t
}

// mergeTouchFromRaw 把 JSON 里的 Touch 子对象覆盖到默认值上，
// 未出现的字段（包括默认 true 的布尔开关）保留默认值。
func mergeTouchFromRaw(raw json.RawMessage, def touchSettings) touchSettings {
	out := def
	if len(raw) == 0 {
		return normalizeTouchSettings(out)
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return normalizeTouchSettings(out)
	}
	setBool := func(k string, p *bool) {
		if v, ok := m[k]; ok {
			var b bool
			if json.Unmarshal(v, &b) == nil {
				*p = b
			}
		}
	}
	setStr := func(k string, p *string) {
		if v, ok := m[k]; ok {
			var s string
			if json.Unmarshal(v, &s) == nil {
				*p = s
			}
		}
	}
	setF64 := func(k string, p *float64) {
		if v, ok := m[k]; ok {
			var f float64
			if json.Unmarshal(v, &f) == nil {
				*p = f
			}
		}
	}
	setBool("enableTouchGestures", &out.EnableTouchGestures)
	setBool("penHoverControls", &out.PenHoverControls)
	setBool("nativeInputBoost", &out.NativeInputBoost)
	setStr("tapAction", &out.TapAction)
	setStr("doubleTapAction", &out.DoubleTapAction)
	setBool("horizontalSeek", &out.HorizontalSeek)
	setStr("seekSpanMode", &out.SeekSpanMode)
	setBool("verticalStep", &out.VerticalStep)
	setBool("leftBrightness", &out.LeftBrightness)
	setBool("rightVolume", &out.RightVolume)
	setF64("brightnessFactor", &out.BrightnessFactor)
	return normalizeTouchSettings(out)
}

func (a *app) touchCfg() touchSettings {
	return normalizeTouchSettings(a.touchSettings)
}

func (a *app) setTouchCfg(t touchSettings) {
	a.touchSettings = normalizeTouchSettings(t)
}

func touchOverrideBadge(c *ui.Context) {
	ui.Row(c).Height(20).PaddingX(6).Radius(5).AlignItems(ui.Center).
		Background(pal.accent.Alpha(0.15)).Border(1, pal.accent.Alpha(0.35)).Children(func() {
		ui.Text(c, tl("覆盖主线")).FontSize(10.5).FontWeight(boldWeight(600)).TextColor(pal.accent).SingleLine()
	})
}

func touchRow(s *settingsUI, label, note string, overrides bool, control func()) {
	if s.searching() {
		s.row(label, note, control)
		return
	}
	c := s.c
	if s.rows > 0 {
		ui.Box(c).Height(1).Margin(0, 16, 0, 16).Background(pal.hairline)
	}
	s.rows++
	ui.Row(c).Gap(12).AlignItems(ui.Center).MinHeight(52).Padding(11, 16, 11, 16).Children(func() {
		ui.Column(c).Gap(3).Grow(1).Shrink(1).MinWidth(0).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, tl(label)).FontSize(13.5).FontWeight(500).TextColor(pal.text).Shrink(1)
				if overrides {
					touchOverrideBadge(c)
				}
			})
			if note != "" {
				ui.Text(c, tl(note)).FontSize(12).TextColor(pal.muted)
			}
		})
		if control != nil {
			control()
		}
	})
}

func touchSwitchRow(s *settingsUI, key, label, note string, overrides bool, get func() bool, set func(bool)) {
	touchRow(s, label, note, overrides, func() {
		v := get()
		if ui.Switch(s.c.Key(key), &v).Label(tl(label)).Changed() {
			set(v)
		}
	})
}

func touchSegRow(s *settingsUI, key, label, note string, overrides bool, cur string, opts []string, onPick func(string)) {
	touchRow(s, label, note, overrides, func() {
		s.seg(key, label, cur, opts, onPick)
	})
}

func touchSegIntRow(s *settingsUI, key, label, note string, cur int, opts []int, unit string, onPick func(int)) {
	labels := make([]string, len(opts))
	curLabel := ""
	for i, v := range opts {
		labels[i] = strconv.Itoa(v) + unit
		if v == cur {
			curLabel = labels[i]
		}
	}
	touchSegRow(s, key, label, note, false, curLabel, labels, func(picked string) {
		for i, l := range labels {
			if l == picked {
				onPick(opts[i])
				return
			}
		}
	})
}

func touchSegFloatRow(s *settingsUI, key, label, note string, cur float64, opts []float64, onPick func(float64)) {
	labels := make([]string, len(opts))
	curLabel := ""
	for i, v := range opts {
		labels[i] = formatRateStr(v)
		if v == cur {
			curLabel = labels[i]
		}
	}
	touchSegRow(s, key, label, note, false, curLabel, labels, func(picked string) {
		for i, l := range labels {
			if l == picked {
				onPick(opts[i])
				return
			}
		}
	})
}

func (a *app) settingsTouchBody(s *settingsUI) {
	c := s.c
	t := a.touchCfg()

	if !s.searching() {
		warn := ui.Hex("#e6a23c")
		ui.Row(c.Key("touch-banner")).Gap(12).Margin(4, 0, 10, 4).Padding(12, 14, 12, 14).Radius(12).
			Background(warn.Alpha(float32(onOff(pal.dark, 0.12, 0.14)))).Border(1, warn.Alpha(0.4)).
			Label(tl("本页为定制扩展功能")).Children(func() {
			ui.Icon(c, iconInfoCircleTouch).Size(20, 20).TextColor(warn).Shrink(0)
			ui.Column(c).Gap(4).Grow(1).Shrink(1).MinWidth(0).Children(func() {
				ui.Text(c, tl("本页为定制扩展功能，部分开关会改变主线默认交互")).FontSize(13).FontWeight(boldWeight(600)).TextColor(pal.strong)
				ui.Text(c, tl("本页集中存放本分支自行添加的功能。开启「启用触摸与笔手势适配」后，手指与笔的点击、双击、长按、拖动将按本页规则响应，覆盖主线原有的播放/暂停、双击点赞与触控板滚轮模拟逻辑（普通鼠标操作不受影响）。下方标注「覆盖主线」的选项会改变原有行为，关闭对应开关即可恢复主线默认表现。")).FontSize(12).TextColor(pal.muted)
			})
		})
	}

	s.group("触摸与笔总开关", func() {
		touchSwitchRow(s, "touch-enabled", "启用触摸与笔手势适配", "总开关：关闭后触摸与笔完全回到主线默认行为，本页其它开关失效；普通鼠标始终按原设置运行", false,
			func() bool { return t.EnableTouchGestures }, func(v bool) {
				if !v {
					a.touchDisableImmediate()
				}
				t.EnableTouchGestures = v
				a.setTouchCfg(t)
				a.saveSettings()
				c.Invalidate()
			})
		touchSwitchRow(s, "touch-native", "原生输入识别增强（Windows）", "在窗口表面层直接读取触摸/笔原始消息与按下时序，长按和拖动跟手且无延迟；仅作用于本窗口，普通鼠标不受影响", false,
			func() bool { return t.NativeInputBoost }, func(v bool) {
				t.NativeInputBoost = v
				a.setTouchCfg(t)
				a.saveSettings()
			})
		touchSwitchRow(s, "touch-pen-hover", "笔悬停唤醒控制栏", "笔悬停在画面附近时显示主线控制栏与按钮", false,
			func() bool { return t.PenHoverControls }, func(v bool) {
				t.PenHoverControls = v
				a.setTouchCfg(t)
				a.saveSettings()
			})
	})

	s.group("手指与笔 · 点击与双击", func() {
		tapCur := map[string]string{"toggle_controls": "显示/隐藏控制栏", "play_pause": "播放/暂停", "none": "无"}[t.TapAction]
		touchSegRow(s, "touch-tap", "单击画面行为", "手指或单笔单击画面的动作", true, tapCur, []string{"显示/隐藏控制栏", "播放/暂停", "无"}, func(v string) {
			t.TapAction = map[string]string{"显示/隐藏控制栏": "toggle_controls", "播放/暂停": "play_pause", "无": "none"}[v]
			a.setTouchCfg(t)
			a.saveSettings()
		})
		dCur := map[string]string{"play_pause": "播放/暂停", "like": "点赞", "fullscreen": "全屏", "none": "无"}[t.DoubleTapAction]
		touchSegRow(s, "touch-double-tap", "双击画面行为", "手指或单笔双击画面的动作（独立于鼠标双击设置）", true, dCur, []string{"播放/暂停", "点赞", "全屏", "无"}, func(v string) {
			t.DoubleTapAction = map[string]string{"播放/暂停": "play_pause", "点赞": "like", "全屏": "fullscreen", "无": "none"}[v]
			a.setTouchCfg(t)
			a.saveSettings()
		})
	})

	s.group("手指与笔 · 进度与切台", func() {
		touchSwitchRow(s, "touch-h-seek", "左右拖动调进度", "按住画面左右拖动预览进度，松手跳转；滑回起点取消。直播与无时长播放不可拖动", true,
			func() bool { return t.HorizontalSeek }, func(v bool) { t.HorizontalSeek = v; a.setTouchCfg(t); a.saveSettings() })
		spanCur := onOff(t.SeekSpanMode == "ratio", "按全片比例", "固定 60 秒")
		touchSegRow(s, "touch-seek-span", "横拖进度量程", "拖满画面宽度对应多少进度：固定 60 秒与手机客户端一致，按比例适合长视频/剧集", false, spanCur, []string{"固定 60 秒", "按全片比例"}, func(v string) {
			t.SeekSpanMode = onOff(v == "按全片比例", "ratio", "fixed60")
			a.setTouchCfg(t)
			a.saveSettings()
		})
		touchSwitchRow(s, "touch-v-step", "上下滑动切视频", "手指在画面上下滑动切换上/下一个视频（主线自带该能力但未提供独立开关，这里统一控制手指上下滑切台；关闭后手指上下滑不再切台）", true,
			func() bool { return t.VerticalStep }, func(v bool) { t.VerticalStep = v; a.setTouchCfg(t); a.saveSettings() })
	})

	s.group("滑动亮度与音量（默认关闭）", func() {
		touchSwitchRow(s, "touch-left-bright", "左半屏上下滑动调画面亮度", "开启后手指在画面左半屏上下滑动调节画面亮度（软件滤镜遮罩，不修改屏幕背光）；关闭后左半屏纵向滑动恢复切视频", false,
			func() bool { return t.LeftBrightness }, func(v bool) { t.LeftBrightness = v; a.setTouchCfg(t); a.saveSettings() })
		touchSwitchRow(s, "touch-right-vol", "右半屏上下滑动调音量", "开启后手指在画面右半屏上下滑动调节音量并显示音量提示；关闭后右半屏纵向滑动恢复切视频", false,
			func() bool { return t.RightVolume }, func(v bool) { t.RightVolume = v; a.setTouchCfg(t); a.saveSettings() })
		if t.LeftBrightness && !s.searching() {
			pcts := []int{30, 50, 70, 85, 100}
			labels := make([]string, len(pcts))
			cur := "100%"
			for i, p := range pcts {
				labels[i] = strconv.Itoa(p) + "%"
				if absF64(t.BrightnessFactor-float64(p)/100) < 0.05 {
					cur = labels[i]
				}
			}
			touchSegRow(s, "touch-bright-level", "画面亮度基准", "当前软件滤镜亮度（也可用左半屏上下滑动连续调节；100% 为不加滤镜）", false, cur, labels, func(v string) {
				for i, l := range labels {
					if l == v {
						t.BrightnessFactor = float64(pcts[i]) / 100
						a.setTouchCfg(t)
						a.saveSettings()
						return
					}
				}
			})
		}
	})

	if !s.searching() {
		ui.Row(c.Key("touch-footer")).Gap(12).Margin(14, 0, 4, 4).AlignItems(ui.Center).Children(func() {
			if ui.Button(c.Key("touch-reset"), tl("恢复本页默认")).Clicked() {
				a.setTouchCfg(defaultTouchSettings())
				a.touchBrightness = 1
				a.saveSettings()
				c.Invalidate()
			}
			ui.Text(c, tl("「恢复本页默认」恢复推荐触摸交互；要回到官方原版鼠标/触摸行为，请关闭第 1 组总开关")).FontSize(11.5).TextColor(pal.muted).SingleLine()
		})
	}
}

var iconInfoCircleTouch = strokeIcon(`<circle cx="12" cy="12" r="10"/><line x1="12" y1="16" x2="12" y2="12"/><line x1="12" y1="8" x2="12.01" y2="8"/>`)

func absF64(f float64) float64 {
	if f < 0 {
		return -f
	}
	return f
}
