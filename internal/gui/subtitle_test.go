// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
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

	"github.com/xukongzangpusa/cundi/internal/data"
	"github.com/xukongzangpusa/cundi/pkg/subtitle"
)

const testSubSRT = "1\n00:00:00,000 --> 00:00:01,000\n第一句\n\n2\n00:00:01,000 --> 00:00:02,000\n第二句\n\n3\n00:00:02,000 --> 00:00:03,000\n第三句\n"

func writeTestSubtitle(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// subtitleTestApp builds a one-window wall playing a local video with four
// caption candidates beside it: Simplified Chinese, Traditional Chinese,
// English and a forced Simplified Chinese track.
func subtitleTestApp(t *testing.T) (*App, string) {
	t.Helper()
	dir := t.TempDir()
	video := filepath.Join(dir, "movie.mp4")
	if err := os.WriteFile(video, []byte("video"), 0o644); err != nil {
		t.Fatal(err)
	}
	writeTestSubtitle(t, filepath.Join(dir, "movie.en.srt"), testSubSRT)
	writeTestSubtitle(t, filepath.Join(dir, "movie.zh-Hans.srt"), testSubSRT)
	writeTestSubtitle(t, filepath.Join(dir, "movie.zh-Hant.srt"), testSubSRT)
	writeTestSubtitle(t, filepath.Join(dir, "movie.zh-Hans.forced.srt"), testSubSRT)
	a := newTestApp()
	a.playerPage.split = 1
	cell := &a.playerPage.cells[0]
	cell.addr = video
	cell.local = true
	cell.state = cellPlaying
	vp, err := ui.NewVideoPlayer(minimizePauseDecoder{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(vp.Close)
	cell.video = vp
	return a, video
}

func subtitleCandidateIndex(t *testing.T, cell *playerCell, namePart string) int {
	t.Helper()
	for i, c := range cell.subCands {
		if strings.Contains(c.Name, namePart) {
			return i
		}
	}
	t.Fatalf("no candidate matching %q in %d candidates", namePart, len(cell.subCands))
	return -1
}

func TestSubtitleAutoSelectsPreferredCandidate(t *testing.T) {
	a, video := subtitleTestApp(t)
	cell := &a.playerPage.cells[0]
	if !a.subtitlePrepare(cell) {
		t.Fatal("a plain local video was not accepted for subtitles")
	}
	a.updateCellSubtitle(cell)
	want := filepath.Join(filepath.Dir(video), "movie.zh-Hans.srt")
	if !sameSubtitlePath(cell.subPath, want) {
		t.Fatalf("default subtitle = %q, want %q", cell.subPath, want)
	}
	if len(cell.subCands) != 4 {
		t.Fatalf("candidates = %d, want 4", len(cell.subCands))
	}
	if cell.subCands[len(cell.subCands)-1].Forced != true {
		t.Fatalf("forced track is not sorted last: %+v", cell.subCands)
	}
	v := cell.subSig.Peek()
	if v.Text != "第一句" {
		t.Fatalf("cue at the start = %q, want 第一句", v.Text)
	}
	if v.Size <= 0 || v.Bottom <= 0 {
		t.Fatalf("overlay layout not computed: %+v", v)
	}
}

func TestSubtitleCueFollowsPositionAndDelay(t *testing.T) {
	a, _ := subtitleTestApp(t)
	cell := &a.playerPage.cells[0]
	a.attachSubtitle(cell)
	if got := cell.subSig.Peek().Text; got != "第一句" {
		t.Fatalf("cue at 0s = %q, want 第一句", got)
	}
	cell.startAt = 1500 * time.Millisecond
	a.updateCellSubtitle(cell)
	if got := cell.subSig.Peek().Text; got != "第二句" {
		t.Fatalf("cue at 1.5s = %q, want 第二句", got)
	}
	a.setSubtitleDelay(0, subDelayStep)
	if got := cell.subSig.Peek().Text; got != "第三句" {
		t.Fatalf("cue at 1.5s with +0.5s delay = %q, want 第三句", got)
	}
	if got := subtitleDelayLabel(cell.subDelay); got != "+0.5 s" {
		t.Fatalf("delay label = %q, want +0.5 s", got)
	}
	a.setSubtitleDelay(0, -subDelayStep*2)
	if got := cell.subSig.Peek().Text; got != "第一句" {
		t.Fatalf("cue at 1.5s with -1.0s delay = %q, want 第一句", got)
	}
	// The delay is clamped to its limit.
	a.setSubtitleDelay(0, 2*subDelayLimit)
	if cell.subDelay != subDelayLimit {
		t.Fatalf("delay = %v, want clamped to %v", cell.subDelay, subDelayLimit)
	}
}

func TestSubtitleChoiceDelaySizeRememberedAcrossReopen(t *testing.T) {
	a, video := subtitleTestApp(t)
	cell := &a.playerPage.cells[0]
	a.attachSubtitle(cell)
	idx := subtitleCandidateIndex(t, cell, "zh-Hant")
	a.pickSubtitle(0, idx)
	a.setSubtitleDelay(0, -subDelayStep)
	a.setSubtitleSize(0, subSizeLarge)
	wantPath := cell.subPath
	key := data.LocalPathKey(video)
	pref, ok := a.subtitles[key]
	if !ok {
		t.Fatal("picking a subtitle stored no preference")
	}
	if !sameSubtitlePath(pref.File, wantPath) || pref.DelayMs != -500 || pref.Size != "large" {
		t.Fatalf("stored preference = %+v, want file %q delay -500 size large", pref, wantPath)
	}

	// Reopen the same file in a fresh cell: the pick, delay and size come back.
	*cell = playerCell{addr: video, local: true, state: cellPlaying}
	vp, err := ui.NewVideoPlayer(minimizePauseDecoder{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(vp.Close)
	cell.video = vp
	a.attachSubtitle(cell)
	if !sameSubtitlePath(cell.subPath, wantPath) {
		t.Fatalf("reopened subtitle = %q, want %q", cell.subPath, wantPath)
	}
	if cell.subDelay != -subDelayStep || cell.subSize != subSizeLarge {
		t.Fatalf("reopened delay/size = %v/%d, want %v/%d", cell.subDelay, cell.subSize, -subDelayStep, subSizeLarge)
	}

	// The document carries the choice even when the layout is not remembered.
	a.remember = false
	doc := a.prefs()
	if doc.SubtitleAuto == nil || !*doc.SubtitleAuto {
		t.Fatalf("prefs lost subtitleAuto: %+v", doc.SubtitleAuto)
	}
	if got := doc.Subtitles[key]; got.Size != "large" || got.DelayMs != -500 {
		t.Fatalf("prefs subtitles = %+v", doc.Subtitles)
	}
}

func TestSubtitleOffSticksAndAutoToggleOnlyDropsAutoPick(t *testing.T) {
	a, video := subtitleTestApp(t)
	cell := &a.playerPage.cells[0]
	a.attachSubtitle(cell)
	if cell.sub == nil {
		t.Fatal("auto-loading did not pick a candidate")
	}
	a.toggleSubtitleAuto()
	if a.subtitleAuto {
		t.Fatal("toggle did not turn auto-loading off")
	}
	if cell.sub != nil {
		t.Fatal("turning auto-loading off left the automatic pick showing")
	}
	a.toggleSubtitleAuto()
	if cell.sub == nil {
		t.Fatal("turning auto-loading on did not load the default candidate")
	}

	// 关闭字幕 is remembered for the file and survives toggling auto-loading.
	a.setSubtitleOff(0)
	if cell.sub != nil || !cell.subOff {
		t.Fatalf("setSubtitleOff left sub=%v off=%v", cell.sub != nil, cell.subOff)
	}
	if pref, ok := a.subtitles[data.LocalPathKey(video)]; !ok || !pref.Off {
		t.Fatalf("关闭字幕 was not stored: %+v (ok=%v)", pref, ok)
	}
	a.toggleSubtitleAuto()
	a.toggleSubtitleAuto()
	if cell.sub != nil || !cell.subOff {
		t.Fatal("toggling auto-loading overrode an explicit 关闭字幕")
	}

	// An explicit pick stays when auto-loading is turned off.
	a.pickSubtitle(0, 0)
	if cell.sub == nil || cell.subOff {
		t.Fatal("picking a candidate did not clear 关闭字幕")
	}
	a.toggleSubtitleAuto()
	if cell.sub == nil {
		t.Fatal("turning auto-loading off dropped an explicit pick")
	}
}

func TestSubtitleMenuAndPickerDialog(t *testing.T) {
	a, video := subtitleTestApp(t)
	a.openCellMenu(0, pt(400, 300))
	entries := a.subtitleEntries(0)
	if len(entries) < 6 {
		t.Fatalf("subtitle menu has %d rows, want at least 6: %+v", len(entries), entries)
	}
	if entries[0].label != T("sub.off") || entries[0].checked {
		t.Fatalf("first row = %+v, want unchecked 关闭字幕", entries[0])
	}
	if entries[1].label != T("sub.autoMenu") || !entries[1].checked {
		t.Fatalf("second row = %+v, want checked 自动加载字幕", entries[1])
	}
	selected := 0
	candidates := 0
	for _, e := range entries {
		if strings.Contains(e.label, "movie.") {
			candidates++
			if e.checked {
				selected++
			}
		}
	}
	if candidates != 4 || selected != 1 {
		t.Fatalf("candidate rows = %d with %d ticked, want 4 with 1", candidates, selected)
	}
	if last := entries[len(entries)-1]; last.label != T("sub.more") {
		t.Fatalf("last row = %+v, want 更多字幕…", last)
	}
	a.closeCellMenu()

	a.openSubtitleDialog(0)
	if !a.subtitleOpen {
		t.Fatal("picker did not open for a local video")
	}
	tt := ui.NewTester(a.View, 1280, 800)
	tt.Frame()
	for _, want := range []string{
		"关闭字幕", "外挂字幕 · 4 个候选", "延迟", "字号",
		"小", "中", "大", "从文件选择…", "movie.zh-Hans.srt", "movie.en.srt",
	} {
		if !tt.HasText(want) {
			t.Fatalf("picker missing %q\ntexts: %v", want, tt.Texts())
		}
	}
	shot(t, tt, "subtitle-picker")

	// Clicking a candidate row shows it and remembers the pick.
	if err := tt.Click("movie.en.srt"); err != nil {
		t.Fatalf("click candidate: %v", err)
	}
	tt.Frame()
	cell := &a.playerPage.cells[0]
	if !sameSubtitlePath(cell.subPath, filepath.Join(filepath.Dir(video), "movie.en.srt")) {
		t.Fatalf("clicking a row chose %q, want movie.en.srt", cell.subPath)
	}
	if got := a.subtitles[data.LocalPathKey(video)].File; !sameSubtitlePath(got, cell.subPath) {
		t.Fatalf("picker pick was not remembered: %q", got)
	}

	// Clicking 关闭字幕 turns them off.
	if err := tt.Click("关闭字幕"); err != nil {
		t.Fatalf("click 关闭字幕: %v", err)
	}
	tt.Frame()
	if cell.sub != nil || !cell.subOff {
		t.Fatal("clicking 关闭字幕 did not turn captions off")
	}

	a.escapeAction()
	if a.subtitleOpen {
		t.Fatal("Esc did not close the picker")
	}
}

func TestSubtitleMenuDisabledWithoutLocalVideo(t *testing.T) {
	a := newTestApp()
	entries := a.subtitleEntries(0)
	if len(entries) != 1 || !entries[0].disabled || entries[0].label != T("msg.subtitleNeedsLocal") {
		t.Fatalf("live/empty cell subtitle menu = %+v, want one disabled hint", entries)
	}
	a.openSubtitleDialog(0)
	if a.subtitleOpen {
		t.Fatal("picker opened for a window without a local video")
	}
}

func TestSubtitleFileFromDiskJoinsCandidates(t *testing.T) {
	a, video := subtitleTestApp(t)
	cell := &a.playerPage.cells[0]
	a.attachSubtitle(cell)
	ext := filepath.Join(t.TempDir(), "extra.srt")
	writeTestSubtitle(t, ext, testSubSRT)
	track, err := subtitle.ParseFile(ext)
	if err != nil {
		t.Fatal(err)
	}
	a.useSubtitleFile(0, ext, track)
	if !sameSubtitlePath(cell.subPath, ext) {
		t.Fatalf("chosen file = %q, want %q", cell.subPath, ext)
	}
	found := false
	for _, c := range cell.subCands {
		if sameSubtitlePath(c.Path, ext) && c.Track != nil {
			found = true
		}
	}
	if !found {
		t.Fatal("chosen file did not join the candidate list")
	}
	if got := a.subtitles[data.LocalPathKey(video)].File; !sameSubtitlePath(got, ext) {
		t.Fatalf("chosen file was not remembered: %q", got)
	}
}

func TestSubtitleOverlayShowsCueAndHidesWhenOff(t *testing.T) {
	a, _ := subtitleTestApp(t)
	cell := &a.playerPage.cells[0]
	a.attachSubtitle(cell)
	tt := ui.NewTester(a.View, 1280, 800)
	tt.Frame()
	tt.Frame()
	if !tt.HasText("第一句") {
		t.Fatalf("overlay did not show the cue\ntexts: %v", tt.Texts())
	}
	shot(t, tt, "subtitle-overlay")
	a.setSubtitleOff(0)
	tt.Frame()
	if tt.HasText("第一句") {
		t.Fatal("overlay kept the cue after captions were turned off")
	}
}
