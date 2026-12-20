// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/xukongzangpusa/cundi/internal/data"
)

func menuLabels(items []menuGroup) []string {
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = it.label
	}
	return out
}

func findMenuItem(items []menuEntry, label string) *menuEntry {
	for i := range items {
		if items[i].label == label {
			return &items[i]
		}
	}
	return nil
}

// TestNativeMenuReflectsState checks the six drawn menus, that 流信息 now leads
// 播放, and that choosing 音频总开关 flips the real state rather than a label.
func TestNativeMenuReflectsState(t *testing.T) {
	l := newLibraryApp(t)
	group, err := l.groups.Create(context.Background(), "A组")
	if err != nil {
		t.Fatal(err)
	}
	l.reloadLibrary()
	l.selectLibraryGroup(group.ID)

	items := l.menuBar()
	if got := len(items); got != 6 {
		t.Fatalf("top-level menus = %d (%v), want 6", got, menuLabels(items))
	}
	wantTop := []string{"媒体(M)", "播放(P)", "视图(V)", "外观", "语言", "帮助(H)"}
	for i, want := range wantTop {
		if items[i].label != want {
			t.Fatalf("menu %d = %q, want %q", i, items[i].label, want)
		}
	}

	play := items[1].items
	if first := play[0]; first.label != "流信息…" {
		t.Fatalf("播放's first entry = %q, want 流信息…", first.label)
	}
	audio := findMenuItem(play, "音频总开关")
	if audio == nil || !audio.checked {
		t.Fatalf("音频总开关 = %+v, want checked", audio)
	}
	audio.onClick()
	if l.playerPage.audioOn {
		t.Fatal("choosing 音频总开关 did not switch audio off")
	}
	audio = findMenuItem(l.menuBar()[1].items, "音频总开关")
	if audio.checked {
		t.Fatal("音频总开关 still checked after switching off")
	}

	view := items[2].items
	split := findMenuItem(view, "1 分屏")
	if split == nil || !split.checked {
		t.Fatalf("1 分屏 = %+v, want checked", split)
	}
}

func TestMinimizePauseMenuDefaultsAndPersists(t *testing.T) {
	l := newLibraryApp(t)
	item := findMenuItem(l.menuBar()[1].items, "最小化暂停")
	if item == nil || !item.checked {
		t.Fatalf("最小化暂停 = %+v, want checked by default", item)
	}
	item.onClick()
	if l.minimizePause {
		t.Fatal("choosing 最小化暂停 did not switch it off")
	}
	item = findMenuItem(l.menuBar()[1].items, "最小化暂停")
	if item == nil || item.checked {
		t.Fatalf("最小化暂停 = %+v, want unchecked after choosing it", item)
	}
	l.remember = false
	l.writePrefs()
	restarted := l.restart(t)
	t.Cleanup(restarted.Stop)
	if restarted.minimizePause {
		t.Fatal("最小化暂停 did not stay off when 记住布局与外观 is off")
	}
}

// TestMenuBarDropsSystemMenu: the menu bar's drop-downs belong to the system.
// A drawn popover clips at the window's edge, so a list taller than a short
// window lost its last rows; the system's menu shows whole at any height, and
// the frame keeps only the bar itself.
// TestDrawnMenuFollowsTheme opens 媒体 and checks the drop-down is drawn by the
// view: the native menu never followed the appearance, which is why the window
// now hides its system title bar and paints both rows.
func TestDrawnMenuFollowsTheme(t *testing.T) {
	l := newLibraryApp(t)
	l.setThemeMode("cinema")
	l.menuOpen = 0
	tt := ui.NewTester(l.View, 1280, 800)
	tt.Frame()
	for _, want := range []string{"CundiPlayer", "媒体(M)", "打开多个文件…", "打开网络流…", "保存场景…", "Alt+F4"} {
		if !tt.HasText(want) {
			t.Errorf("drawn menu missing %q\ntexts: %v", want, tt.Texts())
		}
	}
	shot(t, tt, "menu-media-dark")
}

// TestMenuBarHovers checks the drawn menu labels take the surface-pressed fill
// while the pointer rests on them, like the prototype's .menu-item:hover.
func TestMenuBarHovers(t *testing.T) {
	l := newLibraryApp(t)
	tt := ui.NewTester(l.View, 1280, 800)
	tt.Frame()
	before := tt.Image().RGBAAt(30, 38)
	tt.MoveTo(pt(30, 38))
	tt.Frame()
	after := tt.Image().RGBAAt(30, 38)
	if before == after {
		t.Fatalf("menu bar pixel did not change on hover: %v", after)
	}
}

// TestToolbarSplitPicker checks the split control lists the eight grids and
// choosing one resizes the wall, closing the drop-down.
func TestToolbarSplitPicker(t *testing.T) {
	l := newLibraryApp(t)
	l.splitOpen = true
	tt := ui.NewTester(l.View, 1280, 800)
	tt.Frame()
	if !tt.HasText("64 分屏") {
		t.Fatalf("split drop-down missing its options\ntexts: %v", tt.Texts())
	}
	shot(t, tt, "split-menu")
	if err := tt.Click("16 分屏"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if l.playerPage.split != 16 {
		t.Fatalf("split = %d, want 16", l.playerPage.split)
	}
	if l.splitOpen {
		t.Fatal("split drop-down stayed open after choosing a grid")
	}
}

// TestFocusAndFullScreenViews covers the two full-window modes: the focus layer
// fills the screen and its bar speaks in icons, and the wall-only view names its
// Esc.
func TestFocusAndFullScreenViews(t *testing.T) {
	a := playerPage()
	a.playerPage.split = 4
	tt := ui.NewTester(a.View, 1280, 800)
	tt.Frame()

	a.toggleFocusCell(2)
	if a.focusCell != 2 || a.playerPage.audioFocus != 2 {
		t.Fatalf("focus %d audioFocus %d, want 2/2", a.focusCell, a.playerPage.audioFocus)
	}
	if !a.focusFull {
		t.Fatal("focus layer did not take the screen")
	}
	tt.Frame()
	if !tt.HasText("未播放") {
		t.Fatalf("focus layer missing its bar\ntexts: %v", tt.Texts())
	}
	shot(t, tt, "player-focus")

	a.exitFocus()
	if a.focusCell != -1 {
		t.Fatalf("focus = %d after exit, want -1", a.focusCell)
	}
	if a.focusFull {
		t.Fatal("focus kept the screen after exiting")
	}
	a.toggleGridFullScreen()
	if !a.gridFullScreen {
		t.Fatal("grid full screen did not turn on")
	}
	tt.Frame()
	for _, chrome := range []string{"轮播", "搜索名称或地址", "4 分屏", "退出全屏（Esc）"} {
		if tt.HasText(chrome) {
			t.Fatalf("full screen still shows chrome %q\ntexts: %v", chrome, tt.Texts())
		}
	}
	// The bottom-right disc is the mouse-only way out: hovering it names the
	// exit, and a press leaves the mode. No labelled pill sits on the picture,
	// and the disc stays clear of the window's own close button.
	exitX, exitY := float32(1280-12-14), float32(800-10-14)
	tt.MoveTo(pt(exitX, exitY))
	tt.Advance(700 * time.Millisecond)
	tt.Frame()
	if !tt.HasText("退出全屏（Esc）") {
		t.Fatalf("full screen corner has no exit tip\ntexts: %v", tt.Texts())
	}
	shot(t, tt, "player-gridfs")
	tt.ClickAt(pt(exitX, exitY))
	tt.Frame()
	if a.gridFullScreen {
		t.Fatal("corner exit did not leave full screen")
	}
}

// TestBareModeShowsOnlyThePicture: 播放模式 drops the menu and the toolbar, keeps
// the brand row riding in over the picture, and Esc leaves it.
func TestBareModeShowsOnlyThePicture(t *testing.T) {
	// A real library, because 添加源 opens the import dialog, which the library
	// layer owns.
	a := newLibraryApp(t)
	tt := ui.NewTester(a.View, 1280, 800)
	tt.Frame()
	a.toggleBareMode()
	tt.Frame()
	for _, chrome := range []string{"媒体(M)", "轮播", "事件"} {
		if tt.HasText(chrome) {
			t.Fatalf("bare mode still shows %q\ntexts: %v", chrome, tt.Texts())
		}
	}
	// The brand row is the one surface 播放模式 keeps, and it rides in on entry.
	if !tt.HasText("CundiPlayer") {
		t.Fatalf("bare mode lost the brand row\ntexts: %v", tt.Texts())
	}
	// 添加源 lives in the window's right-click menu now; opening it over the
	// picture-only layer proves the layer still draws the dialogs on top.
	a.playerPage.cellMenuFor, a.playerPage.cellMenuOpen = 0, true
	a.playerPage.cellMenuX, a.playerPage.cellMenuY = 400, 300
	a.invalidate()
	tt.Frame()
	if err := tt.Click("添加源…"); err != nil {
		t.Fatalf("添加源 menu item: %v", err)
	}
	tt.Frame()
	if !tt.HasText("打开网络流") {
		t.Fatalf("添加源 did not open the stream dialog\ntexts: %v", tt.Texts())
	}
	a.closeImport()
	tt.Frame()
	// A click still picks a window: the split wall needs it to move the sound.
	a.playerPage.split = 4
	a.playerPage.active = 3
	tt.Frame()
	tt.ClickAt(pt(320, 300))
	tt.Frame()
	if a.playerPage.active != 0 {
		t.Fatalf("a click did not select the window: active %d", a.playerPage.active)
	}
	// A double click is the full-screen switch here, the way a player does it.
	tt.ClickCount(pt(320, 300), 2)
	tt.Frame()
	if !a.bareFull {
		t.Fatal("a double click did not switch to full screen")
	}
	shot(t, tt, "player-bare")
	// The arrow beside the name is the way back.
	a.bareChromeAt = time.Now()
	tt.Frame()
	tt.Frame()
	tt.Frame()
	if err := tt.Click("返回"); err != nil {
		t.Fatalf("返回: %v", err)
	}
	tt.Frame()
	if a.bareMode {
		t.Fatal("the arrow beside the name did not leave 播放模式")
	}
}

// TestCarouselManagerMenu: 轮播管理 sits directly under 分组管理 in 媒体, the
// place the operator reaches for the rotation's own settings.
func TestCarouselManagerMenu(t *testing.T) {
	l := newLibraryApp(t)
	manage, carousel := -1, -1
	for i, it := range l.menuBar()[0].items {
		switch it.label {
		case T("menu.manage"):
			manage = i
		case T("menu.carouselManage"):
			carousel = i
		}
	}
	if manage < 0 || carousel != manage+1 {
		t.Fatalf("分组管理 at %d, 轮播管理 at %d; want it directly below", manage, carousel)
	}
	l.openCarousel()
	if !l.carouselOpen {
		t.Fatal("轮播管理 did not open")
	}
	l.closeCarousel()
	if l.carouselOpen {
		t.Fatal("轮播管理 stayed open after closing")
	}
}

// TestCarouselOrderDrivesPatrol: reordering and unticking groups in 轮播管理
// changes what patrolNextGroup visits, in that order.
func TestCarouselOrderDrivesPatrol(t *testing.T) {
	l := newLibraryApp(t)
	first, err := l.groups.Create(context.Background(), "一")
	if err != nil {
		t.Fatal(err)
	}
	second, err := l.groups.Create(context.Background(), "二")
	if err != nil {
		t.Fatal(err)
	}
	l.reloadLibrary()
	l.setCarouselIncluded(data.GroupRecentID, false)
	// Default order is 全部, 最近打开, 一, 二; two moves put 二 right after 全部.
	l.moveCarouselGroup(second.ID, -1)
	l.moveCarouselGroup(second.ID, -1)

	l.playerPage.split = 1
	l.lib.groupID = data.GroupAllID
	l.patrolNextGroup()
	if l.lib.groupID != second.ID {
		t.Fatalf("after 全部 = %q, want %q", l.lib.groupID, second.ID)
	}
	l.patrolNextGroup()
	if l.lib.groupID != first.ID {
		t.Fatalf("after 二 = %q, want %q", l.lib.groupID, first.ID)
	}
	l.patrolNextGroup()
	if l.lib.groupID != data.GroupAllID {
		t.Fatalf("after 一 = %q, want 全部", l.lib.groupID)
	}
}

// TestCarouselWindowView paints the manager: the interval choices, the start
// switch and the groups in their rotation order.
func TestCarouselWindowView(t *testing.T) {
	l := newLibraryApp(t)
	if _, err := l.groups.Create(context.Background(), "轮播甲"); err != nil {
		t.Fatal(err)
	}
	l.reloadLibrary()
	l.openCarousel()
	tt := ui.NewTester(l.carouselWindowView, 560, 640)
	tt.Frame()
	for _, want := range []string{T("carousel.title"), T("menu.carouselInterval"), "全部", "最近打开", "轮播甲", T("menu.startCarousel")} {
		if !tt.HasText(want) {
			t.Errorf("轮播管理 missing %q\ntexts: %v", want, tt.Texts())
		}
	}
	shot(t, tt, "carousel-manage")
}

// TestCarouselCustomInterval: 自定义 accepts a pause between the presets and
// rejects values outside the config's bounds.
func TestCarouselCustomInterval(t *testing.T) {
	l := newLibraryApp(t)
	l.openCarousel()
	l.openCarouselInterval()
	if !l.carouselIntervalOpen {
		t.Fatal("custom interval dialog did not open")
	}
	l.carouselIntervalInput = "4"
	l.saveCarouselInterval()
	if !l.carouselIntervalOpen || l.carouselIntervalErr == "" {
		t.Fatalf("4 s was accepted: open=%v err=%q", l.carouselIntervalOpen, l.carouselIntervalErr)
	}
	l.carouselIntervalInput = "75"
	l.saveCarouselInterval()
	if l.carouselIntervalOpen {
		t.Fatal("custom interval dialog stayed open")
	}
	if got := l.patrolSeconds(); got != 75 {
		t.Fatalf("patrol interval = %d, want 75", got)
	}
	tt := ui.NewTester(l.carouselWindowView, 560, 640)
	tt.Frame()
	if !tt.HasText("75 秒") {
		t.Fatalf("carousel window lost the custom interval\ntexts: %v", tt.Texts())
	}
	l.openCarouselInterval()
	tt.Frame()
	if !tt.HasText(T("carousel.intervalRange")) {
		t.Fatalf("custom dialog missing its range hint\ntexts: %v", tt.Texts())
	}
	shot(t, tt, "carousel-custom-interval")
}

// TestCarouselPrefsPersist: the order and the switched-off groups come back on
// the next start, like the interval.
func TestCarouselPrefsPersist(t *testing.T) {
	l := newLibraryApp(t)
	g, err := l.groups.Create(context.Background(), "顺序组")
	if err != nil {
		t.Fatal(err)
	}
	l.reloadLibrary()
	l.moveCarouselGroup(g.ID, -1)
	l.setCarouselIncluded(data.GroupRecentID, false)
	l.writePrefs()

	restarted := l.restart(t)
	t.Cleanup(restarted.Stop)
	want := data.GroupAllID + "," + g.ID + "," + data.GroupRecentID
	if got := strings.Join(restarted.carouselList(), ","); got != want {
		t.Fatalf("restored order = %q, want %q", got, want)
	}
	if !restarted.carouselOff[data.GroupRecentID] {
		t.Fatal("最近打开 came back into the rotation")
	}
	if got := strings.Join(restarted.carouselOrderIDs(), ","); got != data.GroupAllID+","+g.ID {
		t.Fatalf("rotation = %q, want 全部 and 顺序组 only", got)
	}
}

// TestPatrolCyclesGroups walks 全部 → 最近打开 → custom → 全部, the order the
// native menu lists them in.
func TestPatrolCyclesGroups(t *testing.T) {
	l := newLibraryApp(t)
	group, err := l.groups.Create(context.Background(), "轮播组")
	if err != nil {
		t.Fatal(err)
	}
	l.reloadLibrary()
	l.playerPage.split = 1

	l.lib.groupID = data.GroupAllID
	l.patrolNextGroup()
	if l.lib.groupID != data.GroupRecentID {
		t.Fatalf("after 全部 = %q, want 最近打开", l.lib.groupID)
	}
	l.patrolNextGroup()
	if l.lib.groupID != group.ID {
		t.Fatalf("after 最近打开 = %q, want %q", l.lib.groupID, group.ID)
	}
	l.patrolNextGroup()
	if l.lib.groupID != data.GroupAllID {
		t.Fatalf("after custom = %q, want 全部", l.lib.groupID)
	}
}

// TestGroupSwitchLoadsWall: choosing a custom group puts its stored slots on the
// wall, in slot order, and stops the windows the group does not use.
func TestGroupSwitchLoadsWall(t *testing.T) {
	l := newLibraryApp(t)
	l.playerPage.split = 4
	group, err := l.groups.Create(context.Background(), "画面组")
	if err != nil {
		t.Fatal(err)
	}
	a := l.addSource(t, "A", "rtsp://node/a")
	b := l.addSource(t, "B", "rtsp://node/b")
	if err := l.groups.AppendSource(context.Background(), group.ID, a.ID); err != nil {
		t.Fatal(err)
	}
	if err := l.groups.AppendSource(context.Background(), group.ID, b.ID); err != nil {
		t.Fatal(err)
	}
	l.reloadLibrary()
	l.playerPage.cells[0].addr = "rtsp://old/zero"

	l.selectLibraryGroup(group.ID)
	if l.playerPage.cells[0].sourceID != a.ID || l.playerPage.cells[1].sourceID != b.ID {
		t.Fatalf("wall = %q/%q, want %q/%q",
			l.playerPage.cells[0].sourceID, l.playerPage.cells[1].sourceID, a.ID, b.ID)
	}
	if l.playerPage.cells[0].addr != "rtsp://node/a" || l.playerPage.cells[1].addr != "rtsp://node/b" {
		t.Fatalf("wall addresses = %q/%q", l.playerPage.cells[0].addr, l.playerPage.cells[1].addr)
	}
	if l.playerPage.cells[2].sourceID != "" || l.playerPage.cells[2].addr != "" {
		t.Fatalf("unused window kept a source: %+v", l.playerPage.cells[2])
	}
	if l.playerPage.audioFocus != 0 {
		t.Fatalf("audioFocus = %d, want the first filled window", l.playerPage.audioFocus)
	}
}

// TestLibrarySearchStillKeepsWall: typing in the search box must not rebuild the
// wall; only choosing a group does.
func TestLibrarySearchStillKeepsWall(t *testing.T) {
	l := newLibraryApp(t)
	l.playerPage.cells[0].addr = "rtsp://node/kept"
	l.playerPage.cells[0].sourceID = "kept"
	l.lib.keyword = "nothing"
	l.reloadLibrary()
	if l.playerPage.cells[0].sourceID != "kept" {
		t.Fatal("a library search changed the wall")
	}
}

// TestFoldWallLeavesNoStretchedWindow: folding the play list away must always
// take the panel's pixels off the window, even when the wall lands under an
// old "usable" width. Skipping the slide there left the panel hidden but the
// window still as wide as the panel had grown it, which is what made the wall
// jump bigger and grow again on the next toggle.
func TestFoldWallLeavesNoStretchedWindow(t *testing.T) {
	const delta = 302
	cases := []struct{ current, want int }{
		{1102, 800}, // the default window folds back to the wall it grew from
		{622, 320},  // a window at the floor stops at the floor
		{500, 320},  // narrower than the panel still folds, clamped to the floor
	}
	for _, c := range cases {
		if got := foldWall(c.current, delta); got != c.want {
			t.Errorf("foldWall(%d, %d) = %d, want %d", c.current, delta, got, c.want)
		}
	}
}

// TestMenuGroupNamesAreNotDuplicated was the guard on the 视频 menu's dynamic
// group list. That menu and its list are gone — groups are chosen from the
// play list and 分组管理 — so there is nothing left to duplicate.
