// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestEventRingCapsAndKeepsNewest: the panel holds the newest 80 entries and the
// window log holds its own, smaller ring. Events are stored oldest first — the
// panel walks the slice backwards — so the newest lives at the end.
func TestEventRingCapsAndKeepsNewest(t *testing.T) {
	l := newLibraryApp(t)
	for i := 0; i < eventLimit+5; i++ {
		l.addEvent(eventWarn, 0, fmt.Sprintf("事件 %d", i))
	}
	if len(l.events) != eventLimit {
		t.Fatalf("events = %d, want %d", len(l.events), eventLimit)
	}
	newest := l.events[len(l.events)-1]
	if newest.Text != fmt.Sprintf("事件 %d", eventLimit+4) {
		t.Fatalf("newest = %q, want the last added", newest.Text)
	}
	// The clock is rendered on the way in, not on every repaint.
	if len(newest.Clock) != len("15:04:05") {
		t.Fatalf("clock = %q, want a preformatted HH:MM:SS", newest.Clock)
	}
	if logs := l.playerPage.cells[0].logs; len(logs) != cellLogLimit {
		t.Fatalf("cell logs = %d, want %d", len(logs), cellLogLimit)
	}
}

// TestEventJumpSelectsCell: a click moves the selection to the window the event
// names and marks it for the flash.
func TestEventJumpSelectsCell(t *testing.T) {
	l := newLibraryApp(t)
	// The default is one window; this test walks a four-cell grid.
	l.playerPage.split = 4
	l.addEvent(eventError, 2, "窗口 3 拉流失败")
	l.jumpToEvent(l.events[len(l.events)-1])
	if l.playerPage.active != 2 {
		t.Fatalf("active = %d, want 2", l.playerPage.active)
	}
	if l.flashCell != 2 || l.flashUntil.IsZero() {
		t.Fatalf("flash = %d/%v, want the jumped cell", l.flashCell, l.flashUntil)
	}
	// A cell outside the split cannot be selected.
	l.addEvent(eventWarn, 3, "窗口 4 断开")
	l.setPlayerSplit(1)
	l.jumpToEvent(l.events[len(l.events)-1])
	if l.playerPage.active != 0 {
		t.Fatalf("active = %d after jumping outside the split, want 0", l.playerPage.active)
	}
}

// TestFlashClearsAfterRepeatedJumps: two jumps inside the flash window move the
// deadline later. The highlight must still clear on the latest deadline.
func TestFlashClearsAfterRepeatedJumps(t *testing.T) {
	l := newLibraryApp(t)
	l.playerPage.split = 4
	tt := ui.NewTester(l.View, 1280, 800)
	tt.Frame()
	l.addEvent(eventWarn, 0, "窗口 1 断开")
	l.jumpToEvent(l.events[len(l.events)-1])
	tt.Advance(time.Second)
	l.addEvent(eventWarn, 1, "窗口 2 断开")
	l.jumpToEvent(l.events[len(l.events)-1])
	tt.Advance(time.Second)
	if l.flashCell != 1 {
		t.Fatalf("flash = %d, want 1 before the new deadline", l.flashCell)
	}
	tt.Advance(time.Second)
	if l.flashCell != -1 || !l.flashUntil.IsZero() {
		t.Fatalf("flash = %d/%v, want cleared", l.flashCell, l.flashUntil)
	}
}

// TestEventsTabRenders: the event ring lives in 流信息's 事件 tab, so the wall
// paints without it while the tab shows the feed, and a click there still jumps
// to the window the entry names.
func TestEventsTabRenders(t *testing.T) {
	l := newLibraryApp(t)
	l.playerPage.split = 4
	l.openStreamInfo(0)
	l.streamInfo.tab = infoTabEvents
	l.addEvent(eventInfo, 0, "窗口 1 · 大堂：视频流就绪")
	l.addEvent(eventWarn, 1, "窗口 2 · 车库：开始第 2 次重连")
	l.addEvent(eventError, 2, "窗口 3 · 后门：拉流失败")

	wall := ui.NewTester(l.View, 1280, 800)
	wall.Frame()
	for _, gone := range []string{"视频流就绪", "开始第 2 次重连", "拉流失败"} {
		if wall.HasText(gone) {
			t.Errorf("main window still draws the events (%q)\ntexts: %v", gone, wall.Texts())
		}
	}

	tt := ui.NewTester(l.infoWindowView, 820, 600)
	tt.Frame()
	for _, want := range []string{"流信息", "窗口", "事件", "视频流就绪", "开始第 2 次重连", "拉流失败"} {
		if !tt.HasText(want) {
			t.Errorf("流信息 event tab missing %q\ntexts: %v", want, tt.Texts())
		}
	}
	shot(t, tt, "stream-info-events")

	if err := tt.Click("窗口 3 · 后门：拉流失败"); err != nil {
		t.Fatalf("click event: %v", err)
	}
	if l.playerPage.active != 2 || l.flashCell != 2 {
		t.Fatalf("active/flash = %d/%d, want the jumped window 2/2", l.playerPage.active, l.flashCell)
	}
}

// TestEventsTabClearReturnsToEmpty: the ring's empty state comes back after
// 清空事件, so the tab never shows a stale list.
func TestEventsTabClearReturnsToEmpty(t *testing.T) {
	l := newLibraryApp(t)
	l.openStreamInfo(0)
	l.streamInfo.tab = infoTabEvents
	tt := ui.NewTester(l.infoWindowView, 820, 600)
	tt.Frame()
	if !tt.HasText("暂无事件") {
		t.Fatalf("empty tab missing 暂无事件\ntexts: %v", tt.Texts())
	}
	l.addEvent(eventWarn, 0, "窗口 1 · 大堂：开始第 1 次重连")
	l.refreshAll()
	tt.Frame()
	if tt.HasText("暂无事件") || !tt.HasText("开始第 1 次重连") {
		t.Fatalf("event not shown\ntexts: %v", tt.Texts())
	}
	l.clearEvents()
	tt.Frame()
	if !tt.HasText("暂无事件") {
		t.Fatalf("cleared tab missing 暂无事件\ntexts: %v", tt.Texts())
	}
}

// TestNoEventWindowMenu: the standalone event window is gone, so 视图 no longer
// offers it; the feed is reached from 流信息's 事件 tab.
func TestNoEventWindowMenu(t *testing.T) {
	l := newLibraryApp(t)
	for _, it := range l.menuBar()[2].items {
		if it.label == "事件窗口" {
			t.Fatal("视图 still offers the deleted event window")
		}
	}
	l.openStreamInfo(0)
	if l.streamInfo.tab != infoTabWindow {
		t.Fatalf("流信息 opened on tab %d, want the 窗口 tab", l.streamInfo.tab)
	}
}

// TestNoStatusBar: the bottom status line was redundant with the transport and
// the toolbar switch, so it is gone; actions report in the toast pill instead.
func TestNoStatusBar(t *testing.T) {
	l := newLibraryApp(t)
	tt := ui.NewTester(l.View, 1280, 800)
	tt.Frame()
	for _, gone := range []string{"就绪", "解码", "CPU"} {
		if tt.HasText(gone) {
			t.Errorf("status bar still shows %q\ntexts: %v", gone, tt.Texts())
		}
	}
	l.toast("已开始当前分屏内全部窗口")
	tt.Frame()
	if !tt.HasText("已开始当前分屏内全部窗口") {
		t.Errorf("toast did not show\ntexts: %v", tt.Texts())
	}
}

// TestToastRefreshedDeadlineClears: a second toast before the first expires
// moves the deadline later. The timer must follow the latest deadline, or the
// old callback is discarded by the deadline check and the pill stays forever.
func TestToastRefreshedDeadlineClears(t *testing.T) {
	l := newLibraryApp(t)
	tt := ui.NewTester(l.View, 1280, 800)
	tt.Frame()
	l.toast("第一条")
	tt.Frame()
	tt.Advance(1500 * time.Millisecond)
	l.toast("第二条")
	tt.Frame()
	// 2.5s after 第一条, only 1.0s after 第二条: the old deadline must not clear it.
	tt.Advance(1000 * time.Millisecond)
	if !tt.HasText("第二条") {
		t.Fatalf("refreshed toast vanished on the old deadline\ntexts: %v", tt.Texts())
	}
	tt.Advance(1500 * time.Millisecond)
	if tt.HasText("第二条") {
		t.Fatalf("refreshed toast never went away\ntexts: %v", tt.Texts())
	}
	// A normal toast after 撤销 also moves the deadline, this time earlier.
	l.toastUndo("可撤销", func() {})
	tt.Frame()
	l.toast("普通提示")
	tt.Frame()
	tt.Advance(2500 * time.Millisecond)
	if tt.HasText("普通提示") || tt.HasText("可撤销") {
		t.Fatalf("toast after undo did not clear\ntexts: %v", tt.Texts())
	}
}

// TestStreamInfoWindowShowsRealOrUnknownData: with no stream open the inspector
// window must say 未提供 instead of inventing codec values, while the window
// facts come from the cell and the library row.
func TestStreamInfoWindowShowsRealOrUnknownData(t *testing.T) {
	l := newLibraryApp(t)
	cell := &l.playerPage.cells[0]
	cell.addr, cell.sourceName = "http://127.0.0.1/live.flv", "大堂"
	l.openStreamInfo(0)

	tt := ui.NewTester(l.infoWindowView, 820, 600)
	tt.Frame()
	for _, want := range []string{"流信息", "自动刷新", "视频", "音频", "流", "日志", "编码格式", "未提供", "HTTP-FLV", "已停止", "暂无日志"} {
		if !tt.HasText(want) {
			t.Errorf("stream info missing %q\ntexts: %v", want, tt.Texts())
		}
	}
	shot(t, tt, "stream-info")
}

// TestPropsDialogUsesThemeTokens: the window properties show the same real state
// the cell holds.
func TestPropsDialogUsesThemeTokens(t *testing.T) {
	l := newLibraryApp(t)
	l.playerPage.split = 4
	cell := &l.playerPage.cells[2]
	cell.addr, cell.sourceName = "rtsp://127.0.0.1/live", "后门"
	l.openProps(2)

	tt := ui.NewTester(l.View, 1280, 800)
	tt.Frame()
	for _, want := range []string{"窗口属性", "#3", "后门", "rtsp://127.0.0.1/live", "RTSP", "已停止", "未占用", "静音"} {
		if !tt.HasText(want) {
			t.Errorf("props dialog missing %q\ntexts: %v", want, tt.Texts())
		}
	}
	shot(t, tt, "props")
}

// TestMenuStreamInfoEnabled: 播放 leads with 流信息 now that 视频 is gone.
func TestMenuStreamInfoEnabled(t *testing.T) {
	l := newLibraryApp(t)
	play := l.menuBar()[1].items
	it := findMenuItem(play, "流信息…")
	if it == nil || it.disabled || it.onClick == nil {
		t.Fatalf("流信息… = %+v, want an enabled item", it)
	}
}
