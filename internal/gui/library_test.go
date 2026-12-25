// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"context"
	"fmt"
	"math"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/xukongzangpusa/cundi/internal/data"
	"github.com/xukongzangpusa/cundi/pkg/conf"
)

// libraryApp wires the real sqlite DAOs into the panel, so a test exercises the
// same queries production runs instead of a hand-written fake.
type libraryApp struct {
	*App
	db      *data.DB
	sources *data.SourceDAO
	groups  *data.GroupDAO
}

func newLibraryApp(t *testing.T) *libraryApp {
	t.Helper()
	db, err := data.Open(conf.DatabaseConfig{Driver: "sqlite", DSN: filepath.Join(t.TempDir(), "player.db")}, nil)
	if err != nil {
		t.Fatalf("open library: %v", err)
	}
	if err := db.Migrate(); err != nil {
		t.Fatalf("migrate library: %v", err)
	}
	groups := data.NewGroupDAO(db)
	if err := groups.EnsureSystem(context.Background()); err != nil {
		t.Fatalf("prepare system groups: %v", err)
	}
	sources := data.NewSourceDAO(db)
	// Snapshots go under the test's own directory: a pull must never write
	// beside the test binary.
	t.Cleanup(stubSnapshotRoot(t, filepath.Join(t.TempDir(), "snapshots")))
	app := newTestPlayer(conf.DefaultPlayer(), Store{
		Sources:  sources,
		Groups:   groups,
		Settings: data.NewSettingDAO(db),
		Layouts:  data.NewLayoutDAO(db),
	})
	// The build now folds the play list away on a fresh start; these tests are
	// about what the panel shows, so they open it.
	app.treeVisible.Set(true)
	t.Cleanup(func() {
		app.Stop()
		_ = db.Close()
	})
	return &libraryApp{App: app, db: db, sources: sources, groups: groups}
}

func (l *libraryApp) addSource(t *testing.T, name, addr string) data.MediaSource {
	t.Helper()
	src := data.MediaSource{Name: name, URL: addr, Kind: sourceKind(addr)}
	if err := l.sources.Create(context.Background(), &src); err != nil {
		t.Fatalf("create source %q: %v", name, err)
	}
	return src
}

// TestLibraryPanelRenders proves the panel shows the groups the DAO computed and
// the rows of the selected group, with protocol labels from the real detector.
func TestLibraryPanelRenders(t *testing.T) {
	l := newLibraryApp(t)
	l.addSource(t, "大门口", "http://127.0.0.1/live.flv")
	l.addSource(t, "车库", "http://127.0.0.1/cam/index.m3u8")
	l.reloadLibrary()

	tt := ui.NewTester(l.View, 1280, 800)
	tt.Frame()
	for _, want := range []string{"播放列表", "全部", "最近打开", "大门口", "车库", "HTTP-FLV", "HLS"} {
		if !tt.HasText(want) {
			t.Errorf("library panel missing %q\ntexts: %v", want, tt.Texts())
		}
	}
	shot(t, tt, "library")
}

// TestLibraryPanelCollapses opens and folds the play list from the top bar's
// sidebar switch: shown, it heads the panel; folded, it leaves the wall the
// whole width. The slide keeps the list drawn while it travels and hides it
// once the panel has folded away.
func TestLibraryPanelCollapses(t *testing.T) {
	l := newLibraryApp(t)
	l.addSource(t, "大门口", "http://127.0.0.1/live.flv")
	l.reloadLibrary()

	// The panel tests open the list for convenience; this one starts folded, as
	// a fresh build does.
	l.treeVisible.Set(false)
	l.toggleTreeVisible()
	if !l.treeVisible.Peek() {
		t.Fatal("sidebar switch did not show the play list")
	}
	tt := ui.NewTester(l.View, 1280, 800)
	tt.Frame()
	if !tt.HasExactText("播放列表") {
		t.Fatalf("shown play list is missing its head\ntexts: %v", tt.Texts())
	}

	l.toggleTreeVisible()
	tt.Advance(100 * time.Millisecond)
	if l.treeVisible.Peek() || !tt.HasExactText("播放列表") || !tt.Animating() {
		t.Fatalf("folded play list did not slide out\ntexts: %v", tt.Texts())
	}
	tt.Advance(200 * time.Millisecond)
	if tt.Animating() || tt.HasExactText("播放列表") {
		t.Fatalf("folded play list stayed on screen\ntexts: %v", tt.Texts())
	}
	if !tt.HasText("1 分屏") {
		t.Fatalf("wall disappeared with the play list\ntexts: %v", tt.Texts())
	}
	shot(t, tt, "library-collapsed")

	l.toggleTreeVisible()
	tt.Advance(100 * time.Millisecond)
	if !l.treeVisible.Peek() || !tt.HasExactText("播放列表") || !tt.Animating() {
		t.Fatalf("shown play list did not slide in\ntexts: %v", tt.Texts())
	}
	tt.Advance(200 * time.Millisecond)
	if tt.Animating() || !tt.HasExactText("播放列表") {
		t.Fatalf("shown play list did not come to rest\ntexts: %v", tt.Texts())
	}
	shot(t, tt, "library-open")
}

// TestPanelWindowWidth: the outer window width grows by the panel's pixels at
// the current interface scale, so the wall beside it keeps its width, and it
// never folds under the window's floor.
func TestPanelWindowWidth(t *testing.T) {
	if got := panelTargetOuterWidth(816, 0, 302, 1); got != 1118 {
		t.Errorf("at 100%% the outer width is %d, want 1118", got)
	}
	if got := panelTargetOuterWidth(936, 0, 302, 1.15); got != 1283 {
		t.Errorf("at 115%% the outer width is %d, want 1283", got)
	}
	if got := panelTargetOuterWidth(816, 302, 0, 1); got != 514 {
		t.Errorf("folding 302 gives outer width %d, want 514", got)
	}
	if got := panelTargetOuterWidth(100, 0, 0, 1); got != minWindowWidth {
		t.Errorf("at the floor the outer width is %d, want %d", got, minWindowWidth)
	}
}

// TestLibraryPanelSlideReverses: a toggle while the list is still travelling
// turns it around from where it is instead of jumping.
func TestLibraryPanelSlideReverses(t *testing.T) {
	l := newLibraryApp(t)
	l.reloadLibrary()
	tt := ui.NewTester(l.View, 1280, 800)
	tt.Frame()
	open := l.libWidth.Peek() + panelGripWidth
	if got := l.panelShownWidthNow(); got != open {
		t.Fatalf("open width = %v, want %v", got, open)
	}
	l.toggleTreeVisible() // fold
	tt.Advance(80 * time.Millisecond)
	mid := l.panelW.Peek()
	if mid <= 0 || mid >= open {
		t.Fatalf("mid-fold width = %v, want between 0 and %v", mid, open)
	}
	l.toggleTreeVisible() // open again while still folding
	if got := l.panelW.Peek(); got != mid {
		t.Fatalf("reversal jumped from %v to %v", mid, got)
	}
	tt.Advance(300 * time.Millisecond)
	if got := l.panelW.Peek(); got != open {
		t.Fatalf("reversed slide ended at %v, want %v", got, open)
	}
	if tt.Animating() {
		t.Error("slide still animating after it should have landed")
	}
}

// TestLibraryPanelGripResizes drags the grip between the wall and the list: it
// resizes the panel within its clamps, remembers the width, and a double click
// puts it back at the default width without a slide.
func TestLibraryPanelGripResizes(t *testing.T) {
	l := newLibraryApp(t)
	l.addSource(t, "大门口", "http://127.0.0.1/live.flv")
	l.reloadLibrary()
	tt := ui.NewTester(l.View, 1280, 800)
	tt.Frame()

	grip := func() ui.Rect {
		t.Helper()
		r, ok := tt.Find("Divider")
		if !ok {
			t.Fatalf("no divider grip in the play list\ntexts: %v", tt.Texts())
		}
		return r
	}
	z := l.zoomFactor()
	// Left widens the panel: the grip sits on its left edge.
	at := grip().Center()
	tt.Drag(at, ui.Point{X: at.X - 100, Y: at.Y})
	want := clampPanelWidth(defaultTreeWidth + 100/z)
	if got := l.libWidth.Peek(); got-want > 1 || want-got > 1 {
		t.Fatalf("dragging left set the panel to %v, want %v", got, want)
	}
	if l.lib.width != l.libWidth.Peek() {
		t.Errorf("dragged width = %v, remembered %v", l.libWidth.Peek(), l.lib.width)
	}
	if tt.Animating() {
		t.Error("the drag slid instead of following the pointer")
	}
	// Past the window's left edge the panel stops at its maximum.
	at = grip().Center()
	tt.Drag(at, ui.Point{X: 0, Y: at.Y})
	if got := l.libWidth.Peek(); got != panelMaxWidth {
		t.Fatalf("dragging far left set the panel to %v, want %v", got, panelMaxWidth)
	}
	// Past the right edge it stops at its minimum.
	at = grip().Center()
	tt.Drag(at, ui.Point{X: 1279, Y: at.Y})
	if got := l.libWidth.Peek(); got != panelMinWidth {
		t.Fatalf("dragging far right set the panel to %v, want %v", got, panelMinWidth)
	}
	// A double click puts it back at the default width.
	at = grip().Center()
	tt.PressButton(at, 0, 2)
	tt.ReleaseButton(at, 0)
	if got := l.libWidth.Peek(); got != defaultTreeWidth {
		t.Fatalf("double clicking the grip set the panel to %v, want %v", got, defaultTreeWidth)
	}
	if tt.Animating() {
		t.Error("resetting the width slid instead of landing at once")
	}
}

// TestPlayListDividerStartsAtWorkspaceGap: the divider sits on the same top
// line as the wall's black card, sharing the workspace's top chrome gap, so no
// stray vertical line pokes up above the card under the menu row.
func TestPlayListDividerStartsAtWorkspaceGap(t *testing.T) {
	l := newLibraryApp(t)
	tt := ui.NewTester(l.wallWithPanels, 1280, 800)
	tt.Frame()
	r, ok := tt.Find("Divider")
	if !ok {
		t.Fatalf("no divider grip in the play list\ntexts: %v", tt.Texts())
	}
	if math.Abs(float64(r.Y-workspaceTopGap)) > 1 {
		t.Fatalf("divider top = %v, want %v (workspace top gap)", r.Y, workspaceTopGap)
	}
	shot(t, tt, "divider")
}

// TestLibrarySearchFiltersSources checks the name-or-address search, which the
// panel debounces and then reloads.
func TestLibrarySearchFiltersSources(t *testing.T) {
	l := newLibraryApp(t)
	l.addSource(t, "前台", "http://node/alpha.flv")
	l.addSource(t, "后门", "http://node/beta.flv")
	l.reloadLibrary()

	l.lib.keyword = "beta"
	l.reloadLibrary()
	if len(l.lib.sources) != 1 || l.lib.sources[0].Name != "后门" {
		t.Fatalf("keyword beta rows = %v", l.lib.sources)
	}
	l.lib.keyword = "前台"
	l.reloadLibrary()
	if len(l.lib.sources) != 1 || l.lib.sources[0].Name != "前台" {
		t.Fatalf("keyword 前台 rows = %v", l.lib.sources)
	}
	l.lib.keyword = ""
	l.reloadLibrary()
	if len(l.lib.sources) != 2 {
		t.Fatalf("cleared search rows = %d, want 2", len(l.lib.sources))
	}
}

// TestSourceEditorSavesAndAllowsDuplicate: a saved source survives a reload, and
// the same address may be added again under a different name — the manager no
// longer refuses a stream the library already holds.
func TestSourceEditorSavesAndAllowsDuplicate(t *testing.T) {
	l := newLibraryApp(t)
	l.openSourceEditor("")
	l.lib.editorName = "门口"
	l.lib.editorURL = "http://node/live.flv"
	l.saveSourceEditor()
	if l.lib.editorOpen {
		t.Fatalf("editor stayed open after a save: %q", l.lib.editorErr)
	}
	list, err := l.sources.List(context.Background(), data.SourceQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].Name != "门口" {
		t.Fatalf("saved rows = %v", list)
	}

	l.openSourceEditor("")
	l.lib.editorName = "别名"
	l.lib.editorURL = "HTTP://NODE/LIVE.FLV"
	l.saveSourceEditor()
	if l.lib.editorOpen {
		t.Fatalf("a repeated address kept the editor open: %q", l.lib.editorErr)
	}
	list, err = l.sources.List(context.Background(), data.SourceQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 {
		t.Fatalf("rows = %v, want the same address under two names", list)
	}
}

// TestAssignSourceSwapsAndPersists drives the drag result: dropping a source on
// an occupied slot swaps the two, and a custom group stores the arrangement.
func TestAssignSourceSwapsAndPersists(t *testing.T) {
	l := newLibraryApp(t)
	l.playerPage.split = 4
	group, err := l.groups.Create(context.Background(), "一组")
	if err != nil {
		t.Fatal(err)
	}
	a := l.addSource(t, "A", "rtsp://node/a")
	b := l.addSource(t, "B", "rtsp://node/b")
	l.reloadLibrary()
	l.selectLibraryGroup(group.ID)

	l.assignSourceToCell(a.ID, 0)
	l.assignSourceToCell(b.ID, 1)
	// Dropping A on B's window swaps them instead of showing A twice.
	l.assignSourceToCell(a.ID, 1)
	if got := l.playerPage.cells[0].sourceID; got != b.ID {
		t.Fatalf("cell0 source = %q, want B after the swap", got)
	}
	if got := l.playerPage.cells[1].sourceID; got != a.ID {
		t.Fatalf("cell1 source = %q, want A after the swap", got)
	}
	if l.playerPage.cells[0].addr != "rtsp://node/b" || l.playerPage.cells[1].addr != "rtsp://node/a" {
		t.Fatalf("cell addresses = %q / %q", l.playerPage.cells[0].addr, l.playerPage.cells[1].addr)
	}
	slots, err := l.groups.Slots(context.Background(), group.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(slots) != 2 || slots[0] != b.ID || slots[1] != a.ID {
		t.Fatalf("group slots = %v, want [B A]", slots)
	}
}

// TestPlaySourceInCellPlaysInSelectedWindow: clicking a row plays it in the
// selected window — replacing what that window played — while another window
// showing the same source keeps its stream. The selected window takes the sound
// and the list highlights the row.
func TestPlaySourceInCellPlaysInSelectedWindow(t *testing.T) {
	l := newLibraryApp(t)
	l.autoPlay = false
	l.playerPage.split = 4
	first := l.addSource(t, "神农本草经(06)", "rtsp://127.0.0.1:1/06")
	second := l.addSource(t, "神农本草经(07)", "rtsp://127.0.0.1:1/07")
	l.reloadLibrary()
	l.assignSourceToCell(first.ID, 0)
	l.assignSourceToCell(second.ID, 1)
	// Window B is already playing 07; window A is selected and shows 06.
	l.playerPage.cells[1].state = cellPlaying
	l.selectPlayerCell(0)

	l.playSourceInCell(second.ID, -1)
	cellA := &l.playerPage.cells[0]
	if cellA.sourceID != second.ID || cellA.addr != "rtsp://127.0.0.1:1/07" {
		t.Fatalf("window A = source %q addr %q, want 07", cellA.sourceID, cellA.addr)
	}
	if got := l.playerPage.cells[1].sourceID; got != second.ID {
		t.Fatalf("window B source = %q, want it to keep 07", got)
	}
	if l.playerPage.active != 0 || l.playerPage.audioFocus != 0 || !cellA.audio {
		t.Fatalf("after play: active %d focus %d audio %v, want 0/0/true",
			l.playerPage.active, l.playerPage.audioFocus, cellA.audio)
	}
	if l.lib.selected != second.ID {
		t.Fatalf("playlist selection = %q, want %q", l.lib.selected, second.ID)
	}
}

// TestLibraryRowClickSelects: one click on a source row selects it in both the
// pane and tree presentations and brings its window forward, sound included;
// starting it still takes a double click.
func TestLibraryRowClickSelects(t *testing.T) {
	for _, mode := range []string{"panes", "tree"} {
		mode := mode
		t.Run(mode, func(t *testing.T) {
			l := newLibraryApp(t)
			l.playerPage.split = 4
			src := l.addSource(t, "测试视频", "rtsp://127.0.0.1:1/a")
			l.reloadLibrary()
			// Window 3 shows the row (no name painted, so the list text is the
			// only 测试视频 the click can find).
			l.playerPage.cells[2].sourceID = src.ID
			l.selectPlayerCell(0)
			l.lib.mode = mode
			l.lib.selected = ""
			if mode == "tree" {
				l.loadMembers()
				l.lib.open[data.GroupAllID] = true
			}

			tt := ui.NewTester(l.View, 1280, 800)
			tt.Frame()
			if err := tt.Click("测试视频"); err != nil {
				t.Fatalf("click the row: %v", err)
			}
			tt.Frame()
			if l.lib.selected != src.ID {
				t.Fatalf("selected = %q, want %q", l.lib.selected, src.ID)
			}
			if l.playerPage.active != 2 || l.playerPage.audioFocus != 2 || !l.playerPage.cells[2].audio {
				t.Fatalf("after the row click: active %d focus %d audio %v, want 2/2/true",
					l.playerPage.active, l.playerPage.audioFocus, l.playerPage.cells[2].audio)
			}
			if l.playerPage.cells[0].audio {
				t.Fatal("the previously selected window kept the sound")
			}
		})
	}
}

// TestLibraryRowPointerAndFullAddressTip: a tree row answers the pointer with
// the hand cursor, and its tip gives the whole address even when the token is
// longer than one line: the chip wraps it rather than clipping it.
func TestLibraryRowPointerAndFullAddressTip(t *testing.T) {
	l := newLibraryApp(t)
	addr := "rtsp://example.com/very/long/path/segment?token=abcdefghijklmnopqrstuvwxyz0123456789"
	src := l.addSource(t, "长地址", addr)
	l.reloadLibrary()
	l.lib.mode = "tree"
	l.lib.selected = src.ID
	l.loadMembers()
	l.lib.open[data.GroupAllID] = true

	tt := ui.NewTester(l.View, 1280, 800)
	tt.Frame()
	row, ok := tt.Find("长地址")
	if !ok {
		t.Fatalf("source row not found: %v", tt.Texts())
	}
	tt.MoveTo(pt(row.X+row.W/2, row.Y+row.H/2))
	tt.Frame()
	if c := tt.Cursor(); c != style.CursorPointer {
		t.Fatalf("cursor over the row = %v, want the hand", c)
	}
	tt.Advance(time.Second)
	tt.Frame()
	if !tt.HasText(addr) {
		t.Fatalf("the tip does not carry the whole address %q\ntexts: %v", addr, tt.Texts())
	}
}

// TestGroupClickBrowsesDoubleClickLoads: a group single click only switches the
// panel's list; loading the group onto the wall is the double click's job.
func TestGroupClickBrowsesDoubleClickLoads(t *testing.T) {
	l := newLibraryApp(t)
	group, err := l.groups.Create(context.Background(), "B组")
	if err != nil {
		t.Fatal(err)
	}
	src := l.addSource(t, "测试视频", "rtsp://127.0.0.1:1/a")
	if err := l.groups.AppendSource(context.Background(), group.ID, src.ID); err != nil {
		t.Fatal(err)
	}
	l.reloadLibrary()

	tt := ui.NewTester(l.View, 1280, 800)
	tt.Frame()
	if err := tt.Click("B组"); err != nil {
		t.Fatalf("click the group: %v", err)
	}
	tt.Frame()
	if l.lib.groupID != group.ID {
		t.Fatalf("shown group = %q, want B组", l.lib.groupID)
	}
	if len(l.lib.sources) != 1 || l.lib.sources[0].ID != src.ID {
		t.Fatalf("browsed sources = %d, want B组's one row", len(l.lib.sources))
	}
	if got := l.playerPage.cells[0].sourceID; got != "" {
		t.Fatalf("a single click loaded the wall (%q); only the double click may", got)
	}

	// The double click the view performs: show the group, then load it.
	l.showLibraryGroup(group.ID)
	l.loadGroupToWall(group.ID)
	if got := l.playerPage.cells[0].sourceID; got != src.ID {
		t.Fatalf("double click bound %q, want %q", got, src.ID)
	}
}

// TestSelectLibraryGroupStillLoads: the carousel and event jumps switch groups
// and load them in one step, unlike a plain click in the panel.
func TestSelectLibraryGroupStillLoads(t *testing.T) {
	l := newLibraryApp(t)
	group, err := l.groups.Create(context.Background(), "车载组")
	if err != nil {
		t.Fatal(err)
	}
	src := l.addSource(t, "车载", "rtsp://127.0.0.1:1/car")
	if err := l.groups.AppendSource(context.Background(), group.ID, src.ID); err != nil {
		t.Fatal(err)
	}
	l.reloadLibrary()
	l.selectLibraryGroup(group.ID)
	if l.lib.groupID != group.ID || l.playerPage.cells[0].sourceID != src.ID {
		t.Fatalf("selectLibraryGroup left group %q and window %q", l.lib.groupID, l.playerPage.cells[0].sourceID)
	}
}

// TestSelectedActionsLiveOutsideVisibleList: 编辑/删除 read the picked row, not
// only the list on screen. A row in another group, or one the search box
// filtered out, must keep both actions enabled.
func TestSelectedActionsLiveOutsideVisibleList(t *testing.T) {
	l := newLibraryApp(t)
	other, err := l.groups.Create(context.Background(), "其他组")
	if err != nil {
		t.Fatal(err)
	}
	src := l.addSource(t, "选中的源", "rtsp://127.0.0.1:1/pick")
	l.reloadLibrary()

	// Selected while the panel shows a group that does not contain the row.
	l.showLibraryGroup(other.ID)
	l.lib.selected = src.ID
	if s := l.selectedSource(); s == nil || s.ID != src.ID {
		t.Fatalf("selectedSource = %+v, want the row outside the shown group", s)
	}

	// A search that hides the selected row must not disable the actions either.
	l.lib.keyword = "不存在的关键字"
	l.reloadLibrary()
	l.lib.selected = src.ID
	if s := l.selectedSource(); s == nil || s.ID != src.ID {
		t.Fatalf("selectedSource under a filter = %+v, want the pick", s)
	}

	// The tree view shows no pane list at all; the pick still resolves.
	l.lib.keyword = ""
	l.lib.mode = "tree"
	l.reloadLibrary()
	l.lib.selected = src.ID
	if s := l.selectedSource(); s == nil || s.ID != src.ID {
		t.Fatalf("selectedSource in tree mode = %+v, want the pick", s)
	}

	// A deleted row is gone: the actions must go back to disabled.
	if err := l.groups.Delete(context.Background(), other.ID); err != nil {
		t.Fatal(err)
	}
	l.lib.selected = "no-such-source"
	l.reloadLibrary()
	if s := l.selectedSource(); s != nil {
		t.Fatalf("selectedSource = %+v for a missing row, want nil", s)
	}
}

// TestRowDoubleClickPlaysIntoTheWindowPickedFirst: the first click of a double
// click switches the wall to the window already playing the row; the double
// click must still start it in the window the operator had selected before, and
// leave the other window playing.
func TestRowDoubleClickPlaysIntoTheWindowPickedFirst(t *testing.T) {
	l := newLibraryApp(t)
	l.autoPlay = false
	l.playerPage.split = 4
	src := l.addSource(t, "神农本草经(07)", "rtsp://127.0.0.1:1/07")
	l.reloadLibrary()
	// Window 2 already shows the row; window 1 is the one picked first.
	l.playerPage.cells[1].sourceID = src.ID
	l.selectPlayerCell(0)

	// What the row's first click records before it switches the wall to window 2.
	l.lib.rowSrc, l.lib.rowCell, l.lib.rowAt = src.ID, 0, time.Now()
	l.selectSourceCell(src.ID)
	if l.playerPage.active != 1 {
		t.Fatalf("after the first click: active %d, want the window showing the row", l.playerPage.active)
	}
	l.playSourceInCell(src.ID, -1)
	if got := l.playerPage.cells[0].sourceID; got != src.ID {
		t.Fatalf("window 1 source = %q, want the double-clicked row", got)
	}
	if got := l.playerPage.cells[0].addr; got != "rtsp://127.0.0.1:1/07" {
		t.Fatalf("window 1 address = %q", got)
	}
	if got := l.playerPage.cells[1].sourceID; got != src.ID {
		t.Fatalf("window 2 source = %q, want it to keep playing", got)
	}
	if l.playerPage.active != 0 || l.playerPage.audioFocus != 0 || !l.playerPage.cells[0].audio {
		t.Fatalf("after the double click: active %d focus %d audio %v, want 0/0/true",
			l.playerPage.active, l.playerPage.audioFocus, l.playerPage.cells[0].audio)
	}
}

// TestSourceRowDoubleClickPlays: two clicks on the same row through the view
// start the source. The first click rebuilds the tree, so the second release
// lands on a new node with mygo's click count reset to one; the row must still
// recognise the repeat as a double click.
func TestSourceRowDoubleClickPlays(t *testing.T) {
	l := newLibraryApp(t)
	l.autoPlay = false
	src := l.addSource(t, "大门口", "http://127.0.0.1:1/live.flv")
	l.reloadLibrary()
	tt := ui.NewTester(l.View, 1280, 800)
	tt.Frame()
	r, ok := tt.Find("大门口")
	if !ok {
		t.Fatalf("source row not found\ntexts: %v", tt.Texts())
	}
	x, y := r.X+r.W/2, r.Y+r.H/2
	tt.ClickAt(ui.Point{X: x, Y: y})
	tt.Frame()
	if got := l.lib.selected; got != src.ID {
		t.Fatalf("selected = %q after the first click, want %q", got, src.ID)
	}
	time.Sleep(120 * time.Millisecond)
	tt.ClickAt(ui.Point{X: x, Y: y})
	tt.Frame()
	if got := l.playerPage.cells[0].sourceID; got != src.ID {
		t.Fatalf("cell 0 sourceID = %q after a double click, want %q", got, src.ID)
	}
}

// TestTreeScrollSurvivesRebuild: the play list is a virtual tree rebuilt on
// every state change; its scroll position must survive the rebuild, or the
// list snaps back to the top whenever a click or the playback watchdog
// refreshes the view.
func TestTreeScrollSurvivesRebuild(t *testing.T) {
	l := newLibraryApp(t)
	l.lib.mode = "tree"
	for i := 0; i < 40; i++ {
		l.addSource(t, fmt.Sprintf("源%02d", i), fmt.Sprintf("http://127.0.0.1/%d.flv", i))
	}
	l.reloadLibrary()
	l.refreshAll()
	tt := ui.NewTester(l.View, 1280, 800)
	tt.Frame()
	if _, ok := tt.Find("源00"); !ok {
		t.Fatalf("source row missing\ntexts: %v", tt.Texts())
	}
	tt.Scroll(ui.Point{X: 1150, Y: 400}, 0, 300)
	tt.Frame()
	if _, ok := tt.Find("源00"); ok {
		t.Fatal("wheel did not scroll the play list")
	}
	l.refreshAll()
	tt.Frame()
	if _, ok := tt.Find("源00"); ok {
		t.Fatal("rebuild reset the play list's scroll to the top")
	}
}

// TestListSelectionBracketsEveryWindow: the row picked in the play list marks
// every window playing that source, not only the active one, and the mark does
// not wait for the pointer to enter the picture. It is transient: the hold ends
// and the mark fades instead of staying pinned.
func TestListSelectionBracketsEveryWindow(t *testing.T) {
	l := newLibraryApp(t)
	a := l.addSource(t, "大堂", "http://127.0.0.1/a.flv")
	b := l.addSource(t, "车库", "http://127.0.0.1/b.flv")
	l.reloadLibrary()
	l.playerPage.split = 4
	l.playerPage.active = 1
	l.playerPage.cells[0].sourceID = a.ID
	l.playerPage.cells[1].sourceID = b.ID
	l.playerPage.cells[2].sourceID = a.ID
	l.lib.selected = a.ID
	l.listedUntil = time.Now().Add(listedMarkHold) // the row click just went down

	if !l.cellListed(0) || !l.cellListed(2) {
		t.Fatalf("listed = %v/%v, want both windows of the row", l.cellListed(0), l.cellListed(2))
	}
	if !l.listedHighlight(0) || !l.listedHighlight(2) {
		t.Error("the row click must mark both windows of the source")
	}
	if l.cellListed(1) || l.cellListed(3) {
		t.Error("only windows playing the selected row wear the brackets")
	}

	tt := ui.NewTester(l.View, 1000, 640)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	shot(t, tt, "list-selection")

	l.listedUntil = time.Now().Add(-time.Millisecond)
	if l.listedHighlight(0) || l.listedHighlight(2) {
		t.Error("the mark must fade after the hold ends")
	}

	l.lib.selected = ""
	if l.cellListed(0) || l.cellListed(2) {
		t.Error("clearing the row must clear the marks")
	}
}

// TestPlaylistClickSelectsWindowThenFades: clicking a row selects the left
// window it plays in, and that selection mark is a hold, not a permanent frame.
func TestPlaylistClickSelectsWindowThenFades(t *testing.T) {
	l := newLibraryApp(t)
	src := l.addSource(t, "大堂", "http://127.0.0.1/a.flv")
	l.reloadLibrary()
	l.playerPage.split = 2
	l.playerPage.cells[0].sourceID = src.ID
	l.playerPage.active = 1

	l.selectSourceCell(src.ID)
	if l.playerPage.active != 0 || l.playerPage.audioFocus != 0 {
		t.Fatalf("active/focus = %d/%d, want the window playing the row",
			l.playerPage.active, l.playerPage.audioFocus)
	}
	if !l.listedHighlight(0) {
		t.Fatal("the clicked row's window is not marked")
	}
	l.listedUntil = time.Now().Add(-time.Millisecond)
	if l.listedHighlight(0) {
		t.Fatal("the mark is still up after the hold")
	}
}

// TestSplitToOneKeepsSelectedWindow: shrinking a multi-split wall to one window
// keeps the selected window's source, not the first window's.
func TestSplitToOneKeepsSelectedWindow(t *testing.T) {
	l := newLibraryApp(t)
	l.autoPlay = false
	l.playerPage.split = 4
	first := l.addSource(t, "甲", "rtsp://127.0.0.1:1/a")
	third := l.addSource(t, "丙", "rtsp://127.0.0.1:1/c")
	l.reloadLibrary()
	l.assignSourceToCell(first.ID, 0)
	l.assignSourceToCell(third.ID, 2)
	l.selectPlayerCell(2)

	l.setPlayerSplit(1)
	cell := &l.playerPage.cells[0]
	if cell.sourceID != third.ID || cell.addr != "rtsp://127.0.0.1:1/c" {
		t.Fatalf("single window = source %q addr %q, want the selected window's 丙",
			cell.sourceID, cell.addr)
	}
	if l.playerPage.active != 0 {
		t.Fatalf("selection = %d, want the single window", l.playerPage.active)
	}
	if l.playerPage.cells[2].addr != "" {
		t.Fatal("the old slot kept a copy of the source")
	}
}

// TestMarkLibrarySourceShowsRow: when the panel shows a group that does not hold
// the window's source, it switches to 全部 so the highlighted row is on screen.
func TestMarkLibrarySourceShowsRow(t *testing.T) {
	l := newLibraryApp(t)
	l.playerPage.split = 4
	src := l.addSource(t, "外部视频", "rtsp://127.0.0.1:1/out")
	group, err := l.groups.Create(context.Background(), "一组")
	if err != nil {
		t.Fatal(err)
	}
	l.reloadLibrary()
	l.selectLibraryGroup(group.ID)
	if l.lib.groupID != group.ID {
		t.Fatalf("group = %q, want the custom group", l.lib.groupID)
	}
	l.playerPage.cells[2].sourceID = src.ID
	l.selectPlayerCell(2)
	if l.lib.groupID != data.GroupAllID {
		t.Fatalf("group = %q, want 全部 after selecting a source outside the shown group", l.lib.groupID)
	}
	if l.lib.selected != src.ID || !containsSource(l.lib.sources, src.ID) {
		t.Fatalf("selection = %q in %d rows, want the source listed", l.lib.selected, len(l.lib.sources))
	}
}

// TestTreeSelectionDoesNotOpenRecent: picking a window marks its row in the tree
// without expanding 最近打开 — that used to shove the whole list down on every
// pick and made the scrollbar jump.
func TestTreeSelectionDoesNotOpenRecent(t *testing.T) {
	l := newLibraryApp(t)
	l.playerPage.split = 4
	src := l.addSource(t, "大堂", "http://127.0.0.1/a.flv")
	l.reloadLibrary()
	l.lib.mode = "tree"
	l.loadMembers()
	// The row also sits in 最近打开, as a played source would.
	l.lib.members[data.GroupRecentID] = []data.MediaSource{src}
	l.lib.open = map[string]bool{data.GroupAllID: false, data.GroupRecentID: false}
	l.playerPage.cells[1].sourceID = src.ID
	l.selectPlayerCell(1)

	if l.lib.open[data.GroupRecentID] {
		t.Fatal("selecting a window opened 最近打开")
	}
	if !l.lib.open[data.GroupAllID] {
		t.Fatal("the picked row stayed hidden: 全部 did not open")
	}
	if l.lib.selected != src.ID {
		t.Fatalf("selected = %q, want the window's row", l.lib.selected)
	}

	// 最近打开 already on screen and holding the row: the tree stays as it is.
	l.lib.open = map[string]bool{data.GroupRecentID: true}
	l.selectPlayerCell(1)
	if l.lib.open[data.GroupAllID] {
		t.Fatal("a visible row still opened 全部")
	}

	// Both groups open and holding the row: only the first copy wears the mark.
	l.lib.open = map[string]bool{data.GroupAllID: true, data.GroupRecentID: true}
	l.lib.selected = src.ID
	tt := ui.NewTester(l.View, 1000, 640)
	tt.Frame()
	shot(t, tt, "tree-single-mark")
}

// TestRowClickKeepsTreeStill: clicking a row the pointer already found must not
// scroll the tree, even when a second group (最近打开) is open below it.
func TestRowClickKeepsTreeStill(t *testing.T) {
	l := newLibraryApp(t)
	l.lib.mode = "tree"
	for i := 0; i < 30; i++ {
		l.addSource(t, fmt.Sprintf("源%02d", i), fmt.Sprintf("http://127.0.0.1/%02d.flv", i))
	}
	l.reloadLibrary()
	l.lib.open = map[string]bool{data.GroupAllID: true, data.GroupRecentID: true}
	tt := ui.NewTester(l.View, 1000, 640)
	tt.Frame()
	tt.Wheel(pt(830, 300), 0, -300, false, 0)
	tt.Frame()

	visible := func() []string {
		var out []string
		for i := 0; i < 30; i++ {
			name := fmt.Sprintf("源%02d", i)
			if _, ok := tt.Find(name); ok {
				out = append(out, name)
			}
		}
		return out
	}
	rows := visible()
	if len(rows) < 2 {
		t.Fatalf("only %d rows on screen after the scroll, want at least two", len(rows))
	}
	anchor := rows[0]
	before, _ := tt.Find(anchor)
	if err := tt.Click(rows[1]); err != nil {
		t.Fatalf("click the row: %v", err)
	}
	tt.Frame()
	after, ok := tt.Find(anchor)
	if !ok {
		t.Fatalf("the tree scrolled %q out of view after clicking another row", anchor)
	}
	if after.Y != before.Y {
		t.Fatalf("a row click scrolled the tree: %q y %v -> %v", anchor, before.Y, after.Y)
	}
}

// TestDeleteSourceUndoRestores checks that a confirmed delete hides the row and
// the toast's undo brings it back, the promise the panel makes.
func TestDeleteSourceUndoRestores(t *testing.T) {
	l := newLibraryApp(t)
	src := l.addSource(t, "待删", "http://node/gone.flv")
	l.reloadLibrary()

	l.askDeleteSource(src.ID)
	l.confirmDelete()
	if l.lib.confirmOpen {
		t.Fatal("confirmation stayed open after a delete")
	}
	list, err := l.sources.List(context.Background(), data.SourceQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 0 {
		t.Fatalf("deleted source is still listed: %v", list)
	}
	if l.toastFn == nil {
		t.Fatal("delete did not offer an undo")
	}
	l.toastFn()
	list, err = l.sources.List(context.Background(), data.SourceQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].ID != src.ID {
		t.Fatalf("undo rows = %v", list)
	}
}

// TestManageDialogPagesAndMembership renders the management window and checks the
// paging and the membership checkboxes agree with the DAO.
func TestManageDialogPagesAndMembership(t *testing.T) {
	l := newLibraryApp(t)
	group, err := l.groups.Create(context.Background(), "轮播组")
	if err != nil {
		t.Fatal(err)
	}
	var first data.MediaSource
	for i := 0; i < 20; i++ {
		src := l.addSource(t, "源"+string(rune('A'+i)), "http://node/"+string(rune('a'+i))+".flv")
		if i == 0 {
			first = src
		}
	}
	l.reloadLibrary()
	l.openManage()

	if l.lib.manageTotal != 20 {
		t.Fatalf("manage total = %d, want 20", l.lib.manageTotal)
	}
	if len(l.lib.manageRows) != l.lib.manageSize {
		t.Fatalf("first page rows = %d, want %d", len(l.lib.manageRows), l.lib.manageSize)
	}
	l.lib.managePage = 1
	l.reloadManage()
	if want := 20 - l.lib.manageSize; len(l.lib.manageRows) != want {
		t.Fatalf("second page rows = %d, want %d", len(l.lib.manageRows), want)
	}

	// Select the custom group, tick one source and check both views read it.
	l.lib.manageGroup = group.ID
	l.reloadManage()
	if err := l.groups.AppendSource(context.Background(), group.ID, first.ID); err != nil {
		t.Fatal(err)
	}
	l.reloadManage()
	if !l.lib.manageMember[first.ID] {
		t.Fatalf("member map does not mark the appended source")
	}

	tt := ui.NewTester(l.manageWindowView, 880, 640)
	tt.Frame()
	for _, want := range []string{"分组管理", "全部视频源", "轮播组"} {
		if !tt.HasText(want) {
			t.Errorf("management window missing %q\ntexts: %v", want, tt.Texts())
		}
	}
	shot(t, tt, "library-manage")
}

// TestGroupEditorAndConfirmOpenInsideManagePeer: the group editor and a delete
// confirmation raised by 分组管理 paint in that window, over the manager,
// instead of on the main window beneath it.
func TestGroupEditorAndConfirmOpenInsideManagePeer(t *testing.T) {
	l := newLibraryApp(t)
	l.openManage()
	l.openGroupEditorInManage("", "", false)
	if !l.lib.groupOpen || !l.lib.groupOnPeer {
		t.Fatalf("group editor open/peer = %v/%v, want the peer layer",
			l.lib.groupOpen, l.lib.groupOnPeer)
	}
	mt := ui.NewTester(l.manageWindowView, 880, 640)
	mt.Frame()
	if !mt.HasText(T("library.newGroup")) {
		t.Fatalf("manager window lacks the group editor\ntexts: %v", mt.Texts())
	}
	shot(t, mt, "manage-group-editor")
	l.closeGroupEditor()

	l.askDeleteGroupInManage("g-x")
	if !l.lib.confirmOpen || !l.lib.confirmOnPeer {
		t.Fatalf("confirm open/peer = %v/%v, want the peer layer",
			l.lib.confirmOpen, l.lib.confirmOnPeer)
	}
	mt.Frame()
	if !mt.HasText(T("confirm.deleteGroup")) {
		t.Fatalf("manager window lacks the confirmation\ntexts: %v", mt.Texts())
	}
	shot(t, mt, "manage-group-confirm")

	l.closeManage()
	if l.lib.confirmOpen {
		t.Fatal("closing 分组管理 left its confirmation open")
	}
}

// TestSourceEditorOpensInsideManagePeer: an editor opened from 分组管理 paints
// in that window, over the manager, instead of on the main window underneath.
func TestSourceEditorOpensInsideManagePeer(t *testing.T) {
	l := newLibraryApp(t)
	l.openManage()
	l.openSourceEditorInManage("")
	if !l.lib.editorOpen || !l.lib.editorOnPeer {
		t.Fatalf("editor open/peer = %v/%v, want the peer layer", l.lib.editorOpen, l.lib.editorOnPeer)
	}
	mt := ui.NewTester(l.manageWindowView, 880, 640)
	mt.Frame()
	if !mt.HasText(T("library.newSource")) {
		t.Fatalf("manager window lacks the editor\ntexts: %v", mt.Texts())
	}
	shot(t, mt, "manage-editor")

	// Closing the manager takes its editor with it.
	l.closeManage()
	if l.lib.editorOpen {
		t.Fatal("closing 分组管理 left its editor open")
	}

	// An editor from the main window is not marked for the peer.
	l.openSourceEditor("")
	if l.lib.editorOnPeer {
		t.Fatal("a main-window editor was marked for the peer")
	}
}

// TestSourceEditorSavesIntoGroup checks the group select writes membership and
// that reopening the editor preselects the group that owns the source.
func TestSourceEditorSavesIntoGroup(t *testing.T) {
	l := newLibraryApp(t)
	group, err := l.groups.Create(context.Background(), "编辑组")
	if err != nil {
		t.Fatal(err)
	}
	l.reloadLibrary()

	l.openSourceEditor("")
	l.lib.editorName = "组内源"
	l.lib.editorURL = "http://node/in.flv"
	l.lib.editorGroup = group.ID
	l.saveSourceEditor()
	if l.lib.editorOpen {
		t.Fatalf("editor stayed open: %q", l.lib.editorErr)
	}
	list, err := l.sources.List(context.Background(), data.SourceQuery{})
	if err != nil || len(list) != 1 {
		t.Fatalf("saved rows = %v, %v", list, err)
	}
	slots, err := l.groups.Slots(context.Background(), group.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(slots) != 1 || slots[0] != list[0].ID {
		t.Fatalf("group slots = %v, want the saved source", slots)
	}
	l.openSourceEditor(list[0].ID)
	if l.lib.editorGroup != group.ID {
		t.Fatalf("editor preselected %q, want %q", l.lib.editorGroup, group.ID)
	}
}

// TestSourceEditorDefaultsToNoGroup: saving a new source without touching the
// group select must not attach it anywhere. The select shows 不分组, but the
// state carries the empty group id; seeding the label made every such save run
// AppendToGroup("不分组"), which only ever ended in a not-found toast.
func TestSourceEditorDefaultsToNoGroup(t *testing.T) {
	l := newLibraryApp(t)
	l.openSourceEditor("")
	if l.lib.editorGroup != "" {
		t.Fatalf("editorGroup = %q, want the empty no-group id", l.lib.editorGroup)
	}
	l.lib.editorName = "散装源"
	l.lib.editorURL = "http://127.0.0.1/live.flv"
	l.saveSourceEditor()
	if l.lib.editorOpen {
		t.Fatalf("editor stayed open: %q", l.lib.editorErr)
	}
	var slots []data.GroupSlot
	if err := l.db.Find(&slots).Error; err != nil {
		t.Fatal(err)
	}
	if len(slots) != 0 {
		t.Fatalf("ungrouped save wrote %d group rows: %+v", len(slots), slots)
	}
}

// TestSourceEditorMovesOutOfGroup: choosing 不分组 detaches a source from the
// group that owned it.
func TestSourceEditorMovesOutOfGroup(t *testing.T) {
	l := newLibraryApp(t)
	ctx := context.Background()
	group, err := l.groups.Create(ctx, "编辑组")
	if err != nil {
		t.Fatal(err)
	}
	src := l.addSource(t, "组内源", "http://node/in.flv")
	if err := l.groups.AppendSource(ctx, group.ID, src.ID); err != nil {
		t.Fatal(err)
	}
	l.reloadLibrary()

	l.openSourceEditor(src.ID)
	if l.lib.editorGroup != group.ID {
		t.Fatalf("editorGroup = %q, want %q", l.lib.editorGroup, group.ID)
	}
	l.lib.editorGroup = ""
	l.saveSourceEditor()
	if l.lib.editorOpen {
		t.Fatalf("editor stayed open: %q", l.lib.editorErr)
	}
	slots, err := l.groups.Slots(ctx, group.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(slots) != 0 {
		t.Fatalf("group still holds %v after choosing 不分组", slots)
	}
}

// TestSourceEditorKeepsLocalPathUntilTheAddressBecomesAStream: a local file is
// stored as a path, and replacing that path with a stream address converts the
// row instead of leaving both set.
func TestSourceEditorKeepsLocalPathUntilTheAddressBecomesAStream(t *testing.T) {
	l := newLibraryApp(t)
	l.openSourceEditor("")
	l.lib.editorName = "本地片"
	l.lib.editorURL = `C:\videos\a.mp4`
	l.saveSourceEditor()

	list, err := l.sources.List(context.Background(), data.SourceQuery{})
	if err != nil || len(list) != 1 {
		t.Fatalf("saved rows = %v, %v", list, err)
	}
	if list[0].URL != "" || list[0].LocalPath != `C:\videos\a.mp4` || list[0].Kind != "local_file" {
		t.Fatalf("local source = %+v", list[0])
	}

	l.openSourceEditor(list[0].ID)
	l.lib.editorURL = "http://node/converted.flv"
	l.saveSourceEditor()
	src, err := l.sources.Get(context.Background(), list[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if src.URL != "http://node/converted.flv" || src.LocalPath != "" || src.Kind != "http_flv" {
		t.Fatalf("converted source = %+v", src)
	}
}

// TestTouchPlayedUpdatesRecent: playing moves a source to the front of 最近打开,
// which is the prototype's static mock the DAO now answers for real.
func TestTouchPlayedUpdatesRecent(t *testing.T) {
	l := newLibraryApp(t)
	a := l.addSource(t, "先播", "http://node/first.flv")
	b := l.addSource(t, "后播", "http://node/second.flv")
	l.touchPlayed(a.ID)
	time.Sleep(5 * time.Millisecond)
	l.touchPlayed(b.ID)

	l.lib.groupID = data.GroupRecentID
	l.reloadLibrary()
	if len(l.lib.sources) != 2 {
		t.Fatalf("recent rows = %v, want both sources", l.lib.sources)
	}
	if l.lib.sources[0].ID != b.ID {
		t.Fatalf("recent order = %q first, want the last played 后播", l.lib.sources[0].Name)
	}
	if l.lib.counts[data.GroupRecentID] != 2 {
		t.Fatalf("recent badge = %d, want 2", l.lib.counts[data.GroupRecentID])
	}
}

// TestLibraryTreeMode renders the tree presentation with one expanded group.
func TestLibraryTreeMode(t *testing.T) {
	l := newLibraryApp(t)
	group, err := l.groups.Create(context.Background(), "树分组")
	if err != nil {
		t.Fatal(err)
	}
	src := l.addSource(t, "树内源", "http://node/tree.flv")
	if err := l.groups.AppendSource(context.Background(), group.ID, src.ID); err != nil {
		t.Fatal(err)
	}
	l.lib.mode = "tree"
	l.lib.open[group.ID] = true
	l.reloadLibrary()

	tt := ui.NewTester(l.View, 1280, 800)
	tt.Frame()
	if !tt.HasText("树分组") || !tt.HasText("树内源") {
		t.Fatalf("tree view missing group or source\ntexts: %v", tt.Texts())
	}
	shot(t, tt, "library-tree")
}

// TestManageCopyAndMoveSource: 复制 puts a row into another group beside the
// current one; 移动 takes it out of the current group first.
func TestManageCopyAndMoveSource(t *testing.T) {
	l := newLibraryApp(t)
	l.reloadLibrary()
	ctx := context.Background()
	from, err := l.groups.Create(ctx, "一组")
	if err != nil {
		t.Fatal(err)
	}
	to, err := l.groups.Create(ctx, "二组")
	if err != nil {
		t.Fatal(err)
	}
	src := l.addSource(t, "门口", "http://node/a.flv")
	if err := l.groups.AppendSource(ctx, from.ID, src.ID); err != nil {
		t.Fatal(err)
	}
	// reloadLibrary after the groups exist, so the manager knows both names.
	l.reloadLibrary()
	l.openManage()
	l.lib.manageGroup = from.ID
	l.reloadManage()

	mt := ui.NewTester(l.manageWindowView, 980, 700)
	mt.Frame()
	for _, want := range []string{"复制", "移动"} {
		if !mt.HasText(want) {
			t.Errorf("分组管理 missing the %q action\ntexts: %v", want, mt.Texts())
		}
	}
	shot(t, mt, "manage-row-actions")

	l.beginTransferInManage(src.ID, true)
	if l.lib.manageTransferID != src.ID || !l.lib.manageTransferCopy {
		t.Fatalf("picker = %q copy=%v, want the copy picker", l.lib.manageTransferID, l.lib.manageTransferCopy)
	}
	if l.lib.manageTransferGroup != to.ID {
		t.Fatalf("picker starts on %q, want the only other group", l.lib.manageTransferGroup)
	}
	mt.Frame()
	if !mt.HasText("复制到分组") || !mt.HasText("二组") || !mt.HasText("确定") {
		t.Fatalf("copy picker missing the target group or its 确定\ntexts: %v", mt.Texts())
	}
	shot(t, mt, "manage-transfer-picker")
	// The drop-down keeps the choice on its face while closed; opening it lists
	// the same groups as menu rows. Role 18 is the select's own combo role.
	var face ui.Rect
	for _, in := range mt.AccessAll() {
		if in.Name == "二组" && in.Bounds.X > 200 {
			face = in.Bounds
		}
	}
	if face.W == 0 {
		t.Fatalf("the group drop-down is missing\ntexts: %v", mt.Texts())
	}
	mt.ClickAt(pt(face.X+face.W/2, face.Y+face.H/2))
	mt.Frame()
	shot(t, mt, "manage-transfer-open")
	// The open list repeats the chosen group as a menu row below the trigger;
	// picking it closes the popup and leaves the choice where it was.
	var option ui.Rect
	for _, in := range mt.AccessAll() {
		if in.Name == "二组" && in.Bounds.Y > face.Y+face.H {
			option = in.Bounds
		}
	}
	if option.W == 0 {
		t.Fatalf("the drop-down listed no rows\ntexts: %v", mt.Texts())
	}
	mt.ClickAt(pt(option.X+option.W/2, option.Y+option.H/2))
	mt.Frame()
	if l.lib.manageTransferGroup != to.ID {
		t.Fatalf("picking a row changed the target to %q", l.lib.manageTransferGroup)
	}
	l.confirmTransferInManage()
	if l.lib.manageTransferID != "" {
		t.Fatal("picker stayed open after 复制")
	}
	if !slotsHave(t, l.groups, from.ID, src.ID) {
		t.Fatal("复制 removed the row from the current group")
	}
	if !slotsHave(t, l.groups, to.ID, src.ID) {
		t.Fatal("复制 did not add the row to the target group")
	}

	l.lib.manageGroup = to.ID
	l.reloadManage()
	l.beginTransferInManage(src.ID, false)
	if l.lib.manageTransferCopy {
		t.Fatal("移动 marked itself as 复制")
	}
	l.lib.manageTransferGroup = from.ID
	l.confirmTransferInManage()
	if slotsHave(t, l.groups, to.ID, src.ID) {
		t.Fatal("移动 left the row in the old group")
	}
	if !slotsHave(t, l.groups, from.ID, src.ID) {
		t.Fatal("移动 lost the row in the target group")
	}
}

func slotsHave(t *testing.T, groups *data.GroupDAO, groupID, sourceID string) bool {
	t.Helper()
	slots, err := groups.Slots(context.Background(), groupID)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range slots {
		if id == sourceID {
			return true
		}
	}
	return false
}

// TestInspectorSizesPersist: 分组管理 and 流信息 reopen at the size the operator
// dragged them to, not at the built-in default.
func TestInspectorSizesPersist(t *testing.T) {
	l := newLibraryApp(t)
	l.manageW, l.manageH = 1010, 730
	l.infoW, l.infoH = 900, 620
	l.writePrefs()

	restarted := l.restart(t)
	t.Cleanup(restarted.Stop)
	if restarted.manageW != 1010 || restarted.manageH != 730 {
		t.Fatalf("manage size after restart = %dx%d, want 1010x730",
			restarted.manageW, restarted.manageH)
	}
	if restarted.infoW != 900 || restarted.infoH != 620 {
		t.Fatalf("info size after restart = %dx%d, want 900x620",
			restarted.infoW, restarted.infoH)
	}
}

// TestPanelWindowOuterBoundsCycle drives the outer-width + SetBounds model the
// slide uses at fractional interface zooms and with frame chrome, simulating
// SetBounds's DIP<->pixel rounding at non-100% display DPIs as well as mid-slide
// reversals. It requires both outer width and height to stay exact.
func TestPanelWindowOuterBoundsCycle(t *testing.T) {
	const openW = float32(296 + panelGripWidth)
	for _, zoom := range []float32{1, 1.15, 1.25, 1.5, 1.33} {
		for _, dpiScale := range []float64{1, 1.25, 1.5} {
			for _, chromePx := range []int{0, 16, 32} {
				const startOuter = 960
				// SetBounds converts DIP to physical pixels (toPx) and Bounds
				// converts the window rect back to DIPs. Only width changes;
				// height and X/Y stay untouched.
				outerPx := int(math.Round(startOuter * dpiScale))
				outerDIPs := int(math.Round(float64(outerPx) / dpiScale))
				roomLayout := func() float32 {
					clientPx := outerPx - chromePx
					clientDIPs := math.Round(float64(clientPx) / dpiScale)
					return float32(clientDIPs) / zoom
				}

				runSlide := func(from, to, wall float32, base int, endP float32) float32 {
					steps := int(math.Round(float64(endP * 12)))
					if steps < 1 {
						steps = 1
					}
					for i := 1; i <= steps; i++ {
						p := float32(i) / 12
						if p > endP {
							p = endP
						}
						w := from + (to-from)*ui.EaseOut(p)
						if endP == 1 && i == steps {
							w = to
						}
						targetDIPs := panelTargetOuterWidth(base, from, w, zoom)
						// SetBounds: only width changes; height and X/Y untouched.
						outerPx = int(math.Round(float64(targetDIPs) * dpiScale))
						outerDIPs = int(math.Round(float64(outerPx) / dpiScale))
					}
					if endP == 1 {
						return to
					}
					return panelShownInRoom(roomLayout(), wall)
				}

				for cycle := 1; cycle <= 15; cycle++ {
					shown := float32(0)
					baseShow := outerDIPs
					wallShow := roomLayout() - shown
					shown = runSlide(shown, openW, wallShow, baseShow, 1)
					if math.Abs(float64(shown-openW)) > 1 {
						t.Fatalf("zoom=%v dpi=%v cycle=%d: settled open shell = %v, want %v", zoom, dpiScale, cycle, shown, openW)
					}

					// Fold partway, then reverse mid-slide back to open.
					baseHide := outerDIPs
					wallHide := roomLayout() - shown
					mid := runSlide(shown, 0, wallHide, baseHide, 0.4)
					baseMid := outerDIPs
					shown = runSlide(mid, openW, wallHide, baseMid, 1)

					// Fold cleanly back to closed.
					baseFold := outerDIPs
					wallFold := roomLayout() - shown
					shown = runSlide(shown, 0, wallFold, baseFold, 1)
					if shown != 0 {
						t.Fatalf("zoom=%v cycle=%d: closed shell = %v, want 0", zoom, cycle, shown)
					}

					if math.Abs(float64(outerDIPs-startOuter)) > 1 {
						t.Fatalf("zoom=%v dpi=%v chromePx=%d cycle=%d: outer width drifted from %d to %d",
							zoom, dpiScale, chromePx, cycle, startOuter, outerDIPs)
					}
				}
			}
		}
	}
}
