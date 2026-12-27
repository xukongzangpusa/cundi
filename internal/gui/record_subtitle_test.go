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

	"github.com/xukongzangpusa/cundi/pkg/subtitle"
)

func waitForFile(t *testing.T, path string) string {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if data, err := os.ReadFile(path); err == nil {
			return string(data)
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("file %s was not written", path)
	return ""
}

func TestRecordSubtitleSidecar(t *testing.T) {
	a, video := subtitleTestApp(t)
	cell := &a.playerPage.cells[0]
	a.attachSubtitle(cell)
	cell.recording = true
	segment := filepath.Join(filepath.Dir(video), "20261227-000001-001.mp4")
	a.onRecordSubtitleOpen(0, segment)
	a.recordSubtitleCue(cell, "第一句")
	a.recordSubtitleCue(cell, "第二句")
	a.recordSubtitleCue(cell, "")
	a.finishRecordSubtitle(0)

	got := waitForFile(t, filepath.Join(filepath.Dir(video), "20261227-000001-001.srt"))
	if !strings.Contains(got, "第一句") || !strings.Contains(got, "第二句") {
		t.Fatalf("sidecar content = %q", got)
	}
	if !strings.Contains(got, "1\n00:00:00,000 --> ") {
		t.Fatalf("sidecar missing SRT timing: %q", got)
	}
	// The existing Discover finds the sidecar when the recording is played back.
	cands := subtitle.Discover(segment)
	if len(cands) != 1 || !strings.Contains(strings.Join(cands[0].Track.Cues[0].Lines, ""), "第一句") {
		t.Fatalf("Discover on recording = %+v", cands)
	}
}

func TestRecordSubtitleSkipsWhenOffOrBitmap(t *testing.T) {
	a, video := subtitleTestApp(t)
	cell := &a.playerPage.cells[0]
	a.attachSubtitle(cell)
	a.setSubtitleOff(0)
	segment := filepath.Join(filepath.Dir(video), "off.mp4")
	cell.recording = true
	a.onRecordSubtitleOpen(0, segment)
	if cell.recSub != nil {
		t.Fatal("sidecar should not start when captions are off")
	}
	a.finishRecordSubtitle(0)
	if _, err := os.Stat(filepath.Join(filepath.Dir(video), "off.srt")); !os.IsNotExist(err) {
		t.Fatalf("unexpected sidecar when captions are off: %v", err)
	}
}
