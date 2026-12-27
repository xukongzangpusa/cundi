// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/xukongzangpusa/cundi/internal/data"
	"github.com/xukongzangpusa/cundi/pkg/capture"
	"github.com/xukongzangpusa/cundi/pkg/subtitle"
)

// External text subtitles for local videos. The parsing lives in pkg/subtitle;
// this file keeps each window's choice and draws the active cue over the foot
// of the picture. The playback watchdog (every 100 ms while something plays)
// recomputes the cue and publishes it only when the text, size or placement
// changed, so a subtitle costs no repaint between cues.

const (
	// subDelayStep is how far the picker's delay buttons move the captions.
	subDelayStep = 500 * time.Millisecond
	// subDelayLimit caps the delay so a few clicks cannot push captions out of
	// the film entirely.
	subDelayLimit = 30 * time.Second
	// subMenuCandidates is how many candidates the right-click sub-menu lists;
	// the picker dialog lists every one.
	subMenuCandidates = 5
	// subMaxLines is how many lines of one cue the overlay paints; a longer cue
	// keeps its first two and ends the second with an ellipsis.
	subMaxLines = 2
)

// Text size levels. The stored name is empty for the medium default, so a
// preference without a size keeps the default.
const (
	subSizeSmall = iota
	subSizeMedium
	subSizeLarge
)

func subtitleSizeName(level int) string {
	switch level {
	case subSizeSmall:
		return "small"
	case subSizeLarge:
		return "large"
	}
	return ""
}

func subtitleSizeLevel(name string) int {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "small":
		return subSizeSmall
	case "large":
		return subSizeLarge
	}
	return subSizeMedium
}

// subPref is one local video's stored caption choice, keyed by the lowercased
// path data.LocalPathKey gives. An empty File with Off false means no explicit
// pick: the automatic candidate applies while 自动加载字幕 is on.
type subPref struct {
	File    string `json:"file,omitempty"`
	Off     bool   `json:"off,omitempty"`
	DelayMs int    `json:"delayMs,omitempty"`
	Size    string `json:"size,omitempty"`
}

// subView is what the overlay paints for one window: the text, its bottom
// offset inside the cell and its font size. It is the value of the cell's
// signal, so the watchdog only repaints when one of them changes.
type subView struct {
	Text   string
	Bottom float32
	Size   float32
}

// subtitleSignal returns the cell's overlay signal, making it on first use.
func (a *App) subtitleSignal(cell *playerCell) *ui.Signal[subView] {
	if cell.subSig == nil {
		cell.subSig = ui.NewSignal(subView{})
	}
	return cell.subSig
}

// subtitlePrefCopy hands out a copy of the stored caption choices, so the
// document never aliases the live map.
func (a *App) subtitlePrefCopy() map[string]subPref {
	if len(a.subtitles) == 0 {
		return nil
	}
	out := make(map[string]subPref, len(a.subtitles))
	for k, v := range a.subtitles {
		out[k] = v
	}
	return out
}

// subtitlePrepare makes sure a local cell's candidates and choice belong to the
// video it holds. It runs when a file opens, when the cell menu opens and when
// the picker opens, so a stopped-then-replayed cell keeps the operator's pick
// while a different file starts from its stored preference or the default
// candidate. It reports false when the cell is not a plain local video (a live
// stream or a capture), which has no external subtitles.
func (a *App) subtitlePrepare(cell *playerCell) bool {
	raw := strings.TrimSpace(cell.addr)
	if !cell.local || raw == "" || isCaptureAddress(raw) {
		return false
	}
	video := localFilePath(raw)
	if video == "" || capture.IsCaptureFile(video) {
		return false
	}
	if cell.subVideo == video {
		return true
	}
	// Another file: drop the old captions and start from this file's stored
	// preference.
	cell.subVideo = video
	cell.subCands = subtitle.Discover(video)
	cell.sub = nil
	cell.subPath = ""
	cell.subOff = false
	cell.subDelay = 0
	cell.subSize = subSizeMedium
	key := data.LocalPathKey(video)
	pref, stored := a.subtitles[key]
	if stored {
		cell.subDelay = time.Duration(pref.DelayMs) * time.Millisecond
		if cell.subDelay > subDelayLimit {
			cell.subDelay = subDelayLimit
		}
		if cell.subDelay < -subDelayLimit {
			cell.subDelay = -subDelayLimit
		}
		cell.subSize = subtitleSizeLevel(pref.Size)
		cell.subOff = pref.Off
	}
	if cell.subOff {
		return true
	}
	if stored && pref.File != "" {
		if idx := a.ensureSubtitleCandidate(cell, pref.File); idx >= 0 && cell.subCands[idx].Track != nil {
			cell.sub = cell.subCands[idx].Track
			cell.subPath = cell.subCands[idx].Path
			return true
		}
	}
	if a.subtitleAuto {
		selectSubtitleDefault(cell)
	}
	return true
}

// ensureSubtitleCandidate finds path among the cell's candidates, parsing and
// adding it when the operator picked a file outside the video's folder. It
// returns -1 when the file is gone or cannot be parsed.
func (a *App) ensureSubtitleCandidate(cell *playerCell, path string) int {
	for k := range cell.subCands {
		if sameSubtitlePath(cell.subCands[k].Path, path) {
			return k
		}
	}
	if path == "" {
		return -1
	}
	if _, err := os.Stat(path); err != nil {
		return -1
	}
	track, err := subtitle.ParseFile(path)
	if err != nil {
		return -1
	}
	format, _ := subtitle.FormatOf(path)
	cell.subCands = append(cell.subCands, subtitle.Candidate{
		Path:   path,
		Name:   filepath.Base(path),
		Format: format,
		Track:  track,
	})
	return len(cell.subCands) - 1
}

// sameSubtitlePath compares two caption paths the way the platform's file
// system does for this purpose: cleaned and case-insensitive.
func sameSubtitlePath(a, b string) bool {
	return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
}

// selectSubtitleDefault picks the first readable full-caption candidate in the
// order Discover sorted them, falling back to a forced one when nothing else
// exists.
func selectSubtitleDefault(cell *playerCell) {
	cell.sub, cell.subPath = nil, ""
	for _, c := range cell.subCands {
		if c.Track != nil && !c.Forced {
			cell.sub, cell.subPath = c.Track, c.Path
			return
		}
	}
	for _, c := range cell.subCands {
		if c.Track != nil {
			cell.sub, cell.subPath = c.Track, c.Path
			return
		}
	}
}

// attachSubtitle prepares a cell that just opened a stream and publishes the
// cue at its starting position.
func (a *App) attachSubtitle(cell *playerCell) {
	if !a.subtitlePrepare(cell) {
		a.resetCellSubtitle(cell)
		return
	}
	a.updateCellSubtitle(cell)
}

// resetCellSubtitle drops a cell's caption state for a new file or a stream
// that has none; the stored preferences for the video stay.
func (a *App) resetCellSubtitle(cell *playerCell) {
	cell.subVideo = ""
	cell.subCands = nil
	cell.sub = nil
	cell.subPath = ""
	cell.subOff = false
	cell.subDelay = 0
	cell.subSize = subSizeMedium
	a.clearSubtitleView(cell)
}

// clearSubtitleView empties the overlay without touching the chosen captions:
// a stop, a failed attempt or a seek's retired chain hides the cue.
func (a *App) clearSubtitleView(cell *playerCell) {
	cell.subView = subView{}
	if cell.subSig != nil {
		cell.subSig.Set(subView{})
	}
}

// updateCellSubtitle recomputes the lines at the cell's current position and
// publishes them when the text, size or placement changed. The playback
// watchdog calls it every 100 ms; opening a file, seeking, picking a subtitle
// and changing the delay or size call it at once.
func (a *App) updateCellSubtitle(cell *playerCell) {
	sig := a.subtitleSignal(cell)
	var v subView
	if cell.sub != nil && cell.state == cellPlaying && cell.video != nil && !(cell.paused && cell.snap != nil) {
		pos := a.localPosition(cell) + cell.subDelay
		if pos < 0 {
			pos = 0
		}
		if lines := cell.sub.At(pos); len(lines) > 0 {
			v = a.subtitleView(cell, lines)
		}
	}
	if v != cell.subView {
		cell.subView = v
		sig.Set(v)
	}
}

// subtitleView lays one cue over the cell: its text, the bottom offset that
// puts it at the foot of the picture inside the letterbox Contain leaves, and a
// font size that follows the picture's height and the chosen level.
func (a *App) subtitleView(cell *playerCell, lines []string) subView {
	if len(lines) > subMaxLines {
		kept := append([]string(nil), lines[:subMaxLines]...)
		kept[subMaxLines-1] += "…"
		lines = kept
	}
	text := strings.Join(lines, "\n")
	cw, ch := cell.viewW, cell.viewH
	if cw <= 0 || ch <= 0 {
		// Before the first layout pass: estimate from the window divided by the
		// grid so the first cue already sits near its place.
		if c := a.mainCtx; c != nil {
			sz := c.Size().Peek()
			n := float32(playerCols(a.playerPage.split))
			if n > 0 {
				cw, ch = sz.Width/n, sz.Height/n
			}
		}
	}
	if cw <= 0 || ch <= 0 {
		cw, ch = 640, 360
	}
	picH := ch
	if cell.video != nil {
		if vw, vh := cell.video.Size(); vw > 0 && vh > 0 {
			cellAspect := cw / ch
			videoAspect := float32(vw) / float32(vh)
			if videoAspect > cellAspect {
				// Wider than the cell: black bars above and below the picture.
				picH = cw / videoAspect
			}
		}
	}
	size := picH * 0.055
	switch cell.subSize {
	case subSizeSmall:
		size *= 0.85
	case subSizeLarge:
		size *= 1.2
	}
	if size < 11 {
		size = 11
	}
	if size > 40 {
		size = 40
	}
	gap := picH * 0.05
	if gap < 6 {
		gap = 6
	}
	if gap > 30 {
		gap = 30
	}
	if cell.sourceName != "" && !a.bareMode {
		// Keep the cue clear of the window's name in the lower-left corner.
		gap += 10
	}
	bottom := (ch-picH)/2 + gap
	return subView{Text: text, Bottom: bottom, Size: size}
}

// subtitleOverlay paints the cell's active cue over the foot of the picture. It
// ignores the pointer so clicks and the context menu stay with the cell, and it
// sits under the name and hover actions so those remain readable on top.
func (a *App) subtitleOverlay(i int) {
	cell := &a.playerPage.cells[i]
	sig := a.subtitleSignal(cell)
	ui.Show(func() bool {
		a.rev.player.Get()
		v := sig.Get()
		return v.Text != "" && cell.state == cellPlaying && cell.video != nil && !(cell.paused && cell.snap != nil)
	}, func() {
		ui.Box().Style(
			s.Position(s.Absolute), s.Left(0), s.Right(0),
			s.Bottom(func() float32 { return sig.Get().Bottom }),
			s.Align(s.Center), s.Justify(s.Center),
			s.Padding(0, 10),
		).IgnoreInput(true).Children(func() {
			ui.Text(func() string { return sig.Get().Text }).Style(
				s.FontSize(func() float32 { return sig.Get().Size }),
				s.FontWeight(600),
				s.TextColor(s.RGBA(255, 255, 255, 0.97)),
				ui.TextStroke(2.5, s.RGBA(0, 0, 0, 0.78)),
				ui.TextShadow(0, 1, 4, s.RGBA(0, 0, 0, 0.85)),
				s.TextAlign(s.Center),
				s.MaxWidth(s.Percent(94)),
				s.MaxLines(subMaxLines),
				s.Ellipsis("…"),
			)
		})
	})
}

// ---- actions ----

// pickSubtitle shows candidate idx in window i and remembers the pick for the
// video.
func (a *App) pickSubtitle(i, idx int) {
	if i < 0 || i >= a.playerPage.split {
		return
	}
	cell := &a.playerPage.cells[i]
	if idx < 0 || idx >= len(cell.subCands) {
		return
	}
	c := cell.subCands[idx]
	if c.Track == nil {
		if c.Err != nil {
			a.toast(T("err.subtitleParse") + c.Err.Error())
		} else {
			a.toast(T("sub.unsupported"))
		}
		return
	}
	cell.sub, cell.subPath, cell.subOff = c.Track, c.Path, false
	a.rememberSubtitlePref(cell)
	a.updateCellSubtitle(cell)
	a.refreshMenu()
	a.touchDialogs()
	a.playerChanged()
}

// setSubtitleOff turns captions off for window i and remembers that choice for
// the video, so reopening it does not bring them back.
func (a *App) setSubtitleOff(i int) {
	if i < 0 || i >= a.playerPage.split {
		return
	}
	cell := &a.playerPage.cells[i]
	cell.sub, cell.subPath, cell.subOff = nil, "", true
	a.rememberSubtitlePref(cell)
	a.updateCellSubtitle(cell)
	a.refreshMenu()
	a.touchDialogs()
	a.playerChanged()
}

// useSubtitleFile shows a caption file the operator chose from disk, adding it
// to the window's candidates when it is not already one of them.
func (a *App) useSubtitleFile(i int, path string, track *subtitle.Track) {
	if i < 0 || i >= a.playerPage.split || track == nil {
		return
	}
	cell := &a.playerPage.cells[i]
	idx := -1
	for k := range cell.subCands {
		if sameSubtitlePath(cell.subCands[k].Path, path) {
			idx = k
			break
		}
	}
	if idx < 0 {
		format, _ := subtitle.FormatOf(path)
		cell.subCands = append(cell.subCands, subtitle.Candidate{
			Path:   path,
			Name:   filepath.Base(path),
			Format: format,
			Track:  track,
		})
		idx = len(cell.subCands) - 1
	} else {
		cell.subCands[idx].Track = track
		cell.subCands[idx].Err = nil
	}
	a.pickSubtitle(i, idx)
	a.touchDialogs()
}

// adjustSubtitleDelay moves window i's captions by delta.
func (a *App) adjustSubtitleDelay(i int, delta time.Duration) {
	if i < 0 || i >= a.playerPage.split {
		return
	}
	a.setSubtitleDelay(i, a.playerPage.cells[i].subDelay+delta)
}

// setSubtitleDelay sets window i's caption delay, clamped to the limit.
func (a *App) setSubtitleDelay(i int, d time.Duration) {
	if i < 0 || i >= a.playerPage.split {
		return
	}
	if d > subDelayLimit {
		d = subDelayLimit
	}
	if d < -subDelayLimit {
		d = -subDelayLimit
	}
	cell := &a.playerPage.cells[i]
	if cell.subDelay == d {
		return
	}
	cell.subDelay = d
	a.rememberSubtitlePref(cell)
	a.updateCellSubtitle(cell)
	a.refreshMenu()
	a.touchDialogs()
}

// setSubtitleSize sets window i's caption size level.
func (a *App) setSubtitleSize(i, level int) {
	if i < 0 || i >= a.playerPage.split {
		return
	}
	if level < subSizeSmall {
		level = subSizeSmall
	}
	if level > subSizeLarge {
		level = subSizeLarge
	}
	cell := &a.playerPage.cells[i]
	if cell.subSize == level {
		return
	}
	cell.subSize = level
	a.rememberSubtitlePref(cell)
	a.updateCellSubtitle(cell)
	a.refreshMenu()
	a.touchDialogs()
}

// toggleSubtitleAuto flips 自动加载字幕. Windows already open follow: turning it
// on loads the default candidate where nothing was chosen or turned off;
// turning it off drops only the automatic picks, leaving explicit choices.
func (a *App) toggleSubtitleAuto() {
	a.subtitleAuto = !a.subtitleAuto
	a.savePrefs()
	for i := 0; i < a.playerPage.split; i++ {
		cell := &a.playerPage.cells[i]
		if !cell.local || cell.subVideo == "" {
			continue
		}
		pref, stored := a.subtitles[data.LocalPathKey(cell.subVideo)]
		if a.subtitleAuto {
			if cell.sub == nil && !cell.subOff && !(stored && (pref.Off || pref.File != "")) {
				selectSubtitleDefault(cell)
				a.updateCellSubtitle(cell)
			}
		} else if cell.sub != nil && !(stored && (pref.Off || pref.File != "")) {
			cell.sub, cell.subPath = nil, ""
			a.updateCellSubtitle(cell)
		}
	}
	a.refreshMenu()
	a.playerChanged()
	a.touchDialogs()
	if a.subtitleAuto {
		a.toast(T("msg.subtitleAutoOn"))
	} else {
		a.toast(T("msg.subtitleAutoOff"))
	}
}

// rememberSubtitlePref stores window i's caption choice, delay and size for its
// video, deleting the entry when it is back to the plain default.
func (a *App) rememberSubtitlePref(cell *playerCell) {
	if cell.subVideo == "" {
		return
	}
	p := subPref{
		File:    cell.subPath,
		Off:     cell.subOff,
		DelayMs: int(cell.subDelay / time.Millisecond),
		Size:    subtitleSizeName(cell.subSize),
	}
	if p.Off {
		p.File = ""
	}
	key := data.LocalPathKey(cell.subVideo)
	if p == (subPref{}) {
		if _, ok := a.subtitles[key]; !ok {
			return
		}
		delete(a.subtitles, key)
		a.savePrefs()
		return
	}
	if a.subtitles == nil {
		a.subtitles = make(map[string]subPref)
	}
	if len(a.subtitles) >= 200 {
		if _, ok := a.subtitles[key]; !ok {
			for k := range a.subtitles {
				delete(a.subtitles, k)
				break
			}
		}
	}
	a.subtitles[key] = p
	a.savePrefs()
}

// subtitleLangLabel names a candidate's language tag in the interface language.
func subtitleLangLabel(lang string) string {
	switch lang {
	case "zh-Hans":
		return T("menu.langZh")
	case "zh-Hant":
		return T("sub.langZhHant")
	case "en":
		return T("menu.langEn")
	case "ja":
		return T("sub.langJa")
	case "ko":
		return T("sub.langKo")
	case "fr":
		return T("sub.langFr")
	case "de":
		return T("sub.langDe")
	case "es":
		return T("sub.langEs")
	case "ru":
		return T("sub.langRu")
	case "pt":
		return T("sub.langPt")
	case "it":
		return T("sub.langIt")
	}
	return T("sub.langUntagged")
}

// subtitleDelayLabel formats a caption delay with its sign, e.g. "+0.5 s".
func subtitleDelayLabel(d time.Duration) string {
	ms := d / time.Millisecond
	if ms == 0 {
		return "0.0 s"
	}
	return fmt.Sprintf("%+.1f s", float64(ms)/1000)
}

// subtitleEntries builds the 字幕 sub-menu of a window's context menu: 关闭字幕,
// 自动加载字幕, up to subMenuCandidates candidates with a tick on the shown one,
// and 更多字幕… for the full picker. A window without a local video gets one
// disabled hint instead.
func (a *App) subtitleEntries(i int) []menuEntry {
	if i < 0 || i >= a.playerPage.split {
		return nil
	}
	cell := &a.playerPage.cells[i]
	if !cell.local || cell.subVideo == "" {
		return []menuEntry{{label: T("msg.subtitleNeedsLocal"), disabled: true}}
	}
	items := []menuEntry{
		{label: T("sub.off"), checked: cell.sub == nil, onClick: func() {
			a.closeCellMenu()
			a.setSubtitleOff(i)
		}},
		{label: T("sub.autoMenu"), checked: a.subtitleAuto, onClick: func() {
			a.closeCellMenu()
			a.toggleSubtitleAuto()
		}},
	}
	if len(cell.subCands) > 0 {
		items = append(items, menuSep())
		for idx, c := range cell.subCands {
			if idx >= subMenuCandidates {
				break
			}
			idx, c := idx, c
			label := subtitleLangLabel(c.Language) + " · " + c.Name
			disabled := c.Track == nil
			if disabled {
				label += " (" + T("sub.unsupported") + ")"
			}
			items = append(items, menuEntry{
				label:    label,
				checked:  cell.sub != nil && sameSubtitlePath(cell.subPath, c.Path),
				disabled: disabled,
				onClick: func() {
					a.closeCellMenu()
					a.pickSubtitle(i, idx)
				},
			})
		}
	}
	items = append(items, menuSep(), menuEntry{label: T("sub.more"), onClick: func() {
		a.closeCellMenu()
		a.openSubtitleDialog(i)
	}})
	return items
}
