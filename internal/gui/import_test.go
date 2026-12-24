// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"context"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/xukongzangpusa/cundi/internal/data"
)

// TestImportDialogHalves: 打开多个文件 shows only the file half of the import
// dialog, 打开网络流 only the address half.
func TestImportDialogHalves(t *testing.T) {
	l := newLibraryApp(t)
	l.openImportFiles(-1)
	tt := ui.NewTester(l.View, 1000, 640)
	tt.Frame()
	if !tt.HasText(T("import.filesTitle")) {
		t.Fatalf("file dialog title missing\ntexts: %v", tt.Texts())
	}
	if !tt.HasText(T("import.chooseFiles")) {
		t.Fatal("file dialog lacks the choose-files button")
	}
	if tt.HasText(T("import.streamUrls")) {
		t.Fatal("file dialog still shows the stream box")
	}
	shot(t, tt, "import-files")

	l.closeImport()
	l.openImport(-1)
	tt.Frame()
	if !tt.HasText(T("import.title")) {
		t.Fatalf("stream dialog title missing\ntexts: %v", tt.Texts())
	}
	if !tt.HasText(T("import.streamUrls")) {
		t.Fatal("stream dialog lacks the address box")
	}
	if tt.HasText(T("import.chooseFiles")) {
		t.Fatal("stream dialog still shows the file zone")
	}
	shot(t, tt, "import-stream")
}

// TestLocalFileDetection covers the extension list, the file:// form and the
// chip the library shows for a local row.
func TestLocalFileDetection(t *testing.T) {
	for _, p := range []string{`C:\videos\a.mp4`, "/home/u/a.mkv", "file:///C:/v/a.MOV"} {
		if !isVideoFile(p) {
			t.Errorf("isVideoFile(%q) = false", p)
		}
	}
	for _, p := range []string{"http://node/live.flv", `C:\notes.txt`, "rtsp://node/a"} {
		if isVideoFile(p) {
			t.Errorf("isVideoFile(%q) = true", p)
		}
	}
	wantPath := `C:\v\a.mp4`
	if runtime.GOOS != "windows" {
		wantPath = "/C:/v/a.mp4"
	}
	if got := localFilePath("file:///C:/v/a.mp4"); got != wantPath {
		t.Errorf("localFilePath = %q, want %q on %s", got, wantPath, runtime.GOOS)
	}
	if got := addressLabel(`C:\v\a.mp4`); got != "本地" {
		t.Errorf("local chip = %q, want 本地", got)
	}
	wantName := "holiday"
	if runtime.GOOS != "windows" {
		wantName = `C:\v\holiday`
	}
	if got := sourceNameFromPath(`C:\v\holiday.mp4`); got != wantName {
		t.Errorf("source name = %q, want %q on %s", got, wantName, runtime.GOOS)
	}
}

func TestAddImportPathsFollowsFileCase(t *testing.T) {
	a := newTestApp()
	a.addImportPaths([]string{"/home/user/A.mp4", "/home/user/a.mp4"})
	want := 2
	if runtime.GOOS == "windows" {
		want = 1
	}
	if got := len(a.lib.importFiles); got != want {
		t.Fatalf("selected files = %d, want %d on %s", got, want, runtime.GOOS)
	}
}

// TestApplyImportCounts exercises the whole batch: one local file, one new URL,
// two duplicates (one case-only) and one unsupported line.
func TestApplyImportCounts(t *testing.T) {
	l := newLibraryApp(t)
	if err := l.sources.Create(context.Background(), &data.MediaSource{
		Name: "已有", URL: "http://node/dup.flv", Kind: "http_flv",
	}); err != nil {
		t.Fatal(err)
	}
	group, err := l.groups.Create(context.Background(), "导入组")
	if err != nil {
		t.Fatal(err)
	}
	l.reloadLibrary()

	st := &l.lib
	st.importOpen = true
	st.importFiles = []string{`C:\videos\a.mp4`}
	st.importText = strings.Join([]string{
		"http://node/dup.flv",
		"http://node/new.flv",
		"rtsp://node/bad",
		"HTTP://NODE/NEW.FLV",
	}, "\n")
	st.importGroup = group.ID
	st.importTarget = -1
	// The import starts its stream at once; keep the sound device out of a test
	// that has no real file to decode.
	l.playerPage.audioOn = false

	l.applyImport()
	if st.importOpen {
		t.Fatalf("import dialog stayed open: %q", st.importErr)
	}
	want := "1 本地 / 2 流 / 跳过 2 重复 / 0 行未用"
	if !strings.Contains(l.toastText.Peek(), want) {
		t.Fatalf("toast = %q, want %q", l.toastText.Peek(), want)
	}
	rows, err := l.sources.List(context.Background(), data.SourceQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 4 {
		t.Fatalf("rows = %d (%v), want 4", len(rows), rows)
	}
	var local *data.MediaSource
	for i := range rows {
		if rows[i].Kind == "local_file" {
			local = &rows[i]
		}
	}
	if local == nil || local.LocalPath != `C:\videos\a.mp4` || local.URL != "" {
		t.Fatalf("local row = %+v", local)
	}
	// The first imported row requests its stream in the selected window.
	if cell := &l.playerPage.cells[l.playerPage.active]; cell.sourceID != local.ID ||
		cell.state != cellLoading {
		t.Fatalf("selected window = source %q state %v, want the local file loading",
			cell.sourceID, cell.state)
	}
	slots, err := l.groups.Slots(context.Background(), group.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(slots) != 4 {
		t.Fatalf("target group slots = %d, want 4", len(slots))
	}
}

// TestImportTargetCell: a dialog opened from a cell puts the first source there
// and requests it at once.
func TestImportTargetCell(t *testing.T) {
	l := newLibraryApp(t)
	l.playerPage.audioOn = false
	l.playerPage.split = 4
	l.reloadLibrary()
	st := &l.lib
	st.importOpen = true
	st.importFiles = []string{`C:\videos\target.mp4`}
	st.importTarget = 2
	st.importGroup = ""

	l.applyImport()
	if st.importOpen {
		t.Fatalf("import dialog stayed open: %q", st.importErr)
	}
	cell := &l.playerPage.cells[2]
	if cell.sourceID == "" || cell.addr != `C:\videos\target.mp4` || !cell.local {
		t.Fatalf("target cell = source %q addr %q local %v", cell.sourceID, cell.addr, cell.local)
	}
	if cell.state != cellLoading {
		t.Fatalf("target cell state = %v, want the stream requested", cell.state)
	}
	if l.playerPage.active != 2 || l.playerPage.audioFocus != 2 {
		t.Fatalf("active/focus = %d/%d, want 2/2", l.playerPage.active, l.playerPage.audioFocus)
	}
}

// TestDropFiles: files dropped on a window fill the wall from that window, and
// every dropped file joins the library.
func TestDropFiles(t *testing.T) {
	l := newLibraryApp(t)
	l.playerPage.audioOn = false
	l.playerPage.split = 4
	l.reloadLibrary()
	l.dropFiles([]string{`C:\videos\first.mp4`, `C:\videos\second.mkv`, `C:\notes.txt`}, 1)

	rows, err := l.sources.List(context.Background(), data.SourceQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("dropped rows = %d (%v), want 2", len(rows), rows)
	}
	cell := &l.playerPage.cells[1]
	if cell.addr != `C:\videos\first.mp4` || !cell.local {
		t.Fatalf("dropped-on cell = addr %q local %v", cell.addr, cell.local)
	}
	if cell.sourceID == "" {
		t.Fatal("dropped-on cell is not bound to a library row")
	}
	if cell.state != cellLoading {
		t.Fatalf("dropped-on cell state = %v, want the file requested", cell.state)
	}
	next := &l.playerPage.cells[2]
	if next.addr != `C:\videos\second.mkv` || next.sourceID == "" {
		t.Fatalf("second dropped file = addr %q source %q, want the next window filled",
			next.addr, next.sourceID)
	}
}

// TestImportFillsFromFirstWindow: a menu import starts at the first window and
// fills the wall in order, whichever window was selected.
func TestImportFillsFromFirstWindow(t *testing.T) {
	l := newLibraryApp(t)
	l.playerPage.audioOn = false
	l.playerPage.split = 4
	l.reloadLibrary()
	l.selectPlayerCell(2)

	st := &l.lib
	st.importOpen = true
	st.importText = "rtsp://127.0.0.1:1/a\nrtsp://127.0.0.1:1/b"
	st.importTarget = -1
	st.importGroup = ""

	l.applyImport()
	for i, wantAddr := range []string{"rtsp://127.0.0.1:1/a", "rtsp://127.0.0.1:1/b"} {
		cell := &l.playerPage.cells[i]
		if cell.sourceID == "" || cell.addr != wantAddr || cell.state != cellLoading {
			t.Fatalf("window %d = source %q addr %q state %v, want %q loading",
				i+1, cell.sourceID, cell.addr, cell.state, wantAddr)
		}
	}
	if l.playerPage.active != 0 || l.playerPage.audioFocus != 0 {
		t.Fatalf("active/focus = %d/%d, want 0/0", l.playerPage.active, l.playerPage.audioFocus)
	}
}

// TestOpenFilesStartAtFirstWindow: 打开本地文件 fills the wall from the first
// window whichever window was selected, and both files play.
func TestOpenFilesStartAtFirstWindow(t *testing.T) {
	l := newLibraryApp(t)
	l.playerPage.audioOn = false
	l.playerPage.split = 4
	l.reloadLibrary()
	l.selectPlayerCell(1)
	first, err := filepath.Abs(filepath.Join("..", "..", "pkg", "player", "testdata", "av.flv"))
	if err != nil {
		t.Fatal(err)
	}
	second, err := filepath.Abs(filepath.Join("..", "..", "pkg", "player", "testdata", "sample.flv"))
	if err != nil {
		t.Fatal(err)
	}

	l.playLocalFiles([]string{first, second})
	for i, want := range []string{first, second} {
		cell := &l.playerPage.cells[i]
		waitCellState(t, l.App, cell, cellPlaying)
		if cell.sourceID == "" || !cell.local || cell.addr != want {
			t.Fatalf("window %d = source %q addr %q local %v, want %q",
				i+1, cell.sourceID, cell.addr, cell.local, want)
		}
	}
	if l.playerPage.active != 0 || l.playerPage.audioFocus != 0 {
		t.Fatalf("active/focus = %d/%d, want 0/0", l.playerPage.active, l.playerPage.audioFocus)
	}
	rows, err := l.sources.List(context.Background(), data.SourceQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("rows = %d (%v), want both opened files", len(rows), rows)
	}
}

// TestImportDialogRenders draws both halves: the address dialog with its live
// validation pills, and the file dialog with its rows.
func TestImportDialogRenders(t *testing.T) {
	l := newLibraryApp(t)
	l.reloadLibrary()
	st := &l.lib
	st.importOpen = true
	st.importText = "http://node/ok.flv\nrtsp://node/bad"

	tt := ui.NewTester(l.View, 1280, 800)
	tt.Frame()
	for _, want := range []string{"打开网络流", "目标分组", "HTTP-FLV", "RTSP"} {
		if !tt.HasText(want) {
			t.Errorf("import dialog missing %q\ntexts: %v", want, tt.Texts())
		}
	}
	if tt.HasText("落位方式") {
		t.Errorf("import dialog still shows the placement row\ntexts: %v", tt.Texts())
	}
	shot(t, tt, "import-dialog")

	l.closeImport()
	l.openImportFiles(-1)
	l.lib.importFiles = []string{`C:\videos\a.mp4`}
	l.refreshAll()
	tt.Frame()
	for _, want := range []string{"打开多个文件", "已选 1 个文件", "a.mp4", "选择文件"} {
		if !tt.HasText(want) {
			t.Errorf("file dialog missing %q\ntexts: %v", want, tt.Texts())
		}
	}
	shot(t, tt, "open-files-dialog")
}

// TestMenuOpenEntries: 媒体 carries the open entries and the group manager under
// 新建网络流, all enabled; no other menu repeats the group manager.
func TestMenuOpenEntries(t *testing.T) {
	l := newLibraryApp(t)
	l.reloadLibrary()
	media := l.menuBar()[0].items
	labels := []string{"打开本地文件…", "打开多个文件…", "打开网络流…", "新建网络流…", "分组管理…"}
	at := -1
	for _, label := range labels {
		idx := menuItemIndex(media, label)
		if idx < 0 {
			t.Fatalf("%s missing from the 媒体 menu", label)
		}
		if idx <= at {
			t.Fatalf("%s at %d, want after the previous entry (%d)", label, idx, at)
		}
		at = idx
		it := media[idx]
		if it.disabled || it.onClick == nil {
			t.Fatalf("%s = %+v, want an enabled item", label, it)
		}
	}
	if idx := menuItemIndex(l.menuBar()[1].items, "分组管理…"); idx >= 0 {
		t.Fatalf("分组管理 still sits in the 播放 menu at %d", idx)
	}
}

// menuItemIndex finds a label in a menu's rows.
func menuItemIndex(items []menuEntry, label string) int {
	for i, it := range items {
		if it.label == label && !it.heading && !it.separator {
			return i
		}
	}
	return -1
}
