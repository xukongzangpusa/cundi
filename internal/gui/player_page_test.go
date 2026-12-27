// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"fmt"
	"image"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/xukongzangpusa/cundi/internal/data"
	"github.com/xukongzangpusa/cundi/pkg/pull"
)

func playerPage() *App {
	return newTestApp()
}

// TestToolbarToolsStayIconOnly: the strip's tools carry no words, at rest or
// under the pointer, and hovering one never moves the others: the strip is a
// fixed row of icon cells that only take a tint.
func TestToolbarToolsStayIconOnly(t *testing.T) {
	l := newLibraryApp(t)
	l.reloadLibrary()
	tt := ui.NewTester(l.View, 1280, 800)
	tt.Frame()
	words := []string{"停止", "轮播", "音频"}
	tips := []string{
		T("menu.playAll"), T("menu.stopAll"),
		T("toolbar.carouselGroup"), T("toolbar.mute"),
	}
	find := func(tip string) (ui.Rect, bool) {
		for _, in := range tt.AccessAll() {
			if in.Role == ui.RoleButton && in.Description == tip {
				return in.Bounds, true
			}
		}
		return ui.Rect{}, false
	}
	rest := map[string]ui.Rect{}
	for _, tip := range tips {
		b, ok := find(tip)
		if !ok {
			t.Fatalf("%q tool missing\ntexts: %v", tip, tt.Texts())
		}
		rest[tip] = b
	}
	for _, w := range words {
		if tt.HasExactText(w) {
			t.Fatalf("%q is written on the strip\ntexts: %v", w, tt.Texts())
		}
	}
	for _, tip := range tips {
		b := rest[tip]
		tt.MoveTo(pt(b.X+b.W/2, b.Y+b.H/2))
		tt.Frame()
		for _, w := range words {
			// The hover tip names the tool (停止全部), so the word itself
			// would match as a substring; the tool's own label is the whole
			// word, which the strip must not paint.
			if tt.HasExactText(w) {
				t.Fatalf("hovering %q wrote %q\ntexts: %v", tip, w, tt.Texts())
			}
		}
		for _, other := range tips {
			after, ok := find(other)
			if !ok || after != rest[other] {
				t.Fatalf("hovering %q moved %q: %+v -> %+v", tip, other, rest[other], after)
			}
		}
	}
	b := rest[tips[3]]
	tt.MoveTo(pt(b.X+b.W/2, b.Y+b.H/2))
	tt.Frame()
	shot(t, tt, "toolbar-icons")
}

type minimizePauseDecoder struct{}

func (minimizePauseDecoder) Next() (ui.VideoFrame, error) {
	return ui.VideoFrame{Image: image.NewRGBA(image.Rect(0, 0, 2, 2)), Duration: 100 * time.Millisecond}, nil
}

func (minimizePauseDecoder) Rewind() error { return nil }

func TestMinimizePauseResumesOnlyPlayingCells(t *testing.T) {
	a := playerPage()
	a.playerPage.split = 4
	newVideo := func() *ui.VideoPlayer {
		vp, err := ui.NewVideoPlayer(minimizePauseDecoder{})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(vp.Close)
		return vp
	}
	for i := 0; i < 3; i++ {
		cell := &a.playerPage.cells[i]
		cell.state, cell.video = cellPlaying, newVideo()
	}
	a.playerPage.cells[0].local = true
	a.playerPage.cells[2].local = true
	a.playerPage.cells[2].video.Pause()
	a.playerPage.cells[2].paused = true

	a.pauseForMinimize()
	a.pauseForMinimize()
	if !a.minimizePaused {
		t.Fatal("minimize did not activate automatic pause")
	}
	for i := 0; i < 3; i++ {
		cell := &a.playerPage.cells[i]
		if cell.video.Playing() {
			t.Fatalf("cell %d kept playing while minimized", i)
		}
		wantResume := i < 2
		if cell.resumeOnRestore != wantResume {
			t.Fatalf("cell %d resumeOnRestore = %v, want %v", i, cell.resumeOnRestore, wantResume)
		}
	}

	a.resumeAfterMinimize()
	a.resumeAfterMinimize()
	if a.minimizePaused {
		t.Fatal("restore left automatic pause active")
	}
	for i := 0; i < 3; i++ {
		cell := &a.playerPage.cells[i]
		wantPlaying := i < 2
		if cell.video.Playing() != wantPlaying {
			t.Fatalf("cell %d playing = %v after restore, want %v", i, cell.video.Playing(), wantPlaying)
		}
		if cell.resumeOnRestore {
			t.Fatalf("cell %d kept a pending resume after restore", i)
		}
	}

	a.pauseForMinimize()
	late := &a.playerPage.cells[3]
	late.state, late.video = cellPlaying, newVideo()
	a.pauseCellForMinimize(late)
	if late.video.Playing() || !late.resumeOnRestore {
		t.Fatal("a player opened while minimized was not held for restore")
	}
	a.toggleMinimizePause()
	if a.minimizePause || a.minimizePaused || !late.video.Playing() {
		t.Fatal("turning 最小化暂停 off did not resume held playback")
	}
	a.pauseForMinimize()
	if !a.playerPage.cells[0].video.Playing() || a.minimizePaused {
		t.Fatal("minimize still paused playback after the feature was switched off")
	}
}

// TestPlayerFocusMovesSound: the wall has one sound outlet. Selecting a cell
// moves it, the speaker button solos or mutes it, and no other cell can sound at
// the same time.
func TestPlayerFocusMovesSound(t *testing.T) {
	a := playerPage()
	st := &a.playerPage
	st.split = 4
	if !st.audioOn || st.audioFocus != 0 || !st.cells[0].audio {
		t.Fatalf("defaults = audioOn %v focus %d cell0 %v; want on/0/true",
			st.audioOn, st.audioFocus, st.cells[0].audio)
	}
	a.selectPlayerCell(2)
	if st.audioFocus != 2 || st.cells[0].audio || !st.cells[2].audio {
		t.Fatalf("focus 2: focus %d cell0 %v cell2 %v, want 2/false/true",
			st.audioFocus, st.cells[0].audio, st.cells[2].audio)
	}
	// Solo cell 1 from its own speaker: cell 2 must fall silent.
	a.togglePlayerCellAudio(1)
	if st.audioFocus != 1 || !st.cells[1].audio || st.cells[2].audio {
		t.Fatalf("solo 1: focus %d cell1 %v cell2 %v, want 1/true/false",
			st.audioFocus, st.cells[1].audio, st.cells[2].audio)
	}
	a.selectPlayerCell(3)
	if st.audioFocus != 3 || st.cells[1].audio || !st.cells[3].audio {
		t.Fatalf("focus 3: focus %d cell1 %v cell3 %v, want 3/false/true",
			st.audioFocus, st.cells[1].audio, st.cells[3].audio)
	}
	// Muting the sounding cell silences the wall; selecting it again restores it.
	a.togglePlayerCellAudio(3)
	if st.audioFocus != -1 || st.cells[3].audio {
		t.Fatalf("mute 3: focus %d cell3 %v, want -1/false", st.audioFocus, st.cells[3].audio)
	}
	a.selectPlayerCell(3)
	if st.audioFocus != 3 || !st.cells[3].audio {
		t.Fatalf("refocus 3: focus %d cell3 %v, want 3/true", st.audioFocus, st.cells[3].audio)
	}
}

// TestPlayerGlobalAudioKeepsPerCellChoices: the global switch owns the chains but
// never rewrites each cell's own 静音 choice, so reopening restores it.
func TestPlayerGlobalAudioKeepsPerCellChoices(t *testing.T) {
	a := playerPage()
	st := &a.playerPage
	st.split = 4
	a.selectPlayerCell(2)
	before := make([]bool, len(st.cells))
	for i := range st.cells {
		before[i] = st.cells[i].audio
	}
	st.audioOn = false
	a.applyPlayerAudio()
	for i := range st.cells {
		if st.cells[i].audio != before[i] {
			t.Fatalf("cell %d audio = %v after global off, want %v", i, st.cells[i].audio, before[i])
		}
	}
	st.audioOn = true
	a.applyPlayerAudio()
	for i := range st.cells {
		if st.cells[i].audio != before[i] {
			t.Fatalf("cell %d audio = %v after global on, want %v", i, st.cells[i].audio, before[i])
		}
	}
	if !st.cells[2].audio {
		t.Fatal("the focused cell did not get its sound back")
	}
}

// TestPlayerCellToggleInertWhenGlobalOff: while the global switch is off the
// speaker control is inert, so the focus that will sound on reopening survives.
func TestPlayerCellToggleInertWhenGlobalOff(t *testing.T) {
	a := playerPage()
	st := &a.playerPage
	before := st.cells[0].audio
	st.audioOn = false
	a.togglePlayerCellAudio(0)
	if st.cells[0].audio != before || st.audioFocus != 0 {
		t.Fatalf("cell0 = audio %v focus %d while global off, want %v/0",
			st.cells[0].audio, st.audioFocus, before)
	}
	st.audioOn = true
	a.togglePlayerCellAudio(0)
	if st.cells[0].audio || st.audioFocus != -1 {
		t.Fatalf("cell0 = audio %v focus %d after global on, want false/-1", st.cells[0].audio, st.audioFocus)
	}
}

// TestPlayerCellVolumeRemembers checks that each window keeps its own level,
// including a real 0%, and that selecting another window does not reset it.
func TestPlayerCellVolumeRemembers(t *testing.T) {
	a := playerPage()
	a.playerPage.split = 4
	if got := a.cellVolume(&a.playerPage.cells[0]); got != a.playerPage.volume {
		t.Fatalf("fresh cell volume = %d, want %d", got, a.playerPage.volume)
	}
	a.setCellVolume(0, 30)
	a.setCellVolume(2, 0)
	a.selectPlayerCell(0)
	if got := a.cellVolume(&a.playerPage.cells[0]); got != 30 {
		t.Fatalf("cell0 volume = %d, want 30", got)
	}
	a.selectPlayerCell(2)
	if got := a.cellVolume(&a.playerPage.cells[2]); got != 0 {
		t.Fatalf("cell2 volume = %d, want 0", got)
	}
	a.selectPlayerCell(0)
	if got := a.cellVolume(&a.playerPage.cells[0]); got != 30 {
		t.Fatalf("cell0 volume after reselect = %d, want 30", got)
	}
}

// TestSelectPlayerCellHighlightsSource: clicking a window highlights the play
// list row that feeds it and opens its tree group, without scrolling the list.
// A window with no library row clears the highlight.
func TestSelectPlayerCellHighlightsSource(t *testing.T) {
	a := playerPage()
	a.playerPage.split = 4
	a.lib.mode = "tree"
	a.playerPage.cells[2].sourceID = "src-2"
	a.lib.groups = []data.MediaGroup{{ID: "g1"}, {ID: "g2"}}
	a.lib.members = map[string][]data.MediaSource{
		"g1": {{ID: "src-1"}, {ID: "src-2"}},
		"g2": {{ID: "src-3"}},
	}
	a.selectPlayerCell(2)
	if a.lib.selected != "src-2" {
		t.Fatalf("selection = %q, want src-2", a.lib.selected)
	}
	if !a.lib.open["g1"] || a.lib.open["g2"] {
		t.Fatalf("open groups = %v, want only g1", a.lib.open)
	}
	a.selectPlayerCell(0)
	if a.lib.selected != "" {
		t.Fatalf("selection = %q after an unbound window, want cleared", a.lib.selected)
	}
}

// TestPlayerSplitAndClear drops the slots that fall outside the new split and
// empties a cleared cell without touching a neighbour.
func TestPlayerSplitAndClear(t *testing.T) {
	a := playerPage()
	st := &a.playerPage
	a.setPlayerSplit(9)
	for i := 0; i < 9; i++ {
		st.cells[i].addr = "http://node/" + strings.Repeat("a", i+1) + ".flv"
	}
	st.active = 5
	a.setPlayerSplit(4)
	if st.split != 4 || st.active != 0 {
		t.Fatalf("split %d active %d, want 4/0", st.split, st.active)
	}
	for i := 0; i < 9; i++ {
		if st.cells[i].state != cellEmpty {
			t.Fatalf("cell %d state = %v, want empty", i, st.cells[i].state)
		}
	}
	a.clearPlayerCell(0)
	if st.cells[0].addr != "" || st.cells[0].audio || st.cells[0].sourceID != "" {
		t.Fatalf("cleared cell = %q audio %v source %q", st.cells[0].addr, st.cells[0].audio, st.cells[0].sourceID)
	}
	if st.cells[1].addr == "" {
		t.Fatal("clearing cell0 emptied cell1")
	}
}

// TestApplyLayoutClampsInspectors proves loading a layout with fewer slots
// moves open inspector windows onto a surviving cell, matching setPlayerSplit.
func TestApplyLayoutClampsInspectors(t *testing.T) {
	a := playerPage()
	a.setPlayerSplit(9)
	a.streamInfo.cell = 8
	a.propsCell = 7
	a.applyLayout(data.Layout{Split: 4}, nil)
	if a.playerPage.split != 4 {
		t.Fatalf("split = %d, want 4", a.playerPage.split)
	}
	if a.streamInfo.cell != 3 || a.propsCell != 3 {
		t.Fatalf("inspectors = (%d, %d), want (3, 3)", a.streamInfo.cell, a.propsCell)
	}
}

// TestPlayerPlayRejects checks the address bar refuses what it cannot pull before
// touching the network or the audio device.
func TestPlayerPlayRejects(t *testing.T) {
	cases := []struct {
		addr string
		want string
	}{
		{"", "请先输入流地址"},
		{"rtp://node/live", "无法识别协议"},
		{"not-an-address", "无法识别协议"},
	}
	for _, tc := range cases {
		a := playerPage()
		a.playerPage.cells[0].addr = tc.addr
		a.playPlayerCell(0)
		if !strings.Contains(a.toastText.Peek(), tc.want) {
			t.Errorf("addr %q toast = %q, want %q", tc.addr, a.toastText.Peek(), tc.want)
		}
		if a.playerPage.cells[0].state != cellEmpty {
			t.Errorf("addr %q state = %v, want empty (no pull started)", tc.addr, a.playerPage.cells[0].state)
		}
	}
}

// TestPlayerMaxStreamsGates checks a configured cap refuses another cell with a
// visible hint instead of silently dropping it.
func TestPlayerMaxStreamsGates(t *testing.T) {
	a := playerPage()
	a.cfg.Player.MaxStreams = 1
	a.playerPage.cells[0].state = cellPlaying
	a.playerPage.cells[1].addr = "http://127.0.0.1:1/live.flv"
	a.playPlayerCell(1)
	if !strings.Contains(a.toastText.Peek(), "解码上限") {
		t.Fatalf("toast = %q, want 解码上限", a.toastText)
	}
	if a.playerPage.cells[1].state != cellEmpty {
		t.Fatalf("cell1 state = %v, want empty", a.playerPage.cells[1].state)
	}
}

func TestPlayerProtocolsAndCols(t *testing.T) {
	if got := playerCols(1); got != 1 {
		t.Errorf("cols(1) = %d, want 1", got)
	}
	if got := playerCols(9); got != 3 {
		t.Errorf("cols(9) = %d, want 3", got)
	}
	if got := playerCols(64); got != 8 {
		t.Errorf("cols(64) = %d, want 8", got)
	}
	cases := map[string]pull.Protocol{
		"http://node/live.flv":     pull.ProtoFLV,
		"wss://node/live.flv":      pull.ProtoWSFLV,
		"http://node/index.m3u8":   pull.ProtoHLS,
		"rtmp://node/live":         pull.ProtoRTMP,
		"rtsp://node/live":         pull.ProtoRTSP,
		"webrtc://node/live":       pull.ProtoWebRTC,
		"https://node/live/x.whep": pull.ProtoWebRTC,
	}
	for addr, want := range cases {
		if got := pull.Detect(addr); got != want {
			t.Errorf("Detect(%q) = %q, want %q", addr, got, want)
		}
	}
}

// TestPlayerCellAudioControl puts the selected window's sound switch in the
// floating transport across the smallest, a middle and the largest split: the
// bar must stay inside the window, flip only that cell's choice, and go
// disabled (but keep the choice) while the global switch is off.
func TestPlayerCellAudioControl(t *testing.T) {
	const w, h = 1280, 800
	for _, split := range []int{1, 4, 64} {
		split := split
		t.Run(fmt.Sprintf("split-%d", split), func(t *testing.T) {
			a := playerPage()
			a.playerPage.split = split
			tt := ui.NewTester(a.View, w, h)
			tt.Frame()
			// The switches ride in only while the pointer is on a window, so
			// bring it in over the first one before looking for them.
			idx := 0
			if r, ok := tt.Find("Cundi"); ok {
				tt.MoveTo(pt(r.X+r.W/2, r.Y+r.H/2))
			} else {
				tt.MoveTo(pt(w/2, h/2))
			}
			// The bar fades in at the reference player's quarter-second pace, so
			// let the fade land before looking for its switches.
			tt.Advance(300 * time.Millisecond)
			tt.Frame()
			name := fmt.Sprintf("窗口 %d 音频", idx+1)
			info, ok := tt.AccessByRole(ui.RoleButton, name)
			if !ok {
				t.Fatalf("%s missing from the %d split\ntexts: %v", name, split, tt.Texts())
			}
			if info.Disabled {
				t.Fatalf("%s disabled while global audio is on", name)
			}
			b := info.Bounds
			if b.W < 16 || b.H < 16 {
				t.Fatalf("%s bounds %+v, want a usable control", name, b)
			}
			if b.X < 0 || b.Y < 0 || b.X+b.W > w || b.Y+b.H > h {
				t.Fatalf("%s bounds %+v overflow the %dx%d window", name, b, w, h)
			}
			before := a.playerPage.cells[idx].audio
			if err := tt.Click(name); err != nil {
				t.Fatalf("click %s: %v", name, err)
			}
			tt.Frame()
			if a.playerPage.cells[idx].audio == before {
				t.Fatalf("%s did not flip cell %d's audio (still %v)", name, idx, before)
			}
			if a.playerPage.active != 0 {
				t.Fatalf("the audio switch moved the focus to window %d", a.playerPage.active+1)
			}
			wantTip := "打开本窗口声音"
			if !before {
				wantTip = "关闭本窗口声音"
			}
			after, _ := tt.AccessByRole(ui.RoleButton, name)
			if !strings.Contains(after.Description, wantTip) {
				t.Fatalf("%s description = %q, want %q", name, after.Description, wantTip)
			}
			// Global off: inert but holding the value the operator chose.
			a.playerPage.audioOn = false
			a.refreshAll()
			tt.Frame()
			off, found := tt.AccessByRole(ui.RoleButton, name)
			if !found || !off.Disabled {
				t.Fatalf("%s not disabled while global audio is off (found %v)", name, found)
			}
			if a.playerPage.cells[idx].audio == before {
				t.Fatalf("global off rewrote cell %d's choice", idx)
			}
			// Global on: usable again, same value.
			a.playerPage.audioOn = true
			a.refreshAll()
			tt.Frame()
			on, found := tt.AccessByRole(ui.RoleButton, name)
			if !found || on.Disabled {
				t.Fatalf("%s still disabled after global audio returned", name)
			}
			if a.playerPage.cells[idx].audio == before {
				t.Fatalf("global on lost cell %d's choice", idx)
			}
			shot(t, tt, fmt.Sprintf("player-%d", split))
		})
	}
}

// TestTransportLeavesDenseSplits: up to nine windows the transport floats over
// the wall; a denser wall docks it above the toolbar instead.
func TestTransportLeavesDenseSplits(t *testing.T) {
	for _, tc := range []struct {
		split int
		want  bool
	}{
		{1, false}, {4, false}, {9, false},
		{16, true}, {25, true}, {36, true}, {49, true}, {64, true},
	} {
		a := playerPage()
		a.playerPage.split = tc.split
		if got := a.transportInToolbar(); got != tc.want {
			t.Errorf("split %d: in toolbar = %v, want %v", tc.split, got, tc.want)
		}
	}
}

// TestTransportShots draws the final rule at the threshold and on a dense wall:
// nine keeps the floating capsule, sixteen and sixty-four dock above the strip.
func TestTransportShots(t *testing.T) {
	for _, split := range []int{9, 16, 64} {
		a := playerPage()
		a.playerPage.split = split
		for i := 0; i < split; i++ {
			cell := &a.playerPage.cells[i]
			cell.addr = fmt.Sprintf("http://node/%d.flv", i+1)
			cell.sourceName = fmt.Sprintf("通道 %02d", i+1)
		}
		vp, err := ui.NewVideoPlayer(minimizePauseDecoder{})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(vp.Close)
		selected := split - 1
		cell := &a.playerPage.cells[selected]
		cell.state, cell.video, cell.audio = cellPlaying, vp, true
		a.playerPage.active, a.playerPage.audioFocus = selected, selected

		tt := ui.NewTester(a.View, 1280, 800)
		tt.Frame()
		if !a.transportInToolbar() {
			// The floating capsule only wakes on a pointer move.
			tt.MoveTo(pt(a.playerOrigin[0]+40, a.playerOrigin[1]+40))
			tt.Advance(320 * time.Millisecond)
			tt.Frame()
		}
		shot(t, tt, fmt.Sprintf("transport-final-%d", split))
	}
}

// TestBareTransportDocksAndFades: 播放模式 has no toolbar, so a dense wall's
// transport docks along its foot and still clears on the usual idle timer.
func TestBareTransportDocksAndFades(t *testing.T) {
	a := playerPage()
	a.bareMode = true
	a.playerPage.split = 64
	for i := 0; i < 64; i++ {
		cell := &a.playerPage.cells[i]
		cell.addr = fmt.Sprintf("http://node/%d.flv", i+1)
		cell.sourceName = fmt.Sprintf("通道 %02d", i+1)
	}
	vp, err := ui.NewVideoPlayer(minimizePauseDecoder{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(vp.Close)
	cell := &a.playerPage.cells[63]
	cell.state, cell.video, cell.audio = cellPlaying, vp, true
	a.playerPage.active, a.playerPage.audioFocus = 63, 63

	tt := ui.NewTester(a.View, 1280, 800)
	tt.Frame()
	tt.MoveTo(pt(640, 300))
	tt.Advance(320 * time.Millisecond)
	tt.Frame()
	shot(t, tt, "transport-bare-64")
	if a.transportFade.alpha < 0.9 {
		t.Fatalf("transport alpha = %.2f after a pointer move, want it shown", a.transportFade.alpha)
	}
	tt.Advance(4 * time.Second)
	tt.Frame()
	shot(t, tt, "transport-bare-64-hidden")
	if a.transportFade.alpha > 0.01 {
		t.Fatalf("transport alpha = %.2f after the idle timer, want it cleared", a.transportFade.alpha)
	}
}

// TestToolbarTransportKeepsDenseCellsClickable: on a 64-way wall the transport
// no longer floats over the pictures, so a window under where it used to sit can
// be picked.
func TestToolbarTransportKeepsDenseCellsClickable(t *testing.T) {
	a := playerPage()
	a.playerPage.split = 64
	for i := 0; i < 64; i++ {
		a.playerPage.cells[i].addr = fmt.Sprintf("http://node/%d.flv", i+1)
	}
	a.playerPage.active = 57
	tt := ui.NewTester(a.View, 1280, 800)
	tt.Frame()
	want := 60
	zoom := a.zoomFactor()
	// The content is the window divided by the zoom; the foot holds the
	// toolbar transport row (34) above the strip (36).
	areaW := float32(1280) / zoom
	areaH := float32(800)/zoom - a.playerOrigin[1] - 70
	x, y, cw, ch := wallCellRect(a, areaW, areaH, want)
	cx := (a.playerOrigin[0] + x + cw/2) * zoom
	cy := (a.playerOrigin[1] + y + ch/2) * zoom
	tt.MoveTo(pt(cx, cy))
	tt.Advance(320 * time.Millisecond)
	tt.Frame()
	tt.ClickAt(pt(cx, cy))
	tt.Frame()
	if a.playerPage.active != want {
		t.Fatalf("active = %d after clicking window %d, want %d", a.playerPage.active, want+1, want)
	}
}

// wallCellRect is the slot's rectangle inside the picture area, with the inset
// and gutter playerGrid uses.
func wallCellRect(a *App, areaW, areaH float32, i int) (x, y, w, h float32) {
	n := playerCols(a.playerPage.split)
	pad, gap := float32(6), float32(4)
	if a.bareMode || a.gridFullScreen {
		pad, gap = 0, 0
	}
	w = (areaW - pad*2 - gap*float32(n-1)) / float32(n)
	h = (areaH - pad*2 - gap*float32(n-1)) / float32(n)
	row, col := i/n, i%n
	return pad + float32(col)*(w+gap), pad + float32(row)*(h+gap), w, h
}

// TestPlayerPageRenders checks the title bar, the split label and that the grid
// renders one slot per split. The strip's tools stay folded to icons until the
// pointer reaches them, so their words are not part of the resting page.
func TestPlayerPageRenders(t *testing.T) {
	a := playerPage()
	a.playerPage.split = 4
	a.playerPage.cells[1].addr = "http://node/live.flv"
	tt := ui.NewTester(a.View, 1280, 800)
	tt.Frame()
	for _, want := range []string{"CundiPlayer", "4 分屏"} {
		if !tt.HasText(want) {
			t.Errorf("player page missing %q\ntexts: %v", want, tt.Texts())
		}
	}
	if tt.HasText("添加源") {
		t.Errorf("an empty window still spells out 添加源\ntexts: %v", tt.Texts())
	}
	shot(t, tt, "player")
	a.playerPage.audioOn = false
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	shot(t, tt, "player-audio-off")
}

// TestSelectionBracketsRideTheTransport: the picked slot's corner brackets are
// not a permanent frame. They come up with any pointer move over the pictures —
// even over a different, unselected slot — and clear with the transport when the
// pointer leaves the picture area or rests still past wallIdle.
func TestSelectionBracketsRideTheTransport(t *testing.T) {
	a := playerPage()
	a.playerPage.split = 4
	a.playerPage.active = 0
	tt := ui.NewTester(a.View, 1280, 800)
	tt.Frame()

	// The picked slot's top-left corner window: any accent-bright pixel in it is
	// a bracket arm. The rest bed and hover wash stay far below this ink.
	lit := func() bool {
		ox, oy := int(a.playerOrigin[0]), int(a.playerOrigin[1])
		for y := oy + 4; y < oy+44; y++ {
			for x := ox + 4; x < ox+34; x++ {
				r, g, b, _ := tt.Image().RGBAAt(x, y).RGBA()
				if r>>8 > 120 && g>>8 > 120 && b>>8 > 120 {
					return true
				}
			}
		}
		return false
	}

	if lit() {
		t.Fatal("brackets lit on an idle wall with the pointer off the pictures")
	}
	// Pointer over slot 1, NOT the picked slot 0: the brackets still name slot 0.
	ox, oy := a.playerOrigin[0], a.playerOrigin[1]
	tt.MoveTo(pt(ox+700, oy+60))
	tt.Advance(320 * time.Millisecond)
	tt.Frame()
	if !lit() {
		t.Fatal("pointer over an unselected slot did not bring up the picked brackets")
	}
	// Leaving the picture area clears them at the transport's pace.
	tt.MoveTo(pt(ox+700, oy-40))
	tt.Advance(500 * time.Millisecond)
	tt.Frame()
	if lit() {
		t.Fatal("brackets stayed lit after the pointer left the pictures")
	}
	// Resting still on the pictures hides them too, exactly like the bar.
	tt.MoveTo(pt(ox+700, oy+60))
	tt.Advance(320 * time.Millisecond)
	tt.Frame()
	if !lit() {
		t.Fatal("brackets did not return on a fresh pointer move")
	}
	tt.Advance(wallIdle + 500*time.Millisecond)
	tt.Frame()
	if lit() {
		t.Fatal("brackets stayed lit with the pointer resting still past wallIdle")
	}
	shot(t, tt, "brackets-idle")
}
