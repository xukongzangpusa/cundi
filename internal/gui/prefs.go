// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"context"
	"encoding/json"
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/xukongzangpusa/cundi/internal/data"
	"github.com/xukongzangpusa/cundi/pkg/conf"
)

// Preferences live in the one-row AppSetting document, the same place the
// prototype's localStorage kept them. Loading happens before the first group is
// put on the wall, so a restart opens with the split, panels and appearance the
// operator left; saving is debounced and skipped when nothing changed.

// prefsDoc is the JSON stored in AppSetting.ConfigJSON. Field names match the
// prototype's keys so an existing document still reads.
type prefsDoc struct {
	// Remember is a pointer so a document written before 记住布局与外观 existed
	// (nil) still restores its view, which is the default.
	Remember       *bool           `json:"remember"`
	Theme          string          `json:"theme"`
	ThemeExplicit  bool            `json:"themeExplicit,omitempty"`
	Scale          string          `json:"scale"`
	ScaleCustom    float32         `json:"scaleCustom"`
	TreeSide       string          `json:"treeSide"`
	ListMode       string          `json:"listMode"`
	ManagePageSize int             `json:"managePageSize"`
	Split          int             `json:"split"`
	TreeVisible    bool            `json:"treeVisible"`
	TreePanelWidth float32         `json:"treePanelWidth"`
	PatrolInterval int             `json:"patrolIntervalSec"`
	TreeOpen       map[string]bool `json:"treeOpen"`
	// Positions is where each local file last stopped, in seconds, keyed by its
	// lowercased path. It is kept whether or not the layout is remembered: a
	// film's place is not part of the view.
	Positions map[string]float64 `json:"positions"`
	// SubtitleAuto is 自动加载字幕; nil stores the default, which is on.
	SubtitleAuto *bool `json:"subtitleAuto,omitempty"`
	// SubtitleSnapshot is 抓图包含字幕; nil stores the default, which is on.
	SubtitleSnapshot *bool `json:"subtitleSnapshot,omitempty"`
	// Subtitles remembers each local video's caption choice, delay and text
	// size, keyed like Positions. It is kept whether or not the layout is
	// remembered, like a film's place.
	Subtitles map[string]subPref `json:"subtitles,omitempty"`
	// SeekStep is how many seconds the transport's ± buttons and the arrow keys
	// move a local file; zero stores the default.
	SeekStep int `json:"seekStepSec"`
	// AutoPlay is whether a source starts as soon as it reaches a window; nil
	// stores the default, which is on.
	AutoPlay *bool `json:"autoPlay,omitempty"`
	// LowLatency is 低延迟直播: a live picture is shown as it arrives instead of
	// waiting for the sound; nil stores the default, which is on.
	LowLatency *bool `json:"lowLatency,omitempty"`
	// MinimizePause pauses playback while the window is minimized; nil defaults on.
	MinimizePause *bool `json:"minimizePause,omitempty"`
	// Volume is the output level in percent; nil stores the default, 100.
	Volume *int `json:"volume,omitempty"`
	// AudioFocus is the window that owns the sound; it comes back after a
	// restart so 播放 puts the sound where the operator last had it.
	AudioFocus *int `json:"audioFocus,omitempty"`
	// Active is the window the operator last picked; it comes back after a
	// restart so the wall opens on that picture instead of the first one.
	Active *int `json:"active,omitempty"`
	// Bare is whether the player closed in 播放模式; nil stores the default,
	// off. It is a viewing preference like the level, so it is kept even while
	// 记住布局与外观 is off.
	Bare *bool `json:"bareMode,omitempty"`
	// Lang is the interface language the operator picked ("zh" or "en"); empty
	// follows the OS, which is what a first run does before anything is stored.
	// Like the level it survives 记住布局与外观 being off.
	Lang string `json:"lang,omitempty"`
	// RecordDir is the folder recordings go under; empty uses the default
	// beside the executable. Like the language it survives the layout switch.
	RecordDir string `json:"recordDir,omitempty"`
	// WindowWidth and WindowHeight are the window's own size when it last
	// closed, so the next start opens at the same size. Zero means none was
	// recorded yet.
	WindowWidth  int `json:"windowWidth,omitempty"`
	WindowHeight int `json:"windowHeight,omitempty"`
	// ManageWidth…InfoHeight are the inspector peers' own sizes when they last
	// closed, so a restart reopens them at the size the operator dragged to
	// instead of the built-in default. Zero means none was recorded yet.
	ManageWidth  int `json:"manageWidth,omitempty"`
	ManageHeight int `json:"manageHeight,omitempty"`
	InfoWidth    int `json:"infoWidth,omitempty"`
	InfoHeight   int `json:"infoHeight,omitempty"`
	// CarouselWidth and CarouselHeight are 轮播管理's own size when it last
	// closed, so it reopens as the operator dragged it.
	CarouselWidth  int `json:"carouselWidth,omitempty"`
	CarouselHeight int `json:"carouselHeight,omitempty"`
	// CarouselOrder is the rotation order 轮播管理 keeps, and CarouselOff the
	// groups switched out of it. Nil means the library's own order with every
	// group in, which is what a start without a stored arrangement uses.
	CarouselOrder []string `json:"carouselOrder,omitempty"`
	CarouselOff   []string `json:"carouselOff,omitempty"`
	// GB28181 is the last 打开 GB28181 流 form, so a restart reopens it with the
	// device already filled in and 播放 re-invites without retyping. Like the
	// language it is kept while 记住布局与外观 is off.
	GB28181 *gbPrefs `json:"gb28181,omitempty"`
}

// gbPrefs is the stored form. The values stay strings, the way the operator
// typed them, so an entry such as a port with a leading zero comes back intact.
type gbPrefs struct {
	DeviceIP   string `json:"deviceIp"`
	DevicePort string `json:"devicePort"`
	DeviceID   string `json:"deviceId"`
	ChannelID  string `json:"channelId"`
	Transport  string `json:"transport"`
	RecvIP     string `json:"recvIp"`
	RecvPort   string `json:"recvPort"`
}

// panelMinWidth and panelMaxWidth clamp a dragged divider, so neither panel can
// be collapsed to nothing or swallow the wall.
const (
	panelMinWidth = 160
	panelMaxWidth = 420
)

// The configured first-run view: the split, panel sizes and custom percentage
// New starts from, shared with the 回到默认 action.
const (
	defaultPlayerSplit = 1
	defaultTreeWidth   = 296
	defaultScaleCustom = 115
)

func clampPanelWidth(w float32) float32 {
	if w < panelMinWidth {
		return panelMinWidth
	}
	if w > panelMaxWidth {
		return panelMaxWidth
	}
	return w
}

// prefs collects the current state into the document. With 记住布局与外观 off
// only the switch itself is stored, so a later start opens on the configured
// defaults instead of today's view.
func (a *App) prefs() prefsDoc {
	remember := a.remember
	autoPlay := a.autoPlay
	lowLatency := a.lowLatency
	minimizePause := a.minimizePause
	volume := a.playerPage.volume
	bare := a.bareMode
	focus := a.playerPage.audioFocus
	active := a.playerPage.active
	subtitleAuto := a.subtitleAuto
	subtitleSnapshot := a.subtitleSnapshot
	if !a.remember {
		doc := a.defaultPrefs(&remember)
		doc.Positions = a.positionCopy()
		doc.SubtitleAuto = &subtitleAuto
		doc.SubtitleSnapshot = &subtitleSnapshot
		doc.Subtitles = a.subtitlePrefCopy()
		doc.SeekStep = a.seekStepSeconds()
		doc.AutoPlay = &autoPlay
		doc.LowLatency = &lowLatency
		doc.MinimizePause = &minimizePause
		doc.Volume = &volume
		doc.Bare = &bare
		doc.AudioFocus = &focus
		doc.Active = &active
		doc.Lang = a.langPref
		doc.RecordDir = a.recordDir
		doc.GB28181 = a.gbPrefsDoc()
		doc.WindowWidth, doc.WindowHeight = a.winWidth, a.winHeight
		doc.ManageWidth, doc.ManageHeight = a.manageW, a.manageH
		doc.InfoWidth, doc.InfoHeight = a.infoW, a.infoH
		doc.CarouselWidth, doc.CarouselHeight = a.carouselW, a.carouselH
		return doc
	}
	open := make(map[string]bool, len(a.lib.open))
	for id, v := range a.lib.open {
		open[id] = v
	}
	return prefsDoc{
		Remember:       &remember,
		Theme:          a.themePref,
		ThemeExplicit:  a.themeExplicit,
		Scale:          a.scale,
		ScaleCustom:    a.scaleCustom,
		TreeSide:       "right",
		ListMode:       a.lib.mode,
		ManagePageSize: a.lib.manageSize,
		Split:          a.playerPage.split,
		TreeVisible:    a.treeVisible.Peek(),
		TreePanelWidth: a.lib.width,
		PatrolInterval: a.patrolSeconds(),
		TreeOpen:       open,
		Positions:      a.positionCopy(),
		SubtitleAuto:   &subtitleAuto,
		SubtitleSnapshot: &subtitleSnapshot,
		Subtitles:      a.subtitlePrefCopy(),
		SeekStep:       a.seekStepSeconds(),
		AutoPlay:       &autoPlay,
		LowLatency:     &lowLatency,
		MinimizePause:  &minimizePause,
		Volume:         &volume,
		Bare:           &bare,
		AudioFocus:     &focus,
		Active:         &active,
		Lang:           a.langPref,
		RecordDir:      a.recordDir,
		GB28181:        a.gbPrefsDoc(),
		WindowWidth:    a.winWidth,
		WindowHeight:   a.winHeight,
		ManageWidth:    a.manageW,
		ManageHeight:   a.manageH,
		InfoWidth:      a.infoW,
		InfoHeight:     a.infoH,
		CarouselWidth:  a.carouselW,
		CarouselHeight: a.carouselH,
		CarouselOrder:  a.carouselOrder,
		CarouselOff:    a.carouselOffIDs(),
	}
}

// gbPrefsDoc snapshots the GB28181 form, or nil when no device was ever entered,
// so a start without one keeps the document free of an empty object.
func (a *App) gbPrefsDoc() *gbPrefs {
	if strings.TrimSpace(a.gb.deviceIP) == "" && strings.TrimSpace(a.gb.deviceID) == "" {
		return nil
	}
	return &gbPrefs{
		DeviceIP:   a.gb.deviceIP,
		DevicePort: a.gb.devicePort,
		DeviceID:   a.gb.deviceID,
		ChannelID:  a.gb.channelID,
		Transport:  a.gb.transport,
		RecvIP:     a.gb.recvIP,
		RecvPort:   a.gb.recvPort,
	}
}

// defaultPrefs is the document a start reads while memorising is off: the
// configured appearance, size and panel layout, with no group expansion state.
func (a *App) defaultPrefs(remember *bool) prefsDoc {
	d := a.defaultUI
	patrol := 30
	if d.PatrolInterval.D() > 0 {
		patrol = int(d.PatrolInterval.D() / time.Second)
	}
	return prefsDoc{
		Remember:       remember,
		Theme:          normalTheme(d.Theme),
		Scale:          "normal",
		ScaleCustom:    defaultScaleCustom,
		TreeSide:       "right",
		ListMode:       d.ListMode,
		ManagePageSize: d.PageSize,
		Split:          defaultPlayerSplit,
		TreeVisible:    true,
		TreePanelWidth: defaultTreeWidth,
		PatrolInterval: patrol,
	}
}

// loadPrefs applies a stored document over the configuration defaults. A missing
// or unreadable document keeps the defaults instead of failing the start.
func (a *App) loadPrefs() {
	if a.lib.lib == nil {
		return
	}
	doc, err := a.lib.lib.LoadSettings(context.Background())
	if err != nil {
		a.log.Warn("read preferences", "err", err)
		return
	}
	if strings.TrimSpace(doc) == "" {
		return
	}
	var p prefsDoc
	if err := json.Unmarshal([]byte(doc), &p); err != nil {
		a.log.Warn("decode preferences", "err", err)
		return
	}
	// A film's place is kept even while 记住布局与外观 is off, so it loads before
	// the view decision below.
	a.positions = nil
	for path, sec := range p.Positions {
		if path == "" || sec <= 0 {
			continue
		}
		if a.positions == nil {
			a.positions = make(map[string]float64)
		}
		a.positions[path] = sec
	}
	if p.SeekStep > 0 {
		a.seekSeconds = p.SeekStep
	}
	if p.SubtitleAuto != nil {
		a.subtitleAuto = *p.SubtitleAuto
	}
	if p.SubtitleSnapshot != nil {
		a.subtitleSnapshot = *p.SubtitleSnapshot
	}
	if len(p.Subtitles) > 0 {
		a.subtitles = make(map[string]subPref, len(p.Subtitles))
		for path, pref := range p.Subtitles {
			if path == "" {
				continue
			}
			a.subtitles[path] = pref
		}
	}
	if p.AutoPlay != nil {
		a.autoPlay = *p.AutoPlay
	}
	if p.LowLatency != nil {
		a.lowLatency = *p.LowLatency
	}
	if p.MinimizePause != nil {
		a.minimizePause = *p.MinimizePause
	}
	if p.Volume != nil && *p.Volume >= 0 && *p.Volume <= 100 {
		a.playerPage.volume = *p.Volume
	}
	if p.AudioFocus != nil && *p.AudioFocus >= 0 {
		a.playerPage.audioFocus = *p.AudioFocus
	}
	// The language is how the interface reads, like 播放模式: an explicit choice
	// comes back on every start, an empty one follows the OS again.
	a.langPref = p.Lang
	applyLang(a.langPref)
	// The recording folder is where the operator's videos go, like the language:
	// an explicit choice comes back on every start, an empty one follows the
	// default beside the executable.
	a.recordDir = strings.TrimSpace(p.RecordDir)
	// The GB28181 form is where the next invitation goes, like the recording
	// folder: it comes back on every start so 播放 needs no retyping.
	if p.GB28181 != nil {
		a.gb.deviceIP = p.GB28181.DeviceIP
		a.gb.devicePort = p.GB28181.DevicePort
		a.gb.deviceID = p.GB28181.DeviceID
		a.gb.channelID = p.GB28181.ChannelID
		a.gb.transport = p.GB28181.Transport
		a.gb.recvIP = p.GB28181.RecvIP
		a.gb.recvPort = p.GB28181.RecvPort
	}
	// 播放模式 comes back the way the operator left it, like the level and
	// the seek step: it is how the player is watched, not where its panels sit.
	if p.Bare != nil {
		a.bareMode = *p.Bare
		if a.bareMode {
			// A start straight into 播放模式 introduces the brand row too.
			a.bareChromeAt = time.Now()
		}
	}
	// The window's own size is how the player is watched, like 播放模式: it
	// comes back on the next start whether or not the panel layout is remembered.
	if p.WindowWidth >= 320 && p.WindowHeight >= 240 {
		a.winWidth, a.winHeight = p.WindowWidth, p.WindowHeight
	}
	// The inspectors are windows too: the size the operator dragged them to comes
	// back on the next start, whatever the panel-layout switch says.
	if p.ManageWidth >= manageMinWidth && p.ManageHeight >= manageMinHeight {
		a.manageW, a.manageH = p.ManageWidth, p.ManageHeight
	}
	if p.InfoWidth >= infoMinWidth && p.InfoHeight >= infoMinHeight {
		a.infoW, a.infoH = p.InfoWidth, p.InfoHeight
	}
	if p.CarouselWidth >= carouselMinWidth && p.CarouselHeight >= carouselMinHeight {
		a.carouselW, a.carouselH = p.CarouselWidth, p.CarouselHeight
	}
	// 记住布局与外观 off means the stored view is not applied: the start keeps
	// the configured defaults until the operator turns the switch back on.
	if p.Remember != nil && !*p.Remember {
		a.remember = false
		return
	}
	a.remember = true
	a.prefsLoaded = true
	// 深色 is the default. Older builds defaulted to system and stored "system"
	// on unrelated preference saves, so an unmarked "system" is treated as that
	// legacy default, not an operator choice. Picking 跟随系统 explicitly marks
	// ThemeExplicit and still follows the OS across restarts.
	if p.Theme != "" && (p.Theme != "system" || p.ThemeExplicit) {
		a.themePref = normalTheme(p.Theme)
		a.themeManual = a.themePref != "system"
		a.themeExplicit = p.ThemeExplicit || a.themePref != "system"
		a.dark = darkMode(a.themePref)
	}
	// The first build called the 1.3 level "xlarge"; keep that size under its
	// new name now that the labels are 更小 / 适中 / 更大.
	if p.ScaleCustom > 0 {
		a.scaleCustom = p.ScaleCustom
		if a.scaleCustom < 80 {
			a.scaleCustom = 80
		}
		if a.scaleCustom > 200 {
			a.scaleCustom = 200
		}
	}
	if p.Scale == "xlarge" {
		p.Scale = "large"
	}
	if p.Scale != "" {
		if p.Scale == "custom" {
			a.scale = "custom"
		} else {
			for _, m := range scaleModes {
				if m.value == p.Scale {
					a.scale = p.Scale
					break
				}
			}
		}
	}
	// 播放列表的左右位置已固定为右侧，存档里的 tree_side 不再读取。
	// 播放列表只保留树形分组，存档里的 list_mode 不再读取。
	a.lib.mode = "tree"
	if p.ManagePageSize > 0 {
		a.lib.manageSize = pageSizeOption(p.ManagePageSize)
	}
	for _, n := range playerSplits {
		if n == p.Split {
			a.playerPage.split = n
			break
		}
	}
	// The picked window comes back so the wall opens on the picture the operator
	// left on instead of the first one; a stale index under the restored split is
	// ignored.
	if p.Active != nil && *p.Active >= 0 && *p.Active < a.playerPage.split {
		a.playerPage.active = *p.Active
	}
	a.treeVisible.Set(p.TreeVisible)
	if p.TreePanelWidth > 0 {
		a.lib.width = clampPanelWidth(p.TreePanelWidth)
	}
	if a.libWidth != nil {
		a.libWidth.Set(a.lib.width)
	}
	if p.PatrolInterval >= 5 && p.PatrolInterval <= 600 {
		a.cfg.UI.PatrolInterval = conf.Duration(time.Duration(p.PatrolInterval) * time.Second)
		a.patrolLeft = a.patrolSeconds()
	}
	// 轮播管理's arrangement is part of the stored view, like the interval: off
	// means a start keeps the library's own order instead.
	a.carouselOrder = append([]string(nil), p.CarouselOrder...)
	a.carouselOff = make(map[string]bool, len(p.CarouselOff))
	for _, id := range p.CarouselOff {
		a.carouselOff[id] = true
	}
	for id, v := range p.TreeOpen {
		a.lib.open[id] = v
	}
	a.cfg.UI.Theme = a.themePref
}

// WindowSize is the window's page size, in the window's DIPs, for NewWindow
// with UseContentSize: the view's own units times the interface scale. Zero
// means no size has been recorded yet, and the build's default is used.
func (a *App) WindowSize() (int, int) {
	if a.winWidth <= 0 || a.winHeight <= 0 {
		return 0, 0
	}
	z := float64(a.zoomFactor())
	return int(math.Round(float64(a.winWidth) * z)), int(math.Round(float64(a.winHeight) * z))
}

// rememberWindowSize records the page size the view is laying out in, which is
// the operator's window plus or minus the chrome. It compares before writing so
// a still window costs nothing, and skips maximized and full-screen windows,
// whose page is the screen and not a size worth coming back to.
func (a *App) rememberWindowSizeAt(sz ui.Size) {
	if a.win == nil || a.panelAnimOn || a.win.IsMaximized() || a.win.IsFullScreen() || a.win.IsMinimized() {
		return
	}
	width, height := sz.Width, sz.Height
	if width < 320 || height < 240 {
		return
	}
	w, h := int(math.Round(float64(width))), int(math.Round(float64(height)))
	if w == a.winWidth && h == a.winHeight {
		return
	}
	a.winWidth, a.winHeight = w, h
	a.savePrefs()
}

// savePrefs marks the document dirty; flushPrefs writes it after the operator
// stops moving a divider, so dragging one panel does not write the file per frame.
func (a *App) savePrefs() {
	a.prefsDirty = true
	a.prefsAt = time.Now()
	if a.win == nil {
		// Headless tests read the row back at once.
		a.flushPrefs()
		return
	}
	a.after("prefs", 400*time.Millisecond, a.flushPrefs)
}

// flushPrefs writes the document when the debounce elapsed. Without a window
// (headless tests) it writes at once so a test can read the row back.
func (a *App) flushPrefs() {
	if !a.prefsDirty || a.lib.lib == nil {
		return
	}
	if a.win != nil {
		if wait := 400*time.Millisecond - time.Since(a.prefsAt); wait > 0 {
			a.after("prefs", wait, a.flushPrefs)
			return
		}
	}
	a.writePrefs()
}

// writePrefs stores the document now, ignoring the debounce. Closing the window
// is the path that needs it: the last frame may have left a preference pending.
func (a *App) writePrefs() {
	if a.lib.lib == nil {
		return
	}
	a.prefsDirty = false
	doc, err := json.Marshal(a.prefs())
	if err != nil {
		a.log.Warn("encode preferences", "err", err)
		return
	}
	if _, err := a.lib.lib.SaveSettings(context.Background(), string(doc)); err != nil {
		a.lib.err = message(err)
		a.touchLib()
	}
}

// positionCopy hands out a copy of the remembered playback positions, so the
// document never aliases the live map.
func (a *App) positionCopy() map[string]float64 {
	if len(a.positions) == 0 {
		return nil
	}
	out := make(map[string]float64, len(a.positions))
	for k, v := range a.positions {
		out[k] = v
	}
	return out
}

// positionOf is where a local file last stopped, in seconds, or zero.
func (a *App) positionOf(path string) float64 {
	if len(a.positions) == 0 {
		return 0
	}
	return a.positions[data.LocalPathKey(path)]
}

// rememberPosition records where a local file stopped, capped so the document
// stays small, and marks it for writing. A value within a second of the stored
// one is left alone, so the periodic save does not rewrite the document.
func (a *App) rememberPosition(path string, sec float64) {
	if path == "" || sec < 0 || math.IsNaN(sec) || math.IsInf(sec, 0) {
		return
	}
	key := data.LocalPathKey(path)
	if cur, ok := a.positions[key]; ok && math.Abs(cur-sec) < 1 {
		return
	}
	if len(a.positions) >= 200 {
		for k := range a.positions {
			if k != key {
				delete(a.positions, k)
				break
			}
		}
	}
	if a.positions == nil {
		a.positions = make(map[string]float64)
	}
	a.positions[key] = sec
	a.savePrefs()
}

// forgetPosition drops a file's remembered place: it played to its end, or the
// operator asked to start over.
func (a *App) forgetPosition(path string) {
	if len(a.positions) == 0 {
		return
	}
	key := data.LocalPathKey(path)
	if _, ok := a.positions[key]; !ok {
		return
	}
	delete(a.positions, key)
	a.savePrefs()
}
