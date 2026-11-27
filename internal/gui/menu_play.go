// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"strconv"
	"strings"
)

// playEntries is the 播放 menu: the stream inspector first, then batch start and
// stop, audio, focus and the seek step shared by the transport and arrow keys.
func (a *App) playEntries() []menuEntry {
	st := &a.playerPage
	items := []menuEntry{
		// 流信息 used to head its own 视频 menu; inspecting a window's stream is
		// playback work, so it leads 播放 instead.
		entryIcon("info", T("menu.streamInfo"), "Ctrl+L", func() { a.openStreamInfo(-1) }),
		menuSep(),
		entryIcon("play", T("menu.playAll"), "", a.startAllCells),
		entryIcon("stop", T("menu.stopAll"), "", a.stopAllCells),
		menuSep(),
		iconOn(a.entry(T("menu.audioMaster"), "", st.audioOn, false, a.togglePlayerAudio), "volume"),
		iconOn(a.entry(T("menu.muteCurrent"), "", st.audioFocus < 0, false, a.muteCurrentCell), "mute"),
		menuSep(),
		iconOn(a.entry(T("menu.autoPlay"), "", a.autoPlay, false, a.toggleAutoPlay), "playback"),
		iconOn(a.entry(T("menu.lowLatency"), "", a.lowLatency, false, a.toggleLowLatency), "live"),
		iconOn(a.entry(T("menu.minimizePause"), "", a.minimizePause, false, a.toggleMinimizePause), "pause"),
		menuSep(),
		iconOn(a.entry(T("help.keyEnter"), "", a.focusCell >= 0, false, func() {
			a.toggleFocusCell(st.active)
		}), "maximize"),
		iconOn(a.entry(T("menu.gridFullScreen"), "F", a.gridFullScreen, false, a.toggleGridFullScreen), "grid"),
		menuSep(),
		{icon: "clock", label: T("menu.seekStep"), shortcut: strconv.Itoa(a.seekStepSeconds()) + T("frag.seconds"), children: a.seekStepEntries()},
		menuSep(),
		iconOn(a.entry(T("menu.snapshot"), "", false, true, nil), "camera"),
		iconOn(a.entry(T("menu.record"), "", false, true, nil), "disk"),
	}
	return items
}

// toggleAutoPlay flips whether a group switch or a start plays its sources by
// itself; both import dialogs and 打开文件 always play.
func (a *App) toggleAutoPlay() {
	a.autoPlay = !a.autoPlay
	a.savePrefs()
	a.refreshMenu()
	a.invalidate()
	if a.autoPlay {
		a.toast(T("msg.autoPlayOn"))
	} else {
		a.toast(T("msg.autoPlayOff"))
	}
}

// toggleLowLatency flips 低延迟直播. Streams already open follow at once: the
// picture stops tracking the audio clock and the device drops a burst instead of
// stalling the demuxer. The shorter queue itself belongs to the device that is
// already open, so it only changes on the next open; local files ignore both.
func (a *App) toggleLowLatency() {
	a.lowLatency = !a.lowLatency
	for i := range a.playerPage.cells {
		cell := &a.playerPage.cells[i]
		if cell.local || cell.stream == nil {
			continue
		}
		cell.stream.SetLowLatency(a.lowLatency)
		if cell.sink != nil {
			cell.sink.SetDropWhenFull(a.lowLatency)
		}
	}
	a.savePrefs()
	a.refreshMenu()
	a.invalidate()
	if a.lowLatency {
		a.toast(T("msg.lowLatencyOn"))
	} else {
		a.toast(T("msg.lowLatencyOff"))
	}
}

func (a *App) toggleMinimizePause() {
	a.minimizePause = !a.minimizePause
	if !a.minimizePause {
		a.resumeAfterMinimize()
	}
	a.savePrefs()
	a.refreshMenu()
	a.invalidate()
	if a.minimizePause {
		a.toast(T("msg.minimizePauseOn"))
	} else {
		a.toast(T("msg.minimizePauseOff"))
	}
}

// seekSteps are the steps 播放 offers for the transport's ± buttons and the
// arrow keys; 自定义 covers anything else.
var seekSteps = []int{3, 5, 10, 15}

// seekStepEntries lists those steps with the current one checked, plus 自定义…
// which keeps whatever value the operator typed last.
func (a *App) seekStepEntries() []menuEntry {
	cur := a.seekStepSeconds()
	items := make([]menuEntry, 0, len(seekSteps)+3)
	preset := false
	for _, sec := range seekSteps {
		sec := sec
		if cur == sec {
			preset = true
		}
		items = append(items, a.entry(strconv.Itoa(sec)+T("frag.seconds"), "", cur == sec, false, func() {
			a.setSeekStep(sec)
		}))
	}
	custom := menuEntry{label: T("menu.custom"), onClick: a.openSeekStep}
	if !preset {
		custom.checked = true
		custom.shortcut = strconv.Itoa(cur) + T("frag.seconds")
	}
	return append(items, menuSep(), custom)
}

// ---- menu and toolbar actions ----

func (a *App) startAllCells() {
	st := &a.playerPage
	started, first := 0, -1
	for i := 0; i < st.split; i++ {
		cell := &st.cells[i]
		if strings.TrimSpace(cell.addr) == "" {
			continue
		}
		switch cell.state {
		case cellPlaying, cellLoading, cellReconnecting:
			continue
		}
		a.playPlayerCell(i)
		if first < 0 {
			first = i
		}
		started++
	}
	if started == 0 {
		a.toast(T("msg.noWindowsToStart"))
		return
	}
	// The wall restores without a sound outlet; the remembered window takes it
	// back, so one click brings back picture and sound together.
	focusOK := st.audioFocus >= 0 && st.audioFocus < st.split &&
		strings.TrimSpace(st.cells[st.audioFocus].addr) != ""
	if !focusOK {
		a.selectPlayerCell(first)
	}
	a.toast(T("msg.allStarted"))
}

func (a *App) stopAllCells() {
	for i := 0; i < a.playerPage.split; i++ {
		a.stopPlayerCell(i)
	}
	a.refreshMenu()
	a.invalidate()
	a.toast(T("msg.allStopped"))
}

func (a *App) togglePlayerAudio() {
	on := !a.playerPage.audioOn
	a.playerPage.audioOn = on
	a.applyPlayerAudio()
}

func (a *App) muteCurrentCell() {
	a.playerPage.audioFocus = -1
	a.playerFocusAudio()
	a.refreshMenu()
	a.invalidate()
	a.toast(T("msg.allMuted"))
}
