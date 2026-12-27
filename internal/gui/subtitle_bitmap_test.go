// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/xukongzangpusa/cundi/pkg/subtitle"
)

// bitmapTestDecoder reports the fixture's real 160x90 video size so bitmap
// rectangle coordinates are scaled like they are in live playback.
type bitmapTestDecoder struct{}

func (bitmapTestDecoder) Next() (ui.VideoFrame, error) {
	return ui.VideoFrame{Image: image.NewRGBA(image.Rect(0, 0, 160, 90)), Duration: 100 * time.Millisecond}, nil
}

func (bitmapTestDecoder) Rewind() error { return nil }

// bitmapSubtitleTestApp copies the tiny PGS fixture (one synthetic white
// rectangle visible at 0.5s) into a temp directory and prepares one window.
func bitmapSubtitleTestApp(t *testing.T) (*App, string) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "pkg", "player", "testdata", "embedded_pgs.mkv"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	video := filepath.Join(dir, "pgs.mkv")
	if err := os.WriteFile(video, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	a := newTestApp()
	a.playerPage.split = 1
	cell := &a.playerPage.cells[0]
	cell.addr = video
	cell.local = true
	cell.startAt = 500 * time.Millisecond
	cell.state = cellPlaying
	cell.viewW, cell.viewH = 640, 360
	vp, err := ui.NewVideoPlayer(bitmapTestDecoder{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(vp.Close)
	cell.video = vp
	return a, video
}

func TestEmbeddedBitmapSubtitle(t *testing.T) {
	a, _ := bitmapSubtitleTestApp(t)
	a.attachSubtitle(&a.playerPage.cells[0])
	waitForEmbeddedCandidates(t, a, 1)

	a.observe(func() {
		cell := &a.playerPage.cells[0]
		if len(cell.subCands) != 1 {
			t.Fatalf("candidates = %d, want 1", len(cell.subCands))
		}
		c := cell.subCands[0]
		if c.Source != subtitle.SourceEmbedded || !c.Bitmap || c.Track != bitmapActiveTrack {
			t.Fatalf("bitmap candidate = %+v", c)
		}
		if cell.subBitmap == nil || !strings.HasPrefix(cell.subPath, "embedded:") {
			t.Fatalf("bitmap track not active: subBitmap=%v subPath=%q", cell.subBitmap, cell.subPath)
		}
		a.updateCellSubtitle(cell)
	})

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		var ok bool
		a.observe(func() {
			v := a.playerPage.cells[0].subView
			ok = v.Bitmap != nil && v.BitmapW > 0 && a.playerPage.cells[0].subImgSig.Peek() != nil
		})
		if ok {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	a.observe(func() {
		cell := &a.playerPage.cells[0]
		v := cell.subView
		if v.Bitmap == nil || v.BitmapW <= 0 || cell.subImgSig.Peek() == nil {
			t.Fatalf("bitmap cue not published: view=%+v", v)
		}
		// The synthetic PGS rectangle is opaque white; verify the snapshot path
		// composites it into a decoded frame.
		frame := image.NewRGBA(image.Rect(0, 0, 640, 360))
		spec := a.snapshotSubtitleSpec(cell, frame)
		if spec.Bitmap == nil {
			t.Fatal("snapshot spec lost the bitmap cue")
		}
		spec.apply(frame)
		white := 0
		for y := 0; y < 360; y++ {
			for x := 0; x < 640; x++ {
				c := frame.RGBAAt(x, y)
				if c.R > 200 && c.G > 200 && c.B > 200 && c.A > 200 {
					white++
				}
			}
		}
		if white < 10 {
			t.Fatalf("snapshot has no bitmap subtitle pixels: white=%d", white)
		}
	})

	tt := ui.NewTester(a.View, 1280, 800)
	tt.Frame()
	shot(t, tt, "subtitle-bitmap-overlay")
	a.observe(func() { a.openSubtitleDialog(0) })
	tt.Frame()
	if !tt.HasText("位图") {
		t.Fatalf("picker missing bitmap label: %s", strings.Join(tt.Texts(), " | "))
	}
	shot(t, tt, "subtitle-bitmap-picker")
	// Turning captions off clears the bitmap overlay and its image signal.
	a.observe(func() {
		a.setSubtitleOff(0)
		cell := &a.playerPage.cells[0]
		if cell.subBitmap != nil || cell.subImgSig.Peek() != nil {
			t.Fatal("setSubtitleOff left bitmap state behind")
		}
	})
}
