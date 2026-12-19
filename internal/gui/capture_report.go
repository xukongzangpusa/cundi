// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"fmt"
	"path/filepath"
	"sort"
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
	p := localFilePath(strings.TrimSpace(raw))
	return capture.IsCaptureFile(p) || capture.SniffFile(p)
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

// nalSummary renders a NAL type distribution as "SPS 1, PPS 1, IDR 5" for the
// event line. The type names are the codec's own, so they read the same in every
// language and need no translation.
func nalSummary(an *capture.StreamAnalysis) string {
	if an == nil || len(an.NALCounts) == 0 {
		return "-"
	}
	keys := make([]string, 0, len(an.NALCounts))
	for k := range an.NALCounts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s %d", k, an.NALCounts[k]))
	}
	return strings.Join(parts, ", ")
}

// captureBytes renders a byte count for the stream list.
func captureBytes(n int64) string {
	switch {
	case n < 1024:
		return fmt.Sprintf("%d B", n)
	case n < 1024*1024:
		return fmt.Sprintf("%.1f KB", float64(n)/1024)
	default:
		return fmt.Sprintf("%.1f MB", float64(n)/(1024*1024))
	}
}

// sipEventLine renders one SIP message found in a capture.
func sipEventLine(ev capture.SIPEvent) string {
	timePart := ""
	if ev.HasTime {
		timePart = fmt.Sprintf(" +%.3fs", float64(ev.TimeMS)/1000)
	}
	callID := ev.CallID
	if callID == "" {
		callID = "-"
	}
	cseq := ev.CSeq
	if cseq == "" {
		cseq = "-"
	}
	if ev.IsRequest {
		return S("capture.sip.request", timePart, ev.Method, ev.RequestURI,
			ev.Src, ev.SrcPort, ev.Dst, ev.DstPort, callID, cseq)
	}
	return S("capture.sip.response", timePart, ev.StatusCode, ev.StatusText,
		ev.Src, ev.SrcPort, ev.Dst, ev.DstPort, callID, cseq)
}

// sdpMediaLine renders one negotiated media stream: transport, port, address,
// payload encoding and the attributes that decide how it is carried.
func sdpMediaLine(m capture.SDPMedia) string {
	conn := m.Connection
	if conn == "" {
		conn = "-"
	}
	payload := m.PayloadDesc()
	if payload == "" {
		payload = "-"
	}
	extras := ""
	if m.Setup != "" {
		extras += ", setup=" + m.Setup
	}
	if m.SSRC != "" {
		extras += ", SSRC(y)=" + m.SSRC
	}
	if m.Mode != "" {
		extras += ", " + m.Mode
	}
	return S("capture.sdp.media", m.Type, m.Proto, m.Port, conn, payload, extras)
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

	// Each RTP stream the capture carries, so a multi-SSRC capture shows what
	// was there and which one is played.
	for _, st := range info.Streams {
		note := ""
		if st.Primary {
			note = T("capture.stream.primary")
		}
		a.addEvent(eventInfo, cell, a.eventText(cell, S("capture.stream.item",
			st.SSRC, st.PayloadType, st.Packets, captureBytes(st.Bytes),
			st.SrcPort, st.DstPort, note)))
	}

	// SIP signalling and the SDP media it negotiated. Identical media lines
	// from the INVITE and the 200 answer are shown once.
	sdpSeen := map[string]bool{}
	for _, ev := range info.SIPEvents {
		a.addEvent(eventInfo, cell, a.eventText(cell, sipEventLine(ev)))
		if ev.SDP == nil {
			continue
		}
		for _, m := range ev.SDP.Media {
			line := sdpMediaLine(m)
			if sdpSeen[line] {
				continue
			}
			sdpSeen[line] = true
			a.addEvent(eventInfo, cell, a.eventText(cell, line))
		}
	}

	// The three-layer reading of the stream, so the panel shows what the capture
	// is made of - RTP pacing, PS structure and the elementary streams - not just
	// its codec and length. Emitted for every format, so a Wireshark pcap answers
	// the same questions as a media server dump.
	if info.Playable && info.Analysis != nil {
		an := info.Analysis
		a.addEvent(eventInfo, cell, a.eventText(cell, S("capture.analysis.rtp",
			an.RTPPackets, an.PayloadType, an.SSRC, an.SeqFirst, an.SeqLast, an.SeqGaps,
			captureLength(an.TSSpan), an.TSBackward, an.TSNonStep, an.MaxTSStep, an.TSJump, an.Markers)))
		a.addEvent(eventInfo, cell, a.eventText(cell, S("capture.analysis.ps",
			an.PSPacks, an.PES, an.PESNoPTS, an.DTSBack, an.DTSJump, an.PSBytes)))
		a.addEvent(eventInfo, cell, a.eventText(cell, S("capture.analysis.es",
			an.VideoFrames, an.AudioFrames, an.KeyFrames, captureLength(an.MaxGOP), nalSummary(an))))
		if an.HasWall && an.TSSpan > 0 && an.WallSpan > 0 {
			rate := fmt.Sprintf("%.2f", an.TSSpan.Seconds()/an.WallSpan.Seconds())
			a.addEvent(eventInfo, cell, a.eventText(cell, S("capture.analysis.rate",
				rate, captureLength(an.TSSpan), captureLength(an.WallSpan), captureLength(an.MaxWallGap))))
		}
		// Stream parameters: what the SPS declares, what the PES clock measures
		// and how many bits per second the capture carries.
		if an.SPSOK {
			profile := an.Profile
			// The Main tier is the default for H.265 and stays unwritten, so
			// the label reads Main@L4.1 rather than Main Main@L4.1.
			if an.Tier != "" && an.Tier != "Main" {
				profile += " " + an.Tier
			}
			if profile != "" && an.Level != "" {
				profile = fmt.Sprintf("%s@L%s", profile, an.Level)
			}
			a.addEvent(eventInfo, cell, a.eventText(cell, S("capture.params.video",
				info.VideoCodec, profile, an.Width, an.Height, an.Chroma, an.BitDepth,
				an.SPSFPS, an.MeasuredFPS)))
		} else if info.VideoCodec != "" {
			a.addEvent(eventInfo, cell, a.eventText(cell, S("capture.params.videoRaw",
				info.VideoCodec, an.MeasuredFPS)))
		}
		if info.AudioCodec != "" {
			if an.AudioRate > 0 {
				a.addEvent(eventInfo, cell, a.eventText(cell, S("capture.params.audio",
					info.AudioCodec, an.AudioRate, an.AudioChannels, an.AudioBits)))
			} else {
				a.addEvent(eventInfo, cell, a.eventText(cell, S("capture.params.audioRaw", info.AudioCodec)))
			}
		}
		a.addEvent(eventInfo, cell, a.eventText(cell, S("capture.params.bitrate",
			an.VideoKbps, an.AudioKbps, an.TotalKbps, captureLength(an.PSSpan))))
	}
	for _, p := range info.Problems {
		a.addEvent(captureEventLevel(p.Level), cell, a.eventText(cell, S(p.Code, p.Args...)))
	}
}
