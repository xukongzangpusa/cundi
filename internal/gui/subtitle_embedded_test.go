// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/xukongzangpusa/cundi/pkg/subtitle"
)

// embeddedSubtitleTestApp copies the tiny MKV fixture (one Chinese SubRip
// track, one English ASS track) into a temp directory and prepares one window.
func embeddedSubtitleTestApp(t *testing.T) (*App, string) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "pkg", "player", "testdata", "embedded.mkv"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	video := filepath.Join(dir, "movie.mkv")
	if err := os.WriteFile(video, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	a := newTestApp()
	a.playerPage.split = 1
	cell := &a.playerPage.cells[0]
	cell.addr = video
	cell.local = true
	cell.startAt = 500 * time.Millisecond // inside the first embedded cue (0.1–1.1s)
	cell.state = cellPlaying
	vp, err := ui.NewVideoPlayer(minimizePauseDecoder{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(vp.Close)
	cell.video = vp
	return a, video
}

// waitForEmbeddedCandidates drains headless callbacks until the background
// extraction lands or the timeout expires.
func waitForEmbeddedCandidates(t *testing.T, a *App, want int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		var got int
		a.observe(func() {
			for _, c := range a.playerPage.cells[0].subCands {
				if c.Source == subtitle.SourceEmbedded {
					got++
				}
			}
		})
		if got >= want {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("embedded subtitle extraction did not produce %d candidates", want)
}

func TestEmbeddedSubtitleAutoPickAndPicker(t *testing.T) {
	a, _ := embeddedSubtitleTestApp(t)
	a.attachSubtitle(&a.playerPage.cells[0])
	waitForEmbeddedCandidates(t, a, 2)

	var cell *playerCell
	a.observe(func() {
		cell = &a.playerPage.cells[0]
		if len(cell.subCands) != 2 {
			t.Fatalf("candidates = %d, want 2", len(cell.subCands))
		}
		if cell.sub == nil || cell.subPath == "" || !strings.HasPrefix(cell.subPath, "embedded:") {
			t.Fatalf("embedded default not selected: %q", cell.subPath)
		}
		if got := cell.subSig.Peek().Text; got != "第一句内嵌字幕" {
			t.Fatalf("cue = %q, want 第一句内嵌字幕", got)
		}
		if cell.subCands[0].Language != "zh-Hans" || cell.subCands[1].Language != "en" {
			t.Fatalf("embedded order = %+v", cell.subCands)
		}
		a.openSubtitleDialog(0)
	})

	tt := ui.NewTester(a.View, 1280, 800)
	tt.Frame()
	if !tt.HasText("内嵌字幕 · 2 条") || !tt.HasText("Chinese") || !tt.HasText("English") {
		t.Fatalf("picker missing embedded group or tracks: %s", strings.Join(tt.Texts(), " | "))
	}
	shot(t, tt, "subtitle-embedded-picker")
	tt.Click("English")
	tt.Frame()
	a.observe(func() {
		if !strings.Contains(cell.subPath, ":en:") {
			t.Fatalf("English pick not remembered: %q", cell.subPath)
		}
		if got := cell.subSig.Peek().Text; !strings.Contains(got, "Embedded English") {
			t.Fatalf("English cue = %q", got)
		}
	})
}

func TestEmbeddedSubtitleChoiceRestoredFromCache(t *testing.T) {
	a, _ := embeddedSubtitleTestApp(t)
	a.attachSubtitle(&a.playerPage.cells[0])
	waitForEmbeddedCandidates(t, a, 2)
	var picked string
	a.observe(func() {
		a.pickSubtitle(0, 1)
		picked = a.playerPage.cells[0].subPath
	})
	a.observe(func() {
		a.resetCellSubtitle(&a.playerPage.cells[0])
		a.attachSubtitle(&a.playerPage.cells[0])
		cell := &a.playerPage.cells[0]
		if cell.subPath != picked {
			t.Fatalf("restored pick = %q, want %q", cell.subPath, picked)
		}
		if !strings.Contains(cell.subSig.Peek().Text, "Embedded English") {
			t.Fatalf("restored cue = %q", cell.subSig.Peek().Text)
		}
	})
}

func TestExternalSubtitlePreferredOverEmbedded(t *testing.T) {
	a, video := embeddedSubtitleTestApp(t)
	writeTestSubtitle(t, filepath.Join(filepath.Dir(video), "movie.zh-Hans.srt"), testSubSRT)
	a.attachSubtitle(&a.playerPage.cells[0])
	waitForEmbeddedCandidates(t, a, 2)
	a.observe(func() {
		cell := &a.playerPage.cells[0]
		if len(cell.subCands) != 3 {
			t.Fatalf("candidates = %d, want 3", len(cell.subCands))
		}
		if got := cell.subSig.Peek().Text; got != "第一句" {
			t.Fatalf("cue = %q, want external 第一句", got)
		}
		if cell.subCands[0].Source != subtitle.SourceExternal {
			t.Fatalf("external candidate is not first: %+v", cell.subCands[0])
		}
	})
}
