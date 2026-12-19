// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"strings"
	"testing"
	"time"

	"github.com/xukongzangpusa/cundi/internal/capture"
)

// TestReportCaptureShowsSummaryAndProblems: opening a capture must leave a
// readable line in the event panel, not only a picture (or a black window).
func TestReportCaptureShowsSummaryAndProblems(t *testing.T) {
	l := newLibraryApp(t)
	info := &capture.Info{
		Path:       `C:\caps\cam.pcap`,
		Kind:       capture.KindPCAP,
		Packets:    1102,
		RTPPackets: 1095,
		VideoCodec: "H.264",
		AudioCodec: "G.711A",
		Duration:   10720 * time.Millisecond,
		Playable:   true,
		Problems: []capture.Problem{
			{Level: capture.LevelWarn, Code: capture.CodeGaps, Args: []any{8}},
		},
	}
	l.reportCapture(0, info)

	var joined strings.Builder
	for _, e := range l.events {
		joined.WriteString(e.Text)
		joined.WriteString("\n")
	}
	text := joined.String()
	for _, want := range []string{"cam.pcap", "pcap", "1095", "H.264 + G.711A", "8 处不连续"} {
		if !strings.Contains(text, want) {
			t.Errorf("event panel misses %q in:\n%s", want, text)
		}
	}
}

// TestReportCaptureShowsSIPParamsAndStreams: the event panel must describe the
// negotiated stream, the decoded parameters and each RTP stream, not just the
// file summary.
func TestReportCaptureShowsSIPParamsAndStreams(t *testing.T) {
	l := newLibraryApp(t)
	info := &capture.Info{
		Path:       `C:\caps\cam.pcap`,
		Kind:       capture.KindPCAP,
		Packets:    1102,
		RTPPackets: 1095,
		VideoCodec: "H.264",
		AudioCodec: "G.711A",
		Duration:   10720 * time.Millisecond,
		Playable:   true,
		Streams: []capture.StreamInfo{
			{SSRC: 1, Packets: 1095, Bytes: 1335746, PayloadType: 96, SrcPort: 56242, DstPort: 30018, Primary: true},
		},
		SIPEvents: []capture.SIPEvent{
			{
				Index: 0, HasTime: true, TimeMS: 0, Src: "46.64.73.240", SrcPort: 15063, Dst: "46.64.72.10", DstPort: 80,
				IsRequest: true, Method: "INVITE", RequestURI: "sip:34020000001320000001@3402000000",
				CallID: "call-1", CSeq: "1252 INVITE",
				SDP: &capture.SDPInfo{Connection: "46.64.73.240", Media: []capture.SDPMedia{
					{Type: "video", Proto: "RTP/AVP", Port: 30018, Connection: "46.64.73.240",
						Formats: []string{"96"}, Rtpmap: map[string]string{"96": "PS/90000"}, Mode: "recvonly", SSRC: "0425000018"},
				}},
			},
		},
		Analysis: &capture.StreamAnalysis{
			RTPPackets: 1095, PayloadType: 96, SSRC: 1, SeqFirst: 1, SeqLast: 1104, SeqGaps: 8,
			TSSpan: 10720 * time.Millisecond, PSPacks: 269, PES: 834, VideoFrames: 834, KeyFrames: 5,
			Width: 1920, Height: 1080, SPSOK: true, Profile: "Main", Level: "4.1", Chroma: "4:2:0", BitDepth: 8,
			SPSFPS: 25, MeasuredFPS: 25, PSSpan: 10720 * time.Millisecond,
			VideoKbps: 945.7, TotalKbps: 945.7, NALCounts: map[string]int{"SPS": 5},
			AudioRate: 8000, AudioChannels: 1, AudioBits: 8,
		},
	}
	l.reportCapture(0, info)

	var joined strings.Builder
	for _, e := range l.events {
		joined.WriteString(e.Text)
		joined.WriteString("\n")
	}
	text := joined.String()
	for _, want := range []string{
		"RTP 流：SSRC 0x00000001", "端口 56242→30018", "主媒体流",
		"SIP 事件 +0.000s：INVITE", "Call-ID call-1",
		"SDP 媒体：video RTP/AVP，端口 30018", "96=PS/90000", "recvonly",
		"视频参数：H.264 Main@L4.1 1920x1080 4:2:0 8bit", "SPS 帧率 25.00，实测帧率 25.00",
		"音频参数：G.711A，8000 Hz，1 声道，8 bit",
		"码率：视频 945.7 kbps",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("event panel misses %q in:\n%s", want, text)
		}
	}
}

// TestReportCaptureMarksUnplayable: a capture with no RTP is an error line, so
// the panel does not read like a successful open.
func TestReportCaptureMarksUnplayable(t *testing.T) {
	l := newLibraryApp(t)
	info := &capture.Info{
		Path:       `C:\caps\sip.pcap`,
		Kind:       capture.KindPCAP,
		Packets:    42,
		UDPPackets: 42,
		Playable:   false,
		Problems: []capture.Problem{
			{Level: capture.LevelError, Code: capture.CodeNoRTP, Args: []any{42, 42, 0}},
		},
	}
	l.reportCapture(0, info)
	if len(l.events) != 2 {
		t.Fatalf("events = %d, want a summary and one finding", len(l.events))
	}
	if l.events[0].Level != eventError || l.events[1].Level != eventError {
		t.Fatalf("levels = %v/%v, want both error", l.events[0].Level, l.events[1].Level)
	}
	if !strings.Contains(l.events[1].Text, "没有 RTP 媒体流") {
		t.Errorf("finding = %q", l.events[1].Text)
	}
}
