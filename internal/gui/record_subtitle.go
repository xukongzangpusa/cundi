// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Recordings are packet-copy fMP4 files; burning captions into the video would
// require a full decode/encode pipeline. Instead each segment gets a sidecar
// .srt with the same base name: the player's existing Discover finds it
// automatically on playback, and any other player reads it too.

type recSubCue struct {
	start, end time.Duration
	text       string
}

// recSubWriter collects the subtitles actually displayed during one recording
// segment. All fields are main-thread only.
type recSubWriter struct {
	path     string
	start    time.Time
	curText  string
	curStart time.Duration
	cues     []recSubCue
}

// onRecordSubtitleOpen starts a sidecar writer for a newly opened or rotated
// recording segment. It runs on the main thread via the recorder's file hook.
func (a *App) onRecordSubtitleOpen(i int, path string) {
	if i < 0 || i >= len(a.playerPage.cells) {
		return
	}
	cell := &a.playerPage.cells[i]
	a.finishRecordSubtitle(i)
	if !cell.recording || cell.sub == nil || cell.state != cellPlaying || cell.video == nil {
		return
	}
	cell.recSub = &recSubWriter{
		path:  strings.TrimSuffix(path, filepath.Ext(path)) + ".srt",
		start: time.Now(),
	}
}

// recordSubtitleCue tracks the caption shown at this instant. When the text
// changes, it closes the previous interval at the current recording offset.
func (a *App) recordSubtitleCue(cell *playerCell, text string) {
	w := cell.recSub
	if w == nil {
		return
	}
	elapsed := time.Since(w.start)
	if elapsed < 0 {
		elapsed = 0
	}
	if text == w.curText {
		return
	}
	if w.curText != "" {
		a.closeRecSubCue(w, elapsed)
	}
	w.curText = text
	w.curStart = elapsed
}

func (a *App) closeRecSubCue(w *recSubWriter, end time.Duration) {
	if w.curText == "" {
		return
	}
	if end <= w.curStart {
		end = w.curStart + time.Millisecond
	}
	w.cues = append(w.cues, recSubCue{start: w.curStart, end: end, text: w.curText})
	w.curText = ""
	w.curStart = 0
}

// finishRecordSubtitle closes the last cue and writes the sidecar if there is
// anything to save. It is called on stop, hourly rotation, clear and unbind.
func (a *App) finishRecordSubtitle(i int) {
	if i < 0 || i >= len(a.playerPage.cells) {
		return
	}
	cell := &a.playerPage.cells[i]
	w := cell.recSub
	if w == nil {
		return
	}
	cell.recSub = nil
	a.closeRecSubCue(w, time.Since(w.start))
	if len(w.cues) == 0 {
		return
	}
	var b strings.Builder
	for idx, c := range w.cues {
		fmt.Fprintf(&b, "%d\n%s --> %s\n%s\n\n",
			idx+1, formatSRTClock(c.start), formatSRTClock(c.end), c.text)
	}
	path := w.path
	go func() {
		defer func() {
			if r := recover(); r != nil {
				slog.Warn("subtitle: sidecar write panicked", "path", path, "err", r)
			}
		}()
		if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
			slog.Warn("subtitle: cannot write recording sidecar", "path", path, "err", err)
		}
	}()
}

func formatSRTClock(d time.Duration) string {
	ms := d.Milliseconds()
	if ms < 0 {
		ms = 0
	}
	h := ms / 3600000
	ms %= 3600000
	m := ms / 60000
	ms %= 60000
	s := ms / 1000
	ms %= 1000
	return fmt.Sprintf("%02d:%02d:%02d,%03d", h, m, s, ms)
}
