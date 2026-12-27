// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestRenderSubtitleTextIntoFrame(t *testing.T) {
	face, err := subtitleFontFace(20)
	if err != nil {
		t.Skipf("system CJK font unavailable: %v", err)
	}
	img := image.NewRGBA(image.Rect(0, 0, 640, 360))
	if err := renderSubtitleText(img, "第一句内嵌字幕\nsecond line", face, 20); err != nil {
		t.Fatal(err)
	}
	top, bottom := 0, 0
	for y := 0; y < 360; y++ {
		for x := 0; x < 640; x++ {
			c := img.RGBAAt(x, y)
			if c.R > 100 && c.G > 100 && c.B > 100 {
				if y < 180 {
					top++
				} else {
					bottom++
				}
			}
		}
	}
	if top != 0 || bottom < 100 {
		t.Fatalf("rendered pixels: top=%d bottom=%d, want top=0 bottom>100", top, bottom)
	}
	if os.Getenv("CUNDI_SHOT") != "" {
		dir := filepath.Join(os.TempDir(), "cundi-verify")
		_ = os.MkdirAll(dir, 0o755)
		f, _ := os.Create(filepath.Join(dir, "subtitle-render.png"))
		if f != nil {
			_ = png.Encode(f, img)
			_ = f.Close()
		}
	}
}

func TestSnapshotSubtitleSpecRespectsToggle(t *testing.T) {
	a, _ := subtitleTestApp(t)
	cell := &a.playerPage.cells[0]
	a.attachSubtitle(cell)
	cell.viewW, cell.viewH = 640, 360
	frame := image.NewRGBA(image.Rect(0, 0, 640, 360))
	if _, err := subtitleFontFace(20); err != nil {
		t.Skipf("system CJK font unavailable: %v", err)
	}
	spec := a.snapshotSubtitleSpec(cell, frame)
	if spec.Text != "第一句" {
		t.Fatalf("spec text = %q, want 第一句", spec.Text)
	}
	spec.apply(frame)
	bright := 0
	for y := 0; y < 360; y++ {
		for x := 0; x < 640; x++ {
			if frame.RGBAAt(x, y).R > 100 {
				bright++
			}
		}
	}
	if bright < 20 {
		t.Fatalf("snapshot has no caption pixels: bright=%d", bright)
	}
	clean := image.NewRGBA(image.Rect(0, 0, 640, 360))
	a.subtitleSnapshot = false
	off := a.snapshotSubtitleSpec(cell, clean)
	off.apply(clean)
	for y := 0; y < 360; y++ {
		for x := 0; x < 640; x++ {
			if clean.RGBAAt(x, y) != (color.RGBA{}) {
				t.Fatalf("off toggle still painted pixel at %d,%d", x, y)
			}
		}
	}
}

func TestSubtitleDialogSnapshotToggle(t *testing.T) {
	a, _ := subtitleTestApp(t)
	a.attachSubtitle(&a.playerPage.cells[0])
	a.openSubtitleDialog(0)
	tt := ui.NewTester(a.View, 1280, 800)
	tt.Frame()
	if !tt.HasText("抓图包含字幕") {
		t.Fatalf("snapshot toggle missing: %s", strings.Join(tt.Texts(), " | "))
	}
	before := a.subtitleSnapshot
	tt.Click("抓图包含字幕")
	tt.Frame()
	if a.subtitleSnapshot == before {
		t.Fatal("snapshot toggle did not flip")
	}
}
