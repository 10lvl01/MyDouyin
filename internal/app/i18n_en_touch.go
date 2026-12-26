package app

// English strings for the "额外扩展" (Extras & More) settings page and its HUD.
// Registered into enText from init() so upstream i18n_en_settings.go stays
// untouched (avoids merge conflicts when syncing upstream).
func init() {
	for zh, en := range enTouchText {
		enText[zh] = en
	}
}

var enTouchText = map[string]string{
	"「恢复本页默认」恢复推荐触摸交互；要回到官方原版鼠标/触摸行为，请关闭第 1 组总开关": "\"Reset page to defaults\" restores recommended touch behavior. To return fully to stock mouse/touch behavior, turn off the master switch in the first group.",
	"上下滑动切视频":           "Swipe up/down to switch videos",
	"全屏":                "Fullscreen",
	"单击画面行为":            "Single tap on picture",
	"原生输入识别增强（Windows）": "Native input detection boost (Windows)",
	"双击画面行为":            "Double tap on picture",
	"右半屏上下滑动调音量":        "Swipe up/down on right half to adjust volume",
	"启用触摸与笔手势适配":        "Enable touch & pen gesture adaptation",
	"固定 60 秒":           "Fixed 60 s",
	"在窗口表面层直接读取触摸/笔原始消息与按下时序，长按和拖动跟手且无延迟；仅作用于本窗口，普通鼠标不受影响": "Reads raw touch/pen pointer messages directly on the window surface for instant long-press and drag tracking without delays. Only affects this window; regular mouse input is unaffected.",
	"左半屏上下滑动调画面亮度": "Swipe up/down on left half to adjust brightness",
	"左右拖动调进度":      "Drag left/right to seek",
	"开启后手指在画面右半屏上下滑动调节音量并显示音量提示；关闭后右半屏纵向滑动恢复切视频":            "When on, vertical swipes on the right half of the picture adjust playback volume with a volume indicator. When off, vertical swipes step videos.",
	"开启后手指在画面左半屏上下滑动调节画面亮度（软件滤镜遮罩，不修改屏幕背光）；关闭后左半屏纵向滑动恢复切视频": "When on, vertical swipes on the left half of the picture adjust software picture brightness (a filter overlay; never changes backlight). When off, vertical swipes step videos.",
	"当前软件滤镜亮度（也可用左半屏上下滑动连续调节；100% 为不加滤镜）":                   "Current software filter brightness (also adjustable continuously with left-half vertical swipes; 100% means no filter).",
	"总开关：关闭后触摸与笔完全回到主线默认行为，本页其它开关失效；普通鼠标始终按原设置运行":           "Master switch: turn off to return touch and pen fully to mainline behavior (other switches on this page go inert). Regular mouse input always follows its original settings.",
	"恢复本页默认":       "Reset page to defaults",
	"手指与笔 · 点击与双击": "Tap & Double-Tap",
	"手指与笔 · 进度与切台": "Seek & Channel Switching",
	"手指在画面上下滑动切换上/下一个视频（主线自带该能力但未提供独立开关，这里统一控制手指上下滑切台；关闭后手指上下滑不再切台）": "Swipe up/down on the picture for previous/next video. Mainline supports this swipe without a dedicated switch; this controls it here.",
	"手指或单笔单击画面的动作":                             "Action when a finger or the pen tip taps the picture once",
	"手指或单笔双击画面的动作（独立于鼠标双击设置）":                  "Action for a finger or pen-tip double tap (independent of mouse double-click settings)",
	"拖满画面宽度对应多少进度：固定 60 秒与手机客户端一致，按比例适合长视频/剧集": "How much playback time corresponds to dragging across the full width: 60 seconds matches the phone app; ratio is better for long videos and episodes.",
	"按住画面左右拖动预览进度，松手跳转；滑回起点取消。直播与无时长播放不可拖动":    "Drag horizontally on the picture to preview the position and release to seek; slide back to the start to cancel. Live and untimed streams do not seek.",
	"按全片比例":     "Proportional to duration",
	"播放/暂停":     "Play / pause",
	"无":         "None",
	"显示/隐藏控制栏":  "Show / hide controls",
	"本页为定制扩展功能": "Custom Extensions",
	"本页为定制扩展功能，部分开关会改变主线默认交互": "Custom extensions — some switches override mainline defaults",
	"本页集中存放本分支自行添加的功能。开启「启用触摸与笔手势适配」后，手指与笔的点击、双击、长按、拖动将按本页规则响应，覆盖主线原有的播放/暂停、双击点赞与触控板滚轮模拟逻辑（普通鼠标操作不受影响）。下方标注「覆盖主线」的选项会改变原有行为，关闭对应开关即可恢复主线默认表现。": "This page holds features added by this fork in one place. With \"Enable touch & pen gesture adaptation\" on, taps, double-taps, long presses and drags by finger or pen follow the rules on this page instead of the mainline play/pause, double-tap like and touchpad-wheel logic (regular mouse input is unaffected). Rows marked \"Overrides mainline\" change existing behavior; turn them off to return to mainline defaults.",
	"本页集中存放本分支自行添加的功能。开启「启用触摸与笔手势适配」后，手指与笔的点击、双击、长按、拖动将按本页规则响应，覆盖主线原有的播放/暂停、双击点赞与触控滚轮模拟逻辑（普通鼠标操作不受影响）。下方标注「覆盖主线」的选项会改变原有行为，关闭对应开关即可恢复主线默认表现。":  "This page holds features added by this fork in one place. With touch & pen gestures enabled, taps, double-taps, holds and drags follow this page's rules (regular mouse input is unaffected). Items marked \"Overrides mainline\" change mainline behavior; turn them off to restore defaults.",
	"横拖进度量程":        "Horizontal seek span",
	"滑动亮度与音量（默认关闭）": "Brightness & Volume Swipes (Off by Default)",
	"点赞":       "Like",
	"画面亮度基准":   "Base picture brightness",
	"笔悬停唤醒控制栏": "Wake controls on pen hover",
	"笔悬停在画面附近时显示主线控制栏与按钮": "Show the mainline control bar and buttons when the pen hovers over the picture.",
	"覆盖主线":    "Overrides mainline",
	"触控与笔总开关": "Touch & Pen Switches",
	"触摸与笔总开关": "Touch & Pen Master Switches",
	"额外扩展":    "Extras & More",
}
