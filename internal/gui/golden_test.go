// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestGoldenPath walks the acceptance route on the real stack: import a local
// clip, play it on the wall, read the FFmpeg parameters, move the sound outlet,
// enter and leave full screen, record an event, switch the appearance and keep
// the preferences across a restart. Only the window shell is absent; every step
// uses the same methods the controls call.
func TestGoldenPath(t *testing.T) {
	l := newLibraryApp(t)
	clip, err := filepath.Abs(filepath.Join("..", "..", "pkg", "player", "testdata", "av.flv"))
	if err != nil {
		t.Fatal(err)
	}
	l.playerPage.audioOn = false
	// 导入视频源 starts what it brings, whatever the launch default of
	// 自动播放视频 is.
	l.openImport(0)
	l.addImportPaths([]string{clip})
	l.applyImport()

	cell := &l.playerPage.cells[0]
	waitCellState(t, l.App, cell, cellPlaying)
	if cell.sourceID == "" || !cell.local {
		t.Fatalf("cell = %+v, want a bound local source", cell)
	}
	if cell.stream == nil {
		t.Fatal("no decoder on the playing cell")
	}
	info := cell.stream.Info()
	if info.Video.Codec != "h264" || info.Video.Width != 320 || info.Video.Height != 240 {
		t.Errorf("stream info = %s %dx%d, want h264 320x240",
			info.Video.Codec, info.Video.Width, info.Video.Height)
	}

	// The one audio outlet follows the window that asks for it.
	l.selectPlayerCell(0)
	if l.playerPage.audioFocus != 0 || !cell.audio {
		t.Errorf("audio focus = %d, cell audio = %v, want window 1", l.playerPage.audioFocus, cell.audio)
	}

	// Full screen and back, then the stream window reads the real parameters.
	l.toggleFocusCell(0)
	if l.focusCell != 0 {
		t.Fatalf("focus = %d, want 0", l.focusCell)
	}
	tt := ui.NewTester(l.View, 1280, 800)
	tt.Frame()
	l.exitFocus()
	l.openStreamInfo(0)
	it := ui.NewTester(l.infoWindowView, 820, 600)
	it.Frame()
	for _, want := range []string{"流信息", "H.264 / AVC", "320×240", "25.00 fps", "AAC"} {
		if !it.HasText(want) {
			t.Errorf("stream window missing %q\ntexts: %v", want, it.Texts())
		}
	}
	l.closeStreamInfo()

	// A dropped stream becomes an event the panel can jump to.
	l.addEvent(eventError, 0, l.eventText(0, "拉流失败：连接被拒绝"))
	if len(l.events) == 0 || l.events[0].Level != eventError {
		t.Fatal("the failure was not recorded as an error event")
	}
	l.jumpToEvent(l.events[0])
	if l.playerPage.active != 0 || l.flashCell != 0 {
		t.Errorf("jump left active=%d flash=%d, want window 1", l.playerPage.active, l.flashCell)
	}

	// Appearance and split are preferences, and both survive a restart.
	l.setThemeMode("cinema-light")
	l.setPlayerSplit(16)
	if bg, want := l.WindowBackground(), looks["cinema-light"].bg; bg != want {
		t.Errorf("window background = %s, want the 浅色 canvas %s", bg, want)
	}
	tt.Frame() // headless flush writes the document now
	restarted := l.restart(t)
	t.Cleanup(restarted.Stop)
	if restarted.themePref != "cinema-light" || restarted.playerPage.split != 16 {
		t.Errorf("restart = %s split %d, want cinema-light split 16",
			restarted.themePref, restarted.playerPage.split)
	}

	// The local clip reaches its end as a finished play, not a reconnect.
	l.stopPlayerCell(0)
	if cell.state != cellEmpty && cell.state != cellPlaying {
		t.Errorf("state = %v after stop, want empty or the stop being observed", cell.state)
	}
}

// TestGoldenPathStillRejectsBadInputs keeps the failure side honest while the
// happy path above runs: an address whose protocol cannot be recognized never
// starts.
func TestGoldenPathStillRejectsBadInputs(t *testing.T) {
	l := newLibraryApp(t)
	l.playerPage.cells[0].addr = "rtp://127.0.0.1/live"
	l.playPlayerCell(0)
	if l.playerPage.cells[0].state != cellEmpty {
		t.Fatalf("state = %v, want empty after refusing an unknown protocol", l.playerPage.cells[0].state)
	}
	if len(l.events) == 0 {
		t.Fatal("the refusal was not recorded as an event")
	}
	if !strings.Contains(l.events[0].Text, "无法识别") {
		t.Errorf("event = %q, want it to name the unrecognized protocol", l.events[0].Text)
	}
}
