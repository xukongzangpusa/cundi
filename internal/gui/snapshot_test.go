// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestStoppedCellShowsSnapshot checks a window that has played before keeps its
// picture when it stops: the snapshot fills the cell and carries no button, so
// the picture stays a picture.
func TestStoppedCellShowsSnapshot(t *testing.T) {
	l := newLibraryApp(t)
	cell := &l.playerPage.cells[0]
	cell.addr = "rtsp://node/live/1"
	cell.snap = ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 32, 24)))
	cell.state = cellEmpty

	tt := ui.NewTester(l.View, 1280, 800)
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleButton, "播放"); ok {
		t.Error("a stopped window still paints a play button over its snapshot")
	}
}

// TestCellCloseButtonClears: hovering a window that holds a source shows 清空
// at its top-right corner; clicking it drops the source and the snapshot.
func TestCellCloseButtonClears(t *testing.T) {
	l := newLibraryApp(t)
	cell := &l.playerPage.cells[0]
	cell.addr = "rtsp://node/live/1"
	cell.snap = ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 8, 8)))
	cell.state = cellEmpty

	tt := ui.NewTester(l.View, 1280, 800)
	tt.Frame()
	// The picture carries no button of its own; the pointer only has to rest on
	// the window for its switches to come in.
	tt.MoveTo(pt(l.playerOrigin[0]+40, l.playerOrigin[1]+40))
	// The corner switches fade in over a sixth of a second, so let the fade land
	// before looking for them.
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	name := "窗口 1 清空"
	if _, ok := tt.AccessByRole(ui.RoleButton, name); !ok {
		t.Fatalf("%s missing while the pointer is on the window", name)
	}
	if err := tt.Click(name); err != nil {
		t.Fatalf("click %s: %v", name, err)
	}
	tt.Frame()
	if cell.addr != "" || cell.snap != nil || cell.state != cellEmpty {
		t.Fatalf("after 清空: addr %q snap %v state %v, want an empty window",
			cell.addr, cell.snap, cell.state)
	}
}

// TestClearedCellDropsSnapshot keeps 清空 honest: the snapshot belongs to the
// address, so forgetting the address must forget the picture too.
func TestClearedCellDropsSnapshot(t *testing.T) {
	l := newLibraryApp(t)
	cell := &l.playerPage.cells[0]
	cell.addr = "rtsp://node/live/1"
	cell.snap = ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 32, 24)))

	l.clearPlayerCell(0)
	if cell.snap != nil {
		t.Error("清空 kept the snapshot of the address it forgot")
	}
}

// TestSaveSnapshotKeepsEveryStill checks that kept pictures accumulate in the
// address's folder and that the newest file, the one the window shows, is the
// last picture taken.
func TestSaveSnapshotKeepsEveryStill(t *testing.T) {
	root := t.TempDir()
	t.Cleanup(stubSnapshotRoot(t, root))

	addr := "rtsp://node/live/34020000001110000001_34020000001320000005?expired=20270131121907"
	first := image.NewRGBA(image.Rect(0, 0, 4, 3))
	second := image.NewRGBA(image.Rect(0, 0, 4, 3))
	// PNG compares premultiplied color, so the picture needs an opaque pixel for
	// the red to survive the round trip.
	copy(second.Pix, []byte{0x7f, 0, 0, 0xff})

	p1, err := saveSnapshot("前门摄像头", addr, first)
	if err != nil {
		t.Fatalf("save first: %v", err)
	}
	p2, err := saveSnapshot("前门摄像头", addr, second)
	if err != nil {
		t.Fatalf("save second: %v", err)
	}
	if filepath.Dir(p1) != filepath.Dir(p2) {
		t.Fatalf("folders = %q and %q, want one folder per address", filepath.Dir(p1), filepath.Dir(p2))
	}
	files, err := filepath.Glob(filepath.Join(filepath.Dir(p2), "*.png"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 {
		t.Fatalf("kept files = %v, want both stills", files)
	}
	sort.Strings(files)
	f, err := os.Open(files[len(files)-1])
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	got, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	if r, _, _, _ := got.At(0, 0).RGBA(); uint8(r>>8) != 0x7f {
		t.Errorf("newest file holds %#x, want the second picture", r>>8)
	}
}

// TestSnapshotFolderNamesTheStream checks the folder carries the stream name,
// the address tail and a hash: two streams of one name stay apart, and a URL
// still yields a directory name Windows accepts.
func TestSnapshotFolderNamesTheStream(t *testing.T) {
	addr := "rtsp://node/live/34020000001110000001_34020000001320000005?expired=20270131121907"
	a := snapshotFolder("前门摄像头", addr)
	if !strings.HasPrefix(a, "前门摄像头-34020000001110000001_34020000001320000005-") {
		t.Fatalf("folder = %q, want 流名称-地址片段-短哈希", a)
	}
	b := snapshotFolder("后门摄像头", addr)
	if a == b {
		t.Fatalf("two streams name the folder %q", a)
	}
	for _, folder := range []string{a, b} {
		for _, r := range folder {
			if strings.ContainsRune(`\/:*?"<>|`, r) || r < 0x20 {
				t.Fatalf("folder %q holds %q, which a directory name cannot", folder, r)
			}
		}
		if strings.HasPrefix(folder, "-") || strings.HasSuffix(folder, "-") {
			t.Fatalf("folder %q has a leading or trailing dash", folder)
		}
	}
	if got := addrFragment(`E:\videos\cam 1.mp4`); got != "cam 1.mp4" {
		t.Fatalf("addrFragment = %q, want the file name", got)
	}
}

// TestCaptureSnapshotWhilePlaying takes a still from a running window: the
// stream never pauses, the newest picture becomes the cell's snapshot, and the
// PNG lands under the snapshot root.
func TestCaptureSnapshotWhilePlaying(t *testing.T) {
	l := newLibraryApp(t)
	root, err := snapshotRoot()
	if err != nil {
		t.Fatal(err)
	}
	l.playerPage.audioOn = false
	// 导入视频源 starts the clip it brings.
	clip, err := filepath.Abs(filepath.Join("..", "..", "pkg", "player", "testdata", "av.flv"))
	if err != nil {
		t.Fatal(err)
	}
	l.openImport(0)
	l.addImportPaths([]string{clip})
	l.applyImport()
	l.selectPlayerCell(0)
	cell := &l.playerPage.cells[0]
	waitCellState(t, l.App, cell, cellPlaying)

	// Opening the stream keeps its first frame on disk.
	files := waitSnapshots(t, root, 1)
	if got := pngSize(t, files[0]); got != (image.Point{X: 320, Y: 240}) {
		t.Fatalf("first-frame snapshot = %v, want 320x240", got)
	}

	l.captureSnapshot()
	l.observe(func() {
		if cell.state != cellPlaying {
			t.Fatalf("state = %v after 抓图, want the stream still playing", cell.state)
		}
	})
	// The capture write runs off the main thread, so the test waits for the file
	// rather than the cell, whose snapshot was filled when the stream opened.
	waitSnapshots(t, root, 2)
	l.observe(func() {
		if cell.snap == nil {
			t.Fatal("抓图 left the window without a snapshot")
		}
	})
}

// waitSnapshots polls the snapshot folders until want PNGs exist.
func waitSnapshots(t *testing.T, root string, want int) []string {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	var files []string
	for time.Now().Before(deadline) {
		files, _ = filepath.Glob(filepath.Join(root, "*", "*.png"))
		if len(files) >= want {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if len(files) != want {
		t.Fatalf("saved files = %v, want %d", files, want)
	}
	return files
}

// pngSize is the decoded size of the picture at path.
func pngSize(t *testing.T, path string) image.Point {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	cfg, err := png.DecodeConfig(f)
	if err != nil {
		t.Fatal(err)
	}
	return image.Pt(cfg.Width, cfg.Height)
}

// stubSnapshotRoot points the snapshot writer at dir and returns the undo.
func stubSnapshotRoot(t *testing.T, dir string) func() {
	t.Helper()
	old := snapshotRoot
	snapshotRoot = func() (string, error) { return dir, nil }
	return func() { snapshotRoot = old }
}
