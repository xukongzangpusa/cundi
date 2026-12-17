// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/xukongzangpusa/cundi/internal/capture"
)

// A capture file is a recording of the wire, not a container: playing it means
// reading the RTP payloads back out and handing them to the demuxer. The
// findings that reading produced go to the event panel, so an operator whose
// window stays black can read why instead of guessing.

// isCaptureAddress reports whether an address names a pcap/pcapng/rtpdump file.
func isCaptureAddress(raw string) bool {
	return capture.IsCaptureFile(localFilePath(strings.TrimSpace(raw)))
}

// captureCell reports whether a window's source is a capture file. The address
// it most recently opened wins, so a row bound over the cell cannot make the
// transport think the old capture is still showing.
func (a *App) cellHoldsCapture(cell *playerCell) bool {
	path := cell.playAddr
	if path == "" {
		path = cell.addr
	}
	return isCaptureAddress(path)
}

// captureCodec names the tracks a capture carries.
func captureCodec(info *capture.Info) string {
	video, audio := info.VideoCodec, info.AudioCodec
	switch {
	case video != "" && audio != "":
		return S("capture.codecBoth", video, audio)
	case video != "":
		return S("capture.videoOnly", video)
	case audio != "":
		return S("capture.audioOnly", audio)
	default:
		return T("capture.codecUnknown")
	}
}

// captureLength is the stream's wall time, or 时长未知 when the timestamps do
// not span far enough to tell. A short recording keeps its tenths of a second:
// knowing that a capture is 5.6 s rather than "about five" is the difference
// between a usable and a useless diagnostic. Past a minute the clock reads the
// same on the transport bar.
func captureLength(d time.Duration) string {
	if d <= 0 {
		return T("capture.lengthUnknown")
	}
	if d < time.Minute {
		return fmt.Sprintf("%.1fs", d.Seconds())
	}
	return mediaClock(d)
}

// captureEventLevel maps a finding's weight to the panel's dot.
func captureEventLevel(level capture.Level) eventLevel {
	switch level {
	case capture.LevelWarn:
		return eventWarn
	case capture.LevelError:
		return eventError
	default:
		return eventInfo
	}
}

// reportCapture records one capture's summary and every finding in the event
// panel and the window's own log. It runs on the main thread.
func (a *App) reportCapture(cell int, info *capture.Info) {
	if info == nil || cell < 0 {
		return
	}
	level := eventInfo
	if !info.Playable {
		level = eventError
	}
	summary := S("capture.summary",
		filepath.Base(info.Path), string(info.Kind), info.Packets, info.RTPPackets,
		captureCodec(info), captureLength(info.Duration))
	a.addEvent(level, cell, a.eventText(cell, summary))
	for _, p := range info.Problems {
		a.addEvent(captureEventLevel(p.Level), cell, a.eventText(cell, S(p.Code, p.Args...)))
	}
}
